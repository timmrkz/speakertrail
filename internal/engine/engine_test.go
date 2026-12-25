package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/timmrkz/speakertrail/internal/linkedin"
	"github.com/timmrkz/speakertrail/internal/rubric"
	"github.com/timmrkz/speakertrail/internal/search"
	"github.com/timmrkz/speakertrail/internal/store"
)

var t0 = time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)

// finder answers every query with the same invented profiles, or holds
// each call until released when hold is set.
type finder struct {
	mu       sync.Mutex
	queries  []string
	profiles []search.Profile
	err      error
	hold     chan struct{}
	started  chan string
	// read are the profiles Profile reads, by link. A link not in it
	// is not in the index.
	read  map[string]search.Profile
	links []string
	// readHold, when set, holds Profile in place of hold, so a read and a
	// search can be let go one apart from the other.
	readHold chan struct{}
	// byName are the profiles ProfileByName finds, by link, and named the
	// links it was asked for.
	byName map[string]search.Profile
	named  []string
}

func (f *finder) ProfileByName(ctx context.Context, link string) (search.Profile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.named = append(f.named, link)
	if prof, ok := f.byName[link]; ok {
		return prof, nil
	}
	return search.Profile{}, search.ErrNotIndexed
}

func (f *finder) Profile(ctx context.Context, link string) (search.Profile, error) {
	f.mu.Lock()
	f.links = append(f.links, link)
	prof, ok := f.read[link]
	f.mu.Unlock()
	if f.started != nil {
		f.started <- link
	}
	hold := f.hold
	if f.readHold != nil {
		hold = f.readHold
	}
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return search.Profile{}, ctx.Err()
		}
	}
	if !ok {
		return search.Profile{}, fmt.Errorf("%w at %s", search.ErrNotIndexed, link)
	}
	return prof, f.err
}

func (f *finder) People(ctx context.Context, query string, results int) ([]search.Profile, error) {
	f.mu.Lock()
	f.queries = append(f.queries, query)
	f.mu.Unlock()
	if f.started != nil {
		f.started <- query
	}
	if f.hold != nil {
		select {
		case <-f.hold:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.profiles, f.err
}

// heard is a log that hands a test every message the engine writes, so
// the test goes on the moment a step is said, after what it saved.
type heard chan string

func (h heard) Enabled(context.Context, slog.Level) bool { return true }
func (h heard) Handle(_ context.Context, r slog.Record) error {
	h <- r.Message
	return nil
}
func (h heard) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h heard) WithGroup(string) slog.Handler      { return h }

func steps(title, org string, from int, school string, schoolFrom int) []search.Step {
	return []search.Step{{Title: title, Org: org, From: from}, {Education: true, Title: "Bachelor", Org: school, From: schoolFrom, To: schoolFrom + 3}}
}

// Invented people. One runs her own studio in Köln, one is a consultant,
// one lives in Hamburg, one was last active two years ago.
var invented = []search.Profile{
	{URL: "https://de.linkedin.com/in/lea-beispiel/", Name: "Lea Beispiel", Headline: "Gründerin, Studio Beispiel", Location: "Köln, Nordrhein-Westfalen, Deutschland",
		Career: steps("Gründerin", "Studio Beispiel", 2023, "Universität zu Köln", 2019), LastActive: t0.AddDate(0, -1, 0)},
	{URL: "https://www.linkedin.com/in/udo-berater", Name: "Udo Berater", Headline: "Unternehmensberater", Location: "Düsseldorf, Germany",
		Career: steps("Unternehmensberater", "Beratung GmbH", 2010, "RWTH Aachen", 2000), LastActive: t0.AddDate(0, -1, 0)},
	{URL: "https://www.linkedin.com/in/hanna-nord", Name: "Hanna Nord", Headline: "Inhaberin, Yoga Nord", Location: "Hamburg, Germany",
		Career: steps("Inhaberin", "Yoga Nord", 2021, "Universität Hamburg", 2015), LastActive: t0.AddDate(0, -1, 0)},
	{URL: "https://www.linkedin.com/in/stille-sam", Name: "Sam Stille", Headline: "Gründer, Stille GmbH", Location: "Bonn, Germany",
		Career: steps("Gründer", "Stille GmbH", 2020, "Universität Bonn", 2014), LastActive: t0.AddDate(-2, 0, 0)},
}

func newEngine(t *testing.T, f *finder) (*Engine, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir(), func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(d *store.Data) error {
		_, err := d.AddSearch("Gründerin Köln", 0, t0)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{Store: st, Finder: func() (Finder, error) {
		if f == nil {
			return nil, ErrNoKey
		}
		return f, nil
	}}
	return e, st
}

// The end of a run is told once it is saved, with whom it found in the
// file, so the language model can judge them.
func TestARunTellsItsEnd(t *testing.T) {
	e, st := newEngine(t, &finder{profiles: invented})
	var ended []int64
	found := 0
	e.Ended = func(id int64) {
		ended = append(ended, id)
		st.Read(func(d *store.Data) {
			for _, p := range d.People {
				if p.FirstRunID == id {
					found++
				}
			}
		})
	}
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if len(ended) != 1 || ended[0] != id || found != 1 {
		t.Errorf("told %v of run %d, with %d found", ended, id, found)
	}
}

func TestARunKeepsOnlyGuests(t *testing.T) {
	e, st := newEngine(t, &finder{profiles: invented})
	id, started, err := e.Start("manual", 0)
	if err != nil || !started {
		t.Fatalf("start: %v %v", started, err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		if len(d.People) != 1 || d.People[0].Name != "Lea Beispiel" {
			t.Fatalf("kept %+v, want only Lea", d.People)
		}
		p := d.People[0]
		if p.City != "Köln" || p.LinkedIn.URL != "https://www.linkedin.com/in/lea-beispiel" || p.LinkedIn.Roles != "Gründerin, Studio Beispiel" {
			t.Errorf("person = %+v", p)
		}
		if p.LinkedIn.BornAbout == 0 || p.Score <= 0 || len(p.Signals) == 0 {
			t.Errorf("not scored: born %d, score %d, signals %v", p.LinkedIn.BornAbout, p.Score, p.Signals)
		}
		r := d.Run(id)
		if r.FinishedAt.IsZero() || r.Ended != "" || len(r.Checks) != 1 || r.Checks[0].PeopleNew != 1 {
			t.Errorf("run = %+v", r)
		}
		s := d.Searches[0]
		if s.Status != "active" || s.Runs != 1 {
			t.Errorf("search = %+v", s)
		}
		if d.Used(Provider, t0) != 1 {
			t.Errorf("used %d Exa calls, want 1", d.Used(Provider, t0))
		}
	})
	// The search ran, so the next run has nothing due.
	if _, _, err := e.Start("manual", 0); !errors.Is(err, ErrNothing) {
		t.Errorf("second start: %v, want ErrNothing", err)
	}
}

func TestAFailedSearchIsDueAgain(t *testing.T) {
	e, st := newEngine(t, &finder{err: errors.New("exa answered 500")})
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		if c := d.Run(id).Checks; len(c) != 1 || c[0].Error == "" {
			t.Errorf("checks = %+v", c)
		}
		if len(d.Due(t0, 10)) != 1 {
			t.Error("a search that failed is not due again")
		}
	})
}

func TestNoRunWithoutAKey(t *testing.T) {
	e, _ := newEngine(t, nil)
	if _, _, err := e.Start("manual", 0); !errors.Is(err, ErrNoKey) {
		t.Errorf("err = %v, want ErrNoKey", err)
	}
}

// A key that could not be read stops the run with why, not as a missing
// key, and the next start asks for it again.
func TestARunWhoseKeyCouldNotBeReadSaysWhyAndStartsNextTime(t *testing.T) {
	e, st := newEngine(t, &finder{profiles: invented})
	unread := errors.New("the Exa key's file could not be read. Save the key again in Settings")
	var asked atomic.Int32
	found := e.Finder
	e.Finder = func() (Finder, error) {
		if asked.Add(1) == 1 {
			return nil, unread
		}
		return found()
	}
	if _, _, err := e.Start("manual", 0); !errors.Is(err, ErrUnread) || !errors.Is(err, unread) || err.Error() != unread.Error() {
		t.Fatalf("err = %v, want it unread, as ErrUnread", err)
	}
	id, started, err := e.Start("manual", 0)
	if err != nil || !started {
		t.Fatalf("the second start: %v, %v", started, err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		if r := d.Run(id); r == nil || r.FinishedAt.IsZero() || len(r.Checks) != 1 || r.Checks[0].Error != "" {
			t.Errorf("run %+v", r)
		}
	})
}

func TestNoRunWithoutBudget(t *testing.T) {
	e, st := newEngine(t, &finder{})
	_ = st.Update(func(d *store.Data) error { return d.SetSetting("exa_monthly_searches", []byte("0"), t0) })
	if _, _, err := e.Start("manual", 0); !errors.Is(err, ErrNoBudget) {
		t.Errorf("err = %v, want ErrNoBudget", err)
	}
}

func TestStopEndsTheRunAndLeavesTheRestDue(t *testing.T) {
	f := &finder{hold: make(chan struct{}), started: make(chan string, 16)}
	e, st := newEngine(t, f)
	_ = st.Update(func(d *store.Data) error {
		for _, q := range []string{"Yogalehrerin Bonn", "Personal Trainer Essen", "Coach Münster", "Tattoo Studio Dortmund", "Bäckerei Aachen"} {
			if _, err := d.AddSearch(q, 0, t0); err != nil {
				return err
			}
		}
		return nil
	})
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	for range SideBySide {
		<-f.started
	}
	if going, now := e.Going(); going != id || len(now) != SideBySide {
		t.Errorf("going %d with %d searches, want %d with %d", going, len(now), id, SideBySide)
	}
	if !e.Stop(id) {
		t.Fatal("Stop found no run")
	}
	if going, _ := e.Going(); going != 0 {
		t.Error("a run still goes after Stop")
	}
	st.Read(func(d *store.Data) {
		r := d.Run(id)
		if r.Ended != "stopped" || r.FinishedAt.IsZero() {
			t.Errorf("run = %+v", r)
		}
		if len(d.Due(t0, 10)) != 6 {
			t.Errorf("%d searches due after Stop, want all 6", len(d.Due(t0, 10)))
		}
	})
}

// The window starts, watches and stops runs from several goroutines.
func TestStartStopAndGoingFromSeveralGoroutines(t *testing.T) {
	f := &finder{profiles: invented}
	e, st := newEngine(t, f)
	_ = st.Update(func(d *store.Data) error {
		for _, q := range []string{"Yogalehrerin Bonn", "Personal Trainer Essen", "Coach Münster"} {
			if _, err := d.AddSearch(q, 0, t0); err != nil {
				return err
			}
		}
		return nil
	})
	var wg sync.WaitGroup
	ids := make(chan int64, 32)
	for range 8 {
		wg.Go(func() {
			for range 4 {
				id, _, err := e.Start("manual", 0)
				if err == nil {
					ids <- id
				}
				going, _ := e.Going()
				e.Stop(going)
			}
		})
	}
	wg.Wait()
	e.Wait()
	close(ids)
	st.Read(func(d *store.Data) {
		for id := range ids {
			if r := d.Run(id); r == nil || r.FinishedAt.IsZero() {
				t.Errorf("run %d did not end: %+v", id, r)
			}
		}
	})
}

