package main

import (
	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/backups"
	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/judge"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// What the Go side tells the window by itself, without being asked, as
// FrameFairy's events.go does. Each event is registered with Wails in the
// init below, so the generator writes its name and its type into
// web/bindings, and lib/api.ts hears it by that name. The names are
// written here and nowhere else on the Go side. The walks' bridge tells
// the window through the same events and the same wiring, wire in
// routes.go, so a name or a part left unwired here is one the walks see.
// TestEveryEventIsRegisteredAsItIsDeclared holds the registrations to the
// constants.

// emitter is what tells the window: Wails' app.Event in the app, the
// bridge's bus in the walks.
type emitter interface {
	Emit(name string, data ...any) bool
}

// emitterFunc is a function that tells the window.
type emitterFunc func(name string, data ...any) bool

func (f emitterFunc) Emit(name string, data ...any) bool { return f(name, data...) }

// event is something the window is told, by the name it hears it on, with
// the data it carries.
type event[T any] string

// to tells w, when there is one.
func (e event[T]) to(w emitter, data T) {
	if w != nil {
		w.Emit(string(e), data)
	}
}

// Every event.
const (
	// updatesEvent is where updates stand.
	updatesEvent event[UpdateState] = "updates"
	// appLogEvent is the app's log as Settings shows it.
	appLogEvent event[LogStatus] = "applog"
	// chromeAppEvent and chromeReportEvent are where macOS put the title
	// bar of the app's window and of the report window.
	chromeAppEvent    event[Chrome] = "chrome"
	chromeReportEvent event[Chrome] = "chrome-report"
	// speechEvent and languageEvent are where the speech and language
	// models stand.
	speechEvent   event[SpeechState]   = "speech"
	languageEvent event[LanguageState] = "language"
	// draftEvent is a first message being drafted.
	draftEvent event[draft.Job] = "draft"
	// judgeEvent is the judging under way.
	judgeEvent event[judge.Job] = "judge"
	// runEvent is where runs stand, each time the going run moves on.
	runEvent event[apipkg.RunNow] = "run"
	// dictationEvent and loudnessEvent are what Dictate heard, and how
	// loud.
	dictationEvent event[Dictation] = "dictation"
	loudnessEvent  event[Loudness]  = "loudness"
	// reportWindowEvent says the report window opened or closed, and
	// reportDraftEvent is the report as it stands.
	reportWindowEvent event[bool]        = "report-window"
	reportDraftEvent  event[ReportDraft] = "report-draft"
	// quitEvent is what Cmd+Q asks or says.
	quitEvent event[Quitting] = "quit"
	// undoEvent is Undo or Redo in the Edit menu.
	undoEvent event[UndoHow] = "undo"
	// backupsEvent is where the backups stand, see backups.go.
	backupsEvent event[backups.State] = "backups"
)

// Every event is registered with Wails, with the type it carries, so
// Wails' binding generator gives the window its type and Wails refuses
// data of another type. The generator reads these calls as they are
// written, so each names its type and its name again. TestEveryEventIsRegisteredAsItIsDeclared
// holds them to the constants above.
func init() {
	application.RegisterEvent[UpdateState]("updates")
	application.RegisterEvent[LogStatus]("applog")
	application.RegisterEvent[Chrome]("chrome")
	application.RegisterEvent[Chrome]("chrome-report")
	application.RegisterEvent[SpeechState]("speech")
	application.RegisterEvent[LanguageState]("language")
	application.RegisterEvent[draft.Job]("draft")
	application.RegisterEvent[judge.Job]("judge")
	application.RegisterEvent[apipkg.RunNow]("run")
	application.RegisterEvent[Dictation]("dictation")
	application.RegisterEvent[Loudness]("loudness")
	application.RegisterEvent[bool]("report-window")
	application.RegisterEvent[ReportDraft]("report-draft")
	application.RegisterEvent[Quitting]("quit")
	application.RegisterEvent[UndoHow]("undo")
	application.RegisterEvent[backups.State]("backups")
}
