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

// A kind goes by its searches together: two cities with 6 decided each
// are 12 for the kind, and both pause. Whom two of them found counts
// once. In Tim's report of 6 December 2026 no single Fitnessstudio
// Inhaber search reached 10 decided, the kind had 32.
func TestAWeakKindPausesInEveryCity(t *testing.T) {
	d, good, weak := pauseData(t)
	// Split the weak kind over two cities.
	other, err := d.AddSearch("Fitnessstudio Inhaber Bonn", 0, t0)
	if err != nil {
		t.Fatal(err)
	}
	other.Runs, other.LastRun, other.Status = 1, t0, "active"
	moved := 0
	for _, p := range d.People {
		if p.FoundBy[0].SearchID == weak.ID && moved < 6 {
			p.FoundBy[0].SearchID = other.ID
			moved++
		}
	}
	// One person found in both cities counts once for the kind.
	for _, p := range d.People {
		if p.FoundBy[0].SearchID == weak.ID && p.Rejected() {
			p.FoundBy = append(p.FoundBy, Sighting{SearchID: other.ID, At: t0})
			break
		}
	}
	paused := d.PauseWeak(t0)
	if len(paused) != 2 || weak.Status != "retired" || other.Status != "retired" || good.Status != "active" {
		t.Fatalf("paused %v", queries(paused))
	}
	if !strings.Contains(other.PausedWhy, "2 of 12 connected for Fitnessstudio Inhaber") {
		t.Errorf("why %q", other.PausedWhy)
	}
	// Tim resumes one, and the kind is his from then on.
	other.Resume(t0)
	weak.Resume(t0)
	weak.Kept = false
	if again := d.PauseWeak(t0); len(again) != 0 {
		t.Errorf("paused %v after Tim resumed one of the kind", queries(again))
	}
}

// A search Tim adds for a kind that paused itself, by hand or in a
// round, is his choice to ask that kind again, so the next run does not
// pause it before it ever ran. The searches that paused stay paused.
func TestASearchAddedToAPausedKindIsKept(t *testing.T) {
	d, _, weak := pauseData(t)
	d.PauseWeak(t0)
	added, err := d.AddSearch("Fitnessstudio Inhaber Bonn", 0, t0)
	if err != nil {
		t.Fatal(err)
	}
	if !added.Kept {
		t.Errorf("a search added to a paused kind is not kept")
	}
	if again := d.PauseWeak(t0); len(again) != 0 || added.Status == "retired" {
		t.Errorf("paused %v, the added search %s", queries(again), added.Status)
	}
	if weak.Status != "retired" {
		t.Errorf("the search that paused itself is %s, want still paused", weak.Status)
	}
	other, err := d.AddSearch("Manufaktur Gründerin Bonn", 0, t0)
	if err != nil {
		t.Fatal(err)
	}
	if other.Kept {
		t.Errorf("a search of a kind that never paused is kept")
	}
}
