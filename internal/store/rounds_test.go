package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/rubric"
)

// roundData is a file with a few searches like Tim's and invented people
// two of them found.
func roundData(t *testing.T) *Data {
	t.Helper()
	d := &Data{}
	d.fill()
	d.Exclusions = []*Exclusion{}
	for _, q := range []string{"Gründer unter 30 Köln", "Fitnessstudio Inhaber Essen", "Fitnessstudio Inhaber Düsseldorf", "Tanzschule Inhaberin Bonn"} {
		if _, err := d.AddSearch(q, 0, t0); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

const round2 = `Speaker Trail round 2
add search: Jungunternehmerin Köln
add search: Gründerin nach dem Master Köln

pause: Fitnessstudio Inhaber
`

func TestReadRoundTakesTheLinesItKnows(t *testing.T) {
	rt, err := ReadRound(round2)
	if err != nil {
		t.Fatal(err)
	}
	if rt.N != 2 || len(rt.Add) != 2 || rt.Add[1] != "Gründerin nach dem Master Köln" || len(rt.Pause) != 1 || rt.Pause[0] != "Fitnessstudio Inhaber" {
		t.Errorf("read %+v", rt)
	}
	// Claude may write the verbs in another case and the lines with more
	// spaces, and a Mac pastes \r\n from some places.
	rt, err = ReadRound("speaker trail round 3\r\nAdd Search:  Gründerin   Bonn \r\nPAUSE: Tanzschule Inhaberin")
	if err != nil || rt.N != 3 || rt.Add[0] != "Gründerin Bonn" || rt.Pause[0] != "Tanzschule Inhaberin" {
		t.Errorf("read %+v, %v", rt, err)
	}
}

// The text comes from Claude, who read profile texts anyone can write, so
// anything the app does not know refuses the whole round, and says which
// line.
func TestReadRoundRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, c := range []struct{ name, text, says string }{
		{"no head", "add search: Gründerin Köln", "starts with a line like"},
		{"empty", "  \n ", "starts with a line like"},
		{"round 0", "Speaker Trail round 0\nadd search: Gründerin Köln", "starts with a line like"},
		{"unknown verb", "Speaker Trail round 1\nexclude: Köln", "line 2: the app does not know"},
		{"no colon", "Speaker Trail round 1\nadd search Gründerin Köln", "line 2: the app does not know"},
		{"empty value", "Speaker Trail round 1\npause:", "line 2: the app does not know"},
		{"a link", "Speaker Trail round 1\nadd search: https://example.com Köln", "line 2: only letters"},
		{"an operator", "Speaker Trail round 1\nadd search: site:linkedin.com Gründerin Köln", "line 2: only letters"},
		{"quotes", "Speaker Trail round 1\nadd search: \"Gründerin\" Köln", "line 2: only letters"},
		{"LinkedIn", "Speaker Trail round 1\nadd search: LinkedIn Gründerin Köln", "line 2: a search never names LinkedIn"},
		{"no city", "Speaker Trail round 1\nadd search: Gründerin", "line 2: a search ends in a city of NRW"},
		{"outside NRW", "Speaker Trail round 1\nadd search: Gründerin München", "line 2: a search ends in a city of NRW"},
		{"twice", "Speaker Trail round 1\nadd search: Gründerin Köln\nadd search: gründerin köln", "line 3: this search is in the round twice"},
		{"nothing", "Speaker Trail round 1", "changes nothing"},
		{"points without a number", "Speaker Trail round 1\npoints: Younger", "line 2: a points line ends in a number"},
		{"points of nothing", "Speaker Trail round 1\npoints: Charm 10", "line 2: the fit has no part or signal"},
		{"points of a signal not counted", "Speaker Trail round 1\npoints: Corporate title 10", "line 2: the fit has no part or signal"},
		{"points above 100", "Speaker Trail round 1\npoints: Who they are 140", "line 2: points are from 0 to 100"},
		{"points twice", "Speaker Trail round 1\npoints: Author 5\npoints: author 6", "line 3: these points are in the round twice"},
		{"long line", "Speaker Trail round 1\nadd search: " + strings.Repeat("a", 130) + " Köln", "line 2: a line has at most"},
		{"too many", "Speaker Trail round 1\n" + strings.Repeat("pause: Gründer\n", 61), "at most 60 lines"},
		{"too long", "Speaker Trail round 1\n" + strings.Repeat("x", 7261), "at most 7260 characters"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := ReadRound(c.text); err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("got %v, want it to say %q", err, c.says)
			}
		})
	}
	var many strings.Builder
	many.WriteString("Speaker Trail round 1\n")
	for i := range RoundMaxAdd + 1 {
		fmt.Fprintf(&many, "add search: Gründerin %c Köln\n", 'a'+rune(i))
	}
	if _, err := ReadRound(many.String()); err == nil || !strings.Contains(err.Error(), "at most 10 searches") {
		t.Errorf("11 searches gave %v", err)
	}
}