func TestRecoverEndsRunsTheAppClosedUnder(t *testing.T) {
	e, st := newEngine(t, &finder{})
	_ = st.Update(func(d *store.Data) error {
		d.Runs = append(d.Runs, &store.Run{ID: d.NewID(), Kind: "manual", StartedAt: t0,
			Checks: []store.Check{{At: t0.Add(time.Minute)}}})
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		r := d.Runs[0]
		if r.Ended != "interrupted" || !r.FinishedAt.Equal(t0.Add(time.Minute)) {
			t.Errorf("run = %+v", r)
		}
	})
}

// A change to the rubric reaches the people found before it when the app
// starts, not only once a search finds them again.
func TestRecoverScoresAgain(t *testing.T) {
	e, st := newEngine(t, &finder{})
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Gründer Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-kowal", Name: "Mara Kowal",
			Headline: "Founder of Probe AI", Roles: "Founder, Probe AI · Projektmanagerin, Muster Versicherung AG"}, s, 0, t0)
		p.Signals, p.Score, p.Rubric = []store.Signal{{Key: "owner_operator", For: true}}, 1, rubric.Version-1
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		p := d.People[0]
		var keys []string
		for _, s := range p.Signals {
			keys = append(keys, s.Key)
		}
		if p.Rubric != rubric.Version || !slices.Contains(keys, "employed") {
			t.Errorf("rubric %d, signals %v", p.Rubric, keys)
		}
	})
}

// Builds before 25 December 2026 cleaned only the profile text, and not
// of an address with an umlaut, so what they saved loses its email
// addresses and phone numbers when the app opens, and is scored again,
// since the rubric leaves out a line with a contact in it (#260). Nobody
// else changes, or the language model would judge them again.
func TestRecoverTakesOutSavedContacts(t *testing.T) {
	type saved struct{ name, headline, roles, age, text string }
	read := t0.AddDate(0, 0, -9)
	for _, tc := range []struct {
		what         string
		handle       string
		before, want saved
	}{
		{"a contact in every line", "lea-probe",
			saved{"Lea Probe | 0171 2345678", "Gründerin | lea@studio-probe.example | 0171 2345678", "Inhaberin, Studio Probe 0221 1234567 · Dozentin, Beispielschule", "Lehre, lea@studio-probe.example from 2015", "# Lea Probe\n\nSchreib an lea@töpferei-probe.example"},
			saved{"Lea Probe", "Gründerin", "Inhaberin, Studio Probe · Dozentin, Beispielschule", "Lehre, from 2015", "# Lea Probe\n\nSchreib an"}},
		{"none", "ida-beispiel",
			saved{"Ida Beispiel", "Inhaberin @ Studio Beispiel |", "Inhaberin, Studio Beispiel", "Lehre from 2015", "# Ida Beispiel\n\nInhaberin @ Studio"},
			saved{"Ida Beispiel", "Inhaberin @ Studio Beispiel |", "Inhaberin, Studio Beispiel", "Lehre from 2015", "# Ida Beispiel\n\nInhaberin @ Studio"}},
		{"named by the handle in the link", "mara-012345678",
			saved{"mara-012345678", "", "", "Lehre from 2015", ""}, saved{"mara-012345678", "", "", "Lehre from 2015", ""}},
	} {
		t.Run(tc.what, func(t *testing.T) {
			e, st := newEngine(t, &finder{})
			_ = st.Update(func(d *store.Data) error {
				s, _ := d.AddSearch("Keramikerin Köln", 0, t0)
				b := tc.before
				p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/" + tc.handle, Handle: tc.handle, Name: b.name, Headline: b.headline, Roles: b.roles, AgeReason: b.age, BornAbout: 1999, Text: b.text}, s, 0, read)
				p.Rubric = rubric.Version
				return nil
			})
			if err := e.Recover(); err != nil {
				t.Fatal(err)
			}
			st.Read(func(d *store.Data) {
				p := d.People[0]
				l := p.LinkedIn
				if got := (saved{p.Name, p.Headline, l.Roles, l.AgeReason, l.Text}); got != tc.want || l.Headline != tc.want.headline {
					t.Errorf("saved as %+v, headline %q, want %+v", got, l.Headline, tc.want)
				}
				if l.Text != "" && !l.TextAt.Equal(read) {
					t.Errorf("the text was read at %v, want %v", l.TextAt, read)
				}
				if scored := len(p.Signals) > 0; scored != (tc.before != tc.want) {
					t.Errorf("scored again is %v, signals %+v", scored, p.Signals)
				}
			})
		})
	}
}

// A profile Tim rejected keeps what the rubric reads of it, since he
// rejects people who are not a fit too, and a round learns from them
// (Tim, 29 November 2026). It lost its signals until then.
func TestARejectedProfileKeepsItsSignals(t *testing.T) {
	e, st := newEngine(t, &finder{})
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Gründer Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/jona-probe", Name: "Jona Probe",
			Headline: "Founder of Probe AI", Roles: "Founder, Probe AI · Projektmanager, Muster Versicherung AG"}, s, 0, t0)
		p.LinkedIn.Review = "rejected"
		p.Signals, p.Score, p.Rubric = []store.Signal{}, 0, rubric.Version-1
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		p := d.People[0]
		if !slices.ContainsFunc(p.Signals, func(s store.Signal) bool { return s.Key == "employed" }) || p.Rubric != rubric.Version {
			t.Errorf("a rejected profile has signals %v", p.Signals)
		}
	})
}

// Everyone found before reads their age again from the years of work in
// their profile text, unless their headline states it.
func TestRecoverReadsTheAgeAgain(t *testing.T) {
	e, st := newEngine(t, &finder{})
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Life Coach Düsseldorf", 0, t0)
		for i, headline := range []string{"Lifecoach", "29 Jahre alt, Lifecoach"} {
			p, _ := d.AddFound(store.Found{URL: fmt.Sprintf("https://www.linkedin.com/in/rike-probe-%d", i), Name: "Rike Probe", Headline: headline,
				BornAbout: 2001, AgeReason: "First job from 2023", Text: "# Rike Probe\n\n## About\n\n23 Jahre war ich bei Muster Möbel.\n\n## Experience"}, s, 0, t0)
			if i == 1 {
				p.LinkedIn.BornAbout, p.LinkedIn.AgeReason = 1997, "Headline says 29 in 2026"
			}
			p.Rubric = rubric.Version - 1
		}
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		if l := d.People[0].LinkedIn; l.BornAbout != t0.Year()-23-rubric.WorkStart || l.AgeReason != "About says 23 years of work" {
			t.Errorf("born %d, %q", l.BornAbout, l.AgeReason)
		}
		if l := d.People[1].LinkedIn; l.BornAbout != 1997 {
			t.Errorf("the headline's age became %d, %q", l.BornAbout, l.AgeReason)
		}
	})
}

// Everyone found before reads their age again from the jobs and the
// education in their profile text too, so a degree the search's answer
// lacked, or a better reading of one, makes them older. Tim's report of 5
// December 2026 had people guessed in their thirties whom he found too
// old.
func TestRecoverReadsTheAgeFromTheSteps(t *testing.T) {
	e, st := newEngine(t, &finder{})
	text := "# Rike Probe\n\n## About\n\nTänzerin.\n\n## Experience\n\n### Inhaberin - Probe Tanzstudio (Current)\n\nJan 2015 - Present\n\n### Tänzerin - Muster Theater\n\nMar 2010 - Dec 2014\n\n## Education\n\n### Diplom Tanz at Muster Hochschule\n\n2003 - 2008 (5 years)"
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Tanzschule Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/rike-probe", Name: "Rike Probe", Headline: "Inhaberin Tanzstudio",
			BornAbout: 1988, AgeReason: "First job from 2010", Text: text}, s, 0, t0)
		p.Rubric = rubric.Version - 1
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		if l := d.People[0].LinkedIn; l.BornAbout != 1983 || l.AgeReason != "Diplom from 2003" {
			t.Errorf("born %d, %q", l.BornAbout, l.AgeReason)
		}
	})
}

// A first job an older rubric kept, which the text does not show, may not
// be their first, so it says only how old they are at least (#208).
func TestAFirstJobOfAnOlderRubricIsOnlyTheFirstShown(t *testing.T) {
	e, st := newEngine(t, &finder{})
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Tanzschule Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/rike-probe", Name: "Rike Probe", Headline: "Inhaberin Tanzschule",
			BornAbout: 1995, AgeReason: "First job from 2017", Text: "# Rike Probe\n\nTanz."}, s, 0, t0)
		p.Rubric = 10
		// One of a later rubric, as after going back to an older build,
		// says what it means.
		p, _ = d.AddFound(store.Found{URL: "https://www.linkedin.com/in/ida-probe", Name: "Ida Probe", Headline: "Inhaberin Tanzschule",
			BornAbout: 1995, AgeReason: "First job from 2017", Text: "# Ida Probe\n\nTanz."}, s, 0, t0)
		p.Rubric = rubric.Version + 1
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		for i, want := range []string{"First job shown from 2017", "First job from 2017"} {
			if l := d.People[i].LinkedIn; l.BornAbout != 1995 || l.AgeReason != want {
				t.Errorf("born %d, %q, want %q", l.BornAbout, l.AgeReason, want)
			}
		}
	})
}

// An age the years of work gave is read again by a newer rubric, so one
// a rubric read wrongly, from a team's years, becomes not known again
// rather than stay as old as it was (the review of 29 November 2026).
func TestAnAgeFromYearsOfWorkCanGetYounger(t *testing.T) {
	e, st := newEngine(t, &finder{})
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Tanzschule Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/rike-probe", Name: "Rike Probe", Headline: "Inhaberin Tanzschule",
			BornAbout: 1966, AgeReason: "About says 40 years of work", Text: "# Rike Probe\n\n## About\n\nGemeinsam bringen wir über 40 Jahre Erfahrung mit.\n\n## Experience"}, s, 0, t0)
		p.Rubric = rubric.Version - 1
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		if l := d.People[0].LinkedIn; l.BornAbout != 0 || l.AgeReason != "" {
			t.Errorf("born %d, %q", l.BornAbout, l.AgeReason)
		}
	})
}

// A page Tim pasted gives an age from the years of work it states, as a
// profile from Exa does.
func TestAPastedPageGivesAnAgeFromYearsOfWork(t *testing.T) {
	e, st := newEngine(t, &finder{})
	out, err := e.Add("https://www.linkedin.com/in/ida-probe")
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()
	page := "Ida Probe\n· 1st\nGründerin | Probe Werkstatt\nAbout\n23 Jahre war ich bei Muster Möbel, jetzt drechsle ich.\nActivity\nIda Probe\n1w •\nIch drechsle."
	if _, err := e.Paste(out.New[0], page, nil, false); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		if l := d.Person(out.New[0]).LinkedIn; l.BornAbout != t0.Year()-23-rubric.WorkStart || l.AgeReason != "About says 23 years of work" {
			t.Errorf("born %d, %q", l.BornAbout, l.AgeReason)
		}
	})
}

