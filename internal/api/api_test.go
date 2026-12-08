package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/keys"
	"github.com/timmrkz/speakertrail/internal/search"
	"github.com/timmrkz/speakertrail/internal/store"
)

var t0 = time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)

type memKeys struct {
	mu  sync.Mutex
	key string
}

func (k *memKeys) Has() bool { k.mu.Lock(); defer k.mu.Unlock(); return k.key != "" }

// Set refuses a key of nothing, as keys.Exa does.
func (k *memKeys) Set(key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("paste the key from dashboard.exa.ai")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.key = key
	return nil
}
func (k *memKeys) Remove() error { k.mu.Lock(); defer k.mu.Unlock(); k.key = ""; return nil }

type finder struct{}

func (finder) People(ctx context.Context, query string, results int) ([]search.Profile, error) {
	return []search.Profile{{
		URL: "https://www.linkedin.com/in/lea-beispiel", Name: "Lea Beispiel", Headline: "Gründerin, Studio Beispiel",
		// With a profile text, as a search finds most, so the app waits
		// for the language model to judge her rather than cut her by the
		// fit the rubric gives.
		Text:     "# Lea Beispiel\n\nGründerin, Studio Beispiel",
		Location: "Köln, Germany", LastActive: t0.AddDate(0, -1, 0),
		Career: []search.Step{{Title: "Gründerin", Org: "Studio Beispiel", From: 2023}, {Education: true, Title: "Bachelor", Org: "Universität zu Köln", From: 2019, To: 2022}},
	}}, nil
}

// ProfileByName finds nobody by name.
func (finder) ProfileByName(context.Context, string) (search.Profile, error) {
	return search.Profile{}, search.ErrNotIndexed
}

// Profile reads one invented profile, and no other link is in the index.
func (finder) Profile(ctx context.Context, link string) (search.Profile, error) {
	if link != "https://www.linkedin.com/in/ida-probe" {
		return search.Profile{}, search.ErrNotIndexed
	}
	return search.Profile{
		URL: link, Name: "Ida Probe", Headline: "Inhaberin, Probe Studio", Location: "Essen, Germany", LastActive: t0.AddDate(0, -1, 0),
		Text: "Ida Probe\nInhaberin, Probe Studio",
	}, nil
}

func newAPI(t *testing.T) (*API, *store.Store, *engine.Engine) {
	t.Helper()
	st, err := store.Open(t.TempDir(), func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	keys := &memKeys{key: "invented"}
	e := &engine.Engine{Store: st, Finder: func() (engine.Finder, error) {
		if !keys.Has() {
			return nil, engine.ErrNoKey
		}
		return finder{}, nil
	}}
	return New(st, e, keys, nil), st, e
}

func call(t *testing.T, h http.Handler, method, path, body string, out any) int {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil && rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v in %s", method, path, err, rec.Body)
		}
	}
	return rec.Code
}

