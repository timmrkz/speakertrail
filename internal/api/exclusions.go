package api

import (
	"errors"

	"github.com/timmrkz/speakertrail/internal/store"
)

// Exclusion is one of Tim's words or phrases that leave a person out,
// with how many people found so far it hides.
type Exclusion struct {
	ID     int64  `json:"id"`
	Phrase string `json:"phrase"`
	People int    `json:"people"`
}

// Exclusions is every exclusion, in the order of their phrases, and
// how many people they hide together. Adding and removing one answers it
// too, since either moves people between the others, so the window sorts
// and counts nothing itself, issue #105.
type Exclusions struct {
	Exclusions []Exclusion `json:"exclusions"`
	Hiding     int         `json:"hiding"`
}

// ExclusionAdded is every exclusion, with the phrase just added as it
// was kept.
type ExclusionAdded struct {
	Exclusions
	Added string `json:"added"`
}

// listExclusions lists the exclusions in the order of their phrases. Who
// two of them match counts for the first.
func listExclusions(d *store.Data) Exclusions {
	hidden := d.Hidden()
	per := map[string]int{}
	for _, phrase := range hidden {
		per[phrase]++
	}
	out := Exclusions{Exclusions: []Exclusion{}, Hiding: len(hidden)}
	for _, x := range d.SortedExclusions() {
		out.Exclusions = append(out.Exclusions, Exclusion{ID: x.ID, Phrase: x.Phrase, People: per[x.Phrase]})
	}
	return out
}

// Exclusions is every exclusion, and how many people they hide.
func (a *API) Exclusions() Exclusions {
	var out Exclusions
	a.Store.Read(func(d *store.Data) { out = listExclusions(d) })
	return out
}

// AddExclusion adds one as typed, and answers every exclusion with the
// phrase as the app kept it.
func (a *API) AddExclusion(phrase string) (ExclusionAdded, error) {
	var added string
	err := a.Store.Add(func(d *store.Data) (store.Thing, error) {
		x, err := d.AddExclusion(phrase, a.Store.Now())
		if err != nil {
			return store.Thing{}, err
		}
		added = x.Phrase
		return store.ExclusionThing(x.ID), nil
	})
	switch {
	case errors.Is(err, store.ErrExclusionExists):
		return ExclusionAdded{}, refused("This exclusion is already there")
	case errors.Is(err, store.ErrNoPhrase), errors.Is(err, store.ErrLongPhrase):
		return ExclusionAdded{}, refused(capital(err.Error()))
	case err != nil:
		return ExclusionAdded{}, a.failed(err)
	}
	// With the phrase as it was kept, so the window says what it leaves
	// out in the app's words.
	return ExclusionAdded{Exclusions: a.Exclusions(), Added: added}, nil
}

// DeleteExclusion removes one, and answers every exclusion left. The
// people it hid come back. Undo in the Edit menu puts it back.
func (a *API) DeleteExclusion(id int64) (Exclusions, error) {
	err := a.Store.Edit(func(d *store.Data) error {
		if !d.DeleteExclusion(id) {
			return errNotFound
		}
		return nil
	}, store.ExclusionThing(id))
	if err != nil {
		return Exclusions{}, a.changed(err)
	}
	return a.Exclusions(), nil
}