// A page Tim pasted gives an age from its headline, its jobs and its
// education, and keeps it when a search finds the person again with
// Exa's older copy, as it keeps its text (#232).
func TestAPastedPageGivesAnAgeFromItsSteps(t *testing.T) {
	const link = "https://www.linkedin.com/in/ida-probe"
	for _, c := range []struct {
		headline, reason string
		born             int
	}{
		{"Gründerin | Probe Werkstatt", "Bachelor from 2010", 1991},
		{"33 Jahre alt, Gründerin", "Headline says 33 in 2026", 1993},
	} {
		e, st := newEngine(t, &finder{})
		out, err := e.Add(link)
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		page := "Ida Probe\n· 1st\n" + c.headline + "\nExperience\nGründerin\nProbe Werkstatt · Self-employed\nJan 2021 - Present · 5 yrs 11 mos\nEducation\nHochschule Beispiel\nBachelor of Arts, Design\n2010 – 2014\nActivity\nIda Probe\n1w •\nIch drechsle."
		if _, err := e.Paste(out.New[0], page, nil, false); err != nil {
			t.Fatal(err)
		}
		check := func(when string) {
			t.Helper()
			st.Read(func(d *store.Data) {
				if l := d.Person(out.New[0]).LinkedIn; l.BornAbout != c.born || l.AgeReason != c.reason {
					t.Errorf("%s: born %d, %q, want %d, %q", when, l.BornAbout, l.AgeReason, c.born, c.reason)
				}
			})
		}
		check("pasted")
		_ = st.Update(func(d *store.Data) error {
			s, _ := d.AddSearch("Drechslerin Köln", 0, t0)
			d.AddFound(store.Found{URL: link, Name: "Ida Probe", Headline: "Gründerin", BornAbout: 1999, AgeReason: "First job shown from 2021", Text: "# Ida Probe\n\nGründerin"}, s, 0, t0)
			return nil
		})
		check("found again")
	}
}

// What a profile says of an age counts from the year it was read in, so
// a newer rubric that reads it years later does not make them younger.
func TestAnAgeCountsFromTheYearItWasRead(t *testing.T) {
	e, st := newEngine(t, &finder{})
	then := t0.AddDate(-2, 0, 0)
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Tanzschule Köln", 0, then)
		for i, headline := range []string{"Gründerin (23)", "Inhaberin Tanzschule"} {
			p, _ := d.AddFound(store.Found{URL: fmt.Sprintf("https://www.linkedin.com/in/rike-probe-%d", i), Name: fmt.Sprintf("Rike Probe%d", i), Headline: headline,
				Text: fmt.Sprintf("# Rike Probe%d\n\n## About\n\nSeit 15 Jahren selbstständig.\n\n## Experience", i)}, s, 0, then)
			p.Rubric = rubric.Version - 1
		}
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	// Found again two years on, a headline that still says 23 is as old
	// as it was.
	_ = st.Update(func(d *store.Data) error {
		d.AddFound(store.Found{URL: "https://www.linkedin.com/in/rike-probe-0", Name: "Rike Probe0", Headline: "Gründerin (23)", BornAbout: 2003, AgeReason: "Headline says 23 in 2026"}, d.Searches[0], 0, t0)
		return nil
	})
	st.Read(func(d *store.Data) {
		if l := d.People[0].LinkedIn; l.BornAbout != 2001 || l.AgeReason != "Headline says 23 in 2024" {
			t.Errorf("by the headline: born %d, %q", l.BornAbout, l.AgeReason)
		}
		if l := d.People[1].LinkedIn; l.BornAbout != 1989 || l.AgeReason != "About says 15 years of work" {
			t.Errorf("by the About: born %d, %q", l.BornAbout, l.AgeReason)
		}
	})
}

// Relaunch asks whether a run goes, and from then on no run starts until
// it gives up, so the quit into a new build never stops one half way.
func TestNoRunStartsWhileTheAppRelaunches(t *testing.T) {
	f := &finder{hold: make(chan struct{}), started: make(chan string, 16)}
	e, st := newEngine(t, f)
	_ = st.Update(func(d *store.Data) error {
		_, err := d.AddSearch("Yogalehrerin Bonn", 0, t0)
		return err
	})
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	<-f.started
	if _, ok := e.CloseIfIdle(); ok {
		t.Fatal("CloseIfIdle said idle while a run goes")
	}
	e.Stop(id)
	reopen, ok := e.CloseIfIdle()
	if !ok {
		t.Fatal("CloseIfIdle said busy after the run stopped")
	}
	if _, _, err := e.Start("manual", 0); !errors.Is(err, ErrClosed) {
		t.Errorf("a start while closed said %v, want ErrClosed", err)
	}
	reopen()
	if _, started, err := e.Start("manual", 0); err != nil || !started {
		t.Errorf("a start after reopen: %v %v", started, err)
	}
	close(f.hold)
	e.Wait()
}

// Close, as the app closes, stops the run that goes, returns once it
// ended, and no run starts after it, whether by Run or by links. A
// request already on its way when the app closed could start one, which
// wrote the app's file after the bridge removed its folder (#169). The
// app closes from several goroutines at once when Cmd+Q and the shutdown
// hook meet.
func TestCloseStopsRunsForGood(t *testing.T) {
	f := &finder{hold: make(chan struct{}), started: make(chan string, 16)}
	e, st := newEngine(t, f)
	_ = st.Update(func(d *store.Data) error {
		_, err := d.AddSearch("Yogalehrerin Bonn", 0, t0)
		return err
	})
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	<-f.started
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(e.Close)
	}
	wg.Wait()
	if going, _ := e.Going(); going != 0 {
		t.Errorf("run %d goes after Close", going)
	}
	if _, _, err := e.Start("manual", 0); !errors.Is(err, ErrClosed) {
		t.Errorf("a start after Close said %v, want ErrClosed", err)
	}
	if _, err := e.Add("https://www.linkedin.com/in/ida-probe"); !errors.Is(err, ErrClosed) {
		t.Errorf("links after Close said %v, want ErrClosed", err)
	}
	// A look Relaunch made and gave up does not open it again.
	reopen, _ := e.CloseIfIdle()
	reopen()
	if _, _, err := e.Start("manual", 0); !errors.Is(err, ErrClosed) {
		t.Errorf("a start after Close and a reopen said %v, want ErrClosed", err)
	}
	close(f.hold)
	e.Wait()
}

// Starts and the look Relaunch makes come from several goroutines at once.
// Whenever CloseIfIdle says idle, no run goes until reopen.
func TestCloseIfIdleAndStartFromSeveralGoroutines(t *testing.T) {
	e, st := newEngine(t, &finder{profiles: invented})
	_ = st.Update(func(d *store.Data) error {
		for _, q := range []string{"Yogalehrerin Bonn", "Personal Trainer Essen", "Coach Münster"} {
			if _, err := d.AddSearch(q, 0, t0); err != nil {
				return err
			}
		}
		return nil
	})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 8 {
				id, _, _ := e.Start("manual", 0)
				e.Stop(id)
			}
		})
		wg.Go(func() {
			for range 8 {
				reopen, ok := e.CloseIfIdle()
				if ok {
					if going, _ := e.Going(); going != 0 {
						t.Errorf("run %d goes while closed", going)
					}
				}
				reopen()
			}
		})
	}
	wg.Wait()
	e.Wait()
}

// Whose activity is only likes and comments is no guest: Tim connected
// with 9 of 98 such people he decided on, report of 6 December 2026.
// Activity whose kind the text does not show keeps them, as before.
func TestARunLeavesOutWhoNeverPosted(t *testing.T) {
	ben := search.Profile{URL: "https://www.linkedin.com/in/ben-probe", Name: "Ben Probe", Headline: "Gründer, Probe Manufaktur",
		Location: "Köln, Germany", Career: steps("Gründer", "Probe Manufaktur", 2023, "Universität zu Köln", 2019), LastActive: t0.AddDate(0, 0, -5)}
	since := t0.AddDate(0, -6, 0)
	cases := []struct {
		name, text string
		guest      bool
	}{
		{"no activity listed", "# Ben Probe\n\nGründer", true},
		{"only likes and comments", "## Social\n\n- [2026-11-05 · Ben Probe liked this](x)\n- [2026-10-02 · Ben Probe commented on a post](x)", false},
		{"a post of their own", "## Social\n\n- [2026-11-05 · Ben Probe liked this](x)\n- [2026-08-02 · Ben Probe posted this](x)", true},
		{"an old post of their own", "## Social\n\n- [2026-11-05 · Ben Probe liked this](x)\n- [2025-03-02 · Ben Probe posted this](x)", true},
	}
	for _, c := range cases {
		ben.Text = c.text
		if got := Guest(ben, t0, since, nil); got != c.guest {
			t.Errorf("%s: guest %v, want %v", c.name, got, c.guest)
		}
	}
}

// An exclusion leaves out a person who would otherwise be a guest, in
// whatever way the phrase is written.
func TestARunLeavesOutExclusions(t *testing.T) {
	mia := search.Profile{URL: "https://www.linkedin.com/in/mia-muster", Name: "Mia Muster", Headline: "Inhaberin, Studio Muster · #personalbranding",
		Location: "Köln, Germany", Career: steps("Inhaberin", "Studio Muster", 2022, "Universität zu Köln", 2018), LastActive: t0.AddDate(0, -1, 0)}
	if !Guest(mia, t0, t0.AddDate(0, -6, 0), nil) {
		t.Fatal("Mia should be a guest without exclusions")
	}
	if Guest(mia, t0, t0.AddDate(0, -6, 0), []string{"Personal Branding"}) {
		t.Fatal("Mia should be left out by Personal Branding")
	}
	e, st := newEngine(t, &finder{profiles: append([]search.Profile{mia}, invented...)})
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		if len(d.People) != 1 || d.People[0].Name != "Lea Beispiel" {
			t.Errorf("kept %d people, want only Lea", len(d.People))
		}
	})
}

// An age the headline gives beats the guess from the years on the
// profile.
func TestTheAgeTheHeadlineGivesWins(t *testing.T) {
	nora := search.Profile{Headline: "19 year old founder", Career: steps("Founder", "Jung Studio", 2025, "Universität Bonn", 2010)}
	born, reason, _ := careerOf(nora, t0)
	if born != 2007 || reason != "Headline says 19 in 2026" {
		t.Errorf("born %d, %q", born, reason)
	}
	born, _, _ = careerOf(invented[0], t0)
	if born == 0 || born == 2007 {
		t.Errorf("without an age in the headline, born %d", born)
	}
}

