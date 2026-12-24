package main

// The bridge: the interface in a browser, against the real Go side.
// Ported from FrameFairy's cmd/framefairy-app/bridge_test.go, issue #11,
// and every walk runs on it since #152.
//
// A mock in web/mock once answered the interface's requests with a
// stand-in written in TypeScript. It was a second Go side, and it drifted
// from the first: a walk could pass against it while the app broke, so it
// is gone. The bridge answers them with the routes the app serves, made
// by wire in routes.go, over an app's folder of its own: the real store,
// the engine and its runs, Draft, Report a Problem, its draft and its
// zip, Dictate, the updating and the log. Only what wire takes from the
// window and the world around it is a stand-in: the events, which go to
// the browser as server-sent events, the open box, the report window,
// Finder, Chrome, the clipboard, the microphone, the speech model, Exa,
// llama-server with its language model, and the network beyond.
//
// The browser side is web/bridge/runtime.ts, which takes the place of
// the Wails runtime, built into the interface by web/bridge/vite.config.ts.
// web/walks/lib/bridge.mjs starts the bridge for a walk file. See The
// bridge in docs/INTERFACE.md.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/browser"
	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/fetch"
	"github.com/timmrkz/speakertrail/internal/keys"
	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/speech"
	"github.com/timmrkz/speakertrail/internal/store"
)

// bus is what the Go side tells the interface, Wails's app.Event.Emit,
// for every browser listening on /bridge/events.
type bus struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

func newBus() *bus { return &bus{subs: map[chan []byte]struct{}{}} }

// Emit sends what the app tells its windows, the way Wails carries it:
// one piece of data as itself, none or several as a list.
func (b *bus) Emit(name string, data ...any) bool {
	var carried any = data
	if len(data) == 1 {
		carried = data[0]
	}
	body, err := json.Marshal(map[string]any{"name": name, "data": carried})
	if err != nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for c := range b.subs {
		// A browser that does not keep up misses an event rather than
		// holding up what sent it, which is what Wails does too. It is
		// said, since a walk waiting on that event then waits for good,
		// and the reason is in what the bridge printed.
		select {
		case c <- body:
		default:
			fmt.Fprintf(os.Stderr, "the bridge dropped %q for a page that did not keep up\n", name)
		}
	}
	return true
}

// listen is a listener on the bus, as a page is, for a test.
func (b *bus) listen() heard {
	c := make(chan []byte, 256)
	b.mu.Lock()
	b.subs[c] = struct{}{}
	b.mu.Unlock()
	return c
}

// heard is what a listener on the bus was told.
type heard chan []byte

// drain is the names of the events told since the last drain.
func (h heard) drain() []string {
	var names []string
	for {
		select {
		case body := <-h:
			var ev struct{ Name string }
			_ = json.Unmarshal(body, &ev)
			names = append(names, ev.Name)
		default:
			return names
		}
	}
}

func (b *bus) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	c := make(chan []byte, 256)
	b.mu.Lock()
	b.subs[c] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.subs, c)
		b.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, ": open\n\n")
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case body := <-c:
			_, _ = fmt.Fprintf(w, "data: %s\n\n", body)
			flusher.Flush()
		}
	}
}

// bridge is the app's routes over a folder of its own, and what a walk
// can ask of it besides what the interface asks, under /bridge/.
type bridge struct {
	t     *testing.T
	home  string
	dir   string
	bus   *bus
	exa   *inventedExa
	model *inventedModel
	wired *SpeakerTrail
	// st is the app's store, which /bridge/profile-texts gives texts to.
	st *store.Store
	mu sync.Mutex
	// picked counts the screenshots the open box handed over, so each
	// has a name of its own.
	picked int
	// shown is every file shown in Finder, a report among them, and
	// opened every link opened in Chrome.
	shown, opened []string
	// chromeHidden says macOS keeps the app from reading Chrome's profiles.
	chromeHidden bool
	// grounds every colour a window was given, its name and the colour,
	// "app #131314", see ground.go.
	grounds []string
	// showFails is why the next file Finder is asked to show is not
	// shown, when a walk asked for that, see /bridge/show-fails.
	showFails string
	// clipboardFails says the Mac takes nothing on the clipboard next
	// time, when a walk asked for that, see /bridge/clipboard-fails.
	clipboardFails bool
	// channels is the channel list the app updates from, and ups the
	// app's updating, see bridge_updates_test.go.
	channels *channelServer
	ups      *updating
	// builder makes the builds on this Mac, and runs nothing.
	builder *fakeBuilder
}

