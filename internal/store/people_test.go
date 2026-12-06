package store

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// Every order puts the best fit first where it ties, and Newest counts
// whom one run found as found together, so the list reads the way Judge
// goes down it. Tim, 5 December 2026, of New by Newest: "the fit score is
// all over the place. So it looks like the judging is like jumping
// around still".
func TestEveryOrderPutsTheBestFitFirstWhereItTies(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	early := &Run{ID: d.NewID(), Kind: "manual", StartedAt: t0}
	late := &Run{ID: d.NewID(), Kind: "manual", StartedAt: t0.Add(time.Hour)}
	d.Runs = append(d.Runs, early, late)
	add := func(n, born int, run *Run, after time.Duration) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-sort-%d", n), Name: "Probe Gleich",
			Headline: fmt.Sprintf("Inhaberin, Probe Keramik %d", n), City: "Köln", BornAbout: born, AgeReason: "Bachelor"}, s, run.ID, run.StartedAt.Add(after))
		return p
	}
	// One run found the weaker fit a few seconds after the stronger, and
	// the other way round, and a later run found someone weaker still.
	weak := add(1, 1990, early, 20*time.Second)
	strong := add(2, 2000, early, 5*time.Second)
	middle := add(3, 1995, early, 10*time.Second)
	later := add(4, 1990, late, 0)
	now := t0.Add(2 * time.Hour)
	fit := d.Fitter(now)
	if !(fit(strong) > fit(middle) && fit(middle) > fit(weak)) {
		t.Fatalf("fits %d, %d, %d", fit(strong), fit(middle), fit(weak))
	}
	ids := func(sort string) []int64 {
		list, _, err := d.ListPeople(PeopleQuery{Sort: sort, Filter: "new", Now: now})
		if err != nil {
			t.Fatal(err)
		}
		var out []int64
		for _, p := range list {
			out = append(out, p.ID)
		}
		return out
	}
	if got, want := ids("new"), []int64{later.ID, strong.ID, middle.ID, weak.ID}; !slices.Equal(got, want) {
		t.Errorf("Newest: %v, want %v", got, want)
	}
	if got, want := ids("name"), []int64{strong.ID, middle.ID, weak.ID, later.ID}; !slices.Equal(got[:3], want[:3]) {
		t.Errorf("Name: %v, want the best fit first among the same name, %v", got, want)
	}
	// Youngest too, between two born the same year.
	twin := add(5, 2000, late, time.Second)
	no := Checks{OwnBusiness: No, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}
	twin.Judgement = &Judgement{Verdict: No, Why: "Angestellt.", Checks: &no}
	if fit(twin) >= fit(strong) {
		t.Fatalf("fits %d and %d", fit(twin), fit(strong))
	}
	if got := ids("young"); slices.Index(got, strong.ID) > slices.Index(got, twin.ID) {
		t.Errorf("Youngest: %v, want %d before %d", got, strong.ID, twin.ID)
	}
	d.People = slices.DeleteFunc(d.People, func(p *Person) bool { return p == twin })
	// Judge goes down All in the order the list shows.
	for _, p := range []*Person{weak, strong, middle, later} {
		d.SetProfileText(p, "# Probe Gleich\n\nKeramik.", now)
	}
	if got, want := d.JudgeOnPeople("all", "new", now), ids("new"); !slices.Equal(got, want) {
		t.Errorf("Judge goes %v, the list shows %v", got, want)
	}
}

// On New, Judge goes down New alone, in its order, and leaves whom All
// holds besides for a press on All. Tim's choice of 5 December 2026:
// "Only the list I'm on".
func TestJudgeGoesDownTheListTimIsOn(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	now := t0.Add(30 * 24 * time.Hour)
	add := func(n, born int, at time.Time) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-list-%d", n), Name: fmt.Sprintf("Probe Liste%d", n),
			Headline: fmt.Sprintf("Inhaberin, Probe Keramik %d", n), City: "Köln", BornAbout: born, AgeReason: "Bachelor",
			Text: fmt.Sprintf("# Probe Liste%d\n\nKeramik.", n)}, s, 0, at)
		return p
	}
	old := add(1, 2002, t0)
	weak := add(2, 1992, now.Add(-time.Hour))
	strong := add(3, 2000, now.Add(-2*time.Hour))
	if got, want := d.JudgeOnPeople("new", "fit", now), []int64{strong.ID, weak.ID}; !slices.Equal(got, want) {
		t.Errorf("on New: %v, want %v", got, want)
	}
	if got := d.JudgeOnPeople("all", "fit", now); len(got) != 3 || !slices.Contains(got, old.ID) {
		t.Errorf("on All: %v", got)
	}
	if first, again, rejected := d.JudgeCounts("new", now); first != 2 || again != 0 || rejected != 0 {
		t.Errorf("counts on New: %d, %d, %d", first, again, rejected)
	}
	if first, again, rejected := d.JudgeCounts("all", now); first != 3 || again != 0 || rejected != 0 {
		t.Errorf("counts on All: %d, %d, %d", first, again, rejected)
	}
}
