package main

// event is the name of something the app tells its windows unasked, as a
// Wails event. Each is named once, here, and sent by its name, never with
// the name written out where it is sent. web/src/lib/events.ts names the
// same for the window, and TestTheWindowHearsWhatTheAppSends holds the
// two lists to each other, both ways, and every send and every listener
// to them (#109).
type event = string

const (
	// eventUpdates is where updates stand, UpdateState.
	eventUpdates event = "updates"
	// eventAppLog is the app's log as Settings shows it, LogStatus.
	eventAppLog event = "applog"
	// eventChrome and eventChromeReport are where macOS put the title bar
	// of the app's window and of the report window, Chrome.
	eventChrome       event = "chrome"
	eventChromeReport event = "chrome-report"
	// eventSpeech and eventLanguage are where the speech and language
	// models stand, SpeechState and LanguageState.
	eventSpeech   event = "speech"
	eventLanguage event = "language"
	// eventDraft is a first message being drafted, draft.Job.
	eventDraft event = "draft"
	// eventJudge is the judging under way, judge.Job.
	eventJudge event = "judge"
	// eventRun is where runs stand, each time the going run moves on,
	// api.RunNow.
	eventRun event = "run"
	// eventDictation and eventLoudness are what Dictate heard, and how
	// loud, Dictation and Loudness.
	eventDictation event = "dictation"
	eventLoudness  event = "loudness"
	// eventReportWindow says the report window opened or closed, a bool,
	// and eventReportDraft is the report as it stands, ReportDraft.
	eventReportWindow event = "report-window"
	eventReportDraft  event = "report-draft"
	// eventQuit is what Cmd+Q asks or says, Quitting.
	eventQuit event = "quit"
	// eventUndo is Undo or Redo in the Edit menu, "undo" or "redo".
	eventUndo event = "undo"
)

// sent is every event the app sends.
var sent = []event{eventUpdates, eventAppLog, eventChrome, eventChromeReport, eventSpeech, eventLanguage,
	eventDraft, eventJudge, eventRun, eventDictation, eventLoudness, eventReportWindow, eventReportDraft, eventQuit, eventUndo}
