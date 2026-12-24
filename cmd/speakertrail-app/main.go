// Command speakertrail-app is Speaker Trail as a desktop app: one window
// with the workspace in it, and everything it knows in plain files in the
// user's own folder. No server, no database, no Docker.
//
// The window is a webview run by Wails. It shows the interface built from
// web/ and calls Go through Wails, the methods of SpeakerTrail in
// routes.go, as FrameFairy does. Where things stand comes back as Wails
// events, see events.go.
package main

import (
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/keys"
	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/search"
	"github.com/timmrkz/speakertrail/internal/speech/asr"
	"github.com/timmrkz/speakertrail/internal/store"
	"github.com/timmrkz/speakertrail/web"
)

func main() {
	// Started by the build before, to see that the system loads this
	// program and every library it links, before it goes in, see
	// trial.go. Getting here is all it asks.
	if os.Getenv(envLoadCheck) == "1" {
		os.Exit(0)
	}
	// Started again to put a new build in place once the app has quit, on
	// quit and on Relaunch, see install.go. It is done first, before the
	// app starts anything: a step that got further once began to load the
	// language model, and left llama-server running with 16 GB once for
	// every Relaunch.
	installIfAsked()
	// Started again after Restore, to open the app once it has quit, see
	// reopen.go.
	reopenIfAsked()
	go tidyTemp(os.TempDir(), time.Now())
	if folder := stagingFolder(); folder != "" {
		go tidyTemp(folder, time.Now())
	}
	theLog.started()
	// A build on trial counts its start, and one that did not start
	// twice puts the build before back and ends here, before it reads the
	// app's file, see trial.go.
	if undoIfUnstarted() {
		os.Exit(0)
	}

	answers, e, dir, err := open()
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "app").Err(err).Msg("the app cannot start")
		os.Exit(1)
	}
	// What the routes take from Wails and the Mac, see routes.go. app is
	// made after them, since its window is served by them, so each asks
	// for it as it is used.
	var app *application.App
	home, _ := os.UserHomeDir()
	// The app's window and the report window while it is open, for the
	// colour the page asks for, see ground.go.
	var appWindow, reportWindow atomic.Pointer[application.WebviewWindow]
	tell := emitterFunc(func(name string, data ...any) bool {
		return app != nil && app.Event.Emit(name, data...)
	})
	w := wire(answers, e, dir, shell{
		tell:    tell,
		openURL: openLink,
		pick: func() ([]string, error) {
			return app.Dialog.OpenFile().
				SetTitle("Attach screenshots or recordings").
				CanChooseFiles(true).
				AddFilter("Screenshots and recordings", "*.png;*.jpg;*.jpeg;"+recordingPattern()).
				PromptForMultipleSelection()
		},
		pickFolder: func() (string, error) {
			return app.Dialog.OpenFile().
				SetTitle("Choose where backups go").
				CanChooseFiles(false).
				CanChooseDirectories(true).
				CanCreateDirectories(true).
				PromptForSingleSelection()
		},
		home:      home,
		reopen:    startReopen,
		clipboard: func(text string) bool { return app.Clipboard.SetText(text) },
		show:      showInFolder,
		speech:    asr.OpenOne,
		quit:      func() { app.Quit() },
		ground: func(window string, colour application.RGBA) {
			at := &appWindow
			if window == "report" {
				at = &reportWindow
			}
			if win := at.Load(); win != nil {
				win.SetBackgroundColour(colour)
				groundWebView(win, colour)
			}
		},
	})
	ups, report, leave := w.ups, w.report, w.leave
	// A llama-server this app left running when it crashed holds the
	// model's memory until it is stopped, see leftover.go. Then the model
	// is loaded, once that memory is free.
	go func() {
		for _, pid := range language.StopLeftoverServers(w.writer.Notes) {
			theLog.line(zerolog.WarnLevel, "language").Int("pid", pid).Msg("a llama-server left running was stopped")
		}
		w.writers.warm()
	}()
	app = application.New(application.Options{
		Name:        "Speaker Trail",
		Description: "Finds people in NRW worth a conversation",
		// What the window calls, see SpeakerTrail in routes.go.
		Services: []application.Service{application.NewService(w)},
		Assets: application.AssetOptions{
			Handler: handler(web.Dist(), report),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: w.stop,
		ShouldQuit: leave.shouldQuit,
		// What Wails says goes into the app's log. Its debug lines are one
		// for every request the window makes.
		Logger: theLog.slog("wails", zerolog.InfoLevel),
		// A panic Wails catches, in a window's event, an event of the app
		// or a call from the window, goes into the app's log and the app
		// goes on. Without a handler of ours Wails ends the app. What
		// the window loads Wails does not recover, see handler.
		PanicHandler: wailsPanicked,
	})
	// Where updates stand is sent to the page as it changes, as an event
	// called updates, the way FrameFairy sends it. The page calls
	// Updates once when it starts and after a click, and hears the
	// rest. See web/src/lib/updates.svelte.ts.
	c := newUpdating(app.Updater, app.Quit, dir, e.CloseIfIdle, func(u UpdateState) {
		updatesEvent.to(tell, u)
	})
	ups.Store(c)
	// The log as Settings shows it, while Settings is open, as lines are
	// written, about once a second at most, as the event applog. See
	// watch in applog.go.
	go theLog.watch(func(st LogStatus) { appLogEvent.to(tell, st) },
		func() <-chan time.Time { return time.After(time.Second) })
	c.start()
	// A backup now when one is due, and a look every hour, see
	// backups.go.
	w.backups.every(func() <-chan time.Time { return time.After(backupEvery) })
	// Undo and Redo in Edit go to the page, see menu.go.
	app.Menu.SetApplicationMenu(appMenu(app))
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Speaker Trail",
		Width:     1100,
		Height:    820,
		MinWidth:  390,
		MinHeight: 560,
		// What shows where the page has not painted yet, while an edge
		// is dragged above all, see ground.go.
		BackgroundColour: ground(systemDark()),
		URL:              "/app/people",
		Mac:              macWindow(),
	})
	// The title bar is as tall as the one macOS lays out, measured rather
	// than chosen, the way FrameFairy does it. The page hears it on the
	// event called chrome whenever it changes, see lib/chrome.svelte.ts.
	appWindow.Store(window)
	w.chrome.Store(watchChrome(func(c Chrome) { chromeAppEvent.to(tell, c) }, window))
	// The report window goes when the app's window does, see bugs.go.
	// The app's window stays until what is typed in it is saved, and goes
	// with the app, see quit.go. A hook, since only a hook runs before
	// Wails takes the window away and can keep it.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !leave.closeWindow() {
			e.Cancel()
		}
		go report.closeWindow("app")
	})
	report.make = func(closed func()) (front, shut func()) {
		return openReportWindow(app, window, report, func() {
			reportWindow.Store(nil)
			closed()
		}, func(rw *application.WebviewWindow) {
			reportWindow.Store(rw)
			w.reportChrome.Store(watchChrome(func(c Chrome) { chromeReportEvent.to(tell, c) }, rw))
		})
	}
	if err := app.Run(); err != nil {
		theLog.line(zerolog.ErrorLevel, "app").Err(err).Msg("the app stopped")
		os.Exit(1)
	}
}