// A round that rejects as many as one may, each with an id of five
// digits, is read whole.
func TestReadRoundHoldsEveryoneItMayReject(t *testing.T) {
	var b strings.Builder
	b.WriteString("Speaker Trail round 1")
	for i := range RoundMaxReject {
		if i%18 == 0 {
			b.WriteString("\nreject:")
		}
		fmt.Fprintf(&b, " %d", 10000+i)
	}
	r, err := ReadRound(b.String())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(r.Reject); n != 1000 || r.Reject[999] != 10999 {
		t.Errorf("read %d people to reject, want 1000, the last 10999", n)
	}
}

func TestApplyRoundAddsAndPausesWhole(t *testing.T) {
	d := roundData(t)
	r, err := d.ApplyRound(round2, t0)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Added) != 2 || len(r.Paused) != 2 || r.N != 2 || r.Text != strings.TrimSpace(round2) {
		t.Fatalf("round %+v", r)
	}
	for _, id := range r.Added {
		s := d.Search(id)
		if s.Round != 2 || s.From != "" || s.Status != "candidate" {
			t.Errorf("added %+v", s)
		}
	}
	for _, s := range d.Searches {
		fitness := strings.HasPrefix(s.Query, "Fitnessstudio")
		if fitness != (s.Status == "retired") {
			t.Errorf("%s is %s", s.Query, s.Status)
		}
	}
	// The same round again is refused while it holds.
	if _, err := d.ApplyRound(round2, t0); err == nil || !strings.Contains(err.Error(), "in place already") {
		t.Errorf("round 2 again gave %v", err)
	}
}

// One line the file cannot take refuses the round, and nothing changes.
func TestApplyRoundChangesNothingWhenALineFails(t *testing.T) {
	for _, c := range []struct{ text, says string }{
		{"Speaker Trail round 1\nadd search: Jungunternehmerin Köln\nadd search: Gründer unter 30 Köln", "Gründer unter 30 Köln is a search already"},
		{"Speaker Trail round 1\nadd search: Jungunternehmerin Köln\npause: Yogalehrerin", "no search asks for Yogalehrerin"},
	} {
		d := roundData(t)
		before := len(d.Searches)
		if _, err := d.ApplyRound(c.text, t0); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("got %v, want %q", err, c.says)
		}
		if len(d.Searches) != before || len(d.Rounds) != 0 {
			t.Errorf("a refused round changed the file: %d searches, %d rounds", len(d.Searches), len(d.Rounds))
		}
	}
}

func TestTakeBackUndoesTheNewestRound(t *testing.T) {
	d := roundData(t)
	r, err := d.ApplyRound(round2, t0)
	if err != nil {
		t.Fatal(err)
	}
	// A run found someone with the first search the round added, so that
	// one stays, paused, with the person.
	found := d.Search(r.Added[0])
	d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-round", Name: "Mara Probe", City: "Köln"}, found, 0, t0)
	// Tim resumed one of the paused searches himself, so it stays going.
	later := t0.Add(time.Hour)
	d.Search(r.Paused[1]).Resume(later)

	if _, err := d.TakeBackRound(1, later); err == nil {
		t.Error("took back a round that is not there")
	}
	tb, err := d.TakeBackRound(2, later)
	if err != nil {
		t.Fatal(err)
	}
	if tb != (TakenBack{Removed: 1, Paused: 1, Resumed: 1}) {
		t.Errorf("took back %+v", tb)
	}
	if d.Search(r.Added[1]) != nil || found.Status != "retired" {
		t.Errorf("the added searches are %v and %s", d.Search(r.Added[1]), found.Status)
	}
	if s := d.Search(r.Paused[0]); s.Status != "candidate" {
		t.Errorf("a search the round paused is %s", s.Status)
	}
	if r.TakenBack.IsZero() || d.NewestRound() != nil {
		t.Error("the round still holds")
	}
	// Taken back, the same round can be pasted again.
	if _, err := d.ApplyRound(strings.Replace(round2, "add search: Gründerin nach dem Master Köln\n", "", 1), later); err == nil {
		t.Error("pasted again a search that stays")
	}
	if _, err := d.ApplyRound("Speaker Trail round 2\npause: Tanzschule Inhaberin", later); err != nil {
		t.Errorf("round 2 again after it was taken back: %v", err)
	}
}

