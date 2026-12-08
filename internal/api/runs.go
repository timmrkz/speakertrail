package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/store"
)

// stepKind is a step of a run: a check of a search or a read of a
// profile.
type stepKind string

const (
	stepCheck stepKind = "check"
	stepRead  stepKind = "read"
)

// fixAction is the one thing that fixes what failed in a run: retire the
// search, check it again, or nothing.
type fixAction string

const (
	actionNone   fixAction = ""
	actionRetire fixAction = "retire"
	actionCheck  fixAction = "check"
)

// nowJSON is what a going run does at this moment: a check of a search
// or a read of a profile, and since when.
type nowJSON struct {
	Kind  stepKind  `json:"kind"`
	Label string    `json:"label"`
	Since time.Time `json:"since"`
}

// progressJSON says how far a going run is: the searches it asks and the
// profiles of people added from links it reads.
type progressJSON struct {
	Checks        int `json:"checks"`
	ChecksDone    int `json:"checks_done"`
	Reads         int `json:"reads"`
	ReadsDone     int `json:"reads_done"`
	ReadsExpected int `json:"reads_expected"`
	// Done and Of count the searches asked and profiles read, of all the
	// run will do, as New or Connected shows them while it goes. Of
	// counts the reads the run expects, so it does not jump back each
	// time links join it.
	Done int `json:"done"`
	Of   int `json:"of"`
	// Fraction is Done of Of, from 0 to 1, or -1 while there is nothing to
	// count, for the fill of Stop (#109).
	Fraction    float64   `json:"fraction"`
	Now         []nowJSON `json:"now"`
	SecondsLeft *int64    `json:"seconds_left"`
}

type runJSON struct {
	ID             int64         `json:"id"`
	Kind           string        `json:"kind"`
	State          string        `json:"state"`
	ReadsFailed    int           `json:"reads_failed"`
	Progress       *progressJSON `json:"progress"`
	StartedAt      time.Time     `json:"started_at"`
	FinishedAt     *time.Time    `json:"finished_at"`
	SourcesChecked int           `json:"sources_checked"`
	PeopleNew      int           `json:"people_new"`
	Errors         int           `json:"errors"`
}

// recentChecks is how many of the last checks say how long one takes.
const recentChecks = 200

func runOf(d *store.Data, r *store.Run, going int64, now, reading map[int64]time.Time) runJSON {
	out := runJSON{ID: r.ID, Kind: r.Kind, StartedAt: r.StartedAt, FinishedAt: ptrTime(r.FinishedAt), State: "finished"}
	switch {
	case r.ID == going:
		out.State, out.FinishedAt = "going", nil
	case r.Ended == "stopped":
		out.State = "stopped"
	case r.Ended == "interrupted":
		out.State = "interrupted"
	}
	seen := map[int64]bool{}
	for _, c := range r.Checks {
		seen[c.SearchID] = true
		out.PeopleNew += c.PeopleNew
		if c.Error != "" {
			out.Errors++
		}
	}
	out.SourcesChecked = len(seen)
	// A profile Exa's index does not hold yet is no failure, it says so on
	// the person.
	for _, rd := range r.Reads {
		if rd.Error != "" && rd.Error != engine.NotIndexed {
			out.ReadsFailed++
		}
	}
	for _, p := range d.People {
		// People added from links come in with the run that reads them.
		if p.FirstRunID == r.ID && p.Evidence == store.AddedByHand {
			out.PeopleNew++
		}
	}
	if out.State == "going" {
		pr := &progressJSON{Checks: len(r.Searches), ChecksDone: len(r.Checks), Reads: len(r.Links), ReadsDone: len(r.Reads), Now: []nowJSON{}}
		pr.ReadsExpected = pr.Reads
		pr.Done, pr.Of, pr.Fraction = pr.ChecksDone+pr.ReadsDone, pr.Checks+max(pr.Reads, pr.ReadsExpected), -1
		if pr.Of > 0 {
			pr.Fraction = min(1, float64(pr.Done)/float64(pr.Of))
		}
		for id, since := range now {
			label := ""
			if s := d.Search(id); s != nil {
				label = s.Query
			}
			pr.Now = append(pr.Now, nowJSON{Kind: stepCheck, Label: label, Since: since})
		}
		for id, since := range reading {
			label := ""
			if p := d.Person(id); p != nil {
				label = p.Name
			}
			pr.Now = append(pr.Now, nowJSON{Kind: stepRead, Label: label, Since: since})
		}
		slices.SortFunc(pr.Now, func(a, b nowJSON) int { return a.Since.Compare(b.Since) })
		// How long is left, from how long the last checks and reads took,
		// side by side. Nothing is said until there is something to
		// measure.
		var check, read, nc, nr int64
		for i := len(d.Runs) - 1; i >= 0 && (nc < recentChecks || nr < recentChecks); i-- {
			for j := len(d.Runs[i].Checks) - 1; j >= 0 && nc < recentChecks; j-- {
				check += d.Runs[i].Checks[j].DurationMS
				nc++
			}
			for j := len(d.Runs[i].Reads) - 1; j >= 0 && nr < recentChecks; j-- {
				read += d.Runs[i].Reads[j].DurationMS
				nr++
			}
		}
		checksLeft, readsLeft := int64(pr.Checks-pr.ChecksDone), int64(pr.Reads-pr.ReadsDone)
		if (checksLeft == 0 || nc > 0) && (readsLeft == 0 || nr > 0) {
			var ms int64
			if nc > 0 {
				ms += checksLeft * (check / nc)
			}
			if nr > 0 {
				ms += readsLeft * (read / nr)
			}
			left := ms / engine.SideBySide / 1000
			pr.SecondsLeft = &left
		}
		out.Progress = pr
	}
	return out
}

