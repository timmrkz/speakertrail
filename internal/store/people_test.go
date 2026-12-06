package store

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// New shows the newest day first, the last 24 hours at the top, and the
// best fit first within a day, so the list reads the way Judge goes down
// it. Tim, 6 December 2026: "new is primarily sorted by the time those
// profiles were added and found. And then again, secondary as it is
// right now, fit score", with a line between one day and the next.
func TestNewShowsTheNewestDayFirstAndTheBestFitWithinIt(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	now := t0.Add(5 * 24 * time.Hour)
	add := func(n, born int, ago time.Duration) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-sort-%d", n), Name: "Probe Gleich",
			Headline: fmt.Sprintf("Inhaberin, Probe Keramik %d", n), City: "Köln", BornAbout: born, AgeReason: "Bachelor"}, s, 0, now.Add(-ago))
		return p
	}
	// Today a weak fit came in last and a strong one first. Yesterday a
	// strong one came in, and three days ago a middle one, nobody in
	// between.
	weak := add(1, 1990, time.Minute)
	strong := add(2, 2000, 23*time.Hour)
	yesterday := add(3, 2000, 25*time.Hour)
	middle := add(4, 1995, 3*24*time.Hour+time.Hour)
	fit := d.Fitter(now)
	if !(fit(strong) > fit(middle) && fit(middle) > fit(weak)) {
		t.Fatalf("fits %d, %d, %d", fit(strong), fit(middle), fit(weak))
	}
	list, _, err := d.ListPeople(PeopleQuery{Filter: "new", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	var days []int
	for _, p := range list {
		got = append(got, p.ID)
		days = append(days, Day(p, now))
	}
	if want := []int64{strong.ID, weak.ID, yesterday.ID, middle.ID}; !slices.Equal(got, want) {
		t.Errorf("New: %v, want %v", got, want)
	}
	if want := []int{0, 0, 1, 3}; !slices.Equal(days, want) {
		t.Errorf("days %v, want %v", days, want)
	}
	// Judge goes down New in the order it shows.
	for _, p := range list {
		d.SetProfileText(p, "# Probe Gleich\n\nKeramik.", now)
	}
	if j := d.JudgeOnPeople(now); !slices.Equal(j, got) {
		t.Errorf("Judge goes %v, the list shows %v", j, got)
	}
}

// Connected, Rejected and Snoozed each show the last first, whom Tim
// connected with, rejected or snoozed most recently, and the best fit
// first where two tie (Tim, 6 December 2026).
func TestEachListShowsTheLastFirst(t *testing.T) {
	s, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	clock := t0
	s.now = func() time.Time { return clock }
	var ids []int64
	if err := s.Update(func(d *Data) error {
		src, _ := d.AddSearch("Keramik Köln", 0, t0)
		for n := range 4 {
			p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-last-%d", n), Name: []string{"Anna Probe", "Berta Muster", "Clara Beispiel", "Doris Versuch"}[n],
				Headline: "Inhaberin, Probe Keramik", City: "Köln", BornAbout: []int{1995, 1994, 2001, 1990}[n], AgeReason: "Bachelor"}, src, 0, t0)
			ids = append(ids, p.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// One after another, an hour apart, in the order of ids, the last two
	// at the same moment.
	act := func(do func(d *Data, p *Person, at time.Time)) {
		for i, id := range ids {
			if i < 3 {
				clock = clock.Add(time.Hour)
			}
			if err := s.Update(func(d *Data) error {
				do(d, d.Person(id), clock)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	order := func(filter string) []int64 {
		var out []int64
		s.Read(func(d *Data) {
			list, _, err := d.ListPeople(PeopleQuery{Filter: filter, Now: clock})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range list {
				out = append(out, p.ID)
			}
		})
		return out
	}
	// The last two tie, and the better fit goes first, though it came
	// first.
	s.Read(func(d *Data) {
		fit := d.Fitter(clock)
		if a, b := fit(d.Person(ids[2])), fit(d.Person(ids[3])); a <= b {
			t.Fatalf("fits %d and %d, so the tie says nothing", a, b)
		}
	})
	want := []int64{ids[2], ids[3], ids[1], ids[0]}
	act(func(d *Data, p *Person, at time.Time) { _ = p.Snooze(3, at) })
	if got := order("snoozed"); !slices.Equal(got, want) {
		t.Errorf("Snoozed: %v, want %v", got, want)
	}
	act(func(d *Data, p *Person, at time.Time) { d.Reviewed(p, "rejected", at) })
	if got := order("rejected"); !slices.Equal(got, want) {
		t.Errorf("Rejected: %v, want %v", got, want)
	}
	// The first opened again and rejected again counts from then.
	for _, review := range []string{"confirmed", "rejected"} {
		clock = clock.Add(time.Hour)
		if err := s.Update(func(d *Data) error {
			d.Reviewed(d.Person(ids[0]), review, clock)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got, again := order("rejected"), append([]int64{ids[0]}, want[:3]...); !slices.Equal(got, again) {
		t.Errorf("Rejected once more: %v, want %v", got, again)
	}
	act(func(d *Data, p *Person, at time.Time) { d.Connect(p, true, at) })
	if got := order("connected"); !slices.Equal(got, want) {
		t.Errorf("Connected: %v, want %v", got, want)
	}
}

// A file from before the times were kept gives whom it rejected or
// snoozed the time it did as near as it tells, once it is read.
func TestOldRejectionsAndSnoozesGetATime(t *testing.T) {
	d := &Data{}
	d.fill()
	now := t0.Add(30 * 24 * time.Hour)
	snoozed := &Person{ID: 1, FirstSeen: t0, SnoozedUntil: now.Add(-24*time.Hour).AddDate(0, 3, 0)}
	year := &Person{ID: 2, FirstSeen: t0, SnoozedUntil: now.Add(-48*time.Hour).AddDate(1, 0, 0)}
	byHand := &Person{ID: 3, FirstSeen: t0, UpdatedAt: t0.Add(time.Hour), LinkedIn: LinkedIn{Review: "rejected"}}
	byModel := &Person{ID: 4, FirstSeen: t0, UpdatedAt: now, Judgement: &Judgement{Verdict: No, Rejected: true, At: t0.Add(2 * time.Hour)}}
	d.People = []*Person{snoozed, year, byHand, byModel}
	d.dateOld(now)
	for _, c := range []struct {
		name      string
		got, want time.Time
	}{
		{"snoozed for 3 months", snoozed.SnoozedAt, now.Add(-24 * time.Hour)},
		{"snoozed for a year", year.SnoozedAt, now.Add(-48 * time.Hour)},
		{"rejected by hand", byHand.RejectedAt, t0.Add(time.Hour)},
		{"rejected by the model", byModel.RejectedAt, t0.Add(2 * time.Hour)},
	} {
		if !c.got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", c.name, c.got, c.want)
		}
	}
}

// Judge goes down New alone, whichever list Tim is on, and leaves whom
// New no longer shows. Tim's choice of 5 December 2026: "Only the list
// I'm on", and since 6 December 2026 New is the only list of the open.
func TestJudgeGoesDownNew(t *testing.T) {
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
	add(1, 2002, t0)
	weak := add(2, 1992, now.Add(-time.Hour))
	strong := add(3, 2000, now.Add(-2*time.Hour))
	if got, want := d.JudgeOnPeople(now), []int64{strong.ID, weak.ID}; !slices.Equal(got, want) {
		t.Errorf("Judge: %v, want %v", got, want)
	}
	if first, again, rejected := d.JudgeCounts(now); first != 2 || again != 0 || rejected != 0 {
		t.Errorf("counts: %d, %d, %d", first, again, rejected)
	}
}