// openBridge makes the app's folder, its log and its home in a folder of
// the test's, puts in a speech model that is there for Dictate, and wires
// the app's routes to stand-ins for the window.
//
// On the real disk: the app's file, the draft of a report, its pictures
// and the zip on the Desktop are what the walks read the app by.
func openBridge(t *testing.T) *bridge {
	t.Helper()
	home := t.TempDir()
	// Every folder the app finds by itself is under home: the app's file,
	// the Desktop a report goes to, and the log.
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("SPEAKERTRAIL_DIR", filepath.Join(home, "app"))
	if err := os.MkdirAll(filepath.Join(home, "Desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	theLog.open(filepath.Join(home, "logs", "app.log"))
	t.Cleanup(theLog.close)
	// The app's file holds invented people and searches before the app
	// reads it, see bridge_people_test.go, and an Exa key is saved, an
	// invented one, since the real Exa is never asked.
	t.Setenv("EXA_API_KEY", "")
	if err := invent(filepath.Join(home, "app")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "app", keys.File), []byte("invented"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The language model that drafts is downloaded, as on Tim's Mac, and
	// runs in an invented llama-server, see bridge_language_test.go.
	if err := inventedModelFile(language.Dir(filepath.Join(home, "app"))); err != nil {
		t.Fatal(err)
	}
	// Chrome has three invented profiles for LinkedIn to open in, which
	// the app reads where Chrome keeps them, see internal/browser.
	if err := os.MkdirAll(filepath.Join(home, "Library", "Application Support", "Google", "Chrome"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Local State"), []byte(inventedChrome), 0o644); err != nil {
		t.Fatal(err)
	}
	answers, e, dir, err := open()
	if err != nil {
		t.Fatal(err)
	}
	// The app's Exa client asks the invented Exa, once the app found the
	// key saved, as it does without one: a walk that takes the key away
	// sees what the app says then.
	exa := newInventedExa(t, e.Store.Now)
	keyed := e.Finder
	e.Finder = func() (engine.Finder, error) {
		if _, err := keyed(); err != nil {
			return nil, err
		}
		return exa.finder()
	}
	b := &bridge{t: t, home: home, dir: dir, bus: newBus(), exa: exa, model: newInventedModel(t), st: e.Store}
	answers.Browsers = openingChrome{Mac: answers.Browsers.(apipkg.Mac), b: b}
	b.wired = wire(answers, e, dir, shell{
		tell:      b.bus,
		openURL:   func(string) error { return nil },
		pick:      b.pick,
		clipboard: b.clipboard,
		show:      b.show,
		speech:    func(string) (speech.Recognizer, error) { return sayingSpeech{}, nil },
		mic:       func() microphone { return &playingMicrophone{samples: tone(2)} },
		quit:      func() {},
		ground: func(window string, colour application.RGBA) {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.grounds = append(b.grounds, window+" "+cssColour(colour))
		},
	})
	// The language model runs in the invented llama-server, on a Mac with
	// Tim's 32 GB, whatever the machine the walks run on.
	b.wired.writer.Launch = b.model.launch
	b.wired.writers.memory = 32 << 30
	b.wired.writers.server = func() bool { return true }
	// The report window is the page a walk opens at /report. It opens and
	// closes as the app's does, and closing it is the walk's, /bridge/reset.
	b.wired.report.make = func(closed func()) (front, shut func()) {
		return func() {}, closed
	}
	// The title bar is where macOS put it on Tim's Mac: 30 high, the
	// buttons from 12 to 72.
	b.wired.chrome.Store(&chromeWatch{tell: func(c Chrome) { chromeAppEvent.to(b.bus, c) },
		ask: func(*application.WebviewWindow) chromeRaw { return chromeRaw{bar: 30, left: 12, right: 72} }})
	// The second Cmd+Q is timed by a clock that stands still, so it always
	// comes in time, however slow the machine. The first press after
	// /bridge/reset asks, since nothing was asked then.
	still := e.Store.Now()
	b.wired.leave.now = func() time.Time { return still }
	b.updates(t)
	t.Cleanup(func() {
		b.wired.dictate.CancelListening()
		b.wired.dictate.running.Wait()
		b.wired.stop()
	})
	return b
}

// speechModel puts the speech model Dictate hears with where a download
// leaves it, with the file the app looks for. The stand-in below hears
// in its place.
func (b *bridge) speechModel() error {
	model := filepath.Join(speech.Dir(b.dir), speech.Models()[0].Name)
	if err := os.MkdirAll(model, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(model, "tokens.txt"), []byte("x 0\n"), 0o644)
}

// boundAs is how Wails names a method of the service in the app: the path
// of the service's package, its type and the method, see getMethods in
// Wails' bindings.go. The path of a program's package main is "main" in
// the program, and in a test it is the package's import path, so it is
// written here.
var boundAs = "main." + reflect.TypeFor[SpeakerTrail]().Name() + "."

// inventedChrome is Chrome's Local State with three invented profiles.
const inventedChrome = `{"profile":{"info_cache":{
	"Default":{"name":"Privat"},
	"Profile 1":{"name":"Arbeit"},
	"Profile 2":{"name":"Kunden, Projekte und alles für den Podcast"}}}}`

// openingChrome reads the Mac's browser profiles as the app does, and
// stands in for Chrome opening a link, which it only counts.
type openingChrome struct {
	apipkg.Mac
	b *bridge
}

func (c openingChrome) Profiles(app string) ([]browser.Profile, error) {
	c.b.mu.Lock()
	hidden := c.b.chromeHidden
	c.b.mu.Unlock()
	if hidden && app == "Google Chrome" {
		return nil, browser.ErrBlocked
	}
	return c.Mac.Profiles(app)
}

func (c openingChrome) Open(_ context.Context, app, folder, link string) error {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	c.b.opened = append(c.b.opened, app+" "+folder+" "+link)
	return nil
}

// offline stands in for the network: the bridge reaches this machine,
// where the invented Exa answers, and nothing beyond it. A model's
// download is answered by a stand-in that sends a little of it at a time,
// for as long as it is not cancelled, see trickle, so it shows how far it
// has come for as long as a walk looks. Any other request further away
// waits until it is cancelled, so it shows as on its way.
type offline struct{ local http.RoundTripper }

func (o offline) RoundTrip(r *http.Request) (*http.Response, error) {
	if ip := net.ParseIP(r.URL.Hostname()); ip != nil && ip.IsLoopback() {
		return o.local.RoundTrip(r)
	}
	if size := modelSize(r.URL.String()); size > 0 && r.Method == http.MethodGet {
		return trickle(r, size), nil
	}
	<-r.Context().Done()
	return nil, fmt.Errorf("the bridge reaches no network: %w", r.Context().Err())
}

// modelSize is the size of the speech or language model whose download is
// at link, 0 when no model is.
func modelSize(link string) int64 {
	for _, m := range speech.Models() {
		if m.URL == link {
			return m.Download
		}
	}
	for _, m := range language.Models() {
		if m.URL == link {
			return m.Download
		}
	}
	return 0
}

// trickleEvery and trickleBytes are the pace of a model's download in the
// bridge: 2.5 MB a second, so a download says how far it has come within
// a second, as the app reports it once a second, and never ends while a
// walk looks.
const (
	trickleEvery = 100 * time.Millisecond
	trickleBytes = 256 << 10
)

// trickle answers a model's download of size bytes, from where a range
// asks, a little at a time until the request is cancelled. The bytes are
// zeros, so a download that did end would be found not to be the model.
func trickle(r *http.Request, size int64) *http.Response {
	from := int64(0)
	if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from); err != nil || from >= size {
		from = 0
	}
	body, send := io.Pipe()
	go func() {
		chunk := make([]byte, trickleBytes)
		tick := time.NewTicker(trickleEvery) //nolint:forbidigo // the pace of the bridge's network, which the app's download reads by its own clock, once a second

		defer tick.Stop()
		for left := size - from; left > 0; {
			select {
			case <-r.Context().Done():
				send.CloseWithError(r.Context().Err())
				return
			case <-tick.C:
			}
			n := min(left, int64(len(chunk)))
			if _, err := send.Write(chunk[:n]); err != nil {
				return
			}
			left -= n
		}
		send.Close()
	}()
	status := http.StatusOK
	if from > 0 {
		status = http.StatusPartialContent
	}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{}, ContentLength: size - from, Body: body, Request: r}
}

// pick stands in for the open box: it hands over a screenshot made for
// the walk, as large as the Mac makes one.
func (b *bridge) pick() ([]string, error) {
	b.mu.Lock()
	b.picked++
	n := b.picked
	b.mu.Unlock()
	img := image.NewRGBA(image.Rect(0, 0, 1440, 900))
	for y := range 900 {
		for x := range 1440 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(n * 40), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	path := filepath.Join(b.home, fmt.Sprintf("Screenshot 2026-11-16 at 10.12.%02d.png", n))
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return nil, err
	}
	return []string{path}, nil
}

// clipboard stands in for the Mac's clipboard. It takes the text, unless
// a walk asked it to refuse once, so what the app answers then is its own.
func (b *bridge) clipboard(string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.clipboardFails {
		b.clipboardFails = false
		return false
	}
	return true
}

// show stands in for Finder. It fails once with the reason a walk gave,
// so what the app answers then is the app's own.
func (b *bridge) show(path string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if why := b.showFails; why != "" {
		b.showFails = ""
		return errors.New(why)
	}
	b.shown = append(b.shown, path)
	return nil
}

// reset starts the next walk from an empty report: the report window
// closed, as its red button closes it, the recording it had dropped, the
// draft let go of, as a report made from it lets go, and Finder working.
// The next Cmd+Q asks again.
func (b *bridge) reset() {
	b.mu.Lock()
	b.showFails, b.clipboardFails = "", false
	b.mu.Unlock()
	b.wired.report.closeWindow("window")
	// A question Cmd+Q asked is gone, as it is once its time ran out.
	b.wired.leave.stay()
	b.wired.dictate.CancelListening()
	ids, _ := b.wired.report.reportPictures()
	b.wired.report.clear(ids)
}

// callHandler answers a call the way Wails does: the method of the
// service by the name Wails gives it in the app, the arguments by
// position, a leading context filled in, and the error, when there is
// one, as a call that failed with its message and, as its cause, what
// the error is as JSON, which Wails sends the window the same way, see
// defaultMarshalError in Wails' bindings.go. Ported from FrameFairy's
// bridge_test.go.
func callHandler(svc *SpeakerTrail) http.Handler {
	contextType := reflect.TypeFor[context.Context]()
	errorType := reflect.TypeFor[error]()
	failed := func(w http.ResponseWriter, status int, err error) {
		cause, _ := json.Marshal(&err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": err.Error(), "cause": json.RawMessage(cause)})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			Name string            `json:"name"`
			Args []json.RawMessage `json:"args"`
		}
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
			failed(w, http.StatusBadRequest, err)
			return
		}
		// The method by the name Wails knows it by in the app, as the
		// generated bindings name it, so a call named wrong fails here as it
		// fails there.
		name, bound := strings.CutPrefix(call.Name, boundAs)
		if !bound {
			failed(w, http.StatusNotFound, fmt.Errorf("%s is no method of the app, Wails names them %s<Method>", call.Name, boundAs))
			return
		}
		method := reflect.ValueOf(svc).MethodByName(name)
		if !method.IsValid() {
			failed(w, http.StatusNotFound, fmt.Errorf("the service has no method %s", name))
			return
		}
		kind := method.Type()
		var in []reflect.Value
		next := 0
		for i := range kind.NumIn() {
			at := kind.In(i)
			if i == 0 && at == contextType {
				in = append(in, reflect.ValueOf(r.Context()))
				continue
			}
			v := reflect.New(at)
			if next < len(call.Args) {
				if err := json.Unmarshal(call.Args[next], v.Interface()); err != nil {
					failed(w, http.StatusBadRequest, fmt.Errorf("%s argument %d: %w", name, next+1, err))
					return
				}
			}
			next++
			in = append(in, v.Elem())
		}
		if next != len(call.Args) {
			failed(w, http.StatusBadRequest, fmt.Errorf("%s takes %d arguments, got %d", name, next, len(call.Args)))
			return
		}
		out, panicked := callSafely(method, in)
		if panicked != nil {
			failed(w, http.StatusInternalServerError, panicked)
			return
		}
		var answer any
		for _, v := range out {
			if v.Type() == errorType {
				if !v.IsNil() {
					failed(w, http.StatusInternalServerError, v.Interface().(error))
					return
				}
				continue
			}
			answer = v.Interface()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer)
	})
}

