package api

import (
	"errors"
	"slices"
	"time"

	"github.com/timmrkz/speakertrail/internal/rubric"
	"github.com/timmrkz/speakertrail/internal/store"
)

// roundJSON is one round as Rounds in Settings lists it: when it came,
// what it asked for, read again from its text, and what it changed.
type roundJSON struct {
	N    int       `json:"n"`
	At   time.Time `json:"at"`
	Text string    `json:"text"`
	// Adds are the searches the round added, Pauses the kinds of person it
	// paused, as its text says them.
	Adds   []string `json:"adds"`
	Pauses []string `json:"pauses"`
	// Paused is how many searches it paused in all the cities, and
	// Rejected how many people it rejected.
	Paused   int `json:"paused"`
	Rejected int `json:"rejected"`
	// RejectedNames are the names of whom it rejected, so Tim sees who
	// the ids of its text were, in its order. Someone gone since is left
	// out.
	RejectedNames []string `json:"rejected_names"`
	// Points are the points lines it set.
	Points    []pointsJSON `json:"points"`
	TakenBack *time.Time   `json:"taken_back,omitempty"`
	// Newest says Take back undoes this round, the newest in place.
	Newest bool `json:"newest"`
}

// pointsJSON is the points of a part of the fit or of a signal of Who
// they are, by its name as Why shows it. Part says it is a part, whose
// points are what it gives at most. Before is what a round's points line
// found, so Rounds shows from what to what it changed them.
type pointsJSON struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Part   bool   `json:"part"`
	Points int    `json:"points"`
	Before *int   `json:"before,omitempty"`
}

// pointsNowJSON are the points of the fit as they are now: the four
// parts, and the signals a round set, which give something other than a
// third of Who they are. Start says they are where they began.
type pointsNowJSON struct {
	Parts   []pointsJSON `json:"parts"`
	Signals []pointsJSON `json:"signals"`
	Start   bool         `json:"start"`
}

// roundsJSON is every round, the newest first, and the points now.
type roundsJSON struct {
	Rounds    []roundJSON   `json:"rounds"`
	PointsNow pointsNowJSON `json:"points_now"`
}

func pointsNow(d *store.Data) pointsNowJSON {
	pt := rubric.StartPoints()
	if d.Points != nil {
		pt = *d.Points
	}
	out := pointsNowJSON{Parts: []pointsJSON{}, Signals: []pointsJSON{}, Start: d.Points == nil}
	for _, k := range rubric.PartKeys {
		out.Parts = append(out.Parts, pointsJSON{Key: k, Label: rubric.PointsName(k), Part: true, Points: pt.Part(k)})
	}
	for _, k := range rubric.WhoKeys() {
		if n, set := pt.Signal(k); set {
			out.Signals = append(out.Signals, pointsJSON{Key: k, Label: rubric.PointsName(k), Points: n})
		}
	}
	return out
}

func listRounds(d *store.Data) roundsJSON {
	out := roundsJSON{Rounds: []roundJSON{}, PointsNow: pointsNow(d)}
	newest := d.NewestRound()
	for i := len(d.Rounds) - 1; i >= 0; i-- {
		r := d.Rounds[i]
		// The text was read when it was pasted, so it reads again.
		rt, _ := store.ReadRound(r.Text)
		j := roundJSON{N: r.N, At: r.At, Text: r.Text, Adds: rt.Add, Pauses: rt.Pause, Paused: len(r.Paused), Rejected: len(r.Rejected), TakenBack: ptrTime(r.TakenBack), Newest: r == newest}
		if j.Adds == nil {
			j.Adds = []string{}
		}
		j.RejectedNames = []string{}
		for _, id := range r.Rejected {
			if p := d.Person(id); p != nil {
				j.RejectedNames = append(j.RejectedNames, p.Name)
			}
		}
		if j.Pauses == nil {
			j.Pauses = []string{}
		}
		j.Points = []pointsJSON{}
		before := rubric.StartPoints()
		if r.PointsBefore != nil {
			before = *r.PointsBefore
		}
		for _, pl := range r.Points {
			part := slices.Contains(rubric.PartKeys, pl.Key)
			was := before.Part(pl.Key)
			if !part {
				was, _ = before.Signal(pl.Key)
			}
			j.Points = append(j.Points, pointsJSON{Key: pl.Key, Label: rubric.PointsName(pl.Key), Part: part, Points: pl.Points, Before: &was})
		}
		out.Rounds = append(out.Rounds, j)
	}
	return out
}

// Rounds is every round and the points the fit gives now.
func (a *API) Rounds() roundsJSON {
	var out roundsJSON
	a.Store.Read(func(d *store.Data) { out = listRounds(d) })
	return out
}

// ApplyRound applies a round Tim pasted, whole or not at all, and answers
// every round. What refused it is said as the app's words, never as an
// error of its own, since Claude may write a line the app does not know.
func (a *API) ApplyRound(text string) (roundsJSON, error) {
	var no error
	err := a.Store.Update(func(d *store.Data) error {
		// A refused round changed nothing, and Update puts back the file
		// all the same.
		_, no = d.ApplyRound(text, a.Store.Now())
		return no
	})
	if no != nil {
		return roundsJSON{}, refused(capital(no.Error()))
	}
	if err != nil {
		return roundsJSON{}, a.failed(err)
	}
	return a.Rounds(), nil
}

// takenBackJSON is what taking a round back did, with every round after
// it, see store.TakenBack.
type takenBackJSON struct {
	store.TakenBack
	roundsJSON
}

// TakeBackRound undoes round n, the newest, and answers what it did and
// every round.
func (a *API) TakeBackRound(n int) (takenBackJSON, error) {
	var did store.TakenBack
	var no error
	err := a.Store.Update(func(d *store.Data) error {
		did, no = d.TakeBackRound(n, a.Store.Now())
		return no
	})
	switch {
	case errors.Is(no, store.ErrNotNewest):
		return takenBackJSON{}, refused(capital(no.Error()))
	case no != nil:
		return takenBackJSON{}, &Failure{Why: capital(no.Error()), missing: true}
	case err != nil:
		return takenBackJSON{}, a.failed(err)
	}
	return takenBackJSON{TakenBack: did, roundsJSON: a.Rounds()}, nil
}

// PointsToStart sets the points of the fit where they began, Back to the
// start in Rounds, a step Undo takes back, and answers every round.
func (a *API) PointsToStart() (roundsJSON, error) {
	if err := a.Store.Edit(func(d *store.Data) error { d.PointsToStart(); return nil }, store.PointsThing()); err != nil {
		return roundsJSON{}, a.failed(err)
	}
	return a.Rounds(), nil
}