// runsJSON is the last 50 runs, newest first.
type runsJSON struct {
	Runs []runJSON `json:"runs"`
}

func (a *API) runs(w http.ResponseWriter, r *http.Request) {
	going, now := a.Engine.Going()
	reading, _ := a.Engine.Reading()
	var out runsJSON
	a.Store.Read(func(d *store.Data) {
		out.Runs = make([]runJSON, 0, len(d.Runs))
		for i := len(d.Runs) - 1; i >= 0 && len(out.Runs) < 50; i-- {
			out.Runs = append(out.Runs, runOf(d, d.Runs[i], going, now, reading))
		}
	})
	send(w, http.StatusOK, out)
}

func (a *API) currentRun(w http.ResponseWriter, r *http.Request) {
	send(w, http.StatusOK, a.RunNow())
}

// RunNow is where runs stand: the going run, or none, and how long one
// takes. GET /api/runs/current answers it, and the app sends it as the
// event run each time the going run moves on, see engine.Engine.Moved,
// so the window follows a run without asking (#109).
type RunNow struct {
	Run *runJSON `json:"run"`
	// Took is about how long a run by hand took lately, in seconds,
	// null until one finished, which Run says under the pointer.
	Took *int64 `json:"took_seconds"`
	// Seq counts every RunNow, so the window keeps the newest of an
	// answer and an event that cross on their way, or two events told
	// from two goroutines at once.
	Seq int64 `json:"seq"`
}

// RunNow says where runs stand now, from any goroutine. Each is worked
// out after the one before, so a higher Seq never says less than a
// lower one.
func (a *API) RunNow() RunNow {
	a.runMu.Lock()
	defer a.runMu.Unlock()
	a.runSeq++
	going, _ := a.Engine.Going()
	out := RunNow{Run: a.runNow(going), Seq: a.runSeq}
	a.Store.Read(func(d *store.Data) { out.Took = took(d.Runs) })
	return out
}

// lastRuns is how many of the last runs by hand say how long one takes.
const lastRuns = 5

// took is the middle of how long the last runs by hand took that ran to
// their end, in seconds, or nil when none did.
func took(runs []*store.Run) *int64 {
	var secs []int64
	for i := len(runs) - 1; i >= 0 && len(secs) < lastRuns; i-- {
		r := runs[i]
		if r.Kind == "manual" && r.Ended == "" && !r.FinishedAt.IsZero() {
			secs = append(secs, int64(r.FinishedAt.Sub(r.StartedAt).Seconds()))
		}
	}
	if len(secs) == 0 {
		return nil
	}
	slices.Sort(secs)
	mid := secs[len(secs)/2]
	return &mid
}

// runNow is the run with id as it stands now, nil when there is none.
func (a *API) runNow(id int64) *runJSON {
	going, now := a.Engine.Going()
	reading, _ := a.Engine.Reading()
	var out *runJSON
	a.Store.Read(func(d *store.Data) {
		if run := d.Run(id); run != nil {
			v := runOf(d, run, going, now, reading)
			out = &v
		}
	})
	return out
}

func (a *API) startRun(w http.ResponseWriter, r *http.Request) {
	id, started, err := a.Engine.Start("manual", 0)
	if err != nil {
		a.startFailed(w, r, err)
		return
	}
	send(w, http.StatusOK, startedJSON{RunID: id, Started: started})
}

// startedJSON is the run Run started, or the one that went already when
// Started is false.
type startedJSON struct {
	RunID   int64 `json:"run_id"`
	Started bool  `json:"started"`
}

// stoppedJSON is a run as it ended once stopped, null if it is gone.
type stoppedJSON struct {
	Run *runJSON `json:"run"`
}

func (a *API) stopRun(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if !a.Engine.Stop(id) {
		fail(w, http.StatusConflict, "That run is not going")
		return
	}
	// The run as it ended, so the window shows the app's answer rather
	// than a stopped run it made up (#108). Stop returns once the end is
	// saved.
	send(w, http.StatusOK, stoppedJSON{Run: a.runNow(id)})
}

// sourceRefJSON is the search a check asked, or the one it was since it
// was removed.
type sourceRefJSON struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Status string `json:"status"`
}