// callSafely calls a method and turns a panic into the reason the call
// failed, as Wails does, so a method that needs what the bridge does not
// have fails that call and not the bridge.
func callSafely(method reflect.Value, in []reflect.Value) (out []reflect.Value, panicked error) {
	defer func() {
		if r := recover(); r != nil {
			panicked = fmt.Errorf("the call panicked: %v", r)
		}
	}()
	return method.Call(in), nil
}

// handler answers the browser: /bridge/ is the walk's, /bridge/call/ the
// calls the interface makes, the rest is the app's own handler, its
// routes and the interface built for the bridge in dist.
func (b *bridge) handler(dist string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /bridge/events", b.bus)
	// The method is in the path too, for the walks, see Call in
	// web/bridge/runtime.ts, and the body names it as Wails does.
	mux.Handle("POST /bridge/call/{method}", callHandler(b.wired))
	// Exa holds every request until it is released, so a walk sees a read
	// or a check on its way, see bridge_exa_test.go.
	mux.HandleFunc("POST /bridge/exa/hold", func(w http.ResponseWriter, _ *http.Request) {
		b.exa.hold()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /bridge/exa/release", func(w http.ResponseWriter, _ *http.Request) {
		b.exa.release()
		w.WriteHeader(http.StatusNoContent)
	})
	// The language model holds every load and ask, lets the next one go,
	// lets all go, fails the next load for why, writes answers that do
	// not fit or that fit, or is let go of, see
	// bridge_language_test.go.
	mux.HandleFunc("POST /bridge/language/{how}", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("how") {
		case "hold":
			b.model.hold()
		case "pass":
			b.model.pass()
		case "release":
			b.model.release()
		case "misfit":
			b.model.fit(false)
		case "fit":
			b.model.fit(true)
		case "unload":
			// No model is in memory, as when the app has just started.
			for _, m := range language.Models() {
				b.wired.writer.Drop(filepath.Join(b.wired.writers.dir, m.Name))
			}
			b.wired.writers.tell()
		case "fails":
			var body struct {
				Why string `json:"why"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Why == "" {
				http.Error(w, `{"error":"say why"}`, http.StatusBadRequest)
				return
			}
			b.model.failNext(body.Why)
		default:
			http.Error(w, `{"error":"hold, pass, release, fails, misfit, fit or unload"}`, http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// People get the profile text Exa would have read, by id, so the
	// language model has something to judge them by, see judge.mjs. The
	// invented people start without one, as most of Tim's did.
	mux.HandleFunc("POST /bridge/profile-texts", func(w http.ResponseWriter, r *http.Request) {
		var texts map[int64]string
		if err := json.NewDecoder(r.Body).Decode(&texts); err != nil || len(texts) == 0 {
			http.Error(w, `{"error":"give texts by id"}`, http.StatusBadRequest)
			return
		}
		err := b.st.Update(func(d *store.Data) error {
			for id, text := range texts {
				p := d.Person(id)
				if p == nil {
					return fmt.Errorf("nobody is %d", id)
				}
				d.SetProfileText(p, text, b.st.Now())
			}
			return nil
		})
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// FrameFairy has a copy of the language model called name, which
	// Download reads through before it takes it, see frameFairyCopy.
	mux.HandleFunc("POST /bridge/framefairy", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"name a model"}`, http.StatusBadRequest)
			return
		}
		if err := frameFairyCopy(b.home, body.Name); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// The index lacks the profile of a handle, see inventedExa.lack.
	mux.HandleFunc("POST /bridge/exa/lacks", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Handle string `json:"handle"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Handle == "" {
			http.Error(w, `{"error":"name a handle"}`, http.StatusBadRequest)
			return
		}
		b.exa.lack(body.Handle)
		w.WriteHeader(http.StatusNoContent)
	})
	// Undo or Redo in the Edit menu, which tells the window as appMenu
	// does, see menu.go.
	mux.HandleFunc("POST /bridge/menu/{how}", func(w http.ResponseWriter, r *http.Request) {
		how := UndoHow(r.PathValue("how"))
		if how != undoIt && how != redoIt {
			http.Error(w, `{"error":"undo or redo"}`, http.StatusBadRequest)
			return
		}
		undoEvent.to(b.bus, how)
		w.WriteHeader(http.StatusNoContent)
	})
	// Cmd+Q, which asks the app as macOS does, see quit.go.
	mux.HandleFunc("POST /bridge/quit", func(w http.ResponseWriter, _ *http.Request) {
		b.wired.leave.shouldQuit()
		w.WriteHeader(http.StatusNoContent)
	})
	// The speech model is there, as a download leaves it, for Dictate.
	mux.HandleFunc("POST /bridge/speech", func(w http.ResponseWriter, _ *http.Request) {
		if err := b.speechModel(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// What the channel list says, see changeChannels.
	mux.HandleFunc("POST /bridge/updates/{how}", func(w http.ResponseWriter, r *http.Request) {
		if err := b.changeChannels(r.PathValue("how")); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /bridge/reset", func(w http.ResponseWriter, _ *http.Request) {
		b.reset()
		w.WriteHeader(http.StatusNoContent)
	})
	// The next file Finder is asked to show is not shown, for why.
	mux.HandleFunc("POST /bridge/show-fails", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Why string `json:"why"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Why == "" {
			http.Error(w, `{"error":"say why"}`, http.StatusBadRequest)
			return
		}
		b.mu.Lock()
		b.showFails = body.Why
		b.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	// macOS keeps the app from reading Chrome's profiles, as macOS 27
	// does until it is allowed, or lets it again.
	mux.HandleFunc("POST /bridge/chrome/{how}", func(w http.ResponseWriter, r *http.Request) {
		how := r.PathValue("how")
		if how != "hide" && how != "show" {
			http.Error(w, `{"error":"hide or show"}`, http.StatusBadRequest)
			return
		}
		b.mu.Lock()
		b.chromeHidden = how == "hide"
		b.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	// The Mac takes nothing on the clipboard next time.
	mux.HandleFunc("POST /bridge/clipboard-fails", func(w http.ResponseWriter, _ *http.Request) {
		b.mu.Lock()
		b.clipboardFails = true
		b.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	// The lines of the app's log, every file of it, oldest first, as the
	// JSON objects they are written as, so a walk reads what the window
	// and the Go side wrote there.
	mux.HandleFunc("GET /bridge/log", func(w http.ResponseWriter, _ *http.Request) {
		lines := []json.RawMessage{}
		for _, path := range theLog.files() {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			for line := range bytes.Lines(data) {
				if json.Valid(line) {
					lines = append(lines, json.RawMessage(bytes.TrimSpace(line)))
				}
			}
		}
		standIn(w, lines)
	})
	// What the app has made of the walk so far: the reports on the
	// Desktop and what was shown in Finder.
	mux.HandleFunc("GET /bridge/made", func(w http.ResponseWriter, _ *http.Request) {
		found, _ := filepath.Glob(filepath.Join(b.home, "Desktop", "*.zip"))
		reports := []string{}
		for _, r := range found {
			reports = append(reports, filepath.Base(r))
		}
		b.mu.Lock()
		shown := make([]string, len(b.shown))
		for i, s := range b.shown {
			shown[i] = strings.TrimPrefix(s, b.home)
		}
		opened := append([]string{}, b.opened...)
		grounds := append([]string{}, b.grounds...)
		b.mu.Unlock()
		standIn(w, map[string][]string{"reports": reports, "shown": shown, "opened": opened, "grounds": grounds})
	})
	mux.Handle("/", unloaded(handler(os.DirFS(dist), b.wired.report), os.Stdout))
	return mux
}

// unloaded says on said, a line for each, which file of the interface the
// page asked for and could not have, so walks/lib/bridge.mjs ends the walk
// file at once, saying which, rather than keeping it waiting for a page
// that cannot run, as titlebar.mjs did on #133 (#134). Whether a picture
// of the report is there is the app's to say and a walk's to look at, so
// it is left out.
func unloaded(next http.Handler, said io.Writer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen := &statusSeen{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(seen, r)
		if seen.status >= http.StatusBadRequest && r.URL.Path != "/report-picture" {
			_, _ = fmt.Fprintf(said, "unloaded %s %d\n", r.URL.Path, seen.status)
		}
	})
}

// statusSeen keeps the status a handler answered with.
type statusSeen struct {
	http.ResponseWriter
	status int
}

func (s *statusSeen) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the writer beneath, to flush.
func (s *statusSeen) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// TestBridge serves the app's routes and the interface built for the
// bridge on SPEAKERTRAIL_BRIDGE, 127.0.0.1:0 for any free port, until it
// is stopped or its standard input closes, and says where on its first
// line. web/walks/lib/bridge.mjs starts it for a walk file, with the
// interface in SPEAKERTRAIL_BRIDGE_DIST.
//
// On the real disk: the interface is read from where the build wrote it.
func TestBridge(t *testing.T) {
	addr := os.Getenv("SPEAKERTRAIL_BRIDGE")
	if addr == "" {
		t.Skip("SPEAKERTRAIL_BRIDGE is not set, see web/walks/lib/bridge.mjs")
	}
	dist := os.Getenv("SPEAKERTRAIL_BRIDGE_DIST")
	if _, err := os.Stat(filepath.Join(dist, "index.html")); err != nil {
		t.Fatalf("the interface is not built for the bridge in %q: cd web && npx vite build --config bridge/vite.config.ts", dist)
	}
	// Nothing the app asks reaches beyond this machine. TestBridge runs
	// alone in its program, so the default is the bridge's to change, and
	// it is never put back: a download stopped at the end still reads it.
	http.DefaultTransport = offline{local: http.DefaultTransport}
	b := openBridge(t)
	answering := &answering{next: b.handler(dist)}
	server := &http.Server{Handler: answering}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	// Stopped, or left by the walk that started it, it closes, so the
	// test ends and takes its folder with it.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		_ = server.Close()
	}()
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		_ = server.Close()
	}()
	fmt.Printf("bridge on http://%s\n", listener.Addr())
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		t.Fatal(err)
	}
	// Serve returns once the server closed, while what it was asked a
	// moment before may still be answered and write the app's folder, so
	// the test waits for it before the app closes down and its folder is
	// removed (#169). Whatever a walk held lets go first, so nothing
	// answered waits on it.
	b.exa.release()
	b.model.release()
	answering.close()
}

// answering is the bridge's handler, which knows what it answers now, so
// TestBridge ends only once nothing is answered any more. What comes
// after close is not answered.
type answering struct {
	next   http.Handler
	mu     sync.Mutex
	now    int
	closed bool
	idle   *sync.Cond
}

func (a *answering) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		http.Error(w, `{"error":"the bridge is closing"}`, http.StatusServiceUnavailable)
		return
	}
	a.now++
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.now--
		if a.now == 0 && a.idle != nil {
			a.idle.Broadcast()
		}
		a.mu.Unlock()
	}()
	a.next.ServeHTTP(w, r)
}