// The steps a search answers count beside those of the text, which often
// lacks them, and one both show counts once. 103 of the 293 people in
// Tim's report of 9 December 2026 whose age rests on a school or a degree
// have a text without it (the review of #233).
func TestTheStepsASearchAnswersCountBesideTheText(t *testing.T) {
	text := "# Rike Probe\n\n## Experience\n\n### Inhaberin - Probe Studio (Current)\n\n2018 - Present\n"
	own := search.Step{Title: "Inhaberin", Org: "Probe Studio", From: 2018}
	for _, c := range []struct {
		career []search.Step
		born   int
		reason string
	}{
		{[]search.Step{own, {Education: true, Title: "Anglistik", Org: "Universität Beispiel", From: 1997, To: 2003}}, 1978, "Studies from 1997"},
		{[]search.Step{own, {Education: true, Title: "Mittlere Reife", To: 2004}}, 1988, "School until 2004"},
		{[]search.Step{own, {Title: "Verkäuferin", From: 2007, To: 2010}, {Education: true, Title: "Bachelor of Arts", From: 2010, To: 2013}}, 1990, "Job before studying from 2007"},
		{[]search.Step{own}, 0, ""},
	} {
		born, reason, roles := careerOf(search.Profile{Career: c.career, Text: text}, t0)
		if born != c.born || reason != c.reason || roles != "Inhaberin, Probe Studio" {
			t.Errorf("born %d, %q, %q, want %d, %q", born, reason, roles, c.born, c.reason)
		}
	}
}

// Two that close the engine each reopen only their own close: a run
// waits until both have reopened. The test above failed in CI on 13
// November 2026 when one reopen lifted the other's close.
func TestOneReopenNeverLiftsAnothersClose(t *testing.T) {
	e, _ := newEngine(t, &finder{profiles: invented})
	first, ok1 := e.CloseIfIdle()
	second, ok2 := e.CloseIfIdle()
	if !ok1 || !ok2 {
		t.Fatal("an idle engine should close")
	}
	first()
	first()
	if _, _, err := e.Start("manual", 0); !errors.Is(err, ErrClosed) {
		t.Fatalf("start with one close left: %v, want ErrClosed", err)
	}
	second()
	if _, started, err := e.Start("manual", 0); err != nil || !started {
		t.Fatalf("start once both reopened: %v %v", started, err)
	}
	e.Wait()
}

// lines is a log written as JSON, read back a line each, safe to write
// from the run's goroutines while a test reads it after.
type lines struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lines) all(t *testing.T) []map[string]any {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for _, b := range bytes.Split(bytes.TrimSpace(l.buf.Bytes()), []byte("\n")) {
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("a line is not whole JSON: %v\n%s", err, b)
		}
		out = append(out, m)
	}
	return out
}

// Every check of a run is a line of the log with the run, the search,
// how long it took and what it found, and a failed one with its error
// too, while several are asked side by side. Each keeps the act that
// started the run, though the person goes on to others. The lines name
// nobody: no name, headline or profile link of a person found.
func TestEveryCheckIsALineOfTheLog(t *testing.T) {
	e, st := newEngine(t, &finder{profiles: invented})
	if err := st.Update(func(d *store.Data) error {
		for _, q := range []string{"Yogalehrerin Bonn", "Gründer Essen", "Trainerin Münster", "Coach Aachen", "Fotografin Bielefeld"} {
			if _, err := d.AddSearch(q, 0, t0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var out lines
	e.Log = slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	var acting atomic.Value
	acting.Store("a5")
	e.Act = func() string { return acting.Load().(string) }
	id, _, err := e.Start("manual", 0)
	acting.Store("a6")
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()

	asked := 0
	for _, l := range out.all(t) {
		if l["msg"] != "a search was asked" {
			continue
		}
		asked++
		if l["run"] != float64(id) || l["act"] != "a5" || l["search"] == nil || l["ms"] == nil || l["found"] != float64(1) || l["new"] == nil || l["profiles"] != float64(len(invented)) {
			t.Errorf("a check's line is %v", l)
		}
	}
	if asked != 6 {
		t.Errorf("%d checks were logged, want 6", asked)
	}
	text := out.buf.String()
	for _, p := range invented {
		if strings.Contains(text, p.Name) || strings.Contains(text, p.Headline) || strings.Contains(text, "linkedin.com") {
			t.Fatalf("the log names a person: %s", text)
		}
	}

	f, _ := newEngine(t, &finder{err: errors.New("exa answered 500")})
	var failed lines
	f.Log = slog.New(slog.NewJSONHandler(&failed, &slog.HandlerOptions{Level: slog.LevelDebug}))
	fid, _, err := f.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	f.Wait()
	found := false
	for _, l := range failed.all(t) {
		if l["msg"] == "a search failed" {
			found = true
			if l["run"] != float64(fid) || l["ms"] == nil || l["error"] != "exa answered 500" {
				t.Errorf("a failed check's line is %v", l)
			}
		}
	}
	if !found {
		t.Error("a failed check wrote no line")
	}
}

// A profile the invented index holds, of someone Tim connected with.
var ida = search.Profile{
	URL: "https://www.linkedin.com/in/ida-probe-7f", Name: "Ida Probe", Headline: "Inhaberin, Probe Studio",
	Location: "Essen, Nordrhein-Westfalen, Deutschland", LastActive: t0.AddDate(0, -1, 0),
	Career: steps("Inhaberin", "Probe Studio", 2022, "Universität Duisburg-Essen", 2018), Text: "Ida Probe\nInhaberin, Probe Studio",
}

func TestLinks(t *testing.T) {
	text := `Leute vom Gründerfrühstück:
https://www.linkedin.com/in/ida-probe-7f/
https://de.linkedin.com/in/ole-muster?utm_source=share, (linkedin.com/in/ida-probe-7f)
www.linkedin.com/in/pia-beispiel https://www.linkedin.com/company/probe-gmbh/ linkedin.com/in/ https://example.org`
	profiles, other := Links(text)
	want := []string{"https://www.linkedin.com/in/ida-probe-7f", "https://www.linkedin.com/in/ole-muster", "https://www.linkedin.com/in/pia-beispiel"}
	if strings.Join(profiles, " ") != strings.Join(want, " ") || other != 3 {
		t.Errorf("Links = %q and %d others, want %q and 3", profiles, other, want)
	}
	if profiles, other := Links("Yogalehrerin Köln"); len(profiles) != 0 || other != 0 {
		t.Errorf("words alone gave %q and %d", profiles, other)
	}
}

// Links Tim adds are people at once, connected and named by their handle,
// and a run of their own reads their profiles and asks no search. A
// profile Exa's index does not hold keeps the handle and says why.
func TestAddReadsTheProfilesOfTheLinks(t *testing.T) {
	f := &finder{read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	out, err := e.Add(ida.URL + "/ linkedin.com/in/neu-hier-3 https://www.linkedin.com/company/probe-gmbh")
	if err != nil || out.Run == 0 || len(out.New) != 2 || len(out.Here) != 0 || out.Other != 1 {
		t.Fatalf("Add = %+v, %v", out, err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		p := d.PersonByProfile(ida.URL)
		if p == nil || p.Name != "Ida Probe" || !p.Connected || p.ToRead || p.City != "Essen" || p.LinkedIn.Text == "" || p.LinkedIn.BornAbout == 0 || p.Evidence != store.AddedByHand {
			t.Errorf("read %+v", p)
		}
		q := d.PersonByProfile("https://www.linkedin.com/in/neu-hier-3")
		if q == nil || q.Name != "neu-hier-3" || !q.Connected || q.ToRead || q.ReadError != NotIndexed {
			t.Errorf("not in the index %+v", q)
		}
		r := d.Run(out.Run)
		if r == nil || r.Kind != "add" || r.FinishedAt.IsZero() || len(r.Links) != 2 || len(r.Reads) != 2 || len(r.Searches) != 0 {
			t.Errorf("run %+v", r)
		}
		for _, read := range r.Reads {
			if strings.Contains(read.Error, "linkedin") {
				t.Errorf("a read's error names the link: %q", read.Error)
			}
		}
		// One for each link, and one more asking for the one not in the
		// index by name.
		if d.Used(Provider, t0) != 3 {
			t.Errorf("used %d Exa calls, want 3", d.Used(Provider, t0))
		}
	})
	if len(f.queries) != 0 || fmt.Sprint(f.named) != "[https://www.linkedin.com/in/neu-hier-3]" {
		t.Errorf("adding links asked the searches %q, by name %q", f.queries, f.named)
	}
	// The same link again only marks them connected, nobody is added.
	_ = st.Update(func(d *store.Data) error { d.PersonByProfile(ida.URL).Connect(false, t0); return nil })
	again, err := e.Add("https://www.linkedin.com/in/ida-probe-7f")
	if err != nil || len(again.New) != 0 || len(again.Here) != 1 || again.Run != 0 {
		t.Errorf("again %+v, %v", again, err)
	}
	st.Read(func(d *store.Data) {
		if len(d.People) != 2 || !d.PersonByProfile(ida.URL).Connected {
			t.Errorf("people after adding the same link: %d", len(d.People))
		}
	})
	if _, err := e.Add("Yogalehrerin Köln"); !errors.Is(err, ErrNoLinks) {
		t.Errorf("words alone: %v, want ErrNoLinks", err)
	}
}

// A profile Exa holds under another link than Tim's is found by the name
// in the link, and read as if under his. Without a search left for that
// this month, the person waits for the next run.
func TestAProfileNotUnderItsLinkIsAskedForByName(t *testing.T) {
	link := "https://www.linkedin.com/in/jule-probe-75"
	jule := search.Profile{URL: "https://de.linkedin.com/in/jule-probe-75", Name: "Jule Probe", Headline: "Inhaberin, Probe Atelier", Location: "Münster, Germany", Text: "# Jule Probe\n\nInhaberin, Probe Atelier"}
	f := &finder{byName: map[string]search.Profile{link: jule}}
	e, st := newEngine(t, f)
	if _, err := e.Add(link); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		p := d.PersonByProfile(link)
		if p == nil || p.Name != "Jule Probe" || p.ToRead || p.ReadError != "" || p.City != "Münster" || p.LinkedIn.URL != link || p.LinkedIn.Text == "" {
			t.Errorf("read %+v", p)
		}
	})
	// The month has one search left, enough for the link but not the name.
	_ = st.Update(func(d *store.Data) error {
		return d.SetSetting(Provider+"_monthly_searches", json.RawMessage(strconv.Itoa(d.Used(Provider, t0)+1)), t0)
	})
	other := "https://www.linkedin.com/in/olaf-probe-78"
	if _, err := e.Add(other); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		p := d.PersonByProfile(other)
		if p == nil || !p.ToRead || p.ReadError != "" {
			t.Errorf("without a search left %+v", p)
		}
	})
	if len(f.named) != 1 {
		t.Errorf("asked by name for %q", f.named)
	}
}

// Without a key the people are added all the same, and the next run
// reads them.
func TestAddWithoutAKeyLeavesTheProfilesForTheNextRun(t *testing.T) {
	e, st := newEngine(t, nil)
	out, err := e.Add(ida.URL)
	if !errors.Is(err, ErrNoKey) || len(out.New) != 1 || out.Run != 0 {
		t.Fatalf("Add = %+v, %v", out, err)
	}
	st.Read(func(d *store.Data) {
		if p := d.PersonByProfile(ida.URL); p == nil || !p.ToRead || !p.Connected {
			t.Errorf("added %+v", p)
		}
	})
}

// Links added while a run goes join it, read before the searches it has
// left. Stopped, the profiles not read wait for the next run, which reads
// them.
func TestLinksJoinTheRunGoingAndStopLeavesThemForTheNext(t *testing.T) {
	f := &finder{hold: make(chan struct{}), started: make(chan string, 64), read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	_ = st.Update(func(d *store.Data) error {
		for _, q := range []string{"Yogalehrerin Bonn", "Personal Trainer Essen", "Coach Münster", "Tattoo Studio Dortmund", "Bäckerei Aachen"} {
			if _, err := d.AddSearch(q, 0, t0); err != nil {
				return err
			}
		}
		return nil
	})
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	for range SideBySide {
		<-f.started
	}
	out, err := e.Add(ida.URL + " linkedin.com/in/neu-hier-3")
	if err != nil || out.Run != id || len(out.New) != 2 {
		t.Fatalf("Add = %+v, %v, want it to join run %d", out, err, id)
	}
	if reading, waiting := e.Reading(); len(reading) != 0 || len(waiting) != 2 {
		t.Errorf("reading %v, waiting %v, want both waiting", reading, waiting)
	}
	if !e.Stop(id) {
		t.Fatal("Stop found no run")
	}
	st.Read(func(d *store.Data) {
		r := d.Run(id)
		if len(r.Links) != 2 || len(r.Reads) != 0 {
			t.Errorf("stopped run %+v", r)
		}
		for _, p := range d.People {
			if !p.ToRead {
				t.Errorf("%s was not left for the next run", p.Name)
			}
		}
	})
	close(f.hold)
	next, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		if r := d.Run(next); len(r.Links) != 2 || len(r.Reads) != 2 {
			t.Errorf("the next run %+v", r)
		}
		if p := d.PersonByProfile(ida.URL); p.ToRead || p.Name != "Ida Probe" {
			t.Errorf("after the next run %+v", p)
		}
	})
}

