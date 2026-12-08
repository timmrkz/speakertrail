package main

import (
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"
	"github.com/wailsapp/wails/v3/pkg/application"

	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/backups"
	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/judge"
	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/speech"
	"github.com/timmrkz/speakertrail/internal/store"
)

// shell is what the app's routes take from the window around them: Wails
// and the Mac in the app, see main, and stand-ins in the bridge, which
// walks the interface against the real Go side in a browser, see
// bridge_test.go. Everything else the routes answer with is the app's
// own, made by wire for both.
type shell struct {
	// emit sends an event to every window, app.Event.Emit.
	emit func(name string, data any)
	// openURL opens a link in the system's browser.
	openURL func(url string) error
	// pick asks for pictures and recordings in the system's open box.
	pick func() ([]string, error)
	// pickFolder asks for the folder backups go in, in the same box,
	// empty when Tim cancelled.
	pickFolder func() (string, error)
	// home is the home folder, where the default folder for backups is.
	home string
	// reopen starts what opens the app again once it has quit, after
	// Restore, see reopen.go.
	reopen func() error
	// clipboard puts text on the clipboard and says whether it did.
	clipboard func(text string) bool
	// show shows a file in Finder.
	show func(path string) error
	// speech loads the speech model in a folder, asr.OpenOne in the app.
	speech func(dir string) (speech.Recognizer, error)
	// mic gives the microphone Dictate records with, nil for the
	// system's.
	mic func() microphone
	// quit quits the app for real, app.Quit.
	quit func()
	// ground gives a window, "app" or "report", the colour that shows
	// where the page has not painted yet, see ground.go.
	ground func(window string, colour application.RGBA)
}

// wiring is the app's routes and what main still needs of the parts
// behind them, once the window is made.
type wiring struct {
	api     *http.ServeMux
	report  *reporting
	dictate *listening
	host    *speech.Host
	writer  *language.Host
	writers *languageModels
	// ups is where updates stand, set by main once Wails' updater is
	// there. The bridge has none.
	ups *atomic.Pointer[updating]
	// chrome and reportChrome are where macOS put the title bars, set by
	// main once the windows are made.
	chrome, reportChrome *atomic.Pointer[chromeWatch]
	leave                *leaving
	// backups are the daily backups and Restore, see backups.go. main
	// starts their hourly look.
	backups *backing
	// stop stops everything the app started, once, see closeDown.
	stop func()
}