// close answers nothing more, and returns once what was being answered
// has been.
func (a *answering) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	if a.idle == nil {
		a.idle = sync.NewCond(&a.mu)
	}
	for a.now > 0 {
		a.idle.Wait()
	}
}

// sayingSpeech stands in for the speech model in the bridge: whatever it
// hears that is long enough, it writes down as one invented sentence,
// spread over what it heard.
type sayingSpeech struct{}

// sayingSentence is what sayingSpeech hears.
var sayingSentence = []string{" The", " run", " stopped", " at", " the", " third", " search", "."}

func (sayingSpeech) Recognize(samples []float32, rate int) []speech.Token {
	length := float64(len(samples)) / float64(rate)
	if length < 1 {
		return nil
	}
	step := (length - 0.4) / float64(len(sayingSentence))
	tokens := make([]speech.Token, len(sayingSentence))
	for i, w := range sayingSentence {
		tokens[i] = speech.Token{Text: w, Start: 0.1 + float64(i)*step, Duration: step / 2}
	}
	return tokens
}

func (sayingSpeech) Close() {}

// Every page listening on the bridge hears every event the Go side sends,
// sent from several goroutines at once, the way Dictate, a run and a
// download send theirs side by side.
func TestEveryPageHearsWhatTheBridgeIsTold(t *testing.T) {
	t.Parallel()
	b := newBus()
	server := httptest.NewServer(b)
	t.Cleanup(server.Close)
	const pages, senders, each = 2, 4, 25
	heard := make(chan map[string]int, pages)
	for range pages {
		res, err := http.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		lines := bufio.NewScanner(res.Body)
		// The first line says the stream is open, which the bus writes once
		// it holds the page, so from here the page hears every event.
		if !lines.Scan() || lines.Text() != ": open" {
			t.Fatalf("the events began with %q", lines.Text())
		}
		go func() {
			defer res.Body.Close()
			got := map[string]int{}
			for n := 0; n < senders*each && lines.Scan(); {
				if body, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
					var ev struct {
						Name string `json:"name"`
					}
					if err := json.Unmarshal([]byte(body), &ev); err != nil {
						t.Error(err)
					}
					got[ev.Name]++
					n++
				}
			}
			heard <- got
		}()
	}
	var wg sync.WaitGroup
	for s := range senders {
		wg.Go(func() {
			for range each {
				b.Emit(fmt.Sprintf("sender-%d", s), s)
			}
		})
	}
	wg.Wait()
	for range pages {
		got := <-heard
		for s := range senders {
			if n := got[fmt.Sprintf("sender-%d", s)]; n != each {
				t.Errorf("a page heard sender %d %d times, want %d", s, n, each)
			}
		}
	}
}