func TestARunFromStartToPeople(t *testing.T) {
	a, st, e := newAPI(t)
	var added searchJSON
	if code := call(t, a, "POST", "/api/sources", `{"query":"Gründerin Köln","kind":"profile_search"}`, &added); code != http.StatusCreated {
		t.Fatalf("add: %d", code)
	}
	if added.Query != "Gründerin Köln" || added.City != "Köln" || added.Health != "never" {
		t.Errorf("added = %+v", added)
	}
	if code := call(t, a, "POST", "/api/sources", `{"query":"gründerin köln"}`, nil); code != http.StatusConflict {
		t.Errorf("the same search again: %d", code)
	}

	var started struct {
		RunID   int64 `json:"run_id"`
		Started bool  `json:"started"`
	}
	if code := call(t, a, "POST", "/api/runs", `{}`, &started); code != http.StatusOK || !started.Started {
		t.Fatalf("start: %d %+v", code, started)
	}
	e.Wait()
	var current struct{ Run *runJSON }
	call(t, a, "GET", "/api/runs/current", "", &current)
	if current.Run != nil {
		t.Errorf("a run still goes: %+v", current.Run)
	}
	var run struct {
		Run    runJSON
		Checks []checkJSON
	}
	if code := call(t, a, "GET", "/api/runs/"+itoa(started.RunID), "", &run); code != http.StatusOK {
		t.Fatalf("run: %d", code)
	}
	if run.Run.State != "finished" || run.Run.PeopleNew != 1 || run.Run.SourcesChecked != 1 || len(run.Checks) != 1 {
		t.Errorf("run = %+v", run)
	}

	var people struct {
		People []personJSON
		Counts map[string]int
	}
	// People opens on New, which says how many days ago each came in.
	call(t, a, "GET", "/api/people", "", &people)
	if len(people.People) != 1 || people.Counts["connected"] != 0 || people.Counts["new"] != 1 || len(people.Counts) != 4 {
		t.Fatalf("people = %+v", people)
	}
	if day := people.People[0].Day; day == nil || *day != 0 {
		t.Errorf("found today, on day %v", day)
	}
	// About how old she is comes from the app, as the fit counts it.
	if l := people.People[0].LinkedIn; l == nil || l.Age == nil || *l.Age != t0.Year()-*l.BornAbout {
		t.Errorf("linkedin = %+v", l)
	}
	// The run that found them says so, so People marks them as its own.
	if got := people.People[0].RunID; got != started.RunID {
		t.Errorf("found by run %d, says run %d", started.RunID, got)
	}
	p := people.People[0]
	if p.Name != "Lea Beispiel" || p.LinkedIn == nil || p.LinkedIn.BornAbout == nil || len(p.Profiles) != 1 {
		t.Errorf("person = %+v", p)
	}

	// New has no cutoff in days, so there is no setting for one (Tim, 6
	// December 2026).
	if code := call(t, a, "PATCH", "/api/settings/new_days", `{"value":3}`, nil); code == http.StatusOK {
		t.Errorf("new_days is a setting still: %d", code)
	}
	if code := call(t, a, "PATCH", "/api/settings/profile_search_check_days", `{"value":2.5}`, nil); code != http.StatusBadRequest {
		t.Errorf("a part of a day: %d", code)
	}

	var detail personDetail
	if code := call(t, a, "PATCH", "/api/people/"+itoa(p.ID), `{"connected":true,"notes":"Ask about the studio"}`, &detail); code != http.StatusOK {
		t.Fatalf("connect: %d", code)
	}
	if !detail.Connected || detail.Notes != "Ask about the studio" || len(detail.Sightings) != 1 || detail.Sightings[0].Source != "Gründerin Köln" {
		t.Errorf("detail = %+v", detail)
	}
	// The fit is its parts, the same in the list and on the person.
	sum := 0
	for _, part := range detail.FitParts {
		sum += part.Points
	}
	if len(detail.FitParts) != 4 || detail.FitScore != sum || p.FitScore != sum || sum <= 0 {
		t.Errorf("fit %d in the list, %d on the person, parts %+v", p.FitScore, detail.FitScore, detail.FitParts)
	}
	// Connecting keeps her fit and place, first of one, and Searches says
	// so in its line.
	st.Read(func(d *store.Data) {
		if q := d.Person(p.ID); q.ConnectedPlace != 1 || q.ConnectedFit != sum {
			t.Errorf("connected at place %d with %d, want 1 with %d", q.ConnectedPlace, q.ConnectedFit, sum)
		}
	})
	var line struct{ Top struct{ Of, Last, Top int } }
	if call(t, a, "GET", "/api/sources?kind=profile_search", "", &line); line.Top.Of != 20 || line.Top.Last != 1 || line.Top.Top != 1 {
		t.Errorf("the line on Searches reads %+v", line.Top)
	}
	// Connected, she leaves New for Connected.
	call(t, a, "GET", "/api/people?filter=new", "", &people)
	if len(people.People) != 0 || people.Counts["new"] != 0 || people.Counts["connected"] != 1 {
		t.Errorf("people once connected = %+v", people)
	}
	call(t, a, "GET", "/api/people?filter=connected", "", &people)
	if len(people.People) != 1 || people.People[0].ID != p.ID || people.People[0].Day != nil {
		t.Errorf("connected = %+v", people)
	}
	if code := call(t, a, "PATCH", "/api/people/"+itoa(p.ID), `{"connected":"maybe"}`, nil); code != http.StatusBadRequest {
		t.Errorf("connected that is no yes or no: %d", code)
	}
	if code := call(t, a, "PATCH", "/api/people/999", `{"connected":true}`, nil); code != http.StatusNotFound {
		t.Errorf("nobody: %d", code)
	}
	// Not connected and her profile rejected, she is only under Rejected.
	call(t, a, "PATCH", "/api/people/"+itoa(p.ID), `{"connected":false}`, nil)
	if code := call(t, a, "PATCH", "/api/profiles/"+itoa(p.ID), `{"review":"rejected"}`, nil); code != http.StatusNoContent {
		t.Fatalf("reject: %d", code)
	}
	call(t, a, "GET", "/api/people?filter=rejected", "", &people)
	if len(people.People) != 1 || people.People[0].ID != p.ID || people.Counts["new"] != 0 || people.Counts["connected"] != 0 || people.Counts["rejected"] != 1 {
		t.Errorf("people once rejected = %+v", people)
	}
	call(t, a, "PATCH", "/api/profiles/"+itoa(p.ID), `{"review":"confirmed"}`, nil)
	// Snoozed for six months, she is only under Snoozed, with the day she
	// comes back. Brought back, she is under New and marked back.
	if code := call(t, a, "PATCH", "/api/people/"+itoa(p.ID), `{"snooze_months":5}`, nil); code != http.StatusBadRequest {
		t.Errorf("snoozed for 5 months: %d", code)
	}
	if code := call(t, a, "PATCH", "/api/people/"+itoa(p.ID), `{"snooze_months":6}`, &detail); code != http.StatusOK {
		t.Fatalf("snooze: %d", code)
	}
	if detail.SnoozedUntil == nil || !detail.SnoozedUntil.Equal(t0.AddDate(0, 6, 0)) || detail.Back {
		t.Errorf("snoozed until %v, back %v", detail.SnoozedUntil, detail.Back)
	}
	call(t, a, "GET", "/api/people?filter=snoozed", "", &people)
	if len(people.People) != 1 || people.People[0].SnoozedUntil == nil || people.Counts["new"] != 0 || people.Counts["snoozed"] != 1 {
		t.Errorf("people once snoozed = %+v", people)
	}
	call(t, a, "PATCH", "/api/people/"+itoa(p.ID), `{"snooze_months":0}`, &detail)
	call(t, a, "GET", "/api/people?filter=new", "", &people)
	if detail.SnoozedUntil != nil || len(people.People) != 1 || !people.People[0].Back || people.Counts["snoozed"] != 0 || people.Counts["new"] != 1 {
		t.Errorf("people brought back = %+v", people)
	}
	call(t, a, "PATCH", "/api/people/"+itoa(p.ID), `{"connected":true}`, nil)

	var searches struct{ Sources []searchJSON }
	call(t, a, "GET", "/api/sources?kind=profile_search", "", &searches)
	if len(searches.Sources) != 1 || searches.Sources[0].People != 1 || searches.Sources[0].PeopleConnected != 1 || searches.Sources[0].Status != "active" {
		t.Errorf("searches = %+v", searches)
	}
}