// The window adds links, starts, stops and watches runs from several
// goroutines at once.
func TestAddStartStopAndReadingFromSeveralGoroutines(t *testing.T) {
	f := &finder{profiles: invented, read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			link := fmt.Sprintf("https://www.linkedin.com/in/probe-%d", i%4)
			if _, err := e.Add(link + " " + ida.URL); err != nil {
				t.Errorf("Add: %v", err)
			}
		})
		// Links added, and Undo and Redo in the Edit menu, meanwhile,
		// which take out and put back whom adding or a run brought in.
		wg.Go(func() {
			if _, err := e.Add(fmt.Sprintf("https://www.linkedin.com/in/undone-%d", i)); err != nil {
				t.Errorf("Add: %v", err)
			}
			if _, err := st.Undo(); err != nil && !errors.Is(err, store.ErrChangedSince) {
				t.Errorf("Undo: %v", err)
			}
			if _, err := st.Redo(); err != nil && !errors.Is(err, store.ErrChangedSince) {
				t.Errorf("Redo: %v", err)
			}
		})
		wg.Go(func() {
			if id, _, err := e.Start("manual", 0); err == nil && i%3 == 0 {
				e.Stop(id)
			}
		})
		wg.Go(func() { e.Reading() })
		wg.Go(func() { e.Going() })
	}
	wg.Wait()
	e.Wait()
	st.Read(func(d *store.Data) {
		seen := map[string]bool{}
		for _, p := range d.People {
			if p.Evidence != store.AddedByHand {
				continue
			}
			if seen[p.LinkedIn.URL] {
				t.Errorf("%s was added twice", p.LinkedIn.URL)
			}
			seen[p.LinkedIn.URL] = true
		}
		// Undo may have taken out any of them, but Redo never put
		// anyone back twice.
		for _, p := range d.People {
			if d.Person(p.ID) != p {
				t.Errorf("person %d is in the file twice", p.ID)
			}
		}
	})
}

// The same link dropped again and again while its profile is taken up
// is read once: each read is a search of the month's budget.
func TestALinkAddedFromSeveralGoroutinesIsReadOnce(t *testing.T) {
	for range 20 {
		f := &finder{read: map[string]search.Profile{ida.URL: ida}}
		e, st := newEngine(t, f)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				for range 10 {
					if _, err := e.Add(ida.URL); err != nil {
						t.Error(err)
					}
				}
			})
		}
		wg.Wait()
		e.Wait()
		f.mu.Lock()
		reads := len(f.links)
		f.mu.Unlock()
		if reads != 1 {
			t.Fatalf("the profile was read %d times", reads)
		}
		st.Read(func(d *store.Data) {
			if n := d.Used(Provider, t0); n != 1 {
				t.Errorf("%d searches of the budget used, want 1", n)
			}
		})
	}
}

// A profile whose read failed in a run is read again by the next run,
// not by the same one when its link is added again, so the run never
// counts more profiles done than it has.
func TestALinkAddedAgainAfterAFailedReadWaitsForTheNextRun(t *testing.T) {
	f := &finder{hold: make(chan struct{}), readHold: make(chan struct{}), started: make(chan string, 64), read: map[string]search.Profile{ida.URL: ida}, err: errors.New("Exa answered 503")}
	e, st := newEngine(t, f)
	said := make(heard, 64)
	e.Log = slog.New(said)
	_ = st.Update(func(d *store.Data) error {
		_, err := d.AddSearch("Yogalehrerin Bonn", 0, t0)
		return err
	})
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	<-f.started
	if _, err := e.Add(ida.URL); err != nil {
		t.Fatal(err)
	}
	// One search lets go of its worker, which takes the profile next.
	f.hold <- struct{}{}
	for got := <-f.started; got != ida.URL; got = <-f.started {
	}
	// The read fails while the search still runs. The engine says so once
	// the failure is saved.
	f.readHold <- struct{}{}
	for msg := <-said; msg != "a profile could not be read"; msg = <-said {
	}
	st.Read(func(d *store.Data) {
		if n := len(d.Run(id).Reads); n != 1 {
			t.Fatalf("the failed read was said before it was saved, %d reads", n)
		}
	})
	// Added again, nobody is read by this run, so no run reads for it.
	out, err := e.Add(ida.URL)
	if err != nil || out.Run != 0 || len(out.Here) != 1 {
		t.Fatalf("Add again = %+v, %v", out, err)
	}
	close(f.readHold)
	close(f.hold)
	e.Wait()
	st.Read(func(d *store.Data) {
		r := d.Run(id)
		if len(r.Reads) != 1 || len(r.Links) != 1 {
			t.Errorf("the run read %d profiles of %d", len(r.Reads), len(r.Links))
		}
		if p := d.People[len(d.People)-1]; !p.ToRead {
			t.Errorf("%s is not left for the next run", p.Name)
		}
	})
}