// Downloads of a model in the bridge, several at once as a speech model
// and a language model may come side by side, each send a little at a
// time from where its range asks, until each is cancelled.
func TestAModelsDownloadTricklesUntilCancelled(t *testing.T) {
	t.Parallel()
	synctest.Test(t, aModelsDownloadTrickles)
}

func aModelsDownloadTrickles(t *testing.T) {
	link := language.Models()[0].URL
	size := modelSize(link)
	if size == 0 || modelSize(speech.Models()[0].URL) == 0 || modelSize("https://example.com/other") != 0 {
		t.Fatal("the models' downloads are not known by their links")
	}
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			ctx, cancel := context.WithCancel(t.Context())
			r, _ := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
			from := int64(i) * 1000
			if from > 0 {
				r.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
			}
			res, err := offline{}.RoundTrip(r)
			if err != nil {
				t.Error(err)
				cancel()
				return
			}
			defer res.Body.Close()
			if want := map[bool]int{true: http.StatusPartialContent, false: http.StatusOK}[from > 0]; res.StatusCode != want || res.ContentLength != size-from {
				t.Errorf("from %d: %d with %d bytes", from, res.StatusCode, res.ContentLength)
			}
			if _, err := io.ReadFull(res.Body, make([]byte, trickleBytes)); err != nil {
				t.Error(err)
			}
			cancel()
			if _, err := io.Copy(io.Discard, res.Body); !errors.Is(err, context.Canceled) {
				t.Errorf("a cancelled download ended with %v", err)
			}
		})
	}
	wg.Wait()
}

