package main

// The people and searches the bridge starts with, all invented. They are
// written to the app's file before the app opens it, so the app reads
// them as it reads Tim's: the rubric scores them as the app starts, see
// engine.Recover, and every answer about them is the app's own.

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/timmrkz/speakertrail/internal/store"
)

// inventedSearch is a profile search the bridge starts with.
type inventedSearch struct {
	id     int64
	query  string
	status string
	// found is how many people its last check found, -1 when it never ran.
	found int
	// from is the search a run made it from, in another city.
	from string
}

// inventedSearches are the profile searches of the walks: one that found nobody, one paused, one not run yet, and one a run
// made from another, in a city near Düsseldorf.
var inventedSearches = []inventedSearch{
	{101, "Personal Trainer Köln", "active", 4, ""},
	{102, "Fitnessstudio Inhaber Düsseldorf", "active", 2, ""},
	{103, "Yoga Studio Inhaberin Bonn", "active", 3, ""},
	{104, "Gen Z Unternehmer Essen", "active", 5, ""},
	{105, "Ernährungsberaterin Dortmund", "probation", 0, ""},
	{106, "Kampfsportschule Köln", "active", 2, ""},
	{107, "Gründerin direkt nach dem Studium Düsseldorf", "active", 3, ""},
	{108, "Tanzschule Inhaberin Essen", "retired", 1, ""},
	{109, "Gründer unter 30 Dortmund", "candidate", -1, ""},
	{110, "Gründerin direkt nach dem Studium Leverkusen", "active", 2, "Gründerin direkt nach dem Studium Düsseldorf"},
}

// inventedPerson is someone a profile search found.
type inventedPerson struct {
	// roles are the roles held now, as a LinkedIn profile lists them, a
	// title and where, joined by " · ".
	name, headline, roles, city string
	// born is the likely year of birth, 0 when unknown, and age the step
	// on the profile that shows it.
	born int
	age  string
	// active is how many days ago they were last active on LinkedIn.
	active int
	// seen is how many hours ago a search first found them.
	seen   int
	search int64
	// connected says Tim connected with them.
	connected bool
	// also are more searches that found them.
	also []int64
}

// inventedPeople are the people of the walks. The first ten were
// found in the last four days, the rest longer ago, so New holds
// more with 60 days than with 7.
var inventedPeople = []inventedPerson{
	{"Lea Probe", "Personal Trainerin | Selbstständig", "Personal Trainerin, Selbstständig", "Köln", 2000, "Bachelor from 2019", 3, 2, 101, false, nil},
	{"Tom Muster", "Gründer @ Probe Gym", "Gründer, Probe Gym", "Düsseldorf", 1986, "First job shown from 2008", 40, 11, 102, true, nil},
	{"Sara Probe", "Gründerin | Online-Marketing für Coaches", "Gründerin, Online-Marketing für Coaches", "Köln", 1998, "Bachelor from 2017", 5, 20, 104, false, nil},
	{"Mia Beispiel", "Yogalehrerin mit eigenem Studio", "Yogalehrerin und Inhaberin, Studio Beispiel", "Bonn", 1999, "Bachelor from 2018", 9, 29, 103, false, nil},
	{"Jan Probst", "Gen Z Unternehmer | Gründer von Probst Media", "Gründer, Probst Media", "Essen", 2003, "School until 2022", 1, 38, 104, false, nil},
	{"Nora Muster", "Ernährungsberaterin, eigene Praxis", "Ernährungsberaterin, eigene Praxis", "Köln", 0, "", 21, 47, 105, false, nil},
	{"Emil Beispiel", "Inhaber, Beispiel Kampfsport Akademie", "Inhaber, Beispiel Kampfsport Akademie", "Köln", 1994, "Bachelor from 2013", 60, 56, 106, false, nil},
	{"Lina Probe", "Gründerin direkt nach dem Studium · Probe Interiors", "Gründerin, Probe Interiors", "Düsseldorf", 1998, "Master from 2021", 12, 65, 107, false, nil},
	{"Paul Muster", "Life Coach | Selbstständig seit 2021", "Life Coach, Selbstständig", "Bonn", 1991, "Bachelor from 2010", 100, 74, 101, false, nil},
	// Founded something, but works at another organisation, so it stands
	// below the owners (Tim, 22 November 2026).
	{"Nele Muster", "Mitgründerin, Probe Studio und Digitale Projekte beim Beispielverein", "Mitgründerin, Probe Studio · Digitale Projekte, Beispielverein", "Köln", 2000, "Bachelor from 2019", 14, 83, 101, false, nil},
	{"Ida Beispiel", "Keramikerin mit eigener Werkstatt", "Keramikerin und Inhaberin, Werkstatt Beispiel", "Köln", 1997, "Bachelor from 2016", 4, 20 * 24, 106, false, nil},
	{"Ben Probe", "Inhaber, Probe Laufladen", "Inhaber, Probe Laufladen", "Essen", 1998, "Bachelor from 2017", 8, 45 * 24, 108, false, []int64{107, 104, 101}},
}