// wire makes every route the window asks, /api/ and the rest, over the
// app's file in dir, the same in the app and in the bridge. Only what sh
// brings differs.
func wire(answers *apipkg.API, e *engine.Engine, dir string, sh shell) *wiring {
	w := &wiring{api: http.NewServeMux(), ups: &atomic.Pointer[updating]{},
		chrome: &atomic.Pointer[chromeWatch]{}, reportChrome: &atomic.Pointer[chromeWatch]{}}
	api, ups := w.api, w.ups
	// The updates are made once the app is, since Wails' updater is the
	// app's. The page asks for them through the same handler.
	api.Handle("/api/updates", updatesAPI{get: ups.Load, open: sh.openURL})
	api.Handle("/api/updates/", updatesAPI{get: ups.Load, open: sh.openURL})
	// Where macOS put the title bar and its buttons, once the window is
	// made, see chrome.go.
	api.Handle("/api/chrome", chromeAPI{get: w.chrome.Load, report: w.reportChrome.Load})
	// The light or dark the page shows, for the window's own colour, see
	// ground.go.
	api.Handle("/api/ground", groundAPI{set: sh.ground})
	// The window's lines and acts, and the log as Settings shows it, see
	// applog_api.go.
	logs := newLogAPI(theLog, e.Store, sh.show)
	api.Handle("/api/log", logs)
	api.Handle("/api/log/", logs)
	// The speech models in Settings, fetched and removed there, see
	// speechmodels.go. Where a download stands is the event speech.
	voices := newSpeechModels(speech.Dir(dir), func(st SpeechState) { sh.emit(eventSpeech.with(st)) })
	api.Handle("/api/speech", speechAPI{s: voices})
	api.Handle("/api/speech/", speechAPI{s: voices})
	// The language model that drafts first messages, fetched and removed
	// in Settings, see languagemodels.go, and kept loaded between drafts.
	// Where a download stands is the event language, where a draft
	// stands the event draft.
	// The model is loaded as the app starts and kept until it quits, so
	// every draft writes at once, Tim's choice on 21 November 2026.
	w.writer = &language.Host{Log: theLog.slog("language", zerolog.TraceLevel), Notes: language.NotesDir(dir), Always: true}
	writers := newLanguageModels(language.Dir(dir), w.writer, func(st LanguageState) { sh.emit(eventLanguage.with(st)) })
	w.writers = writers
	// Gemma is the file FrameFairy uses too, so a Mac that has it in
	// FrameFairy's folder takes it from there rather than downloading it.
	writers.in.Elsewhere = []string{language.FrameFairyModels()}
	// The model picked in Settings is kept in the app's file.
	writers.chosen = func() (name string) {
		e.Store.Read(func(d *store.Data) { name = d.LanguageModel })
		return name
	}
	writers.choose = func(name string) error {
		return e.Store.Update(func(d *store.Data) error {
			d.LanguageModel = name
			return nil
		})
	}
	api.Handle("/api/language", languageAPI{s: writers})
	api.Handle("/api/language/", languageAPI{s: writers})
	answers.Drafts = &draft.Drafter{Store: e.Store, Host: w.writer, Model: writers.inUse,
		Check: func(m language.Model) error { return language.Check(m, writers.dir) },
		Finder: func() (draft.Finder, error) {
			f, err := e.Finder()
			if err != nil {
				return nil, err
			}
			reader, ok := f.(draft.Finder)
			if !ok {
				return nil, errors.New("the search provider cannot read a profile")
			}
			return reader, nil
		},
		Await: e.AwaitRead,
		Told:  func(j draft.Job) { sh.emit(eventDraft.with(j)) },
		Log:   theLog.slog("draft", zerolog.TraceLevel),
	}
	// A failed draft says nothing any more once a run read the profile
	// it lacked (#109).
	e.OnRead(answers.Drafts.ProfileCame)
	// The same model judges people, one after another, Judge on People
	// and whom a run found, see internal/judge. Where judging stands is
	// the event judge.
	answers.Judge = &judge.Judger{Store: e.Store, Host: w.writer,
		Model: func() (language.Model, string, error) {
			m, path, err := writers.inUse()
			if errors.Is(err, draft.ErrNoModel) {
				err = judge.ErrNoModel
			}
			return m, path, err
		},
		Check: func(m language.Model) error { return language.Check(m, writers.dir) },
		Told:  func(j judge.Job) { sh.emit(eventJudge.with(j)) },
		Log:   theLog.slog("judge", zerolog.TraceLevel),
	}
	e.Ended = answers.Judge.Run
	// Where the run stands is told each time it moves on, the event run,
	// so the window follows it without asking (#109).
	e.Moved = func() { sh.emit(eventRun.with(answers.RunNow())) }
	// Report a Problem in a window of its own, with Dictate, see bugs.go,
	// report.go and listen.go. The speech model is loaded on the first
	// press of Dictate and kept until it is removed or the app quits.
	w.host = &speech.Host{Open: sh.speech}
	voices.hearing, voices.letGo = w.host.Held, w.host.KeepNone
	w.dictate = &listening{host: w.host, models: voices, mic: sh.mic,
		say:  func(d Dictation) { sh.emit(eventDictation.with(d)) },
		loud: func(n Loudness) { sh.emit(eventLoudness.with(n)) },
	}
	w.report = newReporting(afero.NewOsFs(), filepath.Join(dir, "report"))
	w.report.stop = w.dictate.CancelListening
	w.report.told = func(open bool) { sh.emit(eventReportWindow.with(open)) }
	w.report.said = func(d ReportDraft) { sh.emit(eventReportDraft.with(d)) }
	w.report.pick = sh.pick
	reports := reportMaker{report: w.report, st: e.Store, show: sh.show}
	api.Handle("/api/report", reportAPI{r: w.report, make: reports.ReportProblem})
	api.Handle("/api/report/", reportAPI{r: w.report, make: reports.ReportProblem})
	// The daily backups in Settings, and Restore, see backups.go. Where
	// they stand is the event backups.
	w.backups = &backing{
		k: &backups.Keeper{Store: e.Store, App: runningVersion(), Dir: dir, Home: sh.home,
			Log:  theLog.slog("backups", zerolog.TraceLevel),
			Told: func(st backups.State) { sh.emit(eventBackups.with(st)) }},
		pick: sh.pickFolder, show: sh.show, idle: e.CloseIfIdle, reopen: sh.reopen, quit: sh.quit,
		keepUpdate: func() { ups.Load().keepForRestore() },
	}
	api.Handle("/api/backups", backupsAPI{b: w.backups})
	api.Handle("/api/backups/", backupsAPI{b: w.backups})
	api.Handle("/api/listen", listenAPI{l: w.dictate})
	api.Handle("/api/listen/", listenAPI{l: w.dictate})
	// Nothing the app started outlives it: a run, a draft, a judging and a
	// download are stopped, the microphone is closed and the speech model
	// let go, and a build that is ready goes in place, once, see
	// closeDown. On macOS app.Run never returns, Cmd+Q ends the process
	// from inside Cocoa once the shutdown hooks have run, so this has to
	// be one of them.
	w.stop = sync.OnceFunc(func() {
		closeDown(e, ups.Load(), w.dictate, w.host, w.writer, answers.Drafts, answers.Judge, w.backups, voices.get, writers.get)
	})
	// What Cmd+Q does, see quit.go. The hook above stays for whatever ends
	// the app without asking, a signal from the terminal among them.
	w.leave = &leaving{
		asked:  func() bool { return ups.Load().relaunchingNow() || w.backups.restoring.Load() },
		system: quitBySystem,
		say:    func(what quitWord) { sh.emit(eventQuit.with(quitSaid(what))) },
		stop:   w.stop,
		quit:   sh.quit,
	}
	api.Handle("/api/quit/", quitAPI{leave: w.leave})
	api.Handle("/api/clipboard", clipboardAPI{set: sh.clipboard})
	api.Handle("/", answers)
	return w
}