// A file of the interface the page cannot have is named on the bridge's
// output, and a picture of the report that is not there, or a file that
// is, is not.
func TestTheBridgeNamesAFileThePageCannotLoad(t *testing.T) {
	t.Parallel()
	ui := fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}, "assets/app.js": {Data: []byte("//")}}
	var said strings.Builder
	h := unloaded(handler(ui, nil), &said)
	for _, p := range []string{"/app/people", "/assets/app.js", "/report-picture?id=p7", "/assets/not-built.js"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, p, nil))
	}
	if got, want := said.String(), "unloaded /assets/not-built.js 404\n"; got != want {
		t.Errorf("the bridge said %q, want %q", got, want)
	}
}

// The bridge ends only once what it was asked is answered, since an
// answer may still write the app's folder, which the test removes as it
// ends (#169). What comes after is not answered.
func TestTheBridgeEndsOnceNothingIsAnswered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answer := make(chan struct{})
		a := &answering{next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			<-answer
			w.WriteHeader(http.StatusNoContent)
		})}
		go a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/bridge/call/People", nil))
		synctest.Wait()
		closed := make(chan struct{})
		go func() {
			a.close()
			close(closed)
		}()
		synctest.Wait()
		select {
		case <-closed:
			t.Fatal("the bridge ended while it still answered")
		default:
		}
		close(answer)
		<-closed
		late := httptest.NewRecorder()
		a.ServeHTTP(late, httptest.NewRequest(http.MethodPost, "/bridge/call/People", nil))
		if late.Code != http.StatusServiceUnavailable {
			t.Errorf("asked after close: %d", late.Code)
		}
	})
}

