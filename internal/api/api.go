// Package api answers the interface's calls, in the shapes docs/api.md
// describes. Its methods are the app's, bound to Wails, see SpeakerTrail
// in cmd/speakertrail-app, so nothing outside the app can reach them.
package api

import (
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/judge"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Keys keeps the search provider's key, in a file of its own in the app's
// folder, and in memory in tests.
type Keys interface {
	// Has says whether the key is saved, without reading it.
	Has() bool
	// Set saves a key, and refuses an empty one.
	Set(key string) error
	// Remove deletes the saved key.
	Remove() error
}

// API answers the window's calls on people, searches, runs and
// settings, as methods of the service the app binds, see SpeakerTrail in
// cmd/speakertrail-app.
type API struct {
	Store    *store.Store
	Engine   *engine.Engine
	KeyStore Keys
	// Browsers opens LinkedIn in the right browser profile. Nil where
	// there is no Mac to open it on.
	Browsers Browsers
	// Drafter writes first messages on the Mac, nil where no language
	// model can run.
	Drafter *draft.Drafter
	// Judger has the language model judge people on the Mac, nil where
	// no language model can run.
	Judger *judge.Judger
	Log    *slog.Logger
	// runMu keeps one RunNow at a time, and runSeq counts them.
	runMu  sync.Mutex
	runSeq int64
}

// New builds the API.
func New(st *store.Store, e *engine.Engine, keys Keys, log *slog.Logger) *API {
	if log == nil {
		log = slog.Default()
	}
	return &API{Store: st, Engine: e, KeyStore: keys, Log: log}
}

// Failure is a call that failed, as the window is told: why, in words
// the window shows, whether the call was refused, asking for what cannot
// be, which the window says beside what was typed, and whether a choice
// in Settings is what it needs, like where LinkedIn opens. Wails hands
// it to the window as the error's cause, see call in web/src/lib/api.ts.
type Failure struct {
	Why     string `json:"error"`
	Refused bool   `json:"refused,omitempty"`
	Choose  bool   `json:"choose,omitempty"`
	// missing says the call named something the app does not have.
	missing bool
}

func (f *Failure) Error() string { return f.Why }

// Missing says err is a call that named something the app does not
// have, a person or a search taken out in the meantime.
func Missing(err error) bool {
	var f *Failure
	return errors.As(err, &f) && f.missing
}

// Refused says err is a call that asked for what cannot be.
func Refused(err error) bool {
	var f *Failure
	return errors.As(err, &f) && f.Refused
}

// refused is a call that asks for what cannot be, said as msg.
func refused(msg string) error { return &Failure{Why: msg, Refused: true} }

// notFound is a call that names something the app does not have.
func notFound() error { return &Failure{Why: "Not found", missing: true} }

// failed is a call that failed for err, which the app's log says, and
// the window only that it did. A Failure is passed on as it is.
func (a *API) failed(err error) error {
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	a.Log.Error("a call failed", "error", err)
	return &Failure{Why: "Something went wrong. The app's log says what"}
}

// changed is what a change of the store that failed with err fails the
// call with: errNotFound as notFound, errBad as refused, the rest as
// failed.
func (a *API) changed(err error) error {
	var bad errBad
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errNotFound):
		return notFound()
	case errors.As(err, &bad):
		return refused(bad.Error())
	}
	return a.failed(err)
}

// errNotFound ends an update that found nothing to change.
var errNotFound = errors.New("not found")

// edit is a change Tim makes to what, which Undo in the Edit menu can
// take back, see store.Edit, and what the call fails with if it fails,
// see changed.
func (a *API) edit(what store.Thing, fn func(d *store.Data) error) error {
	return a.changed(a.Store.Edit(fn, what))
}

// errBad is a request that asks for something that cannot be.
type errBad struct{ error }

// ptrTime gives nil for the zero time, so JSON says null.
func ptrTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
