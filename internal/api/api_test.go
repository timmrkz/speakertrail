package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/keys"
	"github.com/timmrkz/speakertrail/internal/rubric"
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

func TestARunFromStartToPeople(t *testing.T) {
	a, st, e := newAPI(t)
	var added Source
	if err := into(&added)(a.AddSearch("Gründerin Köln")); err != nil {
		t.Fatalf("add: %v", err)
	}
	if added.Query != "Gründerin Köln" || added.City != "Köln" || added.Health != "never" {
		t.Errorf("added = %+v", added)
	}
	if _, err := a.AddSearch("gründerin köln"); !Refused(err) {
		t.Errorf("the same search again: %v", err)
	}

	var started struct {
		RunID   int64 `json:"run_id"`
		Started bool  `json:"started"`
	}
	if err := into(&started)(a.StartRun()); err != nil || !started.Started {
		t.Fatalf("start: %v %+v", err, started)
	}
	e.Wait()
	var current struct{ Run *Run }
	into(&current)(a.RunNow(), nil)
	if current.Run != nil {
		t.Errorf("a run still goes: %+v", current.Run)
	}
	var run struct {
		Run    Run
		Checks []Check
	}
	if err := into(&run)(a.Run(started.RunID)); err != nil {
		t.Fatalf("run: %v", err)
	}
	if run.Run.State != "finished" || run.Run.PeopleNew != 1 || run.Run.SourcesChecked != 1 || len(run.Checks) != 1 {
		t.Errorf("run = %+v", run)
	}

	var people struct {
		People []Person
		Counts map[string]int
	}
	// People opens on New, which says how many days ago each came in.
	into(&people)(a.People(PeopleQuery{}))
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
	if _, err := a.PatchSetting("new_days", "3"); err == nil {
		t.Error("new_days is a setting still")
	}
	if _, err := a.PatchSetting("profile_search_check_days", "2.5"); !Refused(err) {
		t.Errorf("a part of a day: %v", err)
	}

	var detail PersonDetail
	if err := into(&detail)(a.PatchPerson(p.ID, PersonPatch{Notes: ptr("Ask about the studio"), Connected: ptr(true)})); err != nil {
		t.Fatalf("connect: %v", err)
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
	if want := rubric.LevelOf(sum); p.FitLevel != want || detail.FitLevel != want {
		t.Errorf("a fit of %d is %q in the list and %q on the person, want %q", sum, p.FitLevel, detail.FitLevel, want)
	}
	// Connecting keeps her fit and place, first of one, and Searches says
	// so in its line.
	st.Read(func(d *store.Data) {
		if q := d.Person(p.ID); q.ConnectedPlace != 1 || q.ConnectedFit != sum {
			t.Errorf("connected at place %d with %d, want 1 with %d", q.ConnectedPlace, q.ConnectedFit, sum)
		}
	})
	var line struct{ Top struct{ Of, Last, Top int } }
	if into(&line)(a.Searches(""), nil); line.Top.Of != 20 || line.Top.Last != 1 || line.Top.Top != 1 {
		t.Errorf("the line on Searches reads %+v", line.Top)
	}
	// Connected, she leaves New for Connected.
	into(&people)(a.People(PeopleQuery{Filter: "new"}))
	if len(people.People) != 0 || people.Counts["new"] != 0 || people.Counts["connected"] != 1 {
		t.Errorf("people once connected = %+v", people)
	}
	into(&people)(a.People(PeopleQuery{Filter: "connected"}))
	if len(people.People) != 1 || people.People[0].ID != p.ID || people.People[0].Day != nil {
		t.Errorf("connected = %+v", people)
	}
	if _, err := a.PatchPerson(999, PersonPatch{Connected: ptr(true)}); !Missing(err) {
		t.Errorf("nobody: %v", err)
	}
	// Not connected and her profile rejected, she is only under Rejected.
	a.PatchPerson(p.ID, PersonPatch{Connected: ptr(false)})
	if err := a.PatchProfile(p.ID, "rejected"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	into(&people)(a.People(PeopleQuery{Filter: "rejected"}))
	if len(people.People) != 1 || people.People[0].ID != p.ID || people.Counts["new"] != 0 || people.Counts["connected"] != 0 || people.Counts["rejected"] != 1 {
		t.Errorf("people once rejected = %+v", people)
	}
	a.PatchProfile(p.ID, "confirmed")
	// Snoozed for six months, she is only under Snoozed, with the day she
	// comes back. Brought back, she is under New and marked back.
	if _, err := a.PatchPerson(p.ID, PersonPatch{SnoozeMonths: ptr(5)}); !Refused(err) {
		t.Errorf("snoozed for 5 months: %v", err)
	}
	if err := into(&detail)(a.PatchPerson(p.ID, PersonPatch{SnoozeMonths: ptr(6)})); err != nil {
		t.Fatalf("snooze: %v", err)
	}
	if detail.SnoozedUntil == nil || !detail.SnoozedUntil.Equal(t0.AddDate(0, 6, 0)) || detail.Back {
		t.Errorf("snoozed until %v, back %v", detail.SnoozedUntil, detail.Back)
	}
	into(&people)(a.People(PeopleQuery{Filter: "snoozed"}))
	if len(people.People) != 1 || people.People[0].SnoozedUntil == nil || people.Counts["new"] != 0 || people.Counts["snoozed"] != 1 {
		t.Errorf("people once snoozed = %+v", people)
	}
	into(&detail)(a.PatchPerson(p.ID, PersonPatch{SnoozeMonths: ptr(0)}))
	into(&people)(a.People(PeopleQuery{Filter: "new"}))
	if detail.SnoozedUntil != nil || len(people.People) != 1 || !people.People[0].Back || people.Counts["snoozed"] != 0 || people.Counts["new"] != 1 {
		t.Errorf("people brought back = %+v", people)
	}
	a.PatchPerson(p.ID, PersonPatch{Connected: ptr(true)})

	var searches struct{ Sources []Source }
	into(&searches)(a.Searches(""), nil)
	if len(searches.Sources) != 1 || searches.Sources[0].People != 1 || searches.Sources[0].PeopleConnected != 1 || searches.Sources[0].Status != "active" {
		t.Errorf("searches = %+v", searches)
	}
}

func TestPauseAndResume(t *testing.T) {
	a, _, _ := newAPI(t)
	var s Source
	into(&s)(a.AddSearch("Yogalehrerin Bonn"))
	into(&s)(a.PatchSearch(s.ID, SearchPatch{Paused: ptr(true)}))
	if s.Status != "retired" {
		t.Errorf("paused: %s", s.Status)
	}
	if _, err := a.StartRun(); !Refused(err) {
		t.Errorf("a run with every search paused: %v", err)
	}
	into(&s)(a.PatchSearch(s.ID, SearchPatch{Paused: ptr(false)}))
	if s.Status != "candidate" {
		t.Errorf("resumed: %s", s.Status)
	}
}

// Issue #106: Searches draws the list as the server sends it, in the
// order runs take the searches, with the counts of the line above it, and
// only those that hold the words looked for.
func TestSearchesComeInTheOrderRunsTakeThem(t *testing.T) {
	a, _, _ := newAPI(t)
	add := func(query string) Source {
		var s Source
		if err := into(&s)(a.AddSearch(query)); err != nil {
			t.Fatalf("add %s: %v", query, err)
		}
		return s
	}
	first := add("Yogalehrerin Bonn")
	add("Tanzschule Essen")
	add("Coach Köln")
	a.PatchSearch(first.ID, SearchPatch{Paused: ptr(true)})

	type answer struct {
		Sources          []Source
		All              int
		LedToConnections int `json:"led_to_connections"`
		Paused           int
	}
	var all answer
	into(&all)(a.Searches(""), nil)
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
	into(&found)(a.Searches("köln"), nil)
	if len(found.Sources) != 1 || found.Sources[0].Query != "Coach Köln" || found.All != 3 || found.Paused != 1 {
		t.Errorf("looking for köln: %+v", found)
	}
}

func TestSettingsAndKeys(t *testing.T) {
	a, _, _ := newAPI(t)
	var set store.Setting
	if err := into(&set)(a.PatchSetting("profile_searches_per_run", "5")); err != nil || string(set.Value) != "5" {
		t.Errorf("set: %v %s", err, set.Value)
	}
	if _, err := a.PatchSetting("profile_searches_per_run", "\"many\""); !Refused(err) {
		t.Errorf("text for a number: %v", err)
	}
	if _, err := a.PatchSetting("nothing_like_it", "1"); !Missing(err) {
		t.Errorf("unknown setting: %v", err)
	}
	var keys struct{ Keys []store.Use }
	into(&keys.Keys)(a.Keys(), nil)
	if len(keys.Keys) != 1 || !keys.Keys[0].Set || keys.Keys[0].Budget != 1000 {
		t.Errorf("keys = %+v", keys)
	}
	for _, blank := range []string{`""`, `"   "`} {
		var refused struct{ Error string }
		var key string
		_ = json.Unmarshal([]byte(blank), &key)
		if err := into(&refused)(nil, a.SetKey(key)); !Refused(err) || refused.Error != "Paste the key from dashboard.exa.ai" || !a.KeyStore.Has() {
			t.Errorf("save %s: %v %q, key kept %v", blank, err, refused.Error, a.KeyStore.Has())
		}
	}
	if err := a.RemoveKey(); err != nil || a.KeyStore.Has() {
		t.Errorf("remove the key: %v, still there %v", err, a.KeyStore.Has())
	}
	if _, err := a.StartRun(); !Refused(err) {
		t.Errorf("a run without a key: %v", err)
	}
}

// A run whose key could not be read is refused with why, the way a run
// without a key is, never as something gone wrong inside.
func TestARunWhoseKeyCouldNotBeReadSaysWhy(t *testing.T) {
	a, _, e := newAPI(t)
	a.AddSearch("Yogalehrerin Bonn")
	e.Finder = func() (engine.Finder, error) {
		return nil, keys.ErrUnreadable
	}
	var refused struct{ Error string }
	want := "The Exa key's file could not be read. Save the key again in Settings"
	if err := into(&refused)(a.StartRun()); !Refused(err) || refused.Error != want {
		t.Errorf("%v %q, want %q", err, refused.Error, want)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestExclusions(t *testing.T) {
	a, _, _ := newAPI(t)
	var list Exclusions
	if into(&list)(a.Exclusions(), nil); len(list.Exclusions) != 6 || list.Exclusions[0].Phrase != "LinkedIn" {
		t.Fatalf("the starting exclusions: %+v", list)
	}
	if err := into(&list)(a.AddExclusion("  Business   Coach ")); err != nil || len(list.Exclusions) != 7 || list.Exclusions[0].Phrase != "Business Coach" || list.Exclusions[0].People != 0 {
		t.Fatalf("added: %v %+v", err, list)
	}
	x := list.Exclusions[0]
	if _, err := a.AddExclusion("business coach"); !Refused(err) {
		t.Errorf("the same phrase again: %v", err)
	}
	if _, err := a.AddExclusion("--"); !Refused(err) {
		t.Errorf("a phrase without a word: %v", err)
	}
	if err := into(&list)(a.DeleteExclusion(x.ID)); err != nil || len(list.Exclusions) != 6 || list.Exclusions[0].Phrase != "LinkedIn" {
		t.Errorf("delete: %v %+v", err, list)
	}
	if _, err := a.DeleteExclusion(x.ID); !Missing(err) {
		t.Errorf("delete again: %v", err)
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
	var list Exclusions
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
	into(&list)(a.Exclusions(), nil)
	want("at the start", "LinkedIn 0, Online Marketing 1, Performance Marketing 0, Personal Branding 0, Sichtbarkeit 0, Social Media Marketing 0, hiding 1")
	into(&list)(a.AddExclusion("Coach"))
	want("Coach added", "Coach 2, LinkedIn 0, Online Marketing 0, Performance Marketing 0, Personal Branding 0, Sichtbarkeit 0, Social Media Marketing 0, hiding 2")
	coach := list.Exclusions[0].ID
	into(&list)(a.AddExclusion("Ärztin"))
	want("Ärztin added", "Ärztin 1, Coach 1, LinkedIn 0, Online Marketing 0, Performance Marketing 0, Personal Branding 0, Sichtbarkeit 0, Social Media Marketing 0, hiding 2")
	var again Exclusions
	into(&again)(a.Exclusions(), nil)
	if fmt.Sprint(again) != fmt.Sprint(list) {
		t.Errorf("a reload gave %+v, want what adding answered, %+v", again, list)
	}
	into(&list)(a.DeleteExclusion(coach))
	want("Coach removed", "Ärztin 1, LinkedIn 0, Online Marketing 1, Performance Marketing 0, Personal Branding 0, Sichtbarkeit 0, Social Media Marketing 0, hiding 2")

	// Several at once, as Tim's clicks and a run may come together.
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			var got Exclusions
			if err := into(&got)(a.AddExclusion(fmt.Sprintf("Ölmalerei %d", i))); err != nil {
				t.Errorf("adding %d: %v", i, err)
			}
			into(&got)(a.Exclusions(), nil)
		})
	}
	wg.Wait()
	into(&list)(a.Exclusions(), nil)
	if len(list.Exclusions) != 13 || list.Exclusions[2].Phrase != "Ölmalerei 0" || list.Exclusions[7].Phrase != "Ölmalerei 5" {
		t.Errorf("after six at once: %s", phrases())
	}
}

// People says at least 31, not about 31, of someone whose profile shows
// only their later jobs (#208).
func TestAnAgeThatIsOnlyTheLeastSaysSo(t *testing.T) {
	a, st, _ := newAPI(t)
	want := map[string]bool{"First job shown from 2017": true, "Bachelor from 2014": false}
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		for why := range want {
			name := strings.ReplaceAll(strings.ToLower(why), " ", "-")
			d.AddFound(store.Found{URL: "https://www.linkedin.com/in/" + name, Name: "Probe " + why, Headline: "Inhaberin, Probe Keramik", City: "Köln", BornAbout: 1995, AgeReason: why}, s, 0, t0)
		}
		return nil
	})
	var people struct{ People []Person }
	into(&people)(a.People(PeopleQuery{Filter: "new"}))
	if len(people.People) != len(want) {
		t.Fatalf("%d people", len(people.People))
	}
	for _, p := range people.People {
		if l := p.LinkedIn; l == nil || l.Age == nil || *l.Age != 31 || l.AgeAtLeast != want[l.AgeReason] {
			t.Errorf("%s: %+v", p.Name, l)
		}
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
	type PeopleList struct {
		People []Person
		Filter string     `json:"filter"`
		Judge  JudgeCount `json:"judge"`
	}
	var people PeopleList
	into(&people)(a.People(PeopleQuery{Filter: "new"}))
	if people.Filter != "new" || people.Judge != (JudgeCount{List: "new", Total: 2, First: 2}) || len(people.People) != 2 || people.People[1].Name != "Probe Altfund" ||
		people.People[1].Day == nil || *people.People[1].Day < 28 {
		t.Errorf("on New: %+v", people)
	}
	people = PeopleList{}
	into(&people)(a.People(PeopleQuery{Q: "Altfund", Filter: "new", First: true}))
	if people.Filter != "new" || people.Judge.Total != 2 || len(people.People) != 1 || people.People[0].Day != nil {
		t.Errorf("with words: %+v", people)
	}
	// Judge counts the list Tim is on: Rejected under Rejected, New under
	// any other. Tim, 8 December 2026: "So where does the one hundred
	// ninety one come from?"
	for filter, want := range map[store.Filter]JudgeCount{"rejected": {List: "rejected"}, "connected": {List: "new", Total: 2, First: 2}} {
		people = PeopleList{}
		into(&people)(a.People(PeopleQuery{Filter: filter}))
		if people.Judge != want {
			t.Errorf("Judge under %s: %+v, want %+v", filter, people.Judge, want)
		}
	}
}

// Stop answers the run as it ended, so the window shows the app's answer
// rather than a stopped run it made up (#108).
func TestStopAnswersTheStoppedRun(t *testing.T) {
	a, e, f, _ := newDraftingAPI(t)
	if _, err := a.AddPeople("https://www.linkedin.com/in/ida-probe"); err != nil {
		t.Fatalf("add: %v", err)
	}
	id, _ := e.Going()
	if id == 0 {
		t.Fatal("the links started no run")
	}
	// How far it is comes from the app, the fill of Stop and the count New
	// or Connected shows (#109).
	var current struct{ Run *Run }
	into(&current)(a.RunNow(), nil)
	if p := current.Run.Progress; p == nil || p.Done != 0 || p.Of != 1 || p.Fraction != 0 {
		t.Errorf("the run going reads one profile, and says %+v", p)
	}
	var stopped struct{ Run *Run }
	if err := into(&stopped)(a.StopRun(id)); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if r := stopped.Run; r == nil || r.ID != id || r.State != "stopped" || r.FinishedAt == nil {
		t.Errorf("stop answered %+v", r)
	}
	close(f.gate)
	if _, err := a.StopRun(id); !Refused(err) {
		t.Errorf("stop of a run that ended: %v", err)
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
	into(&current)(a.RunNow(), nil)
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
	if err := into(&set)(a.PatchSetting("profile_searches_per_run", " 12 ")); err != nil || string(set.Value) != "12" || set.Kind != "number" || set.Group != store.GroupSearches {
		t.Errorf("12: %v %+v", err, set)
	}
	var refused struct{ Error string }
	if err := into(&refused)(a.PatchSetting("profile_searches_per_run", "1,5")); !Refused(err) || refused.Error != "profile_searches_per_run takes a whole number" {
		t.Errorf("1,5: %v %q", err, refused.Error)
	}
	if err := into(&refused)(a.PatchSetting("profile_searches_per_run", "many")); !Refused(err) || refused.Error != "profile_searches_per_run takes a number" {
		t.Errorf("many: %v %q", err, refused.Error)
	}
	if err := into(&set)(a.PatchSetting("home_city", "Bonn")); err != nil || string(set.Value) != `"Bonn"` || set.Kind != "text" {
		t.Errorf("Bonn: %v %+v", err, set)
	}
	var all struct{ Settings []store.Setting }
	into(&all.Settings)(a.Settings(), nil)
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
	if err := into(&added)(a.AddTemplatePart("  wave ")); err != nil || added.Added != "wave" ||
		added.Parts[len(added.Parts)-1].Name != "wave" || len(added.Parts[len(added.Parts)-1].Variations) != 1 {
		t.Fatalf("wave: %v %+v", err, added)
	}
	var refused struct{ Error string }
	if err := into(&refused)(a.AddTemplatePart("  ")); !Refused(err) || refused.Error != "Name the part, like wave. Then use it as #wave# in another part." {
		t.Errorf("no name: %v %q", err, refused.Error)
	}
	var before struct {
		Parts []struct {
			Name       string
			Variations []string
		}
	}
	into(&before)(a.Template(), nil)
	if err := into(&refused)(a.AddTemplatePart("origin")); !Refused(err) || refused.Error != "There is a part named origin already." {
		t.Errorf("origin again: %v %q", err, refused.Error)
	}
	var after struct {
		Parts []struct {
			Name       string
			Variations []string
		}
	}
	into(&after)(a.Template(), nil)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("adding origin again changed the template")
	}
}

// An exclusion is sent as typed, and the answer says the phrase as kept,
// which the window's toast names.
func TestAnExclusionSaysThePhraseItKept(t *testing.T) {
	a, _, _ := newAPI(t)
	var added struct{ Added string }
	if err := into(&added)(a.AddExclusion("  Töpfern   Lernen ")); err != nil || added.Added != "Töpfern Lernen" {
		t.Errorf("%v %q", err, added.Added)
	}
	var refused struct{ Error string }
	if err := into(&refused)(a.AddExclusion("   ")); !Refused(err) || refused.Error != "Enter a word or phrase, like Online Marketing" {
		t.Errorf("blank: %v %q", err, refused.Error)
	}
}

// into keeps the answer of a call in out as the window reads it, through
// JSON, as Wails carries it, and gives the call's error. A call that
// failed keeps its api.Failure in out, as the window reads the cause. A
// test reads `if err := into(&p)(a.Person(id)); err != nil`, and out can
// be the few fields a test looks at.
func into[T any](out *T) func(any, error) error {
	return func(v any, err error) error {
		if err != nil {
			v = err
		}
		body, jerr := json.Marshal(v)
		if jerr != nil {
			panic(jerr)
		}
		if jerr := json.Unmarshal(body, out); jerr != nil {
			panic(fmt.Sprintf("%v in %s", jerr, body))
		}
		return err
	}
}

// ptr is v, for a field of a patch that says what changes.
func ptr[T any](v T) *T { return &v }