// Undo of adding links takes whom they brought in out of the going run,
// and out of its count, so a read of them under way keeps nothing.
func TestUndoOfAddingTakesWhomItAddedOutOfTheRun(t *testing.T) {
	f := &finder{hold: make(chan struct{}), started: make(chan string, 64), read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	<-f.started
	out, err := e.Add(ida.URL + " linkedin.com/in/neu-hier-3")
	if err != nil || len(out.New) != 2 {
		t.Fatalf("Add = %+v, %v", out, err)
	}
	u, err := st.Undo()
	if err != nil || !u.Done || u.Said != "Took out 2 people you added" || !slices.Equal(u.Gone, out.New) {
		t.Fatalf("undo = %+v, %v", u, err)
	}
	close(f.hold)
	e.Wait()
	st.Read(func(d *store.Data) {
		if r := d.Run(id); len(r.Links) != 0 || len(r.Reads) != 0 {
			t.Errorf("the run had %d links and %d reads", len(r.Links), len(r.Reads))
		}
		for _, p := range out.New {
			if d.Person(p) != nil {
				t.Errorf("person %d taken out is still there", p)
			}
		}
	})
}

// Links added while a run goes, undone and done again, are read once, and
// the run's count of reads holds, since Undo and Redo keep its queue in
// step.
func TestUndoAndRedoOfAddingWhileARunGoesReadsOnce(t *testing.T) {
	f := &finder{hold: make(chan struct{}), started: make(chan string, 64), readHold: make(chan struct{}), read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	<-f.started
	if _, err := e.Add(ida.URL); err != nil {
		t.Fatal(err)
	}
	if u, err := e.Undo(); err != nil || len(u.Gone) != 1 {
		t.Fatalf("undo = %+v, %v", u, err)
	}
	if u, err := e.Redo(); err != nil || !u.Done {
		t.Fatalf("redo = %+v, %v", u, err)
	}
	close(f.readHold)
	close(f.hold)
	e.Wait()
	f.mu.Lock()
	links := slices.Clone(f.links)
	f.mu.Unlock()
	if len(links) != 1 {
		t.Errorf("Exa read %v, want Ida once", links)
	}
	st.Read(func(d *store.Data) {
		if r := d.Run(id); len(r.Links) != 1 || len(r.Reads) != 1 {
			t.Errorf("the run had %d links and %d reads", len(r.Links), len(r.Reads))
		}
	})
}

// A read job a worker took while Undo had taken the person out is gone,
// so the Redo that puts them back queues their read again, and the run
// reads them before it ends.
func TestRedoQueuesTheReadAgain(t *testing.T) {
	f := &finder{hold: make(chan struct{}), started: make(chan string, 64), read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	// Five searches: four take every worker, the fifth waits behind the read.
	_ = st.Update(func(d *store.Data) error {
		for _, q := range []string{"Gründerin Bonn", "Gründerin Essen", "Gründerin Dortmund", "Gründerin Münster"} {
			if _, err := d.AddSearch(q, 0, t0); err != nil {
				return err
			}
		}
		return nil
	})
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	for range SideBySide {
		<-f.started
	}
	if _, err := e.Add(ida.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Undo(); err != nil {
		t.Fatal(err)
	}
	// One worker lets go of its search, and takes whatever is queued next,
	// up to the fifth search.
	f.hold <- struct{}{}
	for got := <-f.started; got == ida.URL; got = <-f.started {
	}
	if _, err := e.Redo(); err != nil {
		t.Fatal(err)
	}
	close(f.hold)
	e.Wait()
	st.Read(func(d *store.Data) {
		if r := d.Run(id); len(r.Links) != 1 || len(r.Reads) != 1 {
			t.Errorf("the run had %d links and %d reads", len(r.Links), len(r.Reads))
		}
	})
}

// Someone here already whose read failed is asked for again when their
// link is added again. Once the run read them, Undo of adding them still
// opens them again, and their profile stays.
func TestUndoOfAddingSomeoneReadSince(t *testing.T) {
	f := &finder{read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	var who int64
	_ = st.Update(func(d *store.Data) error {
		p, _, _ := d.AddLink(ida.URL, "ida-probe", 0, t0)
		p.Connect(false, t0)
		p.ToRead, p.ReadError = false, NotIndexed
		who = p.ID
		return nil
	})
	if _, err := e.Add(ida.URL); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	u, err := e.Undo()
	if err != nil || !u.Done {
		t.Fatalf("undo = %+v, %v", u, err)
	}
	st.Read(func(d *store.Data) {
		p := d.Person(who)
		if p.Connected || p.Name != ida.Name || p.ToRead {
			t.Errorf("after the undo connected %v, named %q, to read %v", p.Connected, p.Name, p.ToRead)
		}
	})
}

// A run is one step when it ends: Undo takes out whom it found, and Redo
// puts them back as they were.
func TestUndoOfARunTakesOutWhomItFound(t *testing.T) {
	e, st := newEngine(t, &finder{profiles: invented})
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	var lea store.Person
	st.Read(func(d *store.Data) { lea = *d.People[0] })
	u, err := st.Undo()
	if err != nil || !u.Done || u.Said != "Took out 1 person the run found" || u.Shows.Kind != "people" {
		t.Fatalf("undo = %+v, %v", u, err)
	}
	st.Read(func(d *store.Data) {
		if len(d.People) != 0 {
			t.Errorf("%d people after the undo, want none", len(d.People))
		}
	})
	u, err = st.Redo()
	if err != nil || !u.Done || u.Said != "Put back 1 person the run found" {
		t.Fatalf("redo = %+v, %v", u, err)
	}
	st.Read(func(d *store.Data) {
		if p := d.Person(lea.ID); p == nil || !reflect.DeepEqual(*p, lea) {
			t.Errorf("after the redo %+v, want %+v", p, lea)
		}
	})
}

// Someone a run found whom Tim marked connected while it went stays when
// the run is undone, and the undo says so.
func TestUndoOfARunKeepsWhomTimChangedMeanwhile(t *testing.T) {
	f := &finder{profiles: invented, readHold: make(chan struct{}), read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	said := make(heard, 64)
	e.Log = slog.New(said)
	// Someone whose profile the run reads, so it goes on after the search.
	_ = st.Update(func(d *store.Data) error {
		d.AddLink(ida.URL, "ida-probe", 0, t0)
		return nil
	})
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	for msg := <-said; msg != "a search was asked"; msg = <-said {
	}
	var lea int64
	st.Read(func(d *store.Data) { lea = d.PersonByProfile("https://www.linkedin.com/in/lea-beispiel").ID })
	if err := st.Edit(func(d *store.Data) error {
		d.Person(lea).Connect(true, t0)
		return nil
	}, store.PersonThing(lea)); err != nil {
		t.Fatal(err)
	}
	close(f.readHold)
	e.Wait()
	u, err := st.Undo()
	if err != nil || !u.Done || u.Said != "1 person the run found stays, since you changed them" || len(u.Gone) != 0 {
		t.Fatalf("undo = %+v, %v", u, err)
	}
	st.Read(func(d *store.Data) {
		if p := d.Person(lea); p == nil || !p.Connected {
			t.Errorf("Lea after the undo: %+v", p)
		}
	})
	// The next undo is the connect.
	if u, err := st.Undo(); err != nil || u.Shows == nil || *u.Shows != store.PersonThing(lea) {
		t.Fatalf("second undo = %+v, %v", u, err)
	}
}

// A profile Tim pastes while Exa is still asked for it wins over what Exa
// answers, and pasting from several goroutines while the run reads and
// is asked how far it is leaves one profile and no read of it.
func TestAPasteWhileExaReadsWins(t *testing.T) {
	f := &finder{readHold: make(chan struct{}), started: make(chan string, 64), read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	out, err := e.Add(ida.URL + " linkedin.com/in/neu-hier-3")
	if err != nil {
		t.Fatal(err)
	}
	<-f.started
	<-f.started
	page := "Ida Probe\nGründerin | Probe Werkstatt\nInfo\nIch drechsle."
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := e.Paste(out.New[0], page, nil, false); err != nil {
				t.Error(err)
			}
			e.Reading()
		})
	}
	wg.Wait()
	close(f.readHold)
	e.Wait()
	st.Read(func(d *store.Data) {
		p := d.Person(out.New[0])
		if p.Headline != "Gründerin | Probe Werkstatt" || p.ToRead || p.ReadError != "" || !strings.Contains(p.LinkedIn.Text, "drechsle") {
			t.Errorf("after the paste %+v", p)
		}
		r := d.Run(out.Run)
		if len(r.Links) != 1 || len(r.Reads) != 1 {
			t.Errorf("the run counts %d links and %d reads, want the one not pasted", len(r.Links), len(r.Reads))
		}
	})
}

// A pasted page says when they were last active and whether they wrote,
// read from the ages of its Activity, counted back from the paste, so it
// scores like a profile from Exa (#118).
func TestAPastedPageSaysWhenTheyWereActive(t *testing.T) {
	e, st := newEngine(t, &finder{})
	out, err := e.Add("https://www.linkedin.com/in/ida-probe")
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()
	page := "Ida Probe\n· 1st\nGründerin | Probe Werkstatt\nActivity\nIda Probe likes this\nOtto Muster\n2d •\nEin Beitrag.\nIda Probe\n1w •\nIch drechsle."
	if _, err := e.Paste(out.New[0], page, nil, false); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		l := d.Person(out.New[0]).LinkedIn
		if !l.LastActive.Equal(t0.AddDate(0, 0, -2)) || !l.Wrote || !l.LastWrote.Equal(time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("last active %v, wrote %v on %v", l.LastActive, l.Wrote, l.LastWrote)
		}
		if len(l.Posts) != 1 || !l.Posts[0].Equal(l.LastWrote) {
			t.Errorf("posts %v", l.Posts)
		}
		_, parts := rubric.Fit(rubric.FitPerson{LastActive: l.LastActive, LastWrote: l.LastWrote, Wrote: l.Wrote, Posts: l.Posts, ActiveSince: l.ActiveSince, ActiveUntil: l.ActiveUntil, Now: t0})
		for _, part := range parts {
			// The page shows only the last week, a post in it is regular.
			if part.Key == "active" && (part.Points <= 0 || part.Why != "Posts regularly as far as the profile shows, last on 3 November 2026, commented or reacted since") {
				t.Errorf("active lately: %+v", part)
			}
		}
	})
}

// A link with no name in it is not asked for by name, so it takes no
// second search from the budget, and with the last search it is told
// apart as not in the index, not left for next month.
func TestALinkWithNoNameTakesOneSearch(t *testing.T) {
	f := &finder{}
	e, st := newEngine(t, f)
	_ = st.Update(func(d *store.Data) error {
		return d.SetSetting(Provider+"_monthly_searches", json.RawMessage("1"), t0)
	})
	link := "https://www.linkedin.com/in/ACoAAB12345"
	if _, err := e.Add(link); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		if p := d.PersonByProfile(link); p == nil || p.ToRead || p.ReadError != NotIndexed || d.Used(Provider, t0) != 1 {
			t.Errorf("read %+v, %d searches", p, d.Used(Provider, t0))
		}
	})
	if len(f.named) != 0 {
		t.Errorf("asked by name for %q", f.named)
	}
}

// A page pasted anywhere finds whose it is: by the link it holds most
// often, by a link it holds less often whose name it shows, by its name,
// or as the open person's. Asked from several goroutines while pages
// are pasted, it answers the same (Tim, 24 November 2026, #89).
func TestWhoseIsAPastedPage(t *testing.T) {
	e, st := newEngine(t, &finder{})
	add := func(link, name string) int64 {
		var id int64
		_ = st.Update(func(d *store.Data) error {
			s, _ := d.AddSearch("Keramik "+name, 0, t0)
			p, _ := d.AddFound(store.Found{URL: link, Name: name}, s, 1, t0)
			id = p.ID
			return nil
		})
		return id
	}
	mara := add("https://www.linkedin.com/in/mara-s-beispiel", "Mara Beispiel")
	otto := add("https://www.linkedin.com/in/otto-muster-5b", "Otto Muster")
	jonas := add("https://www.linkedin.com/in/ACoAAB12345", "Jonas Probe")
	lena1 := add("https://www.linkedin.com/in/lena-probe", "Lena Probe")
	lena2 := add("https://www.linkedin.com/in/lena-probe-2", "Lena Probe")

	page := func(name string) string {
		return "Home\nMy Network\n\n" + name + "\n· 1st\n\nGründerin\n\nAbout\nIch töpfere."
	}
	// Mara's page, with her links and Otto under People also viewed.
	maraLinks := []string{
		"https://www.linkedin.com/in/mara-s-beispiel/overlay/contact-info/", "/in/mara-s-beispiel/recent-activity/all/",
		"https://de.linkedin.com/in/mara-s-beispiel/details/experience/", "https://www.linkedin.com/in/otto-muster-5b/",
		"https://www.linkedin.com/in/tom-beobachter/", "https://example.com/in/mara-s-beispiel",
	}
	for _, c := range []struct {
		what  string
		text  string
		links []string
		open  int64
		want  int64
		err   error
	}{
		{"her links", page("Mara Beispiel"), maraLinks, 0, mara, nil},
		{"her links, Otto open", page("Mara Beispiel"), maraLinks, otto, mara, nil},
		{"Otto shown on another's page", page("Ida Neu"), []string{"/in/ida-neu/", "/in/ida-neu/details/", "/in/otto-muster-5b/"}, 0, 0, ErrNobodyPasted},
		{"Otto's link once, and his name", page("Otto Muster"), []string{"/in/otto-muster-5b/", "/in/tom-beobachter/", "/in/tom-beobachter/x"}, 0, otto, nil},
		{"text alone, by name", page("Mara Beispiel"), nil, 0, mara, nil},
		{"a link with no name in it, by name", page("Jonas Probe"), nil, 0, jonas, nil},
		{"two of that name", page("Lena Probe"), nil, 0, 0, ErrManyPasted},
		{"two of that name, one open", page("Lena Probe"), nil, lena2, lena2, nil},
		{"two of that name, her link", page("Lena Probe"), []string{"/in/lena-probe/", "/in/lena-probe/overlay/"}, 0, lena1, nil},
		{"nobody's name, someone open", page("Ida Neu"), nil, otto, otto, nil},
		{"nobody's name", page("Ida Neu"), nil, 0, 0, ErrNobodyPasted},
		{"nothing", " \n ", nil, mara, 0, ErrNothingPasted},
	} {
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				got, err := e.Whose(c.text, c.links, c.open)
				if got != c.want || !errors.Is(err, c.err) {
					t.Errorf("%s: %d, %v, want %d, %v", c.what, got, err, c.want, c.err)
				}
				// Her own page again, so the names the cases ask by stay.
				if got == mara {
					if _, err := e.Paste(got, c.text, nil, false); err != nil {
						t.Error(err)
					}
				}
			})
		}
		wg.Wait()
	}
}

