package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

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
	// Paused is how many searches it paused in all the cities.
	Paused    int        `json:"paused"`
	TakenBack *time.Time `json:"taken_back,omitempty"`
	// Newest says Take back undoes this round, the newest in place.
	Newest bool `json:"newest"`
}

// roundsJSON is every round, the newest first.
type roundsJSON struct {
	Rounds []roundJSON `json:"rounds"`
}

func listRounds(d *store.Data) roundsJSON {
	out := roundsJSON{Rounds: []roundJSON{}}
	newest := d.NewestRound()
	for i := len(d.Rounds) - 1; i >= 0; i-- {
		r := d.Rounds[i]
		// The text was read when it was pasted, so it reads again.
		rt, _ := store.ReadRound(r.Text)
		j := roundJSON{N: r.N, At: r.At, Text: r.Text, Adds: rt.Add, Pauses: rt.Pause, Paused: len(r.Paused), TakenBack: ptrTime(r.TakenBack), Newest: r == newest}
		if j.Adds == nil {
			j.Adds = []string{}
		}
		if j.Pauses == nil {
			j.Pauses = []string{}
		}
		out.Rounds = append(out.Rounds, j)
	}
	return out
}

func (a *API) rounds(w http.ResponseWriter, r *http.Request) {
	var out roundsJSON
	a.Store.Read(func(d *store.Data) { out = listRounds(d) })
	send(w, http.StatusOK, out)
}

// applyRound applies a round Tim pasted, whole or not at all, and answers
// every round. What refused it is said as the app's words, never as an
// error of its own, since Claude may write a line the app does not know.
func (a *API) applyRound(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &body) {
		return
	}
	var refused error
	err := a.Store.Update(func(d *store.Data) error {
		// A refused round changed nothing, and Update puts back the file
		// all the same.
		_, refused = d.ApplyRound(body.Text, a.Store.Now())
		return refused
	})
	if refused != nil {
		fail(w, http.StatusBadRequest, capital(refused.Error()))
		return
	}
	if err != nil {
		a.internal(w, r, err)
		return
	}
	var out roundsJSON
	a.Store.Read(func(d *store.Data) { out = listRounds(d) })
	send(w, http.StatusCreated, out)
}

// takeBackRound undoes the newest round, and answers what it did and
// every round.
func (a *API) takeBackRound(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		fail(w, http.StatusNotFound, "No such round")
		return
	}
	var did store.TakenBack
	var refused error
	err = a.Store.Update(func(d *store.Data) error {
		did, refused = d.TakeBackRound(n, a.Store.Now())
		return refused
	})
	switch {
	case errors.Is(refused, store.ErrNotNewest):
		fail(w, http.StatusConflict, capital(refused.Error()))
		return
	case refused != nil:
		fail(w, http.StatusNotFound, capital(refused.Error()))
		return
	case err != nil:
		a.internal(w, r, err)
		return
	}
	out := struct {
		store.TakenBack
		roundsJSON
	}{TakenBack: did}
	a.Store.Read(func(d *store.Data) { out.roundsJSON = listRounds(d) })
	send(w, http.StatusOK, out)
}