// The app closing down stops every part that writes its folder for good,
// as main wires them: no run, no draft and no download of a model starts
// after it, whoever asks (#169).
func TestClosingDownStopsEveryPartForGood(t *testing.T) {
	b := openBridge(t)
	b.wired.stop()
	if rec := b.call("StartRun"); rec.Code == http.StatusOK {
		t.Errorf("a run started after closing down: %s", rec.Body)
	}
	if rec := b.call("PatchPerson", 1001, map[string]any{"connected": true}); rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	if rec := b.call("DraftJobs"); strings.Contains(rec.Body.String(), `"person_id":1001`) {
		t.Errorf("a draft started after closing down: %s", rec.Body)
	}
	if j := b.wired.InstallSpeechModel(speech.Models()[0].Name); j.State != "failed" {
		t.Errorf("a speech model's download after closing down: %+v", j)
	}
	installed := func(context.Context, func(*fetch.Progress)) error { return nil }
	if j := b.wired.writers.get.start("model", "A model", 1, installed); j.State != "failed" {
		t.Errorf("a language model's download after closing down: %+v", j)
	}
	b.wired.writers.get.wait()
}

// call calls the service's method as the window does, through the
// bridge, its arguments and its answer as JSON.
func (b *bridge) call(method string, args ...any) *httptest.ResponseRecorder {
	body, err := json.Marshal(map[string]any{"name": boundAs + method, "args": args})
	if err != nil {
		b.t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	callHandler(b.wired).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/bridge/call/"+method, bytes.NewReader(body)))
	return rec
}

// standIn answers what a stand-in serves a walk or the app, the bridge's
// own routes and Exa's.
func standIn(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