// A page of someone nobody here has adds them: under the link in its
// HTML, connected when it says "· 1st", or, pasted as text alone, under
// the link Exa gives for the name and headline on it, one search from
// the budget. A namesake under another name in the link, or nobody,
// leaves the link missing, and says so. Pasted from several goroutines
// at once, the page adds one person (Tim, 25 November 2026, #89).
func TestAPageAddsSomeoneNew(t *testing.T) {
	f := &finder{profiles: []search.Profile{
		{URL: "https://www.linkedin.com/in/ida-neumann-7", Name: "Ida Neumann", Headline: "Coach"},
		{URL: "https://de.linkedin.com/in/eva-neu-3b/", Name: "Eva Neu", Headline: "Gründerin | Neu Keramik"},
	}}
	e, st := newEngine(t, f)
	page := "Home\n\nEva Neu\n· 1st\n\nGründerin | Neu Keramik\nDortmund, North Rhine-Westphalia, Germany\nAbout\nIch töpfere."
	links := []string{"/in/tim-beobachter/", "https://www.linkedin.com/in/Eva-Neu-3b/overlay/contact-info/", "/in/eva-neu-3b/recent-activity/all/"}

	ids := make(chan int64, 4)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := e.Whose(page, links, 0); !errors.Is(err, ErrNobodyPasted) && err != nil {
				t.Error(err)
			}
			id, _, err := e.AddPage(context.Background(), page, links)
			if err != nil {
				t.Error(err)
			}
			ids <- id
		})
	}
	wg.Wait()
	close(ids)
	var first int64
	for id := range ids {
		if first == 0 {
			first = id
		} else if id != first {
			t.Errorf("one page added %d and %d", first, id)
		}
	}
	st.Read(func(d *store.Data) {
		p := d.Person(first)
		if p == nil || p.Name != "Eva Neu" || p.LinkedIn.URL != "https://www.linkedin.com/in/Eva-Neu-3b" || !p.Connected || p.Evidence != store.AddedByHand || len(d.People) != 1 {
			t.Fatalf("added %+v of %d", p, len(d.People))
		}
		if d.Used(Provider, t0) != 0 {
			t.Errorf("a page with its link asked Exa %d times", d.Used(Provider, t0))
		}
	})
	// The page again, now with nobody open, is hers.
	if id, err := e.Whose(page, links, 0); id != first || err != nil {
		t.Errorf("her page again: %d %v", id, err)
	}
	// Adding her was one step, which Undo takes back.
	if u, err := st.Undo(); err != nil || !slices.Equal(u.Gone, []int64{first}) {
		t.Fatalf("undo = %+v, %v", u, err)
	}

	// As text alone, Exa gives the link, and someone not connected stays so.
	second := strings.Replace(page, "· 1st", "· 2nd", 1)
	id, isNew, err := e.AddPage(context.Background(), second, nil)
	if err != nil || !isNew {
		t.Fatalf("text alone: %d %v %v", id, isNew, err)
	}
	st.Read(func(d *store.Data) {
		p := d.Person(id)
		if p.LinkedIn.URL != "https://www.linkedin.com/in/eva-neu-3b" || p.Connected || d.Used(Provider, t0) != 1 {
			t.Errorf("by Exa %+v, %d searches", p.LinkedIn, d.Used(Provider, t0))
		}
	})
	if q := f.queries[len(f.queries)-1]; q != "Eva Neu Gründerin | Neu Keramik" {
		t.Errorf("Exa was asked %q", q)
	}
	// A namesake's link never counts, and the link stays missing.
	if _, _, err := e.AddPage(context.Background(), strings.Replace(page, "Eva Neu", "Ida Neu", 1), nil); !errors.Is(err, ErrNoPageLink) {
		t.Errorf("a namesake: %v", err)
	}
	// Without the Exa key it is missing too.
	off, _ := newEngine(t, nil)
	if _, _, err := off.AddPage(context.Background(), page, nil); !errors.Is(err, ErrNoPageLink) {
		t.Errorf("without a key: %v", err)
	}
	if _, _, err := e.AddPage(context.Background(), "Ich töpfere.\nIn Dortmund.", nil); !errors.Is(err, ErrNoPageName) {
		t.Errorf("no name: %v", err)
	}
	// A page with its own link that nobody here has is never the person
	// open, it is someone new.
	if _, err := e.Whose("Ida Neu\n· 2nd\nCoach", []string{"/in/ida-neu-9/", "/in/ida-neu-9/details/"}, id); !errors.Is(err, ErrNobodyPasted) {
		t.Errorf("someone new with someone open: %v", err)
	}
}

// A draft waits on the run that reads a profile rather than ask Exa for
// it again (#115). AwaitRead, from several goroutines at once, returns
// once the read is kept, at once for someone the run does not read, and
// early when its context ends.
func TestAwaitReadFromSeveralGoroutines(t *testing.T) {
	f := &finder{readHold: make(chan struct{}), started: make(chan string, 64), read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	out, err := e.Add(ida.URL + " linkedin.com/in/neu-hier-3")
	if err != nil || len(out.New) != 2 {
		t.Fatalf("Add = %+v, %v", out, err)
	}
	<-f.started
	<-f.started
	idaID, neuID := out.New[0], out.New[1]
	if waited, err := e.AwaitRead(context.Background(), 999); waited || err != nil {
		t.Errorf("nobody the run reads: %v, %v", waited, err)
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if waited, err := e.AwaitRead(ended, idaID); !waited || !errors.Is(err, context.Canceled) {
		t.Errorf("a context that ended: %v, %v", waited, err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := e.AwaitRead(context.Background(), idaID); err != nil {
				t.Error(err)
			}
			// Whether it waited or came after the read, the profile is
			// kept once it returns.
			st.Read(func(d *store.Data) {
				if d.Person(idaID).LinkedIn.Text == "" {
					t.Error("AwaitRead returned before the profile was kept")
				}
			})
			e.Reading()
		})
	}
	close(f.readHold)
	wg.Wait()
	e.Wait()
	st.Read(func(d *store.Data) {
		if p := d.Person(neuID); p.ReadError != NotIndexed {
			t.Errorf("the other read %+v", p)
		}
	})
}

// A draft waiting on a read is let go as soon as nothing is left to wait
// for: a paste kept the profile while Exa is still asked for it, or Undo
// took out someone the run had still to read (review of #121). The
// bubble says when every goroutine waits, so the test knows each waiter
// waits before it lets it go.
func TestAwaitReadEndsWithAPasteOrUndo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &finder{readHold: make(chan struct{}), started: make(chan string, 64), read: map[string]search.Profile{ida.URL: ida}}
		e, _ := newEngine(t, f)
		out, err := e.Add(ida.URL + " linkedin.com/in/neu-hier-3 linkedin.com/in/lea-probe-4 linkedin.com/in/mia-probe-5 linkedin.com/in/ole-probe-6")
		if err != nil || len(out.New) != 5 {
			t.Fatalf("Add = %+v, %v", out, err)
		}
		synctest.Wait()
		// Four are read side by side, and the fifth waits its turn.
		_, waiting := e.Reading()
		if len(waiting) != 1 || waiting[0] == out.New[0] {
			t.Fatalf("waiting %v", waiting)
		}
		read, queued := out.New[0], waiting[0]
		ended := map[int64]chan struct{}{}
		for _, id := range []int64{read, queued} {
			done := make(chan struct{})
			ended[id] = done
			go func() {
				defer close(done)
				if waited, err := e.AwaitRead(context.Background(), id); !waited || err != nil {
					t.Errorf("person %d: waited %v, %v", id, waited, err)
				}
			}()
		}
		synctest.Wait()
		over := func(id int64) bool {
			select {
			case <-ended[id]:
				return true
			default:
				return false
			}
		}
		if over(read) || over(queued) {
			t.Fatal("a waiter did not wait")
		}
		if _, err := e.Paste(read, "Ida Probe\nGründerin | Probe Werkstatt\nInfo\nIch drechsle.", nil, false); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if !over(read) || over(queued) {
			t.Errorf("after the paste: the one pasted let go %v, the other %v", over(read), over(queued))
		}
		// Undo takes back the paste, then the adding, which takes out
		// everyone it added.
		if _, err := e.Undo(); err != nil {
			t.Fatal(err)
		}
		if u, err := e.Undo(); err != nil || len(u.Gone) != len(out.New) {
			t.Fatalf("undo of adding = %+v, %v", u, err)
		}
		synctest.Wait()
		if !over(queued) {
			t.Error("Undo of someone queued did not let their waiter go")
		}
		close(f.readHold)
		e.Wait()
	})
}

// Someone whose text Exa cut before the activity is read again by the
// next run, and keeps the activity now. Someone Exa no longer holds
// keeps the text they have, with no line that Exa lacks them (Tim's
// report of 27 November 2026).
func TestATextCutBeforeTheActivityIsReadAgain(t *testing.T) {
	cut := "# Lea Beispiel\n\n## Experience\n\n" + strings.Repeat("### Gründerin - Beispiel GmbH\n\nBeispiel GmbH is a company in Köln.\n\n", 120)
	lea, gone := invented[0], invented[1]
	full := lea
	full.LastActive = t0.AddDate(0, 0, -2)
	full.Text = "# Lea Beispiel\n\n## Experience\n\n### Gründerin\n\n## Social\n\n- [2026-11-08 · Lea Beispiel posted this] [Ein Beitrag](https://www.linkedin.com/posts/x)"
	f := &finder{read: map[string]search.Profile{linkedin.Link(lea.URL): full}}
	dir := t.TempDir()
	st, err := store.Open(dir, func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	if err := st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Gründerin Köln", 0, t0)
		for _, prof := range []search.Profile{lea, gone} {
			p, _ := d.AddFound(store.Found{URL: linkedin.Link(prof.URL), Name: prof.Name, Text: strings.ReplaceAll(cut, "Lea Beispiel", prof.Name)}, s, 1, t0)
			ids[prof.Name] = p.ID
		}
		// As a file from a build before.
		d.CutRead = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if st, err = store.Open(dir, func() time.Time { return t0 }); err != nil {
		t.Fatal(err)
	}
	e := &Engine{Store: st, Finder: func() (Finder, error) { return f, nil }}
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		p := d.Person(ids[lea.Name])
		if p.ToRead || p.ReadError != "" || !p.LinkedIn.LastActive.Equal(full.LastActive) || p.LinkedIn.Text != full.Text {
			t.Errorf("read again: to read %v, %q, last active %v", p.ToRead, p.ReadError, p.LinkedIn.LastActive)
		}
		q := d.Person(ids[gone.Name])
		if q.ToRead || q.ReadError != "" || !strings.HasPrefix(q.LinkedIn.Text, "# Udo Berater") {
			t.Errorf("not in the index now: to read %v, %q", q.ToRead, q.ReadError)
		}
	})
}