func TestPauseAndResume(t *testing.T) {
	a, _, _ := newAPI(t)
	var s searchJSON
	call(t, a, "POST", "/api/sources", `{"query":"Yogalehrerin Bonn","kind":"profile_search"}`, &s)
	call(t, a, "PATCH", "/api/sources/"+itoa(s.ID), `{"paused":true}`, &s)
	if s.Status != "retired" {
		t.Errorf("paused: %s", s.Status)
	}
	if code := call(t, a, "POST", "/api/runs", `{}`, nil); code != http.StatusConflict {
		t.Errorf("a run with every search paused: %d", code)
	}
	call(t, a, "PATCH", "/api/sources/"+itoa(s.ID), `{"paused":false}`, &s)
	if s.Status != "candidate" {
		t.Errorf("resumed: %s", s.Status)
	}
}

// Issue #106: Searches draws the list as the server sends it, in the
// order runs take the searches, with the counts of the line above it, and
// only those that hold the words looked for.
func TestSearchesComeInTheOrderRunsTakeThem(t *testing.T) {
	a, _, _ := newAPI(t)
	add := func(query string) searchJSON {
		var s searchJSON
		if code := call(t, a, "POST", "/api/sources", `{"query":"`+query+`"}`, &s); code != http.StatusCreated {
			t.Fatalf("add %s: %d", query, code)
		}
		return s
	}
	first := add("Yogalehrerin Bonn")
	add("Tanzschule Essen")
	add("Coach Köln")
	call(t, a, "PATCH", "/api/sources/"+itoa(first.ID), `{"paused":true}`, nil)

	type answer struct {
		Sources          []searchJSON
		All              int
		LedToConnections int `json:"led_to_connections"`
		Paused           int
	}
	var all answer
	call(t, a, "GET", "/api/sources?kind=profile_search", "", &all)
	var got []string
	for _, s := range all.Sources {
		got = append(got, s.Query)
	}
	// None ran, so the older first, and the paused one last.
	if want := "[Tanzschule Essen Coach Köln Yogalehrerin Bonn]"; fmt.Sprint(got) != want {
		t.Errorf("order %v, want %s", got, want)
	}
	if all.All != 3 || all.Paused != 1 || all.LedToConnections != 0 {
		t.Errorf("counts %+v", all)
	}
	var found answer
	call(t, a, "GET", "/api/sources?kind=profile_search&q=k%C3%B6ln", "", &found)
	if len(found.Sources) != 1 || found.Sources[0].Query != "Coach Köln" || found.All != 3 || found.Paused != 1 {
		t.Errorf("looking for köln: %+v", found)
	}
}

