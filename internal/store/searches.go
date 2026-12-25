package store

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/place"
)

// startingSearches are the profile searches a new app begins with: a kind
// of person who fits and a place in NRW. Those aimed at younger people
// carry a point, so runs take them first.
//
//go:embed starting_searches.csv
var startingSearches string

// Start adds the starting searches, once. A search Tim removes later does
// not come back.
func (d *Data) Start(at time.Time) error {
	if d.Started {
		return nil
	}
	rows, err := csv.NewReader(strings.NewReader(startingSearches)).ReadAll()
	if err != nil {
		return fmt.Errorf("starting searches: %w", err)
	}
	for _, row := range rows[1:] {
		points, _ := strconv.ParseFloat(row[1], 64)
		if _, err := d.AddSearch(row[0], points, at); err != nil && err != ErrSearchExists {
			return err
		}
	}
	d.Started = true
	return nil
}

// ErrSearchExists says a search with the same words is there already.
var ErrSearchExists = fmt.Errorf("that search is there already")

// AddSearch adds a profile search. A new search is due at once. One of
// a kind that paused itself is Tim's choice to ask that kind again, so
// it is kept, as a resumed one is, and PauseWeak never pauses it before
// it ran. Spread never adds one, since it takes only kinds above the
// rate of all searches.
func (d *Data) AddSearch(query string, points float64, at time.Time) (*Search, error) {
	query = strings.Join(strings.Fields(query), " ")
	if query == "" {
		return nil, fmt.Errorf("enter a kind of person and a place, like Yogalehrerin Köln")
	}
	if len([]rune(query)) > 200 {
		return nil, fmt.Errorf("a search has at most 200 characters")
	}
	for _, s := range d.Searches {
		if strings.EqualFold(s.Query, query) {
			return s, ErrSearchExists
		}
	}
	s := &Search{ID: d.NewID(), Query: query, Status: "candidate", StatusChanged: at, Points: points, CreatedAt: at}
	kind := personKind(query)
	s.Kept = slices.ContainsFunc(d.Searches, func(o *Search) bool {
		return o.Status == "retired" && o.PausedWhy != "" && personKind(o.Query) == kind
	})
	d.Searches = append(d.Searches, s)
	return s, nil
}

// Pause leaves a search out of runs until Resume.
func (s *Search) Pause(at time.Time) {
	if s.Status != "retired" {
		s.Status, s.StatusChanged = "retired", at
	}
}

// Resume lets runs take a search again, in the next run. One the app
// paused itself is Tim's from then on, so PauseWeak never pauses it
// again.
func (s *Search) Resume(at time.Time) {
	if s.Status == "retired" {
		s.Status, s.StatusChanged = "candidate", at
		s.NextRun = time.Time{}
		s.EmptyInRow = 0
		if s.PausedWhy != "" {
			s.PausedWhy, s.Kept = "", true
		}
	}
}

// PauseAfterDecided is how many of the people searches of one kind found
// must be decided, connected or rejected, by Tim or by judging, before
// PauseWeak weighs the kind.
const PauseAfterDecided = 10

// PauseWeak pauses every running search of a kind of person, like
// "Fitnessstudio Inhaber" of "Fitnessstudio Inhaber Köln", whose people
// Tim connected with at under half the rate of all searches, once
// PauseAfterDecided of them are decided, and says why on each search.
// Each person counts once for a kind, however many of its searches found
// them. Before, only runs that found nobody new paused a search, so in
// Tim's report of 6 December 2026 the Physiotherapie eigene Praxis
// searches had 40 people rejected and 4 connected before a round paused
// them by hand, and the Fitnessstudio Inhaber searches 32 and none. A
// kind goes by its searches together, since in one city a search
// seldom reaches 10 decided. A kind with a search Tim resumed after it
// paused itself is left to him.
//
// A rejection by judging counts at once, while Tim takes days to
// connect, so whoever waits for him counts as if he connected with them,
// see waitsForTim. A kind pauses only when it stays under half the rate
// even then. Before, a new kind with 10 rejected and 15 worth asking was
// paused at "0 of 10" before Tim had looked at anyone (#259).
func (d *Data) PauseWeak(at time.Time) []*Search {
	overall, _ := d.ConnectRate()
	if overall == 0 {
		return nil
	}
	kindOf := make(map[int64]string, len(d.Searches))
	kept := map[string]bool{}
	for _, s := range d.Searches {
		k := personKind(s.Query)
		kindOf[s.ID] = k
		kept[k] = kept[k] || s.Kept
	}
	type count struct{ connected, decided, waiting int }
	counts := map[string]*count{}
	hidden := d.Hidden()
	for _, p := range d.People {
		decided := p.Connected || p.Rejected()
		if !decided && !d.waitsForTim(p, at, hidden) {
			continue
		}
		seen := map[string]bool{}
		for _, f := range p.FoundBy {
			k, ok := kindOf[f.SearchID]
			if !ok || seen[k] {
				continue
			}
			seen[k] = true
			c := counts[k]
			if c == nil {
				c = &count{}
				counts[k] = c
			}
			switch {
			case !decided:
				c.waiting++
			case p.Connected:
				c.connected++
				c.decided++
			default:
				c.decided++
			}
		}
	}
	var out []*Search
	for _, s := range d.Searches {
		k := kindOf[s.ID]
		c := counts[k]
		if s.Status == "retired" || kept[k] || c == nil || c.decided < PauseAfterDecided {
			continue
		}
		if float64(c.connected+c.waiting)/float64(c.decided+c.waiting) >= overall/2 {
			continue
		}
		name, _ := place.Split(s.Query)
		s.Pause(at)
		s.PausedWhy = fmt.Sprintf("Paused itself: %d of %d connected for %s, under half of your %.0f %%", c.connected, c.decided, name, overall*100)
		out = append(out, s)
	}
	return out
}

