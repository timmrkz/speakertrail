package main

import (
	"sync"
	"time"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/judge"
	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/speech"
)

// Ported from FrameFairy's cmd/framefairy-app/quit.go at abb9007, issue
// #17. What differs: the question is taken away by the call StayOpen,
// the question carries how long it stays,
// a logout, restart or shutdown of the Mac quits without asking,
// quitting waits until the window has saved what was being typed, closing
// the app's window goes the same way, with the window there until then, and
// closeDown stops what Speaker Trail starts, a run, a draft, a judging,
// a download of a model, a dictation and a build waiting to go in place.

// quitAgain is how long the second Cmd+Q has to come after the first. The
// interface shows the question for as long, told with it, see Quitting.
const quitAgain = 3 * time.Second

// typedWait is how long quitting waits for the window to say it has saved
// what was being typed, see TypedSaved. The window answers in a moment, or
// once the last words of a dictation are written down. One that hangs
// never does, and must not keep the app open.
const typedWait = 5 * time.Second

// Quitting is what the interface hears on the Wails event called quit:
// "ask" for the question, with how long it stays, and "going" once the
// app is on its way out. FrameFairy sends the word alone, and its
// interface kept its own 3000 ms, a second copy of quitAgain.
type Quitting struct {
	What QuitWord `json:"what"`
	MS   int64    `json:"ms,omitempty"`
}

// QuitWord is what Cmd+Q says: ask for the question, going once the app
// is on its way out.
type QuitWord string

const (
	quitAsk   QuitWord = "ask"
	quitGoing QuitWord = "going"
)

// quitSaid is what the interface is told for the word leaving says.
func quitSaid(what QuitWord) Quitting {
	if what == quitAsk {
		return Quitting{What: what, MS: quitAgain.Milliseconds()}
	}
	return Quitting{What: what}
}

// leaving decides what Cmd+Q, Quit in the menu and closing the app's window
// do, and it is where Wails asks, ShouldQuit.
//
// Stopping everything the app started takes a moment: a run has to let
// its checks end. On macOS Wails runs its shutdown hooks on the main
// thread, so doing it there froze the app with the spinning wheel for as
// long as it took, and nothing said the key had been heard. So the first
// answer is always no. The app says at once what is happening, stops
// everything on a goroutine of its own, and then quits for real, which
// Wails asks about again and this time hears yes.
//
// The first Cmd+Q only asks, the way Chrome does, and the second within
// quitAgain quits. Always, on every page, whether work runs or not. In
// FrameFairy it asked only while work ran, so one page took two presses
// and another quit on the first, and a key that does not do the same
// thing twice is a key nobody can trust.
type leaving struct {
	mu      sync.Mutex
	askedAt time.Time
	// now is the clock the second press is timed by, time.Now when nil.
	// The bridge holds it still, so a walk's second press always comes in
	// time however slow the machine, see bridge_test.go.
	now   func() time.Time
	going bool
	gone  bool
	// typed is closed once the window has saved what was being typed.
	typed chan struct{}

	// asked says whether the quitting was asked for in the app already, by
	// Relaunch on the Updates page, which quits into the new build and has
	// nothing to ask about.
	asked func() bool
	// system says whether the Mac itself asks the app to quit, to log out,
	// restart or shut down, see quitBySystem. FrameFairy has no such
	// case: its first answer no cancelled the logout, and macOS said the
	// app had stopped it.
	system func() bool
	// say tells the interface: "ask" for the question, "going" once the app
	// is on its way out.
	say func(QuitWord)
	// stop stops everything the app started, and quit quits for real.
	stop func()
	quit func()
}

// clock is the time now, by now when it is set.
func (l *leaving) clock() time.Time {
	if l.now != nil {
		return l.now()
	}
	return time.Now()
}

func (l *leaving) shouldQuit() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.gone:
		return true
	case l.system():
		// Said at once, so macOS goes on with the logout. The shutdown
		// hook stops everything on the main thread then, and macOS waits
		// for it. When the second press has started stopping already, the
		// hook waits for that, since both run the one closeDown.
		return true
	case l.going:
		return false
	case !l.asked() && l.clock().Sub(l.askedAt) > quitAgain:
		l.askedAt = l.clock()
		l.say(quitAsk)
		return false
	}
	l.leave()
	return false
}

// leave starts the way out, under the lock.
func (l *leaving) leave() {
	l.going = true
	l.typed = make(chan struct{})
	typed := l.typed
	l.say(quitGoing)
	go func() {
		// A note, a setting or a first message saves as its field is
		// left, and Cmd+Q with the caret in it left nothing, so what was
		// typed was gone. The window leaves the field once it hears
		// "going", and says when all of it is saved.
		select {
		case <-typed:
		case <-time.After(typedWait):
		}
		l.stop()
		l.mu.Lock()
		l.gone = true
		l.mu.Unlock()
		l.quit()
	}()
}

// stay is the question taken away, with Escape or a click. The next Cmd+Q
// asks again. In FrameFairy it did not at first: the question went from
// the screen and the press still counted, so Cmd+Q, Escape, a click on
// another page and Cmd+Q there quit on what looked like the first press.
func (l *leaving) stay() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.going {
		l.askedAt = time.Time{}
	}
}

// saved is the window saying it has saved what was being typed.
func (l *leaving) saved() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.typed != nil {
		close(l.typed)
		l.typed = nil
	}
}

// closeWindow is the app's window closed, which quits without asking. It
// says whether the window may go. Not yet, at first: it goes with the app,
// once what was being typed is saved.
func (l *leaving) closeWindow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.going {
		l.leave()
	}
	return l.gone
}

// closeDown is the one way the app stops everything it started, on the
// way out: a dictation is ended and the speech model let go, a draft is
// stopped, the language model let go, a run that goes is stopped, and
// what it did not get to waits for the next run, a judging is stopped
// once the run's end may have started one, a download of a model is
// stopped, and what arrived stays for the next, a backup being made is
// finished and the hourly look for one ends, and a build that is ready
// goes in place once the app is gone, see updating.quitting. None of
// them starts again after it, so nothing writes the app's folder once it
// returns (#169). main runs it once, as the shutdown hook and as what
// Cmd+Q stops. A part that is to stop on the way out stops here.
func closeDown(e *engine.Engine, c *updating, l *listening, h *speech.Host, w *language.Host, d *draft.Drafter, j *judge.Judger, b *backing, fetches ...*downloads) {
	if l != nil {
		l.CancelListening()
	}
	if h != nil {
		h.Close()
	}
	// A draft that waited on the run's read would go on once the run
	// stopped, so it stops first.
	if d != nil {
		d.Close()
	}
	// The language model holds gigabytes, and llama-server is a program of
	// its own that would outlive the app.
	if w != nil {
		w.Close()
	}
	e.Close()
	if j != nil {
		j.Close()
	}
	for _, f := range fetches {
		f.close()
	}
	// A backup being made is finished, and none is made after it. It
	// comes before the updates, since a Restore in hand keeps a build that
	// is ready from going in place, see backing.restore.
	b.stop()
	c.quitting()
}
