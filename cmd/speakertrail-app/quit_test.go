package main

// Ported from FrameFairy's cmd/framefairy-app/quit_test.go at abb9007,
// with a test each for what Speaker Trail adds: the time the question
// lasts told with it, a logout of the Mac, and StayOpen.

import (
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A leaving that records what it said and whether it stopped and quit.
type leaveProbe struct {
	mu      sync.Mutex
	said    []string
	stopped atomic.Int32
	quit    chan struct{}
}

// asked is quitting asked for in the app already, the way Relaunch does.
func newLeaving(asked bool) (*leaving, *leaveProbe) {
	p := &leaveProbe{quit: make(chan struct{}, 4)}
	var l *leaving
	l = &leaving{
		asked:  func() bool { return asked },
		system: func() bool { return false },
		say: func(what QuitWord) {
			p.mu.Lock()
			p.said = append(p.said, string(what))
			p.mu.Unlock()
			// The window saves what was being typed and says so.
			if what == quitGoing {
				go l.saved()
			}
		},
		stop: func() { p.stopped.Add(1) },
	}
	l.quit = func() {
		// Quitting for real asks again, the way Wails does.
		if l.shouldQuit() {
			p.quit <- struct{}{}
		}
	}
	return l, p
}

func (p *leaveProbe) words() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.said...)
}

// Cmd+Q answers at once, whatever stopping takes. It used to stop
// everything on the main thread, which froze the app under the spinning
// wheel for five seconds with nothing to say the key had been heard.
//
// Stopping is held until Cmd+Q has answered, so an answer that waited for
// it never comes, on a machine of any speed. In the bubble every goroutine
// is then blocked, so the test fails at once as a deadlock. A bound of
// 50 ms on the answer measured the machine as much as the app.
func TestCmdQAnswersAtOnceAndQuitsWhenStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(false)
		hold := make(chan struct{})
		stop := l.stop
		l.stop = func() { <-hold; stop() }
		l.shouldQuit()
		if l.shouldQuit() {
			t.Fatal("quit before anything was stopped")
		}
		close(hold)
		if got := p.words(); len(got) != 2 || got[1] != "going" {
			t.Errorf("the interface heard %v", got)
		}
		<-p.quit
		if p.stopped.Load() != 1 {
			t.Errorf("stopped %d times", p.stopped.Load())
		}
	})
}

// The first Cmd+Q only asks, and the second quits. Always, whether work
// runs or not: it asked only while work ran, so the workspace took two
// presses and the settings page quit on the first.
func TestTheFirstCmdQAlwaysAsks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(false)
		if l.shouldQuit() {
			t.Fatal("the first Cmd+Q quit")
		}
		if got := p.words(); len(got) != 1 || got[0] != "ask" {
			t.Fatalf("the interface heard %v", got)
		}
		if p.stopped.Load() != 0 {
			t.Fatal("the first Cmd+Q stopped everything")
		}
		l.shouldQuit()
		<-p.quit
		if got := p.words(); len(got) != 2 || got[1] != "going" {
			t.Errorf("the interface heard %v", got)
		}
	})
}

// A second Cmd+Q long after the first asks again.
func TestALateSecondCmdQAsksAgain(t *testing.T) {
	l, p := newLeaving(false)
	l.shouldQuit()
	l.mu.Lock()
	l.askedAt = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC) // long before any test runs
	l.mu.Unlock()
	l.shouldQuit()
	if got := p.words(); len(got) != 2 || got[1] != "ask" {
		t.Errorf("the interface heard %v", got)
	}
}

// The second Cmd+Q is timed by the leaving's own clock when it has one,
// so the bridge can hold it still and a walk's second press comes in time
// on however slow a machine: within quitAgain it quits, after it it asks
// again.
func TestTheSecondCmdQIsTimedByTheClockHandedIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		at := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
		l, p := newLeaving(false)
		l.now = func() time.Time { return at }
		l.shouldQuit()
		at = at.Add(quitAgain + time.Second)
		l.shouldQuit()
		if got := p.words(); len(got) != 2 || got[1] != "ask" {
			t.Fatalf("a press after quitAgain by the clock handed in: the interface heard %v", got)
		}
		at = at.Add(quitAgain)
		l.shouldQuit()
		<-p.quit
		if got := p.words(); len(got) != 3 || got[2] != "going" {
			t.Errorf("a press at quitAgain by the clock handed in: the interface heard %v", got)
		}
	})
}

// Closing the app's window quits without asking, and the window stays
// until the app goes, so what is typed in it can be saved. Closed again
// meanwhile, it still stays, and the app stops once.
func TestClosingTheWindowQuitsWithoutAsking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(false)
		if l.closeWindow() || l.closeWindow() {
			t.Fatal("the window went before the app had stopped")
		}
		<-p.quit
		if got := p.words(); len(got) != 1 || got[0] != "going" {
			t.Errorf("the interface heard %v", got)
		}
		if n := p.stopped.Load(); n != 1 {
			t.Errorf("stopped %d times", n)
		}
		if !l.closeWindow() {
			t.Error("the window was kept once the app was on its way out")
		}
	})
}