// inventedTexts are the profiles and Tim's notes of some of the invented
// people, for the search on People to find words in.
var inventedTexts = map[string]struct{ text, notes string }{
	"Paul Muster": {
		text:  "Life Coach | Selbstständig seit 2021\n\nInfo\nIch begleite Menschen in Bonn bei Veränderungen, am liebsten beim Wandern im Siebengebirge.",
		notes: "Spricht gern über seine Zeit als Bergführer.",
	},
}

// invent writes the invented searches and people into the app's file in
// dir before the app opens it, as of now by the app's own clock, which is
// the one the bridge runs on.
func invent(dir string) error {
	st, err := store.Open(dir, nil)
	if err != nil {
		return err
	}
	now := st.Now()
	return st.Update(func(d *store.Data) error {
		// The starting searches are not added, so Searches holds only these.
		d.Started = true
		// Where you are is Köln, so the people near it get points for it,
		// and none of the walks' people fall to a fit the app cuts, see
		// store.FitCut.
		if err := d.SetSetting(store.HomeCity, json.RawMessage(`"Köln"`), now); err != nil {
			return err
		}
		// Earlier drafts took as long as they take on Tim's Mac, so a
		// draft says how far it is and how long is left.
		for range 3 {
			d.Drafted(store.DraftTime{LoadMS: 12_000, WriteMS: 8_000})
		}
		for _, s := range inventedSearches {
			search := &store.Search{ID: s.id, Query: s.query, Status: s.status, StatusChanged: now.Add(-10 * 24 * time.Hour),
				CreatedAt: now.Add(-10 * 24 * time.Hour), From: s.from, NextRun: now.Add(time.Hour)}
			if s.found >= 0 {
				last := now.Add(-6 * time.Hour)
				search.LastRun, search.Runs = last, 1
				search.Last = &store.Check{SearchID: s.id, At: last, DurationMS: 1200, PeopleFound: s.found, PeopleNew: s.found}
				if s.found == 0 {
					search.EmptyInRow = 1
				}
			} else {
				search.NextRun = now
			}
			// The paused one paused itself, see store.Data.PauseWeak.
			if s.status == "retired" {
				search.PausedWhy = "Paused itself: 1 of 12 connected for Tanzschule Inhaberin, under half of your 31 %"
			}
			d.Searches = append(d.Searches, search)
			d.LastID = max(d.LastID, s.id)
		}
		// The checks of six hours ago were one run, which read two
		// profiles too, of people taken out since. How long its checks and
		// reads took tells how long the next run has left.
		earlier := &store.Run{ID: 900, Kind: "manual", StartedAt: now.Add(-6 * time.Hour), FinishedAt: now.Add(-6*time.Hour + time.Minute),
			Searches: []int64{}, Checks: []store.Check{},
			Links: []int64{901, 902}, Reads: []store.Read{
				{PersonID: 901, At: now.Add(-6 * time.Hour), DurationMS: 2500},
				{PersonID: 902, At: now.Add(-6 * time.Hour), DurationMS: 3500}}}
		for _, s := range d.Searches {
			if s.Last != nil {
				earlier.Searches = append(earlier.Searches, s.ID)
				earlier.Checks = append(earlier.Checks, *s.Last)
			}
		}
		d.Runs = append(d.Runs, earlier)
		// The people are 1000 on, and their links name them
		// by that, example-1000 on.
		d.LastID = 999
		for _, p := range inventedPeople {
			d.LastID++
			seen := now.Add(-time.Duration(p.seen) * time.Hour)
			handle := fmt.Sprintf("example-%d", d.LastID)
			query := ""
			for _, s := range inventedSearches {
				if s.id == p.search {
					query = s.query
				}
			}
			person := &store.Person{ID: d.LastID, Name: p.name, Headline: p.headline, City: p.city,
				Evidence: "Found by the profile search " + query, FirstSeen: seen, UpdatedAt: seen,
				LinkedIn: store.LinkedIn{URL: "https://www.linkedin.com/in/" + handle, Handle: handle, Headline: p.headline,
					Review: "confirmed", BornAbout: p.born, AgeReason: p.age, Roles: p.roles,
					LastActive: now.Add(-time.Duration(p.active) * 24 * time.Hour)},
				FoundBy: []store.Sighting{{SearchID: p.search, At: seen}},
			}
			if p.connected {
				person.Connected, person.ConnectedAt = true, seen.Add(time.Hour)
			}
			for _, id := range p.also {
				person.FoundBy = append(person.FoundBy, store.Sighting{SearchID: id, At: seen})
			}
			d.People = append(d.People, person)
			if t, ok := inventedTexts[p.name]; ok {
				d.SetProfileText(person, t.text, seen)
				person.Notes = t.notes
			}
		}
		return nil
	})
}