// openReportWindow makes the report window, beside the app's window, with
// the app's own page showing Report a Problem alone, at /report. It gives
// what brings it forward and what closes it, and calls closed once it is
// gone. Pictures dropped on it are attached to the report, see bugs.go.
// Ported from FrameFairy's main.go.
func openReportWindow(app *application.App, main *application.WebviewWindow, report *reporting, closed func(), watch func(*application.WebviewWindow)) (front, shut func()) {
	x, y := 0, 0
	start := application.WindowCentered
	if main != nil {
		b := main.Bounds()
		at := image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height)
		work := at
		if screen, err := main.GetScreen(); err == nil && screen != nil {
			wa := screen.WorkArea
			work = image.Rect(wa.X, wa.Y, wa.X+wa.Width, wa.Y+wa.Height)
		}
		p := beside(at, work, reportWidth, reportHeight)
		x, y, start = p.X, p.Y, application.WindowXY
	}
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "report",
		Title:           "Report a Problem",
		Width:           reportWidth,
		Height:          reportHeight,
		MinWidth:        reportMinWidth,
		MinHeight:       reportMinHeight,
		InitialPosition: start,
		X:               x,
		Y:               y,
		// The page's ground, as for the app's window, see ground.go.
		BackgroundColour: ground(systemDark()),
		URL:              "/report",
		Mac:              macWindow(),
		// Pictures dropped anywhere on it are attached, see bugs.go.
		EnableFileDrop: true,
	})
	w.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		files := e.Context().DroppedFiles()
		go report.dropped(files)
	})
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { closed() })
	// Its own title bar, measured on its own, before the page can ask.
	watch(w)
	w.Show()
	w.Focus()
	return func() { w.Show(); w.Focus() }, func() { w.Close() }
}

// Folder is where the app keeps its file: ~/Library/Application
// Support/Speaker Trail on a Mac. SPEAKERTRAIL_DIR names another, for a
// try that should not touch the real one.
func Folder() (string, error) {
	if dir := os.Getenv("SPEAKERTRAIL_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Speaker Trail"), nil
}

