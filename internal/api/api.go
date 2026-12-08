// Package api answers the interface's requests, in the shapes
// docs/api.md describes. It runs inside the app, behind the window, so
// there is no login: nothing outside the app can reach it.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strconv"
	"strings"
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

// API is the handler.
type API struct {
	Store    *store.Store
	Engine   *engine.Engine
	KeyStore Keys
	// Browsers opens LinkedIn in the right browser profile. Nil where
	// there is no Mac to open it on.
	Browsers Browsers
	// Drafts writes first messages on the Mac, nil where no language
	// model can run.
	Drafter *draft.Drafter
	// Judge has the language model judge people on the Mac, nil where
	// no language model can run.
	Judger *judge.Judger
	Log    *slog.Logger
	mux    *http.ServeMux
	// runMu keeps one RunNow at a time, and runSeq counts them.
	runMu  sync.Mutex
	runSeq int64
}

// New builds the handler.
func New(st *store.Store, e *engine.Engine, keys Keys, log *slog.Logger) *API {
	if log == nil {
		log = slog.Default()
	}
	a := &API{Store: st, Engine: e, KeyStore: keys, Log: log, mux: http.NewServeMux()}
	m := a.mux
	m.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		send(w, http.StatusOK, meJSON{LoggedIn: true})
	})
	m.HandleFunc("GET /api/people", a.people)
	m.HandleFunc("POST /api/people", a.addPeople)
	m.HandleFunc("GET /api/people/{id}", a.person)
	m.HandleFunc("PATCH /api/people/{id}", a.patchPerson)
	m.HandleFunc("PUT /api/people/{id}/profile", a.pasteProfile)
	m.HandleFunc("POST /api/people/profile", a.pastePage)
	m.HandleFunc("PATCH /api/profiles/{id}", a.patchProfile)
	m.HandleFunc("GET /api/sources", a.searches)
	m.HandleFunc("POST /api/sources", a.addSearch)
	m.HandleFunc("PATCH /api/sources/{id}", a.patchSearch)
	m.HandleFunc("POST /api/sources/{id}/check", a.checkSearch)
	m.HandleFunc("GET /api/exclusions", a.exclusions)
	m.HandleFunc("POST /api/exclusions", a.addExclusion)
	m.HandleFunc("DELETE /api/exclusions/{id}", a.deleteExclusion)
	m.HandleFunc("GET /api/runs", a.runs)
	m.HandleFunc("GET /api/runs/current", a.currentRun)
	m.HandleFunc("POST /api/runs", a.startRun)
	m.HandleFunc("POST /api/runs/{id}/stop", a.stopRun)
	m.HandleFunc("GET /api/runs/{id}", a.run)
	m.HandleFunc("GET /api/settings", a.settings)
	m.HandleFunc("PATCH /api/settings/{key}", a.patchSetting)
	m.HandleFunc("GET /api/keys", a.keys)
	m.HandleFunc("PUT /api/keys/exa", a.setKey)
	m.HandleFunc("DELETE /api/keys/exa", a.removeKey)
	m.HandleFunc("GET /api/linkedin", a.linkedin)
	m.HandleFunc("PUT /api/linkedin", a.setLinkedin)
	m.HandleFunc("POST /api/people/{id}/linkedin", a.openLinkedin)
	m.HandleFunc("GET /api/template", a.template)
	m.HandleFunc("DELETE /api/template", a.resetTemplate)
	m.HandleFunc("GET /api/template/example", a.templateExample)
	m.HandleFunc("POST /api/template/parts", a.addTemplatePart)
	m.HandleFunc("PUT /api/template/parts/{name}", a.putTemplatePart)
	m.HandleFunc("DELETE /api/template/parts/{name}", a.deleteTemplatePart)
	m.HandleFunc("GET /api/drafts", a.drafts)
	m.HandleFunc("POST /api/people/{id}/draft/cancel", a.cancelDraft)
	m.HandleFunc("GET /api/judge", a.judging)
	m.HandleFunc("POST /api/judge", a.startJudging)
	m.HandleFunc("POST /api/judge/cancel", a.cancelJudging)
	m.HandleFunc("POST /api/judge/take-back", a.takeBackJudged)
	m.HandleFunc("GET /api/rounds", a.rounds)
	m.HandleFunc("POST /api/rounds", a.applyRound)
	m.HandleFunc("POST /api/rounds/{n}/take-back", a.takeBackRound)
	m.HandleFunc("POST /api/points/start", a.pointsToStart)
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, http.StatusNotFound, "No such endpoint") })
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch r.Method {
	case http.MethodPost, http.MethodPatch, http.MethodPut:
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			fail(w, http.StatusUnsupportedMediaType, "Send JSON with Content-Type application/json")
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	a.mux.ServeHTTP(w, r)
}

// sending hears the type of every answer, for the tests, which hold each
// to a shape the window knows, see TestMain. Nil in the app.
var sending func(reflect.Type)

func send(w http.ResponseWriter, status int, v any) {
	if sending != nil {
		sending(reflect.TypeOf(v))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// meJSON says the window is let in, always, since nothing outside the app
// reaches the API.
type meJSON struct {
	LoggedIn bool `json:"logged_in"`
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

func fail(w http.ResponseWriter, status int, msg string) {
	send(w, status, Failure{Why: msg})
}

func (a *API) internal(w http.ResponseWriter, r *http.Request, err error) {
	a.Log.Error("a request failed", "path", r.URL.Path, "error", err)
	fail(w, http.StatusInternalServerError, "Something went wrong. The app's log says what")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "The request is not valid JSON")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, http.StatusBadRequest, "The id must be a number")
		return 0, false
	}
	return id, true
}

// errNotFound ends an update that found nothing to change.
var errNotFound = errors.New("not found")

// update runs fn on the store and answers a failure: 404 for errNotFound,
// 400 for errBad, 500 for the rest. It reports whether fn succeeded.
func (a *API) update(w http.ResponseWriter, r *http.Request, fn func(d *store.Data) error) bool {
	return a.answered(w, r, a.Store.Update(fn))
}

// edit is update for a change Tim makes to what, which Undo in the Edit
// menu can take back, see store.Edit.
func (a *API) edit(w http.ResponseWriter, r *http.Request, what store.Thing, fn func(d *store.Data) error) bool {
	return a.answered(w, r, a.Store.Edit(fn, what))
}

// answered answers the failure of an update, if it failed, and reports
// whether it succeeded.
func (a *API) answered(w http.ResponseWriter, r *http.Request, err error) bool {
	var bad errBad
	switch {
	case err == nil:
		return true
	case errors.Is(err, errNotFound):
		fail(w, http.StatusNotFound, "Not found")
	case errors.As(err, &bad):
		fail(w, http.StatusBadRequest, bad.Error())
	default:
		a.internal(w, r, err)
	}
	return false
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
