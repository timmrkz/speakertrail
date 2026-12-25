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

// Whoever waits under New for Tim may still be a connection, so a kind
// is paused only when it stays weak even if he connects with all of them.
// Until then the language model's rejections, which count at once, paused
// a new kind before Tim had looked at anyone it found (#259).
func TestAKindWaitsForTimToLook(t *testing.T) {
	// Every question answered with yes, and nothing that speaks against
	// them, which VerdictOf counts as worth asking.
	ask := func(p *Person) {
		age := 30
		p.LinkedIn.LastActive, p.LinkedIn.LastWrote, p.LinkedIn.Wrote = t0, t0, true
		p.Judgement = &Judgement{Verdict: Ask, Checks: &Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes, Age: &age}}
	}
	for _, tc := range []struct {
		name string
		// rejected by the language model, waiting under New.
		rejected, waiting int
		wait              func(d *Data, p *Person)
		paused            bool
	}{
		{"worth asking", 10, 15, func(_ *Data, p *Person) { ask(p) }, false},
		{"still to be judged", 10, 15, func(_ *Data, p *Person) { p.LinkedIn.Text = "# Probe" }, false},
		{"worth asking, and found almost 4 weeks ago", 10, 15, func(_ *Data, p *Person) { ask(p); p.FirstSeen = t0.AddDate(0, 0, -27) }, false},
		{"passed over for more than 4 weeks", 10, 15, func(_ *Data, p *Person) { ask(p); p.FirstSeen = t0.AddDate(0, 0, -29) }, true},
		{"back from a snooze, though found long ago", 10, 15, func(_ *Data, p *Person) {
			ask(p)
			p.FirstSeen, p.SnoozedUntil = t0.AddDate(-1, 0, 0), t0.AddDate(0, 0, -1)
		}, false},
		{"too few to change the answer", 40, 1, func(_ *Data, p *Person) { ask(p) }, true},
		{"judged maybe", 10, 15, func(_ *Data, p *Person) { p.Judgement = &Judgement{Verdict: Maybe} }, true},
		{"no profile text to judge", 10, 15, func(*Data, *Person) {}, true},
		{"snoozed", 10, 15, func(_ *Data, p *Person) { ask(p); p.SnoozedUntil = t0.AddDate(0, 3, 0) }, true},
		{"hidden by an exclusion", 10, 15, func(d *Data, p *Person) { ask(p); p.Headline = "Probewort" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, good, _ := pauseData(t)
			d.Exclusions = append(d.Exclusions, &Exclusion{ID: d.NewID(), Phrase: "Probewort"})
			kind, err := d.AddSearch("Keramikerin Köln", 0, t0)
			if err != nil {
				t.Fatal(err)
			}
			for i := range tc.rejected + tc.waiting {
				p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-neu-%d", i), Name: fmt.Sprintf("Probe Neu %d", i), City: "Köln"}, kind, 0, t0)
				if i < tc.rejected {
					p.Judgement = &Judgement{Verdict: No, Rejected: true}
				} else {
					tc.wait(d, p)
				}
			}
			d.PauseWeak(t0)
			if got := kind.Status == "retired"; got != tc.paused {
				t.Errorf("paused is %v, want %v, %q", got, tc.paused, kind.PausedWhy)
			}
			if tc.paused && !strings.Contains(kind.PausedWhy, fmt.Sprintf("0 of %d connected", tc.rejected)) {
				t.Errorf("why %q, want only whom was decided on in it", kind.PausedWhy)
			}
			if good.Status != "active" {
				t.Errorf("the good search is %s", good.Status)
			}
		})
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