func TestOnlyTheNewestRoundIsTakenBack(t *testing.T) {
	d := roundData(t)
	if _, err := d.ApplyRound("Speaker Trail round 1\nadd search: Gründerin Bonn", t0); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ApplyRound("Speaker Trail round 2\nadd search: Gründerin Köln", t0); err != nil {
		t.Fatal(err)
	}
	if _, err := d.TakeBackRound(1, t0); !errors.Is(err, ErrNotNewest) {
		t.Errorf("took back round 1 under round 2: %v", err)
	}
	if _, err := d.TakeBackRound(2, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := d.TakeBackRound(1, t0); err != nil {
		t.Errorf("round 1 once round 2 is back: %v", err)
	}
}

// A round's search counts as one Tim added, so it keeps its kind going in
// Spread, while one a run made never does.
func TestARoundsSearchKeepsItsKindGoing(t *testing.T) {
	d := roundData(t)
	if _, err := d.ApplyRound("Speaker Trail round 1\nadd search: Tanzschule Inhaberin Köln", t0); err != nil {
		t.Fatal(err)
	}
	for _, s := range d.Searches {
		if s.Query == "Tanzschule Inhaberin Bonn" {
			s.Pause(t0)
		}
	}
	// One going that Tim's round added, one paused: the kind still spreads
	// once it led to a connection.
	s := d.Searches[len(d.Searches)-1]
	p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-tanz", Name: "Lina Probe", City: "Köln"}, s, 0, t0)
	p.Connected = true
	if made := d.Spread(1, t0); len(made) != 1 || !strings.HasPrefix(made[0].Query, "Tanzschule Inhaberin") {
		t.Errorf("spread %v", made)
	}
}

// Rounds are applied and taken back from the window while a run writes
// the file, so each holds under the store's lock from several goroutines.
func TestRoundsFromSeveralGoroutines(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	if err := s.Update(func(d *Data) error { return d.Start(t0) }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			text := fmt.Sprintf("Speaker Trail round %d\nadd search: Gründerin %c Köln", i+1, 'a'+rune(i))
			if err := s.Update(func(d *Data) error { _, err := d.ApplyRound(text, t0); return err }); err != nil {
				t.Error(err)
			}
			s.Read(func(d *Data) { _ = d.NewestRound() })
		})
	}
	wg.Wait()
	s.Read(func(d *Data) {
		if len(d.Rounds) != 8 {
			t.Errorf("%d rounds, want 8", len(d.Rounds))
		}
	})
	again := open(t, dir)
	again.Read(func(d *Data) {
		if len(d.Rounds) != 8 || d.NewestRound() == nil {
			t.Errorf("read back %d rounds", len(d.Rounds))
		}
	})
}

