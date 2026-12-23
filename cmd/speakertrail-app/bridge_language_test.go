package main

// The language model in the bridge: an invented llama-server, which the
// app's own Host starts in place of the real one, and the app's own
// AskFor asks over HTTP, streamed, on a port of the test's. The model's
// file is in the app's models folder as a download leaves it, checked,
// so Settings, Draft and the load ahead read it as they read Tim's. No
// real model runs in a test, which has neither the 14.4 GB nor the
// memory for it. What it writes is invented: a portrait and a reason
// that fit the hook's schema, or, asked to judge a person, the answers
// to the five questions, see judged.
//
// A walk that has to see a load or a draft on its way holds the model
// with POST /bridge/language/hold. Then every load and every ask waits,
// and POST /bridge/language/pass lets the next one go, one each time, so
// a walk sees a draft load, then write, then end, without waiting on the
// clock. POST /bridge/language/release lets every one go, and those after
// it answer at once. POST /bridge/language/fails makes the next load fail
// with the reason a walk gives, as a Mac short of memory does, and POST
// /bridge/language/misfit makes every answer leave out the portrait,
// until POST /bridge/language/fit.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/timmrkz/speakertrail/internal/language"
)

// inventedHook is what the invented model writes, as the hook's schema
// asks for it.
const inventedPortrait, inventedReason = "Gründerin aus Köln", "du dein eigenes Studio aufgebaut hast"

// inventedModel is llama-server with a model loaded, invented.
type inventedModel struct {
	server *httptest.Server
	mu     sync.Mutex
	// held says every load and ask waits for a pass, and passes is how
	// many may go before the next waits. changed is closed and made anew
	// whenever either changes, for those waiting.
	held    bool
	passes  int
	changed chan struct{}
	// fails is why the next load fails, empty when it does not.
	fails string
	// misfit says every answer leaves out the portrait, which the hook's
	// schema asks for, until it is told to fit again.
	misfit bool
	// waiting is told of each load or ask as it starts to wait, for a
	// test.
	waiting func()
}

func newInventedModel(t *testing.T) *inventedModel {
	m := &inventedModel{changed: make(chan struct{})}
	m.server = httptest.NewServer(http.HandlerFunc(m.serve))
	t.Cleanup(func() {
		m.release()
		m.server.Close()
	})
	return m
}

// set changes what the model does, under its lock, and wakes those
// waiting to look again.
func (m *inventedModel) set(change func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	change()
	close(m.changed)
	m.changed = make(chan struct{})
}

func (m *inventedModel) hold()    { m.set(func() { m.held = true }) }
func (m *inventedModel) pass()    { m.set(func() { m.passes++ }) }
func (m *inventedModel) release() { m.set(func() { m.held, m.passes = false, 0 }) }

// failNext makes the next load fail for why.
func (m *inventedModel) failNext(why string) { m.set(func() { m.fails = why }) }

// fit says whether the answers fit the hook's schema from now on.
func (m *inventedModel) fit(fits bool) { m.set(func() { m.misfit = !fits }) }