// open reads the app's file, adds the starting searches the first time,
// ends a run the app closed under, and builds what answers the window. It
// also gives the engine and the app's folder.
func open() (*apipkg.API, *engine.Engine, string, error) {
	dir, err := Folder()
	if err != nil {
		return nil, nil, "", err
	}
	st, err := store.Open(dir, nil)
	if err != nil {
		return nil, nil, "", err
	}
	theLog.line(zerolog.InfoLevel, "app").Str("file", st.Path()).Msg("the app's file is read")
	if n := st.Joined(); n > 0 {
		theLog.line(zerolog.InfoLevel, "app").Int("people", n).Msg("people kept twice are one again")
	}
	// What the copy of the judgements held, and what it brought back
	// that a build without judgements dropped, by id, never by name.
	// A backup Tim restored, put in place before the file was read, see
	// docs/backup.md.
	if taken, aside := st.RestoredBackup(); taken {
		theLog.line(zerolog.InfoLevel, "backups").Msg("a backup was restored")
	} else if aside != "" {
		theLog.line(zerolog.WarnLevel, "backups").Str("folder", aside).Msg("the backup waiting to be restored could not be read and was set aside")
	}
	r := st.Restored()
	theLog.line(zerolog.InfoLevel, "app").Int("judgements", st.Kept()).Int("restored", len(r.People)).Bool("times", r.Times).Msg("the copy of the judgements is read")
	if len(r.People) > 0 {
		theLog.line(zerolog.WarnLevel, "app").Ints64("people", r.People).Msg("judgements another build dropped are back")
	}
	if r.Unreadable != "" {
		theLog.line(zerolog.WarnLevel, "app").Str("file", r.Unreadable).Msg("the copy of the judgements could not be read and was set aside")
	}
	if ids := st.Rebuilt(); len(ids) > 0 {
		theLog.line(zerolog.WarnLevel, "app").Ints64("people", ids).Msg("people a round rejected, which another build had dropped, are the round's again")
	}
	// Drafts an older build made that greet a family name greet the
	// first name now, see store.Data.Regreet, by id, never by name.
	var regreeted []int64
	if err := st.Update(func(d *store.Data) error {
		regreeted = d.Regreet()
		return d.Start(st.Now())
	}); err != nil {
		return nil, nil, "", err
	}
	if len(regreeted) > 0 {
		theLog.line(zerolog.InfoLevel, "app").Ints64("people", regreeted).Msg("first messages that greeted a family name greet the first name now")
	}
	exa := keys.NewExa(dir, theLog.slog("keys", zerolog.TraceLevel))
	e := &engine.Engine{Store: st, Log: theLog.slog("engine", zerolog.TraceLevel), Act: theLog.acting, Finder: func() (engine.Finder, error) {
		key, err := exa.Get()
		switch {
		case errors.Is(err, keys.ErrNoKey):
			return nil, engine.ErrNoKey
		case err != nil:
			return nil, err
		}
		return &search.Exa{Key: key}, nil
	}}
	if err := e.Recover(); err != nil {
		return nil, nil, "", err
	}
	a := apipkg.New(st, e, exa, theLog.slog("api", zerolog.TraceLevel))
	a.Browsers = apipkg.Mac{}
	return a, e, dir, nil
}

// handler answers everything the window loads: the built interface, and
// at /report-picture?id= a picture of the report's draft, as FrameFairy's
// reportMiddleware does. A path that names no file is a screen of the
// interface, like /app/people, so it gets index.html and the interface's
// own router takes over.
func handler(ui fs.FS, report *reporting) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Wails serves each request on a goroutine of its own with no
		// recover, so a panic in one ended the whole app. Now it fails
		// that request and says so in the app's log, with its stack.
		// http.ErrAbortHandler is how a handler ends a response on
		// purpose, which net/http expects to see again, so it goes on.
		defer func() {
			caught := recover()
			if caught == nil {
				return
			}
			if caught == http.ErrAbortHandler {
				panic(caught)
			}
			theLog.line(zerolog.ErrorLevel, "app").Str("path", r.URL.Path).Str("stack", string(debug.Stack())).
				Msgf("the window's request stopped unexpectedly: %v", caught)
			http.Error(w, fmt.Sprintf("the request stopped unexpectedly: %v", caught), http.StatusInternalServerError)
		}()
		if r.URL.Path == "/report-picture" {
			report.servePicture(w, r)
			return
		}
		if ui == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, notBuiltPage)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if st, err := fs.Stat(ui, name); err == nil && !st.IsDir() {
				http.ServeFileFS(w, r, ui, name)
				return
			}
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}
		http.ServeFileFS(w, r, ui, "index.html")
	})
}

const notBuiltPage = `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Speaker Trail</title>
<style>body{font-family:-apple-system,system-ui,sans-serif;background:#16171a;color:#ebe8e3;
margin:0;display:grid;place-items:center;height:100vh}main{max-width:32rem;padding:2rem}
code{background:#262930;padding:2px 6px;border-radius:4px}</style></head>
<body><main><h1>The interface is not built</h1>
<p>This program was built without its interface. Build it with <code>make</code> from the
top of the repository, which builds the interface first.</p>
</main></body></html>`
