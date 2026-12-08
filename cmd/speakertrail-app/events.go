package main

import (
	"reflect"

	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/backups"
	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/judge"
	"github.com/timmrkz/speakertrail/internal/shapes"
)

// event is something the app tells its windows unasked, as a Wails
// event, by its name, carrying a T. Each is named once, here, and sent
// through with, never with its name written out where it is sent, and
// only with a T. The window's AppEvent and what each carries are made
// from this list, see shapes.go, so a name or a field changed here is
// one the window hears (#109).
type event[T any] struct {
	// key is the event's name in the window's AppEvent, name its name.
	key, name string
}

// with is the event with what it carries, for Wails' Emit, as in
// app.Event.Emit(eventUpdates.with(u)).
func (e event[T]) with(v T) (string, any) { return e.name, v }

// shape is the event as the window's types say it.
func (e event[T]) shape() shapes.Event {
	return shapes.Event{Key: e.key, Name: e.name, Data: reflect.TypeFor[T]()}
}

var (
	// eventUpdates is where updates stand.
	eventUpdates = event[UpdateState]{"updates", "updates"}
	// eventAppLog is the app's log as Settings shows it.
	eventAppLog = event[LogStatus]{"appLog", "applog"}
	// eventChrome and eventChromeReport are where macOS put the title bar
	// of the app's window and of the report window.
	eventChrome       = event[Chrome]{"chrome", "chrome"}
	eventChromeReport = event[Chrome]{"chromeReport", "chrome-report"}
	// eventSpeech and eventLanguage are where the speech and language
	// models stand.
	eventSpeech   = event[SpeechState]{"speech", "speech"}
	eventLanguage = event[LanguageState]{"language", "language"}
	// eventDraft is a first message being drafted.
	eventDraft = event[draft.Job]{"draft", "draft"}
	// eventJudge is the judging under way.
	eventJudge = event[judge.Job]{"judge", "judge"}
	// eventRun is where runs stand, each time the going run moves on.
	eventRun = event[apipkg.RunNow]{"run", "run"}
	// eventDictation and eventLoudness are what Dictate heard, and how
	// loud.
	eventDictation = event[Dictation]{"dictation", "dictation"}
	eventLoudness  = event[Loudness]{"loudness", "loudness"}
	// eventReportWindow says the report window opened or closed, and
	// eventReportDraft is the report as it stands.
	eventReportWindow = event[bool]{"reportWindow", "report-window"}
	eventReportDraft  = event[ReportDraft]{"reportDraft", "report-draft"}
	// eventQuit is what Cmd+Q asks or says.
	eventQuit = event[Quitting]{"quit", "quit"}
	// eventUndo is Undo or Redo in the Edit menu.
	eventUndo = event[UndoAsked]{"undo", "undo"}
	// eventBackups is where the backups stand, see backups.go.
	eventBackups = event[backups.State]{"backups", "backups"}
)

// UndoAsked is what the Edit menu asks for, undo or redo.
type UndoAsked string

const (
	undoAsked UndoAsked = "undo"
	redoAsked UndoAsked = "redo"
)

// sent is every event the app sends, in the order the window lists them.
var sent = []shapes.Event{eventUpdates.shape(), eventAppLog.shape(), eventChrome.shape(), eventChromeReport.shape(),
	eventSpeech.shape(), eventLanguage.shape(), eventDraft.shape(), eventJudge.shape(), eventRun.shape(),
	eventDictation.shape(), eventLoudness.shape(), eventReportWindow.shape(), eventReportDraft.shape(),
	eventQuit.shape(), eventUndo.shape(), eventBackups.shape()}