// A round sets the points of the fit, within the limits Tim set, and Take
// back puts them back.
func TestARoundSetsThePoints(t *testing.T) {
	d := roundData(t)
	if _, err := d.ApplyRound("Speaker Trail round 1\nadd search: Gründerin Köln\npoints: Who they are 35", t0); err == nil || !strings.Contains(err.Error(), "add up to 95, not 100") {
		t.Errorf("points that add up to 95 gave %v", err)
	}
	if len(d.Searches) != 4 || d.Points != nil || len(d.Rounds) != 0 {
		t.Fatalf("a refused round changed the file: %d searches, points %v", len(d.Searches), d.Points)
	}
	r, err := d.ApplyRound("Speaker Trail round 1\npoints: Works with people 5\npoints: Who they are 35\npoints: Younger 15", t0)
	if err != nil {
		t.Fatal(err)
	}
	want := rubric.Points{Who: 35, Active: 30, Near: 20, Younger: 15, Signals: map[string]int{"works_with_people": 5}}
	if d.Points == nil || !d.Points.Same(want) || r.PointsBefore != nil || !r.PointsAfter.Same(want) {
		t.Fatalf("points %+v, round %+v", d.Points, r)
	}
	// The fit reads them: a person who works with people and shows nothing
	// else gets 5 for Who they are.
	p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-points", Name: "Ada Probe", City: "Köln"}, d.Searches[0], 0, t0)
	p.Signals = []Signal{{Key: "works_with_people", For: true}}
	if _, parts := d.Fit(p, t0); parts[0].Points != 5 {
		t.Errorf("Who they are gave %d, want 5", parts[0].Points)
	}

	// A second round builds on the first, and its take back leaves the
	// first's points.
	if _, err := d.ApplyRound("Speaker Trail round 2\npoints: Works with people 20", t0); err != nil {
		t.Fatal(err)
	}
	if tb, err := d.TakeBackRound(2, t0); err != nil || !tb.Points || !d.Points.Same(want) {
		t.Errorf("took back %+v, %v, points %+v", tb, err, d.Points)
	}
	if tb, err := d.TakeBackRound(1, t0); err != nil || !tb.Points || d.Points != nil {
		t.Errorf("took back %+v, %v, points %+v", tb, err, d.Points)
	}

	// Back to the start after a round: Take back leaves the points alone.
	if _, err := d.ApplyRound("Speaker Trail round 3\npoints: Author 30", t0); err != nil {
		t.Fatal(err)
	}
	d.PointsToStart()
	if tb, err := d.TakeBackRound(3, t0); err != nil || tb.Points || d.Points != nil {
		t.Errorf("took back %+v, %v, points %+v", tb, err, d.Points)
	}
}

