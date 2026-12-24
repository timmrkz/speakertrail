package main

import (
	"errors"

	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/updates"
)

// The calls of the window that are the app's own rather than api.API's:
// the log, Report a Problem, Dictate, the speech and language models,
// updates, the title bar, the window's colour and Cmd+Q. Each is named as
// FrameFairy names it where FrameFairy has it, and hands the call on to
// the part that does the work, in the file beside it.

// failure is what a part's error fails the call with, as a sentence the
// window shows.
func failure(err error) error {
	if err == nil {
		return nil
	}
	return &apipkg.Failure{Why: sentence(err.Error())}
}

// refusal is a part's error as a call the app refuses, which the window
// says beside the control that asked.
func refusal(err error) error {
	if err == nil {
		return nil
	}
	return &apipkg.Failure{Why: sentence(err.Error()), Refused: true}
}

// The log, see applog.go and docs/LOGGING.md.

// Said writes the window's lines into the app's log, without the name or
// handle of anyone the app knows, issue #104.
func (s *SpeakerTrail) Said(lines []SaidLine) {
	clean := s.Store.Unnamed()
	for i := range lines[:min(len(lines), saidLines)] {
		lines[i].Text = clean(lines[i].Text)
	}
	theLog.said(lines)
}

// Acted writes the person's act into the app's log, without names.
func (s *SpeakerTrail) Acted(a Act) {
	a.What = s.Store.Unnamed()(a.What)
	theLog.acted(a)
}

// AppLog is the log as Settings shows it.
func (s *SpeakerTrail) AppLog() LogStatus { return theLog.status() }

// WatchAppLog says whether Settings is open, so the log is sent to it as
// lines are written, as the event applog.
func (s *SpeakerTrail) WatchAppLog(on bool) { theLog.watchFor(on) }

// ShowAppLog shows the log in Finder.
func (s *SpeakerTrail) ShowAppLog() error {
	path := theLog.status().Path
	if path == "" {
		return refusal(errors.New("the app keeps no log yet"))
	}
	return refusal(s.sh.show(path))
}

// RemoveAppLog removes every file of the log, after Settings asked, and
// gives the log as it is then: the one line that says so.
func (s *SpeakerTrail) RemoveAppLog() (LogStatus, error) {
	st, err := theLog.removed()
	return st, refusal(err)
}

// Report a Problem, see bugs.go and report.go.

// OpenReport opens the report window, or brings it forward, and says how
// it was asked for: "bugs" from the sidebar.
func (s *SpeakerTrail) OpenReport(how string) { s.report.OpenReport(how) }

// ReportAbout opens it with a toast's words, as a report of its own.
func (s *SpeakerTrail) ReportAbout(text string) { s.report.ReportAbout(text) }

// ReportWindowOpen says whether the report window is open.
func (s *SpeakerTrail) ReportWindowOpen() bool { return s.report.ReportWindowOpen() }

// ReportDraft is the draft the Go side keeps until Report: what was
// written and the pictures, so closing the window loses nothing.
func (s *SpeakerTrail) ReportDraft() ReportDraft { return s.report.ReportDraft() }

// SaveReportText keeps what was written.
func (s *SpeakerTrail) SaveReportText(text string) error {
	return failure(s.report.SaveReportText(text))
}

// TakePeople says whether the report takes People along.
func (s *SpeakerTrail) TakePeople(on bool) ReportDraft { return s.report.TakePeople(on) }

// AttachPictures asks for pictures and recordings in the open box.
func (s *SpeakerTrail) AttachPictures() ReportDraft { return s.report.AttachPictures() }

// AttachPasted attaches a pasted picture or recording, data in base64.
// One too big is turned away by its name, see reporting.AttachPasted.
func (s *SpeakerTrail) AttachPasted(name, data string) ReportDraft {
	return s.report.AttachPasted(name, data)
}

// RemovePicture takes a picture or a recording out. It can be put back.
func (s *SpeakerTrail) RemovePicture(id string) ReportDraft { return s.report.RemovePicture(id) }

// PutBackPicture puts it back where it was.
func (s *SpeakerTrail) PutBackPicture(id string) ReportDraft { return s.report.PutBackPicture(id) }

// ClearReport lets go of the draft and gives the empty one.
func (s *SpeakerTrail) ClearReport() ReportDraft { return s.report.ClearReport() }

// ReportProblem makes the report on the Desktop, with People when the
// draft takes them, and gives its path with the home folder as ~.
func (s *SpeakerTrail) ReportProblem(what string) (string, error) {
	path, err := s.reports.ReportProblem(what)
	if err != nil {
		return "", failure(err)
	}
	return tildePath(path), nil
}

// Dictate, see listen.go. What is written down comes as the event
// dictation, and how loud the microphone is as loudness.

// Listen starts a recording once the microphone is open, and gives its
// number, which what it hears names.
func (s *SpeakerTrail) Listen() (int, error) {
	id, err := s.dictate.Listen()
	return id, refusal(err)
}

// StopListening ends it and gives every piece written down.
func (s *SpeakerTrail) StopListening() (Dictation, error) {
	d, err := s.dictate.StopListening()
	return d, refusal(err)
}

// SettleListening says the window took the first pieces of the recording
// in, the last of them as text, the way the person left it.
func (s *SpeakerTrail) SettleListening(recording, pieces int, text string) {
	s.dictate.SettleListening(recording, pieces, text)
}

// BreakListening says the window took them in and moved on, a new line.
func (s *SpeakerTrail) BreakListening(recording, pieces int) {
	s.dictate.BreakListening(recording, pieces)
}