// wait returns once the model may go on, at once while it is not held,
// and with ctx's error when ctx ends first.
func (m *inventedModel) wait(ctx context.Context) error {
	told := false
	for {
		m.mu.Lock()
		if !m.held {
			m.mu.Unlock()
			return nil
		}
		if m.passes > 0 {
			m.passes--
			m.mu.Unlock()
			return nil
		}
		changed, waiting := m.changed, m.waiting
		m.mu.Unlock()
		if !told && waiting != nil {
			told = true
			waiting()
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// launch stands in for starting llama-server with the model at path, in
// Host.Launch: it loads once it may, or fails for why a walk said.
func (m *inventedModel) launch(ctx context.Context, path string) (*language.Server, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("the language model cannot be read: %w", err)
	}
	if err := m.wait(ctx); err != nil {
		return nil, err
	}
	m.mu.Lock()
	why := m.fails
	m.fails = ""
	m.mu.Unlock()
	if why != "" {
		return nil, errors.New(why)
	}
	return &language.Server{URL: m.server.URL, Key: "invented"}, nil
}

// serve answers /v1/chat/completions as llama-server does, streamed, a
// few words a piece, once the ask may go.
func (m *inventedModel) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer invented" {
		http.NotFound(w, r)
		return
	}
	if err := m.wait(r.Context()); err != nil {
		return
	}
	var ask struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
		Format struct {
			Schema struct {
				Schema struct {
					Properties map[string]any `json:"properties"`
				} `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var answer map[string]any
	if _, judging := ask.Format.Schema.Schema.Properties["own_business"]; judging && len(ask.Messages) == 2 {
		answer = judged(ask.Messages[1].Content)
	} else {
		answer = map[string]any{"portrait": inventedPortrait, "reason": inventedReason}
	}
	m.mu.Lock()
	if m.misfit {
		delete(answer, "portrait")
		delete(answer, "own_business")
	}
	m.mu.Unlock()
	hook, err := json.Marshal(answer)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(v any) {
		body, _ := json.Marshal(v)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", body)
		if flusher != nil {
			flusher.Flush()
		}
	}
	text := string(hook)
	for len(text) > 0 {
		n := min(len(text), 12)
		send(map[string]any{"choices": []map[string]any{{"delta": map[string]any{"content": text[:n]}}}})
		text = text[n:]
	}
	stop := "stop"
	send(map[string]any{"choices": []map[string]any{{"delta": map[string]any{}, "finish_reason": stop}},
		"usage": map[string]any{"prompt_tokens": 900, "completion_tokens": 40}})
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

// judged is what the invented model answers when it judges the person
// whose profile is in ask, the user's turn, as judge.Schema asks for it:
// a maker is worth asking, a trainer or a coach is not for the podcast,
// and of the rest the profile tells too little.
func judged(ask string) map[string]any {
	_, profile, _ := strings.Cut(ask, "Their LinkedIn profile:")
	answer := func(own, real, lives, tells, shows string, excluded bool, why string) map[string]any {
		return map[string]any{"own_business": own, "real_thing": real, "lives_from_it": lives, "tells_story": tells, "shows_it": shows, "excluded": excluded, "why": why, "age_why": "", "age": 0}
	}
	switch {
	case strings.Contains(profile, "Keramik"):
		return answer("yes", "yes", "yes", "yes", "yes", false, "Töpfert in der eigenen Werkstatt und erzählt davon.")
	case strings.Contains(profile, "Trainer"), strings.Contains(profile, "Coach"):
		return answer("yes", "no", "unclear", "no", "yes", true, "Bietet Training an, kein eigenes Produkt.")
	}
	return answer("yes", "unclear", "unclear", "unclear", "unclear", false, "Das Profil zeigt zu wenig über das Geschäft.")
}

// inventedModelFile puts the model that drafts first, Gemma 4 26B A4B, in
// the models folder in dir as a download leaves it, checked: a file that
// begins the way a model does, and the record the download's check left
// beside it, so the app takes it for the model without reading 14.4 GB.
func inventedModelFile(dir string) error {
	m := language.Models()[0]
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, m.Name)
	if err := os.WriteFile(path, []byte("GGUF invented"), 0o644); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	record, err := json.Marshal(map[string]any{m.Name: map[string]any{"size": info.Size(), "mod": info.ModTime(), "sha256": m.SHA256}})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ".checked.json"), record, 0o644)
}

// frameFairyCopy puts a copy of the model titled title, as Settings
// names it, in FrameFairy's folder under home, as large as the real one, which Download then reads
// through before it takes it. It is a sparse file, so it takes no room on
// disk, and it is not the real model, so the check finds that and the
// download goes on, to a network the bridge does not reach.
func frameFairyCopy(home, title string) error {
	i := slices.IndexFunc(language.Models(), func(m language.Model) bool { return m.Title == title })
	if i < 0 {
		return fmt.Errorf("there is no language model called %s", title)
	}
	m := language.Models()[i]
	dir := filepath.Join(home, ".framefairy", "models")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.Create(filepath.Join(dir, m.Name))
	if err != nil {
		return err
	}
	if _, err := file.WriteString("GGUF"); err != nil {
		file.Close()
		return err
	}
	if err := file.Truncate(m.Download); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// The model file the bridge puts in place is one the app takes for a
// downloaded model, checked, without reading it again.
func TestTheInventedModelFileIsTakenAsDownloaded(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := inventedModelFile(dir); err != nil {
		t.Fatal(err)
	}
	m := language.Models()[0]
	if !m.Installed(dir) {
		t.Fatal("the app does not take the invented model for one that is here")
	}
	if err := language.Check(m, dir); err != nil {
		t.Fatalf("the app does not load the invented model: %v", err)
	}
}

// Loads and asks held from several goroutines at once each wait for a
// pass of their own, and all go once released, the way a draft and a
// load ahead may both wait on the model.
func TestTheInventedModelLetsOneGoForEachPass(t *testing.T) {
	t.Parallel()
	m := newInventedModel(t)
	path := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(path, []byte("GGUF"), 0o644); err != nil {
		t.Fatal(err)
	}
	const loads = 4
	waiting := make(chan struct{}, loads)
	m.waiting = func() { waiting <- struct{}{} }
	m.hold()
	loaded := make(chan error, loads)
	for range loads {
		go func() {
			_, err := m.launch(t.Context(), path)
			loaded <- err
		}()
	}
	for range loads {
		<-waiting
	}
	m.pass()
	if err := <-loaded; err != nil {
		t.Fatal(err)
	}
	// The pass is spent, so the other three wait for the next.
	m.mu.Lock()
	spent := m.passes == 0
	m.mu.Unlock()
	if !spent || len(loaded) > 0 {
		t.Fatal("two loads went on one pass")
	}
	m.failNext("Not enough free memory")
	m.pass()
	if err := <-loaded; err == nil || err.Error() != "Not enough free memory" {
		t.Fatalf("the load that was to fail gave %v", err)
	}
	m.release()
	for range loads - 2 {
		if err := <-loaded; err != nil {
			t.Fatal(err)
		}
	}
	// And what it writes is a hook the app reads.
	s, err := m.launch(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	a, err := language.AskFor(t.Context(), nil, s, []language.Message{{Role: "user", Content: "Hallo"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var hook struct{ Portrait, Reason string }
	if err := json.Unmarshal([]byte(a.Text), &hook); err != nil || hook.Portrait != inventedPortrait || hook.Reason != inventedReason {
		t.Errorf("the model wrote %q", a.Text)
	}
}
