package api

import (
	"github.com/timmrkz/speakertrail/internal/browser"
	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/judge"
	"github.com/timmrkz/speakertrail/internal/shapes"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Shapes are what the API answers, each by the name the window knows it
// by. The window's types are made from them, see internal/shapes, so a
// shape sent here and not named fails the test that makes them (#109).
func Shapes() []shapes.Shape {
	return []shapes.Shape{
		shapes.Of[meJSON]("Me"),
		shapes.Of[Failure]("Failure"),
		// People
		shapes.Strings("PeopleFilter", store.Filters...),
		shapes.Of[peopleJSON]("PeopleList"),
		shapes.Of[personJSON]("Person"),
		shapes.Of[personDetail]("PersonDetail"),
		shapes.Of[profileJSON]("Profile"),
		shapes.Strings("Review", reviews...),
		shapes.Of[linkedInJSON]("LinkedInFacts"),
		shapes.Of[judgementJSON]("Judgement"),
		shapes.Of[sightingJSON]("Sighting"),
		shapes.Of[fitPartJSON]("FitPart"),
		shapes.Of[fitLineJSON]("FitLine"),
		shapes.Of[store.Signal]("FitSignal"),
		shapes.Of[store.Match]("PersonMatch"),
		shapes.Of[judgeJSON]("JudgeCount"),
		shapes.Of[linksJSON]("LinksFound"),
		shapes.Of[addedJSON]("Added"),
		shapes.Of[pastedJSON]("PastedProfile"),
		shapes.Of[store.Undone]("Undone"),
		shapes.Of[store.Thing]("UndoThing"),
		// Searches and exclusions
		shapes.Of[searchesJSON]("Searches"),
		shapes.Of[searchJSON]("Source"),
		shapes.Of[lastCheckJSON]("LastCheck"),
		shapes.Of[topJSON]("TopByFit"),
		shapes.Of[exclusionJSON]("Exclusion"),
		shapes.Of[exclusionsJSON]("Exclusions"),
		shapes.Of[exclusionAddedJSON]("ExclusionAdded"),
		shapes.Of[roundJSON]("Round"),
		shapes.Of[roundsJSON]("Rounds"),
		shapes.Of[pointsJSON]("PointsOf"),
		shapes.Of[pointsNowJSON]("PointsNow"),
		shapes.Of[takenBackJSON]("TakenBack"),
		// Runs
		shapes.Of[RunNow]("RunNow"),
		shapes.Of[runJSON]("Run"),
		shapes.Of[progressJSON]("RunProgress"),
		shapes.Of[nowJSON]("RunStep"),
		shapes.Of[runsJSON]("Runs"),
		shapes.Of[startedJSON]("RunStarted"),
		shapes.Of[stoppedJSON]("RunStopped"),
		shapes.Of[runDetailJSON]("RunDetail"),
		shapes.Of[checkJSON]("Check"),
		shapes.Of[failureJSON]("RunFailure"),
		shapes.Of[sourceRefJSON]("SourceRef"),
		// Settings
		shapes.Of[settingsJSON]("Settings"),
		shapes.Of[store.Setting]("Setting"),
		shapes.Of[keysJSON]("Keys"),
		shapes.Of[store.Use]("SearchUse"),
		shapes.Of[linkedinJSON]("LinkedinWhere"),
		shapes.Of[browserJSON]("Browser"),
		shapes.Of[browser.Profile]("BrowserProfile"),
		// Drafts, the template and judging
		shapes.Of[draft.Job]("DraftJob"),
		shapes.Of[templateJSON]("FirstMessageTemplate"),
		shapes.Of[templateAddedJSON]("TemplateAdded"),
		shapes.Of[exampleJSON]("TemplateExample"),
		shapes.Of[partJSON]("TemplatePart"),
		shapes.Of[store.Field]("TemplateField"),
		shapes.Of[judge.Job]("JudgeJob"),
		shapes.Of[judgingJSON]("Judging"),
		shapes.Of[agreementJSON]("Agreement"),
		shapes.Of[verdictsJSON]("Verdicts"),
		shapes.Of[takenBackJudgedJSON]("JudgedTakenBack"),
	}
}