// The speech and language models in Settings, see speechmodels.go and
// languagemodels.go. Where a download stands comes as the event speech or
// language.

// Speech is every speech model, whether it is here, and the latest
// download.
func (s *SpeakerTrail) Speech() SpeechState { return s.voices.state() }

// InstallSpeechModel fetches the speech model called name, and answers
// the download at once.
func (s *SpeakerTrail) InstallSpeechModel(name string) ModelJob { return s.voices.install(name) }

// CancelSpeechDownload stops the download id. What arrived stays.
func (s *SpeakerTrail) CancelSpeechDownload(id string) error { return refusal(s.voices.stop(id)) }

// RemoveSpeechModel takes the speech model called name off the Mac.
func (s *SpeakerTrail) RemoveSpeechModel(name string) error { return refusal(s.voices.remove(name)) }

// Language is every language model, whether it is here, the one in use,
// and the latest download.
func (s *SpeakerTrail) Language() LanguageState { return s.writers.state() }

// InstallLanguageModel fetches the language model called name.
func (s *SpeakerTrail) InstallLanguageModel(name string) ModelJob { return s.writers.install(name) }

// UseLanguageModel picks the model that drafts, downloaded or not, and
// answers how they all stand then.
func (s *SpeakerTrail) UseLanguageModel(name string) (LanguageState, error) {
	if err := s.writers.use(name); err != nil {
		return LanguageState{}, refusal(err)
	}
	return s.writers.state(), nil
}

// CancelLanguageDownload stops the download id. What arrived stays.
func (s *SpeakerTrail) CancelLanguageDownload(id string) error { return refusal(s.writers.stop(id)) }

// RemoveLanguageModel takes the language model called name off the Mac.
func (s *SpeakerTrail) RemoveLanguageModel(name string) error {
	return refusal(s.writers.remove(name))
}

// Updates, see updates.go and docs/UPDATES.md. Where they stand comes as
// the event updates.

// ready is the updating, or why there is none yet.
func (s *SpeakerTrail) ready() (*updating, error) {
	c := s.ups.Load()
	if c == nil {
		return nil, &apipkg.Failure{Why: "Not ready yet"}
	}
	return c, nil
}

// Updates is where updates stand, with the channel list read again at
// most once a minute.
func (s *SpeakerTrail) Updates() (UpdateState, error) {
	c, err := s.ready()
	if err != nil {
		return UpdateState{}, err
	}
	c.saidStarted()
	go c.refreshList()
	return c.State(), nil
}

// CheckForUpdates reads the list and looks for a newer build now.
func (s *SpeakerTrail) CheckForUpdates() (UpdateState, error) {
	c, err := s.ready()
	if err != nil {
		return UpdateState{}, err
	}
	c.pressCheck()
	go c.checkNow()
	return c.State(), nil
}

// FollowChannel picks the channel to follow, "main" or "pr-9".
func (s *SpeakerTrail) FollowChannel(channel string) (UpdateState, error) {
	c, err := s.ready()
	if err != nil {
		return UpdateState{}, err
	}
	if err := c.Follow(channel); err != nil {
		return UpdateState{}, refusal(err)
	}
	return c.State(), nil
}

// SetUpdateMode picks how a newer build comes: "" downloaded from GitHub,
// "build" made on this Mac, see building.go.
func (s *SpeakerTrail) SetUpdateMode(mode UpdateMode) (UpdateState, error) {
	c, err := s.ready()
	if err != nil {
		return UpdateState{}, err
	}
	if err := c.SetMode(mode); err != nil {
		return UpdateState{}, refusal(err)
	}
	return c.State(), nil
}

// RestartToUpdate quits into the build that is ready.
func (s *SpeakerTrail) RestartToUpdate() error {
	c, err := s.ready()
	if err != nil {
		return err
	}
	return refusal(c.Restart())
}

// OpenCommit opens the running build's commit on GitHub, never one the
// window names.
func (s *SpeakerTrail) OpenCommit() error {
	link := updates.CommitURL(buildCommit)
	if link == "" {
		return refusal(errors.New("this build was made on this Mac and has no commit"))
	}
	if s.sh.openURL == nil {
		return refusal(errors.New("there is no browser to open it in"))
	}
	return refusal(s.sh.openURL(link))
}

// The window around the page.

// WindowName is which window a call is about, the app's or Report a
// Problem's.
type WindowName string

// The windows of the app.
const (
	windowApp    WindowName = "app"
	windowReport WindowName = "report"
)

// Chrome is where macOS put the title bar and its buttons, of window.
// Nothing before the window is made.
func (s *SpeakerTrail) Chrome(window WindowName) Chrome {
	at := s.chrome
	if window == windowReport {
		at = s.reportChrome
	}
	if c := at.Load(); c != nil {
		return c.measure()
	}
	return Chrome{}
}

// Ground tells window whether the page shows dark, for the colour it
// shows where the page has not painted yet, see ground.go.
func (s *SpeakerTrail) Ground(window WindowName, dark bool) {
	if window != windowReport {
		window = windowApp
	}
	if s.sh.ground != nil {
		s.sh.ground(string(window), ground(dark))
	}
}

// StayOpen takes the question Cmd+Q asked away, with Escape or a click,
// so the next Cmd+Q asks again rather than quitting, see quit.go.
func (s *SpeakerTrail) StayOpen() { s.leave.stay() }

// TypedSaved says the window has saved what was being typed, once it heard
// the app is quitting, which waits for it, see quit.go.
func (s *SpeakerTrail) TypedSaved() { s.leave.saved() }