func TestSettingsAndKeys(t *testing.T) {
	a, _, _ := newAPI(t)
	var set store.Setting
	if code := call(t, a, "PATCH", "/api/settings/profile_searches_per_run", `{"value":5}`, &set); code != http.StatusOK || string(set.Value) != "5" {
		t.Errorf("set: %d %s", code, set.Value)
	}
	if code := call(t, a, "PATCH", "/api/settings/profile_searches_per_run", `{"value":"many"}`, nil); code != http.StatusBadRequest {
		t.Errorf("text for a number: %d", code)
	}
	if code := call(t, a, "PATCH", "/api/settings/nothing_like_it", `{"value":1}`, nil); code != http.StatusNotFound {
		t.Errorf("unknown setting: %d", code)
	}
	var keys struct{ Keys []store.Use }
	call(t, a, "GET", "/api/keys", "", &keys)
	if len(keys.Keys) != 1 || !keys.Keys[0].Set || keys.Keys[0].Budget != 1000 {
		t.Errorf("keys = %+v", keys)
	}
	for _, blank := range []string{`""`, `"   "`} {
		var refused struct{ Error string }
		if code := call(t, a, "PUT", "/api/keys/exa", `{"key":`+blank+`}`, &refused); code != http.StatusBadRequest || refused.Error != "Paste the key from dashboard.exa.ai" || !a.KeyStore.Has() {
			t.Errorf("save %s: %d %q, key kept %v", blank, code, refused.Error, a.KeyStore.Has())
		}
	}
	if code := call(t, a, "DELETE", "/api/keys/exa", "", nil); code != http.StatusNoContent || a.KeyStore.Has() {
		t.Errorf("remove the key: %d, still there %v", code, a.KeyStore.Has())
	}
	if code := call(t, a, "POST", "/api/runs", `{}`, nil); code != http.StatusConflict {
		t.Errorf("a run without a key: %d", code)
	}
}

