package store

import (
	"fmt"
	"strings"
	"testing"
)

// pauseData has a good search and a weak one, with invented people Tim
// decided on: 13 connected of 30 in all, 43 %.
func pauseData(t *testing.T) (d *Data, good, weak *Search) {
	t.Helper()
	d = &Data{}
	d.fill()
	n := 0
	search := func(query string, connected, rejected, open int) *Search {
		s, err := d.AddSearch(query, 0, t0)
		if err != nil {
			t.Fatal(err)
		}
		s.Runs, s.LastRun, s.Status = 1, t0, "active"
		for i := range connected + rejected + open {
			n++
			p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", n), Name: fmt.Sprintf("Probe %d", n), City: "Köln"}, s, 0, t0)
			switch {
			case i < connected:
				p.Connected = true
			case i < connected+rejected:
				p.LinkedIn.Review = "rejected"
			}
		}
		return s
	}
	good = search("Manufaktur Gründerin Köln", 11, 7, 3)
	weak = search("Fitnessstudio Inhaber Köln", 2, 10, 5)
	return d, good, weak
}

func TestAWeakSearchPausesItself(t *testing.T) {
	d, good, weak := pauseData(t)
	paused := d.PauseWeak(t0)
	if len(paused) != 1 || paused[0] != weak {
		t.Fatalf("paused %v, want only the weak search", queries(paused))
	}
	if weak.Status != "retired" || !strings.Contains(weak.PausedWhy, "2 of 12") || !strings.Contains(weak.PausedWhy, "43 %") {
		t.Errorf("weak search: %s, %q", weak.Status, weak.PausedWhy)
	}
	if good.Status != "active" || good.PausedWhy != "" {
		t.Errorf("good search: %s, %q", good.Status, good.PausedWhy)
	}
	// Once Tim resumes it, it is his, and the app never pauses it again.
	weak.Resume(t0)
	if weak.PausedWhy != "" || !weak.Kept || weak.Status == "retired" {
		t.Fatalf("resumed: %+v", weak)
	}
	if again := d.PauseWeak(t0); len(again) != 0 {
		t.Errorf("paused %v again after Tim resumed it", queries(again))
	}
}

// Under PauseAfterDecided decided people, a search is too young to
// judge, however few of them Tim connected with.
func TestAYoungSearchIsNotPaused(t *testing.T) {
	d, _, weak := pauseData(t)
	n := 0
	for _, p := range d.People {
		if p.Rejected() && p.FoundBy[0].SearchID == weak.ID {
			n++
			if n > 1 {
				p.LinkedIn.Review = "confirmed"
			}
		}
	}
	// 2 connected and 1 rejected left, 3 decided.
	if paused := d.PauseWeak(t0); len(paused) != 0 {
		t.Errorf("paused %v", queries(paused))
	}
}

// Without anyone decided, there is no rate to weigh by, and nothing is
// paused.
func TestNothingPausesBeforeAnyDecision(t *testing.T) {
	d, _, _ := pauseData(t)
	for _, p := range d.People {
		p.Connected, p.LinkedIn.Review = false, "confirmed"
	}
	if paused := d.PauseWeak(t0); len(paused) != 0 {
		t.Errorf("paused %v", queries(paused))
	}
}