// A note is saved as its field is left. Cmd+Q with the caret in it quit
// before the window had left it, and the note was gone. So nothing stops
// and nothing quits until the window says all of it is saved. Closing the
// window waits the same.
func TestQuittingWaitsUntilWhatWasTypedIsSaved(t *testing.T) {
	for name, leave := range map[string]func(*leaving){
		"Cmd+Q twice":       func(l *leaving) { l.shouldQuit(); l.shouldQuit() },
		"the window closed": func(l *leaving) { l.closeWindow() },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l, p := newLeaving(false)
				l.say = func(QuitWord) {}
				leave(l)
				synctest.Wait()
				if p.stopped.Load() != 0 {
					t.Fatal("the app stopped before the window had saved")
				}
				(&SpeakerTrail{leave: l}).TypedSaved()
				synctest.Wait()
				if p.stopped.Load() != 1 || len(p.quit) != 1 {
					t.Errorf("once saved, stopped %d times and quit %d times", p.stopped.Load(), len(p.quit))
				}
				// Said again, it changes nothing.
				l.saved()
			})
		})
	}
}

// A window that hangs never says it has saved, and the app quits all the
// same.
func TestAWindowThatHangsDoesNotKeepTheAppOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(true)
		l.say = func(QuitWord) {}
		l.shouldQuit()
		synctest.Wait()
		if p.stopped.Load() != 0 {
			t.Fatal("the app did not wait for the window")
		}
		// The bubble's clock moves on to typedWait. Without that end the
		// bubble says at once that nothing can ever come.
		<-p.quit
	})
}

// The View menu has no Reload: Cmd+R with the caret in a note threw the
// note away.
func TestTheMenuHasNoReload(t *testing.T) {
	menu := application.NewMenu()
	addMenus(menu, nil)
	for _, label := range []string{"Reload", "Force Reload"} {
		if menu.FindByLabel(label) != nil {
			t.Errorf("the menu has %s", label)
		}
	}
	if menu.FindByLabel("Undo") == nil {
		t.Error("the menu has no Undo, so the labels are not read as they are")
	}
}

// Relaunch on the Updates page quits into the new build without asking: it
// was asked for with a click, and the question would stand in its way.
func TestRelaunchQuitsWithoutAsking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(true)
		l.shouldQuit()
		<-p.quit
		if got := p.words(); len(got) != 1 || got[0] != "going" {
			t.Errorf("the interface heard %v", got)
		}
	})
}

// Cmd+Q pressed again and again while the app stops stops it once and
// quits once. Stopping is held until every press has answered, and the
// bubble says when every goroutine the presses started is done.
func TestCmdQPressedOverAndOverStopsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(false)
		hold := make(chan struct{})
		stop := l.stop
		l.stop = func() { <-hold; stop() }
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() { l.shouldQuit() })
		}
		wg.Wait()
		close(hold)
		synctest.Wait()
		if n := len(p.quit); n != 1 {
			t.Errorf("quit %d times", n)
		}
		if p.stopped.Load() != 1 {
			t.Errorf("stopped %d times", p.stopped.Load())
		}
	})
}

// Cmd+Q, the question taken away with Escape or a click, and Cmd+Q again
// asks again. The second press counted though the question had gone, so
// Cmd+Q on one page, Escape, and Cmd+Q on the next quit at once.
func TestCmdQAfterTheQuestionWasTakenAwayAsksAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(false)
		l.shouldQuit()
		l.stay()
		if l.shouldQuit() {
			t.Fatal("quit")
		}
		if got := p.words(); len(got) != 2 || got[1] != "ask" {
			t.Fatalf("the interface heard %v", got)
		}
		if p.stopped.Load() != 0 {
			t.Fatal("stopped everything")
		}
		// Once on its way out, taking the question away changes nothing.
		l.shouldQuit()
		l.stay()
		<-p.quit
	})
}

// The question lasts on screen as long as the second Cmd+Q may come: the
// interface is told how long with it. FrameFairy's interface kept its own
// 3000, equal to quitAgain by a comment alone.
func TestTheQuestionSaysHowLongItStays(t *testing.T) {
	if got := quitSaid("ask"); got.What != "ask" || got.MS != quitAgain.Milliseconds() {
		t.Errorf(`"ask" is told as %+v`, got)
	}
	if got := quitSaid("going"); got != (Quitting{What: "going"}) {
		t.Errorf(`"going" is told as %+v`, got)
	}
}

// A logout, restart or shutdown of the Mac quits at once, with nothing
// asked and nothing said: an answer of no cancels the logout. The
// shutdown hook stops everything then, so leaving starts nothing.
func TestALogoutQuitsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(false)
		l.system = func() bool { return true }
		if !l.shouldQuit() {
			t.Fatal("the logout was cancelled")
		}
		synctest.Wait()
		if got := p.words(); len(got) != 0 {
			t.Errorf("the interface heard %v", got)
		}
		if p.stopped.Load() != 0 {
			t.Errorf("leaving stopped %d times, the shutdown hook does that", p.stopped.Load())
		}
	})
}

// Escape or a click on the question calls StayOpen, and the next Cmd+Q
// asks again.
func TestStayOpenAsksAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, p := newLeaving(false)
		l.shouldQuit()
		(&SpeakerTrail{leave: l}).StayOpen()
		if l.shouldQuit() {
			t.Fatal("quit")
		}
		if got := p.words(); len(got) != 2 || got[1] != "ask" {
			t.Errorf("the interface heard %v", got)
		}
	})
}