// A run whose key could not be read is refused with why, the way a run
// without a key is, never as something gone wrong inside.
func TestARunWhoseKeyCouldNotBeReadSaysWhy(t *testing.T) {
	a, _, e := newAPI(t)
	call(t, a, "POST", "/api/sources", `{"query":"Yogalehrerin Bonn","kind":"profile_search"}`, nil)
	e.Finder = func() (engine.Finder, error) {
		return nil, keys.ErrUnreadable
	}
	var refused struct{ Error string }
	want := "The Exa key's file could not be read. Save the key again in Settings"
	if code := call(t, a, "POST", "/api/runs", `{}`, &refused); code != http.StatusConflict || refused.Error != want {
		t.Errorf("%d %q, want %q", code, refused.Error, want)
	}
}

func TestOnlyJSONChangesAnything(t *testing.T) {
	a, _, _ := newAPI(t)
	req := httptest.NewRequest("POST", "/api/runs", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("code %d", rec.Code)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestExclusions(t *testing.T) {
	a, _, _ := newAPI(t)
	var list exclusionsJSON
	if code := call(t, a, "GET", "/api/exclusions", "", &list); code != http.StatusOK || len(list.Exclusions) != 6 || list.Exclusions[0].Phrase != "LinkedIn" {
		t.Fatalf("the starting exclusions: %d %+v", code, list)
	}
	if code := call(t, a, "POST", "/api/exclusions", `{"phrase":"  Business   Coach "}`, &list); code != http.StatusCreated || len(list.Exclusions) != 7 || list.Exclusions[0].Phrase != "Business Coach" || list.Exclusions[0].People != 0 {
		t.Fatalf("added: %d %+v", code, list)
	}
	x := list.Exclusions[0]
	if code := call(t, a, "POST", "/api/exclusions", `{"phrase":"business coach"}`, nil); code != http.StatusConflict {
		t.Errorf("the same phrase again: %d", code)
	}
	if code := call(t, a, "POST", "/api/exclusions", `{"phrase":"--"}`, nil); code != http.StatusBadRequest {
		t.Errorf("a phrase without a word: %d", code)
	}
	if code := call(t, a, "DELETE", "/api/exclusions/"+itoa(x.ID), "", &list); code != http.StatusOK || len(list.Exclusions) != 6 || list.Exclusions[0].Phrase != "LinkedIn" {
		t.Errorf("delete: %d %+v", code, list)
	}
	if code := call(t, a, "DELETE", "/api/exclusions/"+itoa(x.ID), "", nil); code != http.StatusNotFound {
		t.Errorf("delete again: %d", code)
	}
}

// The window showed exclusions in its own order after adding one, so one
// that starts with an umlaut jumped on the next load, and kept the old
// counts after adding or removing one, though a person counts for the
// first exclusion that matches, issue #105. Adding and removing now
// answer the list in German order, Ä with the A, with the counts and how
// many people all of them hide.
func TestExclusionsAnswerTheirOrderAndCounts(t *testing.T) {
	a, st, _ := newAPI(t)
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Coach Köln", 0, t0)
		d.AddFound(store.Found{URL: "https://www.linkedin.com/in/ida-beispiel", Name: "Ida Beispiel", Headline: "Online Marketing Coach"}, s, 1, t0)
		d.AddFound(store.Found{URL: "https://www.linkedin.com/in/ole-beispiel", Name: "Ole Beispiel", Headline: "Ärztin und Coach"}, s, 1, t0)
		return nil
	})
	var list exclusionsJSON
	phrases := func() string {
		var out []string
		for _, x := range list.Exclusions {
			out = append(out, fmt.Sprintf("%s %d", x.Phrase, x.People))
		}
		return fmt.Sprintf("%s, hiding %d", strings.Join(out, ", "), list.Hiding)
	}
	want := func(step, says string) {
		t.Helper()
		if got := phrases(); got != says {
			t.Errorf("%s: %s, want %s", step, got, says)
		}
	}
	call(t, a, "GET", "/api/exclusions", "", &list)
	want("at the start", "LinkedIn 0, Online Marketing 1, Performance Marketing 0, Personal Branding 0, Sichtbarkeit 0, Social Media Marketing 0, hiding 1")
	call(t, a, "POST", "/api/exclusions", `{"phrase":"Coach"}`, &list)
	want("Coach added", "Coach 2, LinkedIn 0, Online Marketing 0, Performance Marketing 0, Personal Branding 0, Sichtbarkeit 0, Social Media Marketing 0, hiding 2")
	coach := list.Exclusions[0].ID
	call(t, a, "POST", "/api/exclusions", `{"phrase":"Ärztin"}`, &list)
	want("Ärztin added", "Ärztin 1, Coach 1, LinkedIn 0, Online Marketing 0, Performance Marketing 0, Personal Branding 0, Sichtbarkeit 0, Social Media Marketing 0, hiding 2")
	var again exclusionsJSON
	call(t, a, "GET", "/api/exclusions", "", &again)
	if fmt.Sprint(again) != fmt.Sprint(list) {
		t.Errorf("a reload gave %+v, want what adding answered, %+v", again, list)
	}
	call(t, a, "DELETE", "/api/exclusions/"+itoa(coach), "", &list)
	want("Coach removed", "Ärztin 1, LinkedIn 0, Online Marketing 1, Performance Marketing 0, Personal Branding 0, Sichtbarkeit 0, Social Media Marketing 0, hiding 2")

	// Several at once, as Tim's clicks and a run may come together.
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			var got exclusionsJSON
			if code := call(t, a, "POST", "/api/exclusions", fmt.Sprintf(`{"phrase":"Ölmalerei %d"}`, i), &got); code != http.StatusCreated {
				t.Errorf("adding %d: %d", i, code)
			}
			call(t, a, "GET", "/api/exclusions", "", &got)
		})
	}
	wg.Wait()
	call(t, a, "GET", "/api/exclusions", "", &list)
	if len(list.Exclusions) != 13 || list.Exclusions[2].Phrase != "Ölmalerei 0" || list.Exclusions[7].Phrase != "Ölmalerei 5" {
		t.Errorf("after six at once: %s", phrases())
	}
}