// Tim, 27 November 2026: Run said no search was due and searched nothing.
// Now a run with room makes new searches of a kind that led to a
// connection, in other cities, and asks them at once. Started from
// several goroutines at once, only one run starts and nothing is made
// twice.
func TestARunWithNothingDueMakesNewSearches(t *testing.T) {
	f := &finder{profiles: invented}
	e, st := newEngine(t, f)
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if err := st.Update(func(d *store.Data) error {
		d.People[0].Connect(true, t0)
		return d.SetSetting("profile_searches_per_run", json.RawMessage(`3`), t0)
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	ids := make(chan int64, 4)
	for range 4 {
		wg.Go(func() {
			id, _, err := e.Start("manual", 0)
			if err != nil {
				t.Error(err)
			}
			ids <- id
		})
	}
	wg.Wait()
	close(ids)
	var id int64
	for got := range ids {
		if id != 0 && got != id {
			t.Errorf("two runs started, %d and %d", id, got)
		}
		id = got
	}
	e.Wait()
	want := []string{"Gründerin Köln", "Gründerin Bonn", "Gründerin Düsseldorf", "Gründerin Essen"}
	f.mu.Lock()
	asked := slices.Clone(f.queries)
	f.mu.Unlock()
	slices.Sort(asked)
	sorted := slices.Sorted(slices.Values(want))
	if !slices.Equal(asked, sorted) {
		t.Errorf("Exa was asked %q, want %q", asked, sorted)
	}
	st.Read(func(d *store.Data) {
		if len(d.Searches) != 4 {
			t.Errorf("%d searches, want 4", len(d.Searches))
		}
		for _, s := range d.Searches[1:] {
			if s.From != "Gründerin Köln" || s.Runs != 1 {
				t.Errorf("%s: from %q, %d runs", s.Query, s.From, s.Runs)
			}
		}
		if r := d.Run(id); len(r.Searches) != 3 {
			t.Errorf("the run took %d searches, want 3", len(r.Searches))
		}
	})
}

// The long tail is cut when the app opens and when a run ends, so whom
// an age or a fit puts there leaves New without a press of Judge, see
// store.Data.CutLongTail.
func TestRecoverAndTheEndOfARunCutTheLongTail(t *testing.T) {
	older := func(st *store.Store, n int) {
		t.Helper()
		_ = st.Update(func(d *store.Data) error {
			s, _ := d.AddSearch(fmt.Sprintf("Tanzschule Köln %d", n), 0, t0)
			d.Searches[len(d.Searches)-1].Status = "paused"
			d.AddFound(store.Found{URL: fmt.Sprintf("https://www.linkedin.com/in/rike-probe-%d", n), Name: "Rike Probe",
				Headline: fmt.Sprintf("Inhaberin, Probe Tanzstudio %d", n), BornAbout: 1970, AgeReason: "Diplom from 1990"}, s, 0, t0)
			return nil
		})
	}
	cut := func(st *store.Store) string {
		var why string
		st.Read(func(d *store.Data) {
			for _, p := range d.People {
				if p.Name == "Rike Probe" {
					why = store.AutoRejectedBecause(p)
				}
			}
		})
		return why
	}
	e, st := newEngine(t, &finder{profiles: invented})
	older(st, 1)
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	if why := cut(st); why != "Likely 56, over 40" {
		t.Errorf("after opening: %q", why)
	}
	e, st = newEngine(t, &finder{profiles: invented})
	older(st, 2)
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if why := cut(st); why != "Likely 56, over 40" {
		t.Errorf("after a run: %q", why)
	}
}

// A run pauses the searches whose people Tim seldom connects with before
// it takes the due ones, so a weak search is not asked again, and the
// rest run in its place. Tim's report of 6 December 2026.
func TestARunLeavesWeakSearchesOut(t *testing.T) {
	e, st := newEngine(t, &finder{profiles: invented})
	var weak int64
	_ = st.Update(func(d *store.Data) error {
		good, _ := d.AddSearch("Manufaktur Gründerin Köln", 0, t0)
		bad, _ := d.AddSearch("Fitnessstudio Inhaber Köln", 0, t0)
		weak = bad.ID
		for i := range 24 {
			s := good
			if i >= 12 {
				s = bad
			}
			p, _ := d.AddFound(store.Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", i), Name: "Rike Probe"}, s, 0, t0)
			switch {
			case i < 6, i == 12:
				p.Connected = true
			default:
				p.LinkedIn.Review = "rejected"
			}
		}
		return nil
	})
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		s := d.Search(weak)
		if s.Status != "retired" || s.PausedWhy == "" || s.Runs != 0 {
			t.Errorf("the weak search: %s, %q, ran %d times", s.Status, s.PausedWhy, s.Runs)
		}
		for _, r := range d.Runs {
			for _, id := range r.Searches {
				if id == weak {
					t.Error("the run took the weak search")
				}
			}
		}
	})
}

// Each read a run ends is heard once it ended, with the profile kept,
// so a draft that lacked it hears it at once (#109). Reads run on
// several goroutines, so the hook is heard from several at once.
func TestOnReadHearsEachReadOnceItEnded(t *testing.T) {
	f := &finder{read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	var mu sync.Mutex
	heard := map[int64]bool{}
	e.OnRead(func(id int64) {
		var text string
		st.Read(func(d *store.Data) {
			if p := d.Person(id); p != nil {
				text = p.LinkedIn.Text
			}
		})
		mu.Lock()
		heard[id] = text != ""
		mu.Unlock()
	})
	out, err := e.Add(ida.URL + "/ linkedin.com/in/neu-hier-3")
	if err != nil || len(out.New) != 2 {
		t.Fatalf("Add = %+v, %v", out, err)
	}
	e.Wait()
	var idaID int64
	st.Read(func(d *store.Data) { idaID = d.PersonByProfile(ida.URL).ID })
	mu.Lock()
	defer mu.Unlock()
	if len(heard) != 2 || !heard[idaID] {
		t.Errorf("heard %v, want both, Ida with her profile kept", heard)
	}
}

// Each step of a run is told as it happens, with what it changed in
// place, so the window hears where the run stands without asking (#109):
// it starts, a search is asked and done, and it ends, the last word once
// its end is saved and no run goes. Start's word and the first worker's
// may come in either order, since both are told with nothing held, so
// what is held is what the window keeps: the newest word after each step.
func TestMovedTellsEveryStepOfARun(t *testing.T) {
	f := &finder{profiles: invented, hold: make(chan struct{}), started: make(chan string, 4)}
	e, st := newEngine(t, f)
	type seen struct {
		going   int64
		asking  int
		checks  int
		endSave bool
	}
	var mu sync.Mutex
	var heard []seen
	// What is heard is worked out and kept under one lock, so heard is in
	// the order the words were worked out, as seq orders them for the
	// window.
	e.Moved = func() {
		mu.Lock()
		defer mu.Unlock()
		going, now := e.Going()
		s := seen{going: going, asking: len(now)}
		st.Read(func(d *store.Data) {
			if len(d.Runs) > 0 {
				r := d.Runs[len(d.Runs)-1]
				s.checks, s.endSave = len(r.Checks), !r.FinishedAt.IsZero()
			}
		})
		heard = append(heard, s)
	}
	last := func() seen {
		mu.Lock()
		defer mu.Unlock()
		return heard[len(heard)-1]
	}
	id, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	// The search is being asked, and told before it was.
	<-f.started
	if got := last(); got != (seen{going: id, asking: 1}) {
		t.Errorf("while the search is asked the newest word is %+v", got)
	}
	close(f.hold)
	e.Wait()
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(heard, seen{going: id, checks: 1}) {
		t.Errorf("the search done was not told: %+v", heard)
	}
	if got := heard[len(heard)-1]; got != (seen{endSave: true, checks: 1}) {
		t.Errorf("the last word is %+v, want the end saved and no run going", got)
	}
}

// A profile being read, and its read ended, are told: the window shows
// the row being read, and then what the read found.
func TestMovedTellsAProfileReadAndItsEnd(t *testing.T) {
	f := &finder{readHold: make(chan struct{}), started: make(chan string, 4), read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	type seen struct {
		going   int64
		reading int
		reads   int
	}
	var mu sync.Mutex
	var heard []seen
	e.Moved = func() {
		mu.Lock()
		defer mu.Unlock()
		going, _ := e.Going()
		reading, _ := e.Reading()
		s := seen{going: going, reading: len(reading)}
		st.Read(func(d *store.Data) {
			if len(d.Runs) > 0 {
				s.reads = len(d.Runs[len(d.Runs)-1].Reads)
			}
		})
		heard = append(heard, s)
	}
	out, err := e.Add(ida.URL)
	if err != nil {
		t.Fatal(err)
	}
	<-f.started
	mu.Lock()
	if got := heard[len(heard)-1]; got != (seen{going: out.Run, reading: 1}) {
		t.Errorf("while the profile is read the newest word is %+v", got)
	}
	mu.Unlock()
	close(f.readHold)
	e.Wait()
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(heard, seen{going: out.Run, reads: 1}) {
		t.Errorf("the read ended untold, before the run's end: %+v", heard)
	}
}

// Links that join the going run, a profile read, and Undo taking them
// out again are told too, since each changes what the run reads.
func TestMovedTellsLinksJoiningAndLeaving(t *testing.T) {
	f := &finder{hold: make(chan struct{}), started: make(chan string, 4), read: map[string]search.Profile{ida.URL: ida}}
	e, _ := newEngine(t, f)
	var told atomic.Int32
	e.Moved = func() { told.Add(1) }
	if _, _, err := e.Start("manual", 0); err != nil {
		t.Fatal(err)
	}
	<-f.started
	before := told.Load()
	if _, err := e.Add("https://www.linkedin.com/in/neu-hier-4"); err != nil {
		t.Fatal(err)
	}
	if told.Load() == before {
		t.Error("links joined the run untold")
	}
	before = told.Load()
	if _, err := e.Undo(); err != nil {
		t.Fatal(err)
	}
	if told.Load() == before {
		t.Error("Undo took links out of the run untold")
	}
	close(f.hold)
	e.Wait()
}

// Moved is told from every goroutine that moves a run, while runs start,
// stop and take links from several at once, and asks the engine where
// the run stands as it is told, which must hold nothing.
func TestMovedFromSeveralGoroutines(t *testing.T) {
	f := &finder{profiles: invented, read: map[string]search.Profile{ida.URL: ida}}
	e, st := newEngine(t, f)
	var told atomic.Int32
	e.Moved = func() {
		e.Going()
		e.Reading()
		st.Read(func(*store.Data) {})
		told.Add(1)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			if id, _, err := e.Start("manual", 0); err == nil && i%2 == 0 {
				e.Stop(id)
			}
		})
		wg.Go(func() {
			if _, err := e.Add(fmt.Sprintf("https://www.linkedin.com/in/probe-%d %s", i, ida.URL)); err != nil {
				t.Errorf("Add: %v", err)
			}
		})
	}
	wg.Wait()
	e.Wait()
	if told.Load() == 0 {
		t.Error("nothing was told")
	}
	if going, _ := e.Going(); going != 0 {
		t.Errorf("run %d still goes", going)
	}
}

// An age whose step the profile text shows is read again from the text,
// so a newer rubric makes the person younger too, and whom it rejected
// for that age is open again. Tim's report of 9 December 2026 had a cook
// guessed at over 40 from his "Ausbildung zum Koch", read as a first
// job at 22, and rejected before Tim saw him.
func TestRecoverMakesAnAgeYoungerWhereTheTextShowsItsStep(t *testing.T) {
	e, st := newEngine(t, &finder{})
	text := "# Rike Probe\n\n## About\n\nKöchin.\n\n## Experience\n\n### Küchenchefin - Probe Bistro (Current)\n\nJan 2012 - Present\n\n### Ausbildung zur Köchin - Muster Hotel\n\nAug 2005 - Jul 2008 (3 years)"
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Restaurant Gründerin Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/rike-probe", Name: "Rike Probe", Headline: "Küchenchefin",
			BornAbout: 1983, AgeReason: "First job from 2005", Text: text}, s, 0, t0)
		p.Rubric = rubric.Version - 1
		p.AutoRejected = &store.AutoRejection{Because: "Likely 43, over 40", At: t0}
		return nil
	})
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		p := d.People[0]
		if l := p.LinkedIn; l.BornAbout != 1988 || l.AgeReason != "Apprenticeship from 2005" {
			t.Errorf("born %d, %q", l.BornAbout, l.AgeReason)
		}
		if p.Rejected() {
			t.Errorf("still rejected: %+v", p.AutoRejected)
		}
	})
}
