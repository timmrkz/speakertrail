package store

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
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
		{"long line", "Speaker Trail round 1\nadd search: " + strings.Repeat("a", 130) + " Köln", "line 2: a line has at most"},
		{"too many", "Speaker Trail round 1\n" + strings.Repeat("pause: Gründer\n", 41), "at most 40 lines"},
		{"too long", "Speaker Trail round 1\n" + strings.Repeat("x", 4001), "at most 4000 characters"},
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