// Back to the start is a step of Undo, so one click takes it back.
func TestBackToTheStartIsUndone(t *testing.T) {
	s := open(t, t.TempDir())
	if err := s.Update(func(d *Data) error {
		if err := d.Start(t0); err != nil {
			return err
		}
		if _, err := d.AddSearch("Gründerin Köln", 0, t0); err != nil {
			return err
		}
		_, err := d.ApplyRound("Speaker Trail round 1\npoints: Author 30", t0)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Edit(func(d *Data) error { d.PointsToStart(); return nil }, PointsThing()); err != nil {
		t.Fatal(err)
	}
	s.Read(func(d *Data) {
		if d.Points != nil {
			t.Errorf("points %+v after Back to the start", d.Points)
		}
	})
	u, err := s.Undo()
	if err != nil || !u.Done || u.Shows == nil || u.Shows.Kind != "points" {
		t.Fatalf("undo %+v, %v", u, err)
	}
	s.Read(func(d *Data) {
		if n, set := d.pointsNow().Signal("author"); n != 30 || !set {
			t.Errorf("author gives %d after the undo", n)
		}
	})
}

// A search Spread made from a round's search goes with it on Take back,
// or is paused when it found someone, so the round leaves nothing running.
func TestTakeBackStopsWhatARoundsSearchSpreadTo(t *testing.T) {
	d := roundData(t)
	r, err := d.ApplyRound("Speaker Trail round 1\nadd search: Jungunternehmerin Köln", t0)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-spread", Name: "Ida Probe", City: "Köln"}, d.Search(r.Added[0]), 0, t0)
	p.Connected = true
	made := d.Spread(2, t0)
	if len(made) == 0 || made[0].From != "Jungunternehmerin Köln" {
		t.Fatalf("spread %v", made)
	}
	// One of them found someone too, so it stays, paused.
	d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-spread-2", Name: "Una Probe", City: "Bonn"}, made[0], 0, t0)
	tb, err := d.TakeBackRound(1, t0)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Paused != 2 || tb.Removed != len(made)-1 {
		t.Errorf("took back %+v, with %d spread", tb, len(made))
	}
	for _, s := range d.Searches {
		if strings.HasPrefix(s.Query, "Jungunternehmerin") && s.Status != "retired" {
			t.Errorf("%s still runs", s.Query)
		}
	}
}

// A search the round paused that Tim resumed and paused again himself
// stays as he left it.
func TestTakeBackLeavesWhatTimChangedSince(t *testing.T) {
	d := roundData(t)
	r, err := d.ApplyRound("Speaker Trail round 1\npause: Tanzschule Inhaberin", t0)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Search(r.Paused[0])
	s.Resume(t0.Add(time.Hour))
	s.Pause(t0.Add(2 * time.Hour))
	tb, err := d.TakeBackRound(1, t0.Add(3*time.Hour))
	if err != nil || tb.Resumed != 0 || s.Status != "retired" {
		t.Errorf("took back %+v, %v, the search is %s", tb, err, s.Status)
	}
}

// A reject line lists people by their id in the report, by spaces or
// commas, over as many lines as it takes.
func TestReadRoundReadsRejectLines(t *testing.T) {
	rt, err := ReadRound("Speaker Trail round 4\nreject: 3 4, 5\nREJECT: 4,6")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(rt.Reject) != "[3 4 5 6]" {
		t.Errorf("read %v", rt.Reject)
	}
	for _, bad := range []string{"reject: 3 Mara", "reject: 0", "reject: -4", "reject: 3.5"} {
		if _, err := ReadRound("Speaker Trail round 4\n" + bad); err == nil || !strings.Contains(err.Error(), "line 2: a reject line holds the ids") {
			t.Errorf("%q gave %v", bad, err)
		}
	}
}

// A round rejects whom it names who is open, and leaves whom Tim
// connected with or rejected himself as they are. Take back opens again
// whom it rejected, unless Tim took a rejection back himself since.
func TestARoundRejectsOpenPeopleAndTakeBackOpensThem(t *testing.T) {
	d := roundData(t)
	s := d.Searches[0]
	add := func(handle string) *Person {
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/" + handle, Name: "Probe " + handle, City: "Köln"}, s, 0, t0)
		return p
	}
	open1, open2, open3, met, no, later := add("open-eins"), add("open-zwei"), add("open-drei"), add("kontakt"), add("nein"), add("spaeter")
	met.Connected = true
	later.SnoozedUntil = t0.AddDate(0, 3, 0)
	no.LinkedIn.Review = "rejected"
	text := fmt.Sprintf("Speaker Trail round 5\nreject: %d %d %d %d %d %d 99999", open1.ID, open2.ID, open3.ID, met.ID, no.ID, later.ID)
	r, err := d.ApplyRound(text, t0)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(r.Rejected) != fmt.Sprint([]int64{open1.ID, open2.ID, open3.ID}) {
		t.Errorf("rejected %v", r.Rejected)
	}
	if !open1.Rejected() || !open2.Rejected() || !open3.Rejected() || met.Rejected() || !no.Rejected() || later.Rejected() {
		t.Errorf("reviews: %s %s %s %s %s", open1.LinkedIn.Review, open2.LinkedIn.Review, open3.LinkedIn.Review, met.LinkedIn.Review, no.LinkedIn.Review)
	}
	// Since, Tim brought one back himself and connected with another.
	open2.LinkedIn.Review = "confirmed"
	open3.Connected = true
	tb, err := d.TakeBackRound(5, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if tb != (TakenBack{Unrejected: 1}) {
		t.Errorf("took back %+v", tb)
	}
	if open1.Rejected() || open2.Rejected() || !open3.Rejected() || !no.Rejected() {
		t.Errorf("after take back: %s %s %s %s", open1.LinkedIn.Review, open2.LinkedIn.Review, open3.LinkedIn.Review, no.LinkedIn.Review)
	}
}

// Rounds that reject people, applied from several goroutines, each
// reject whom they name, once.
func TestRejectingRoundsFromSeveralGoroutines(t *testing.T) {
	dir := t.TempDir()
	st := open(t, dir)
	var ids []int64
	if err := st.Update(func(d *Data) error {
		if err := d.Start(t0); err != nil {
			return err
		}
		s, err := d.AddSearch("Gründerin Köln", 0, t0)
		if err != nil {
			return err
		}
		for i := range 8 {
			p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", i), Name: fmt.Sprintf("Probe %d", i), City: "Köln"}, s, 0, t0)
			ids = append(ids, p.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			text := fmt.Sprintf("Speaker Trail round %d\nreject: %d %d", i+1, id, ids[0])
			if err := st.Update(func(d *Data) error { _, err := d.ApplyRound(text, t0); return err }); err != nil {
				t.Error(err)
			}
			st.Read(func(d *Data) { _ = d.Person(id).Rejected() })
		})
	}
	wg.Wait()
	again := open(t, dir)
	again.Read(func(d *Data) {
		n := 0
		for _, r := range d.Rounds {
			n += len(r.Rejected)
		}
		if n != 8 {
			t.Errorf("the rounds rejected %d people, want each of the 8 once", n)
		}
		for _, id := range ids {
			if !d.Person(id).Rejected() {
				t.Errorf("person %d is open", id)
			}
		}
	})
}

// A build without Round.Rejected saves the file without it, as pull
// request 150 did on 2 December 2026. Whom the round rejected stays the
// round's, not Tim's own, and Take back still opens them.
func TestARoundsRejectionsSurviveABuildThatDropsThem(t *testing.T) {
	d := roundData(t)
	s := d.Searches[0]
	add := func(handle string) *Person {
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/" + handle, Name: "Probe " + handle, City: "Köln"}, s, 0, t0)
		return p
	}
	open1, open2, byTim := add("open-eins"), add("open-zwei"), add("eigen")
	text := fmt.Sprintf("Speaker Trail round 5\nreject: %d %d", open1.ID, open2.ID)
	if _, err := d.ApplyRound(text, t0); err != nil {
		t.Fatal(err)
	}
	byTim.LinkedIn.Review = "rejected"
	// Since, Tim connected with one of them.
	open2.Connected = true
	// What the older build saved: everything but the round's rejected.
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var saved Data
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	saved.Rounds[0].Rejected, saved.Rounds[0].Recorded = nil, false
	saved.fill()
	if r := saved.Rounds[0].Rejected; fmt.Sprint(r) != fmt.Sprint([]int64{open1.ID}) {
		t.Errorf("rejected %v, want %v", r, []int64{open1.ID})
	}
	if !saved.RoundRejected(open1.ID) || saved.Decided(saved.Person(open1.ID)) || !saved.Decided(saved.Person(byTim.ID)) {
		t.Error("whom the round rejected counts as Tim's own")
	}
	if tb, err := saved.TakeBackRound(5, t0.Add(time.Hour)); err != nil || tb != (TakenBack{Unrejected: 1}) || saved.Person(open1.ID).Rejected() {
		t.Errorf("take back: %+v, %v", tb, err)
	}
}

// A round that rejected nobody, kept by a build that knows it, never
// claims whom Tim rejects himself later, and a round rebuilt from its
// lines never claims whom another round rejected. Rebuilt once.
func TestARoundClaimsOnlyWhomItRejected(t *testing.T) {
	d := roundData(t)
	s := d.Searches[0]
	add := func(handle string) *Person {
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/" + handle, Name: "Probe " + handle, City: "Köln"}, s, 0, t0)
		return p
	}
	first, later := add("erste"), add("spaeter")
	if _, err := d.ApplyRound(fmt.Sprintf("Speaker Trail round 5\nreject: %d", first.ID), t0); err != nil {
		t.Fatal(err)
	}
	// Round 6 names the same person and one Tim had not decided on, and
	// rejects nobody new: the first is round 5's already.
	if _, err := d.ApplyRound(fmt.Sprintf("Speaker Trail round 6\nreject: %d", first.ID), t0); err != nil {
		t.Fatal(err)
	}
	if len(d.Rounds[1].Rejected) != 0 {
		t.Fatalf("round 6 rejected %v", d.Rounds[1].Rejected)
	}
	// Later Tim rejects someone himself, whom round 6 named too.
	d.Rounds[1].Text += fmt.Sprintf(" %d", later.ID)
	later.LinkedIn.Review = "rejected"
	d.fill()
	if len(d.Rounds[1].Rejected) != 0 || d.RoundRejected(later.ID) || !d.Decided(later) {
		t.Errorf("a round that rejected nobody claimed %v", d.Rounds[1].Rejected)
	}
	// A build without the field drops both rounds' lists: each gets back
	// only whom it rejected, the first once.
	d.Rounds[0].Rejected, d.Rounds[0].Recorded = nil, false
	d.Rounds[1].Rejected, d.Rounds[1].Recorded = nil, false
	later.LinkedIn.Review = "confirmed"
	d.fill()
	if fmt.Sprint(d.Rounds[0].Rejected) != fmt.Sprint([]int64{first.ID}) || len(d.Rounds[1].Rejected) != 0 || len(d.rebuilt) != 1 {
		t.Errorf("rebuilt %v and %v, said %v", d.Rounds[0].Rejected, d.Rounds[1].Rejected, d.rebuilt)
	}
	later.LinkedIn.Review = "rejected"
	d.fill()
	if len(d.Rounds[1].Rejected) != 0 {
		t.Errorf("rebuilt twice: %v", d.Rounds[1].Rejected)
	}
}
