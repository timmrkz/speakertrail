package main

import (
	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/backups"
	"github.com/timmrkz/speakertrail/internal/fetch"
	"github.com/timmrkz/speakertrail/internal/shapes"
	"github.com/timmrkz/speakertrail/internal/store"
)

// windowShapes are what the app sends its windows, each by the name the
// window knows it by: the API's, see api.Shapes, and the app's own. The
// window's types in web/src/lib/shapes.ts are made from them and the
// events, never written by hand, see TestTheWindowsShapesAreMadeFromGo
// (#109).
func windowShapes() []shapes.Shape {
	return append(apipkg.Shapes(),
		shapes.Of[UpdateState]("UpdateState"),
		shapes.Of[UpdateChannel]("UpdateChannel"),
		shapes.Of[UpdateStanding]("UpdateStanding"),
		shapes.Union("ChannelTone", toneNone, toneWarn, toneErr),
		shapes.Of[Chrome]("Chrome"),
		shapes.Of[LogStatus]("LogStatus"),
		shapes.Of[LoggedToast]("LoggedToast"),
		shapes.Of[SaidLine]("SaidLine"),
		shapes.Of[Act]("Act"),
		shapes.Of[SpeechState]("SpeechState"),
		shapes.Of[SpeechModelView]("SpeechModel"),
		shapes.Of[LanguageState]("LanguageState"),
		shapes.Of[LanguageModelView]("LanguageModel"),
		shapes.Of[LanguageStanding]("LanguageStanding"),
		shapes.Union("StandingMark", markOK, markWarn, markErr),
		shapes.Of[ModelJob]("ModelJob"),
		shapes.Of[fetch.Progress]("ModelProgress"),
		shapes.Of[Dictation]("Dictation"),
		shapes.Of[Loudness]("Loudness"),
		shapes.Of[Listening]("Listening"),
		shapes.Of[ReportDraft]("ReportDraft"),
		shapes.Of[ReportPicture]("ReportPicture"),
		shapes.Of[ReportWindow]("ReportWindow"),
		shapes.Of[ReportMade]("ReportMade"),
		shapes.Of[Quitting]("Quitting"),
		shapes.Union("QuitWord", quitAsk, quitGoing),
		shapes.Union("UndoAsked", undoAsked, redoAsked),
		shapes.Of[backups.State]("BackupsState"),
		shapes.Of[backups.Entry]("Backup"),
		shapes.Of[store.About]("BackupAbout"),
	)
}