// The counts in Judge's title are of New as it shows without words,
// which Judge goes down, whatever a search shows. New holds whom a search
// found a month ago too, with their day, and words find them under New,
// without a day.
func TestJudgeCountsAreNewsWithoutWords(t *testing.T) {
	a, st, _ := newAPI(t)
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		d.AddFound(store.Found{URL: "https://www.linkedin.com/in/probe-alt", Name: "Probe Altfund", Headline: "Inhaberin, Probe Keramik",
			City: "Köln", BornAbout: 2000, AgeReason: "Bachelor", Text: "# Probe Altfund\n\nKeramik."}, s, 0, t0.AddDate(0, -1, 0))
		d.AddFound(store.Found{URL: "https://www.linkedin.com/in/probe-other", Name: "Probe Anders", Headline: "Inhaberin, Probe Atelier",
			City: "Köln", BornAbout: 2000, AgeReason: "Bachelor", Text: "# Probe Anders\n\nAtelier."}, s, 0, t0)
		return nil
	})
	type peopleJSON struct {
		People []personJSON
		Filter string    `json:"filter"`
		Judge  judgeJSON `json:"judge"`
	}
	var people peopleJSON
	call(t, a, "GET", "/api/people?filter=new", "", &people)
	if people.Filter != "new" || people.Judge != (judgeJSON{List: "new", Total: 2, First: 2}) || len(people.People) != 2 || people.People[1].Name != "Probe Altfund" ||
		people.People[1].Day == nil || *people.People[1].Day < 28 {
		t.Errorf("on New: %+v", people)
	}
	people = peopleJSON{}
	call(t, a, "GET", "/api/people?filter=new&q=Altfund&first=true", "", &people)
	if people.Filter != "new" || people.Judge.Total != 2 || len(people.People) != 1 || people.People[0].Day != nil {
		t.Errorf("with words: %+v", people)
	}
	// Judge counts the list Tim is on: Rejected under Rejected, New under
	// any other. Tim, 8 December 2026: "So where does the one hundred
	// ninety one come from?"
	for filter, want := range map[string]judgeJSON{"rejected": {List: "rejected"}, "connected": {List: "new", Total: 2, First: 2}} {
		people = peopleJSON{}
		call(t, a, "GET", "/api/people?filter="+filter, "", &people)
		if people.Judge != want {
			t.Errorf("Judge under %s: %+v, want %+v", filter, people.Judge, want)
		}
	}
}