// WaitsFor is how long someone under New counts as waiting for Tim, from
// the day they came in, see Person.Seen. Whom he passes over stays under
// New, and without an end a few of them would keep a weak kind running for
// good, while he wants those to pause (6 December 2026).
const WaitsFor = 4 * 7 * 24 * time.Hour

// waitsForTim says whether someone he has not decided on may still be a
// connection: they came in within WaitsFor, and the language model finds
// them worth asking, or has their profile text and is still to judge them,
// as CutLongTail waits for it too.
func (d *Data) waitsForTim(p *Person, now time.Time, hidden map[int64]string) bool {
	if !isOpen(p, now, hidden) || now.Sub(p.Seen(now)) > WaitsFor {
		return false
	}
	return d.VerdictOf(p, now) == Ask || p.Judgement == nil && p.LinkedIn.Text != ""
}

// Due lists the searches a run takes now: those not paused whose time has
// come, the best first, see RankSearches. At most limit of them.
func (d *Data) Due(now time.Time, limit int) []*Search {
	due, _, _ := d.inRunOrder(now)
	if limit >= 0 && len(due) > limit {
		due = due[:limit]
	}
	return due
}

// InRunOrder lists every profile search in the order runs take them, as
// Searches shows them. First those due now, the way the next run takes
// them, see Due. Then those waiting for their day, the soonest first,
// and among those due the same day, the way a run would rank them. Paused
// ones last, the way a run would rank them once resumed.
func (d *Data) InRunOrder(now time.Time) []*Search {
	due, waiting, paused := d.inRunOrder(now)
	return slices.Concat(due, waiting, paused)
}

func (d *Data) inRunOrder(now time.Time) (due, waiting, paused []*Search) {
	yields := d.Yields()
	var groups [3][]SearchYield
	for _, s := range d.Searches {
		g := 0
		switch {
		case s.Status == "retired":
			g = 2
		case s.Query == "" || !s.NextRun.IsZero() && s.NextRun.After(now):
			g = 1
		}
		groups[g] = append(groups[g], yields[s.ID])
	}
	byID := make(map[int64]*Search, len(d.Searches))
	for _, s := range d.Searches {
		byID[s.ID] = s
	}
	var out [3][]*Search
	for g, ys := range groups {
		RankSearches(ys)
		out[g] = make([]*Search, 0, len(ys))
		for _, y := range ys {
			out[g] = append(out[g], byID[y.ID])
		}
	}
	// Stable, so searches due the same day keep their rank.
	slices.SortStableFunc(out[1], func(a, b *Search) int { return a.NextRun.Compare(b.NextRun) })
	return out[0], out[1], out[2]
}

// Ran moves a search on after a run took it: active while it finds new
// people, on probation when a new one found nobody, and paused when it
// found nobody new for too long, until Tim resumes it. A search that
// failed is due again in the next run.
func (d *Data) Ran(s *Search, c Check) {
	s.Last = &c
	if c.Error != "" {
		return
	}
	s.Runs++
	s.LastRun = c.At
	status := s.Status
	switch {
	case c.PeopleNew > 0:
		s.EmptyInRow, status = 0, "active"
	default:
		s.EmptyInRow++
		switch {
		case s.Status == "candidate":
			status = "probation"
		case s.Status == "probation" && c.At.Sub(s.StatusChanged) > time.Duration(d.Int("probation_weeks"))*7*24*time.Hour,
			s.Status == "active" && s.EmptyInRow >= d.Int("retire_after_empty_checks"):
			status = "retired"
		}
	}
	if status != s.Status {
		s.Status, s.StatusChanged = status, c.At
	}
	// A little early, so a search due on the same day next month is taken
	// by a run at any time of that day.
	s.NextRun = c.At.Add(d.Days("profile_search_check_days") - 2*time.Hour)
}