type checkJSON struct {
	ID          int           `json:"id"`
	Source      sourceRefJSON `json:"source"`
	Mode        string        `json:"mode"`
	HTTPStatus  int           `json:"http_status"`
	PeopleFound int           `json:"people_found"`
	Error       string        `json:"error"`
	DurationMS  int64         `json:"duration_ms"`
	CheckedAt   string        `json:"checked_at"`
	FetchID     *int64        `json:"fetch_id"`
}

// failureJSON is what failed in a run, in plain words, and Action the
// one thing that fixes it.
type failureJSON struct {
	What   stepKind       `json:"what"`
	Source *sourceRefJSON `json:"source"`
	Reason string         `json:"reason"`
	Action fixAction      `json:"action"`
	Count  int            `json:"count"`
	Detail string         `json:"detail"`
}

// runDetailJSON is one run with its checks and what failed in it.
type runDetailJSON struct {
	Run      runJSON       `json:"run"`
	Checks   []checkJSON   `json:"checks"`
	Failures []failureJSON `json:"failures"`
}

func (a *API) run(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	going, now := a.Engine.Going()
	reading, _ := a.Engine.Reading()
	var out *runDetailJSON
	a.Store.Read(func(d *store.Data) {
		run := d.Run(id)
		if run == nil {
			return
		}
		out = &runDetailJSON{Run: runOf(d, run, going, now, reading), Checks: []checkJSON{}, Failures: []failureJSON{}}
		for i, c := range run.Checks {
			ref := sourceRefJSON{ID: c.SearchID, Name: "a search since removed", Status: "retired"}
			if s := d.Search(c.SearchID); s != nil {
				ref.Name, ref.Status = s.Query, s.Status
			}
			status := 200
			if c.Error != "" {
				status = 0
				out.Failures = append(out.Failures, failureJSON{What: stepCheck, Source: &ref, Reason: "Exa did not answer this search",
					Action: actionCheck, Count: 1, Detail: c.Error})
			}
			out.Checks = append(out.Checks, checkJSON{ID: i + 1, Source: ref, Mode: "search", HTTPStatus: status,
				PeopleFound: c.PeopleFound, Error: c.Error, DurationMS: c.DurationMS, CheckedAt: c.At.Format(time.RFC3339)})
		}
	})
	if out == nil {
		fail(w, http.StatusNotFound, "Not found")
		return
	}
	send(w, http.StatusOK, out)
}

// settingsJSON is every setting.
type settingsJSON struct {
	Settings []store.Setting `json:"settings"`
}

func (a *API) settings(w http.ResponseWriter, r *http.Request) {
	var out settingsJSON
	out.Settings = []store.Setting{}
	a.Store.Read(func(d *store.Data) {
		out.Settings = append(out.Settings, d.AllSettings()...)
	})
	send(w, http.StatusOK, out)
}

func (a *API) patchSetting(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	// The window sends text, as Tim typed it, and Go reads it by the
	// setting's kind. A value, JSON of the setting's kind, is taken too.
	var body struct {
		Value json.RawMessage `json:"value"`
		Text  *string         `json:"text"`
	}
	if !decode(w, r, &body) {
		return
	}
	var out store.Setting
	if !a.edit(w, r, store.SettingThing(key), func(d *store.Data) error {
		if _, ok := d.Setting(key); !ok {
			return errNotFound
		}
		value := body.Value
		if body.Text != nil {
			var err error
			if value, err = store.SettingText(key, *body.Text); err != nil {
				return errBad{err}
			}
		}
		if err := d.SetSetting(key, value, a.Store.Now()); err != nil {
			return errBad{err}
		}
		out, _ = d.Setting(key)
		return nil
	}) {
		return
	}
	send(w, http.StatusOK, out)
}

// keys says which search keys are saved, never the keys themselves.
func (a *API) keys(w http.ResponseWriter, r *http.Request) {
	var used, budget int
	a.Store.Read(func(d *store.Data) {
		now := a.Store.Now()
		used, budget = d.Used(engine.Provider, now), d.Int(engine.Provider+"_monthly_searches")
	})
	send(w, http.StatusOK, keysJSON{Keys: []store.Use{{Provider: engine.Provider, Used: used, Budget: budget, Set: a.KeyStore != nil && a.KeyStore.Has()}}})
}

// keysJSON says which search keys are saved, never the keys themselves,
// and what each has used of its budget.
type keysJSON struct {
	Keys []store.Use `json:"keys"`
}

func (a *API) setKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key string `json:"key"`
	}
	if !decode(w, r, &body) {
		return
	}
	if a.KeyStore == nil {
		fail(w, http.StatusNotImplemented, "Keys cannot be saved here")
		return
	}
	if err := a.KeyStore.Set(body.Key); err != nil {
		fail(w, http.StatusBadRequest, capital(err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// removeKey deletes the saved key, which only Remove in Settings asks
// for. A save of nothing is refused instead, so it never removes it.
func (a *API) removeKey(w http.ResponseWriter, r *http.Request) {
	if a.KeyStore == nil {
		fail(w, http.StatusNotImplemented, "Keys cannot be removed here")
		return
	}
	if err := a.KeyStore.Remove(); err != nil {
		fail(w, http.StatusInternalServerError, capital(err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