// Stop answers the run as it ended, so the window shows the app's answer
// rather than a stopped run it made up (#108).
func TestStopAnswersTheStoppedRun(t *testing.T) {
	a, e, f, _ := newDraftingAPI(t)
	if code := call(t, a, "POST", "/api/people", `{"text":"https://www.linkedin.com/in/ida-probe"}`, nil); code != http.StatusOK {
		t.Fatalf("add: %d", code)
	}
	id, _ := e.Going()
	if id == 0 {
		t.Fatal("the links started no run")
	}
	// How far it is comes from the app, the fill of Stop and the count New
	// or Connected shows (#109).
	var current struct{ Run *runJSON }
	call(t, a, "GET", "/api/runs/current", "", &current)
	if p := current.Run.Progress; p == nil || p.Done != 0 || p.Of != 1 || p.Fraction != 0 {
		t.Errorf("the run going reads one profile, and says %+v", p)
	}
	var stopped struct{ Run *runJSON }
	if code := call(t, a, "POST", "/api/runs/"+itoa(id)+"/stop", `{}`, &stopped); code != http.StatusOK {
		t.Fatalf("stop: %d", code)
	}
	if r := stopped.Run; r == nil || r.ID != id || r.State != "stopped" || r.FinishedAt == nil {
		t.Errorf("stop answered %+v", r)
	}
	close(f.gate)
	if code := call(t, a, "POST", "/api/runs/"+itoa(id)+"/stop", `{}`, nil); code != http.StatusConflict {
		t.Errorf("stop of a run that ended: %d", code)
	}
}

// How long a run takes, which Run says under the pointer, is measured
// from the last runs by hand that ran to their end, never guessed
// (#109). One stopped, or another kind, says nothing about it.
func TestHowLongARunTakesIsMeasured(t *testing.T) {
	run := func(kind, ended string, secs int) *store.Run {
		return &store.Run{Kind: kind, Ended: ended, StartedAt: t0, FinishedAt: t0.Add(time.Duration(secs) * time.Second)}
	}
	if got := took(nil); got != nil {
		t.Errorf("with no run, %d s", *got)
	}
	if got := took([]*store.Run{run("add", "", 9), run("manual", "stopped", 3)}); got != nil {
		t.Errorf("with no run by hand to its end, %d s", *got)
	}
	runs := []*store.Run{run("manual", "", 600), run("manual", "", 40), run("manual", "", 50), run("add", "", 5),
		run("manual", "", 60), run("manual", "stopped", 1), run("manual", "", 70), run("manual", "", 45)}
	if got := took(runs); got == nil || *got != 50 {
		t.Errorf("the last five took 40, 50, 60, 70 and 45 s, and it says %v", got)
	}
	a, _, _ := newAPI(t)
	var current struct {
		Took *int64 `json:"took_seconds"`
	}
	call(t, a, "GET", "/api/runs/current", "", &current)
	if current.Took != nil {
		t.Errorf("before any run, %d s", *current.Took)
	}
}

