package api

import (
	"errors"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/place"
	"github.com/timmrkz/speakertrail/internal/store"
)

type lastCheckJSON struct {
	PeopleFound int    `json:"people_found"`
	HTTPStatus  int    `json:"http_status"`
	Mode        string `json:"mode"`
	Error       string `json:"error"`
}

// searchJSON is a profile search in the shape of a source, which is what
// the interface knows it as.
type searchJSON struct {
	ID             int64          `json:"id"`
	Name           string         `json:"name"`
	Kind           string         `json:"kind"`
	URL            *string        `json:"url"`
	Query          string         `json:"query"`
	Category       string         `json:"category"`
	City           string         `json:"city"`
	Status         string         `json:"status"`
	FetchMode      string         `json:"fetch_mode"`
	Notes          string         `json:"notes"`
	LastCheckedAt  *time.Time     `json:"last_checked_at"`
	NextCheckAt    *time.Time     `json:"next_check_at"`
	Checks         int            `json:"checks"`
	EmptyInRow     int            `json:"empty_checks_in_row"`
	Points         float64        `json:"points"`
	LastCheck      *lastCheckJSON `json:"last_check"`
	Health         string         `json:"health"`
	HealthNote     string         `json:"health_note"`
	DiscoveredFrom string         `json:"discovered_from"`
	// MadeFrom is the search a run made this one from, see store.Spread.
	MadeFrom string `json:"made_from,omitempty"`
	// Round is the round from Claude that added it, see store.Round.
	Round  int `json:"round,omitempty"`
	People int `json:"people"`
	// PeopleConnected is how many of them Tim connected with.
	PeopleConnected int `json:"people_connected"`
	// PausedWhy says why the app paused the search itself, see
	// store.Data.PauseWeak.
	PausedWhy string `json:"paused_why,omitempty"`
}

func searchOf(s *store.Search, y store.SearchYield) searchJSON {
	out := searchJSON{
		ID: s.ID, Name: s.Query, Kind: "profile_search", Query: s.Query, Category: "Profile search",
		City: place.CityOf(s.Query), Status: s.Status, FetchMode: "auto", Notes: s.Notes,
		LastCheckedAt: ptrTime(s.LastRun), NextCheckAt: ptrTime(s.NextRun), Checks: s.Runs,
		EmptyInRow: s.EmptyInRow, Points: s.Points, Health: "never", MadeFrom: s.From, Round: s.Round,
		People: y.People, PeopleConnected: y.Connected, PausedWhy: s.PausedWhy,
	}
	if c := s.Last; c != nil {
		out.LastCheck = &lastCheckJSON{PeopleFound: c.PeopleFound, Mode: "search", Error: c.Error, HTTPStatus: 200}
		out.Health = "ok"
		if c.Error != "" {
			out.LastCheck.HTTPStatus = 0
			out.Health, out.HealthNote = "error", "The last run of this search failed: "+c.Error
		}
	}
	return out
}

// searches lists the profile searches in the order runs take them, see
// store.Data.InRunOrder, those whose words hold q if it is given. The
// counts are of every search, whatever q is.
// searchesJSON is what Searches shows, GET /api/sources.
type searchesJSON struct {
	Sources []searchJSON `json:"sources"`
	// All is how many searches there are, LedToConnections how many
	// found someone Tim connected with, Paused how many are paused.
	All              int     `json:"all"`
	LedToConnections int     `json:"led_to_connections"`
	Paused           int     `json:"paused"`
	Top              topJSON `json:"top"`
}

// topJSON is the line on Searches: of the last connections from the
// order of open people, up to Of, how many were in its top Of then.
type topJSON struct {
	Of   int `json:"of"`
	Last int `json:"last"`
	Top  int `json:"top"`
}

// Searches is the profile searches in the order runs take them, those
// whose words hold q, and the counts and the line on Searches.
func (a *API) Searches(q string) searchesJSON {
	q = strings.ToLower(strings.TrimSpace(q))
	var out searchesJSON
	a.Store.Read(func(d *store.Data) {
		out.Top.Of = store.TopOf
		out.Top.Last, out.Top.Top = d.TopByFit()
		yields := d.Yields()
		out.Sources = make([]searchJSON, 0, len(d.Searches))
		for _, s := range d.InRunOrder(a.Store.Now()) {
			out.All++
			if yields[s.ID].Connected > 0 {
				out.LedToConnections++
			}
			if s.Status == "retired" {
				out.Paused++
			}
			if q == "" || strings.Contains(strings.ToLower(s.Query), q) {
				out.Sources = append(out.Sources, searchOf(s, yields[s.ID]))
			}
		}
	})
	return out
}

// search is the search id, or notFound.
func (a *API) search(id int64) (searchJSON, error) {
	var out *searchJSON
	a.Store.Read(func(d *store.Data) {
		if s := d.Search(id); s != nil {
			v := searchOf(s, d.Yields()[id])
			out = &v
		}
	})
	if out == nil {
		return searchJSON{}, notFound()
	}
	return *out, nil
}

// AddSearch adds a profile search of query, as typed.
func (a *API) AddSearch(query string) (searchJSON, error) {
	var id int64
	err := a.Store.Add(func(d *store.Data) (store.Thing, error) {
		s, err := d.AddSearch(query, 0, a.Store.Now())
		if err != nil {
			return store.Thing{}, err
		}
		id = s.ID
		return store.SearchThing(id), nil
	})
	switch {
	case errors.Is(err, store.ErrSearchExists):
		return searchJSON{}, refused("That search is there already")
	case err != nil:
		return searchJSON{}, refused(capital(err.Error()))
	}
	return a.search(id)
}

// searchPatch is what changes a search: paused pauses it, or resumes it,
// and notes keeps a note. What is left out stays.
type searchPatch struct {
	Paused *bool   `json:"paused"`
	Notes  *string `json:"notes"`
}

// PatchSearch pauses a search, paused true, or resumes it, paused false,
// and changes its notes. Undo in the Edit menu takes it back.
func (a *API) PatchSearch(id int64, patch searchPatch) (searchJSON, error) {
	if err := a.edit(store.SearchThing(id), func(d *store.Data) error {
		s := d.Search(id)
		if s == nil {
			return errNotFound
		}
		now := a.Store.Now()
		if patch.Paused != nil {
			if *patch.Paused {
				s.Pause(now)
			} else {
				s.Resume(now)
			}
		}
		if patch.Notes != nil {
			s.Notes = *patch.Notes
		}
		return nil
	}); err != nil {
		return searchJSON{}, err
	}
	return a.search(id)
}

// CheckSearch runs one search now, as a run of its own.
func (a *API) CheckSearch(id int64) error {
	if _, err := a.search(id); err != nil {
		return err
	}
	if _, started, err := a.Engine.Start("check", id); err != nil {
		return a.startFailed(err)
	} else if !started {
		return refused("A run is going. Check again once it has ended")
	}
	return nil
}

// startFailed is what a run that did not start fails the call with.
func (a *API) startFailed(err error) error {
	switch {
	case errors.Is(err, engine.ErrNoKey), errors.Is(err, engine.ErrUnread), errors.Is(err, engine.ErrNoBudget),
		errors.Is(err, engine.ErrNothing), errors.Is(err, engine.ErrClosed):
		return refused(capital(err.Error()))
	}
	return a.failed(err)
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