// The window sends a setting as Tim typed it and shows what Go says, so
// a number with a comma, a word for a number and the kind and part of
// Settings each setting has are Go's alone (#109).
func TestASettingIsReadAsTyped(t *testing.T) {
	a, _, _ := newAPI(t)
	var set store.Setting
	if code := call(t, a, "PATCH", "/api/settings/profile_searches_per_run", `{"text":" 12 "}`, &set); code != http.StatusOK || string(set.Value) != "12" || set.Kind != "number" || set.Group != store.GroupSearches {
		t.Errorf("12: %d %+v", code, set)
	}
	var refused struct{ Error string }
	if code := call(t, a, "PATCH", "/api/settings/profile_searches_per_run", `{"text":"1,5"}`, &refused); code != http.StatusBadRequest || refused.Error != "profile_searches_per_run takes a whole number" {
		t.Errorf("1,5: %d %q", code, refused.Error)
	}
	if code := call(t, a, "PATCH", "/api/settings/profile_searches_per_run", `{"text":"many"}`, &refused); code != http.StatusBadRequest || refused.Error != "profile_searches_per_run takes a number" {
		t.Errorf("many: %d %q", code, refused.Error)
	}
	if code := call(t, a, "PATCH", "/api/settings/home_city", `{"text":"Bonn"}`, &set); code != http.StatusOK || string(set.Value) != `"Bonn"` || set.Kind != "text" {
		t.Errorf("Bonn: %d %+v", code, set)
	}
	var all struct{ Settings []store.Setting }
	call(t, a, "GET", "/api/settings", "", &all)
	groups := map[string]string{}
	for _, s := range all.Settings {
		groups[s.Key] = s.Group
	}
	if groups[store.FirstMessagePrompt] != store.GroupDrafts || groups[store.JudgeBrief] != store.GroupJudging || groups["probation_weeks"] != store.GroupSearches {
		t.Errorf("groups %v", groups)
	}
}

// A new part is named as Tim typed it, and Go says what is wrong with the
// name: none at all, or one a part has already, whose variations stay.
func TestAPartIsAddedByTheNameTyped(t *testing.T) {
	a, _, _ := newAPI(t)
	var added struct {
		Parts []struct {
			Name       string
			Variations []string
		}
		Added string
	}
	if code := call(t, a, "POST", "/api/template/parts", `{"name":"  wave "}`, &added); code != http.StatusOK || added.Added != "wave" ||
		added.Parts[len(added.Parts)-1].Name != "wave" || len(added.Parts[len(added.Parts)-1].Variations) != 1 {
		t.Fatalf("wave: %d %+v", code, added)
	}
	var refused struct{ Error string }
	if code := call(t, a, "POST", "/api/template/parts", `{"name":"  "}`, &refused); code != http.StatusBadRequest || refused.Error != "Name the part, like wave. Then use it as #wave# in another part." {
		t.Errorf("no name: %d %q", code, refused.Error)
	}
	var before struct {
		Parts []struct {
			Name       string
			Variations []string
		}
	}
	call(t, a, "GET", "/api/template", "", &before)
	if code := call(t, a, "POST", "/api/template/parts", `{"name":"origin"}`, &refused); code != http.StatusBadRequest || refused.Error != "There is a part named origin already." {
		t.Errorf("origin again: %d %q", code, refused.Error)
	}
	var after struct {
		Parts []struct {
			Name       string
			Variations []string
		}
	}
	call(t, a, "GET", "/api/template", "", &after)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("adding origin again changed the template")
	}
}

// An exclusion is sent as typed, and the answer says the phrase as kept,
// which the window's toast names.
func TestAnExclusionSaysThePhraseItKept(t *testing.T) {
	a, _, _ := newAPI(t)
	var added struct{ Added string }
	if code := call(t, a, "POST", "/api/exclusions", `{"phrase":"  Töpfern   Lernen "}`, &added); code != http.StatusCreated || added.Added != "Töpfern Lernen" {
		t.Errorf("%d %q", code, added.Added)
	}
	var refused struct{ Error string }
	if code := call(t, a, "POST", "/api/exclusions", `{"phrase":"   "}`, &refused); code != http.StatusBadRequest || refused.Error != "Enter a word or phrase, like Online Marketing" {
		t.Errorf("blank: %d %q", code, refused.Error)
	}
}

// into keeps the answer of a call in out, and gives the call's error, so
// a test reads `if err := into(&p)(a.Person(id)); err != nil`.
func into[T any](out *T) func(T, error) error {
	return func(v T, err error) error {
		if err == nil {
			*out = v
		}
		return err
	}
}
