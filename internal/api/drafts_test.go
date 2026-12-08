package api

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/search"
	"github.com/timmrkz/speakertrail/internal/store"
)

// A first message is drafted, shows on the person, and keeps what Tim
// changed in it.
func TestDraftAFirstMessage(t *testing.T) {
	a, st, _ := newAPI(t)
	var id int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-beispiel", Name: "Mara Beispiel",
			Text: "# Mara Beispiel\n\n## About\n\nKeramik"}, s, 1, t0)
		id = p.ID
		return nil
	})
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	a.Drafter = &draft.Drafter{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		Ask: func(context.Context, *language.Server, []language.Message, json.RawMessage, func(string)) (language.Answer, error) {
			return language.Answer{Text: `{"reason":"du töpferst.","portrait":"Töpferin"}`, Finish: "stop"}, nil
		},
		Pick: func(int) int { return 0 },
	}
	// Without a model connecting drafts nothing, and the person page says
	// why from the language model's standing.
	a.Drafter.Model = func() (language.Model, string, error) { return language.Model{}, "", draft.ErrNoModel }
	if _, err := a.PatchPerson(id, personPatch{Connected: ptr(true)}); err != nil {
		t.Fatalf("connect without a model: %v", err)
	}
	if jobs := a.Drafter.Jobs(); len(jobs) != 0 {
		t.Errorf("without a model: %+v", jobs)
	}
	a.PatchPerson(id, personPatch{Connected: ptr(false)})
	a.Drafter.Model = func() (language.Model, string, error) { return m, "/models/" + m.Name, nil }
	// Connecting with them drafts it (Tim, 4 December 2026).
	if _, err := a.PatchPerson(id, personPatch{Connected: ptr(true)}); err != nil {
		t.Fatalf("connect: %v", err)
	}
	a.Drafter.Wait()
	// Marked connected again with a message, they get no other.
	a.PatchPerson(id, personPatch{Connected: ptr(true)})
	a.Drafter.Wait()
	var jobs []draft.Job
	into(&jobs)(a.DraftJobs(), nil)
	if len(jobs) != 1 || jobs[0].State != "done" {
		t.Errorf("jobs %+v", jobs)
	}
	var p personDetail
	into(&p)(a.Person(id))
	if !strings.HasPrefix(p.Draft, "Hallo Mara,\n\nsuper cool mit dir zu connecten. Du bist mir in meinem LinkedIn Feed aufgefallen, weil du töpferst.\n") ||
		!strings.Contains(p.Draft, "als Töpferin zu erzählen") || p.DraftedAt == nil || p.ProfileReadAt == nil {
		t.Errorf("person %+v", p)
	}
	into(&p)(a.PatchPerson(id, personPatch{Draft: ptr("Hallo Mara, danke!")}))
	if p.Draft != "Hallo Mara, danke!" || p.DraftedAt == nil {
		t.Errorf("edited draft %q drafted at %v", p.Draft, p.DraftedAt)
	}
	// An emptied message was drafted at no time, so the person page says
	// nothing was drafted over an empty box (review of #60, 22 November
	// 2026).
	into(&p)(a.PatchPerson(id, personPatch{Draft: ptr("")}))
	if p.Draft != "" || p.DraftedAt != nil {
		t.Errorf("emptied draft %q drafted at %v", p.Draft, p.DraftedAt)
	}
	// Undo in the Edit menu takes back each change Tim made. The message
	// Connect drafted is the app's doing and no step, so it stays, and the
	// third undo takes back the Connect.
	for _, want := range []string{"Hallo Mara, danke!", "Hallo Mara,\n\nsuper cool", "Hallo Mara,\n\nsuper cool"} {
		a.Undo()
		into(&p)(a.Person(id))
		if !strings.HasPrefix(p.Draft, want) || (want == "") != (p.DraftedAt == nil) {
			t.Errorf("after undo the draft is %q drafted at %v, want %q", p.Draft, p.DraftedAt, want)
		}
	}
	if err := a.CancelDraft(id); !Refused(err) {
		t.Errorf("cancel with nothing under way: %v", err)
	}
}

// A LinkedIn page pasted with nobody open finds whose it is by the links
// Chrome copied with it, keeps it as their profile, and drafts the first
// message of someone connected who has none (Tim's report of 24
// November 2026, #88 and #89). One Undo in the Edit menu takes back the
// paste and the draft it started, and Redo does both again (#161). The
// paste that added someone is part of adding them, which one undo takes
// back with their draft.
func TestAPastedPageFindsItsPersonAndDrafts(t *testing.T) {
	a, st, e := newAPI(t)
	var added struct{ New []int64 }
	into(&added)(a.AddPeople("https://www.linkedin.com/in/mara-s-beispiel"))
	e.Wait()
	id := added.New[0]
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	a.Drafter = &draft.Drafter{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		Ask: func(context.Context, *language.Server, []language.Message, json.RawMessage, func(string)) (language.Answer, error) {
			return language.Answer{Text: `{"reason":"du töpferst.","portrait":"Töpferin"}`, Finish: "stop"}, nil
		},
		Pick: func(int) int { return 0 },
	}
	page := "Home\nMara Beispiel\n· 1st\nGründerin | Probe Keramik\nDortmund, North Rhine-Westphalia, Germany\nAbout\nIch töpfere."
	var out struct {
		Person   personDetail
		Named    bool
		Drafting bool
	}
	if err := into(&out)(a.PastePage(context.Background(), page, []string{"/in/mara-s-beispiel/overlay/contact-info/", "/in/mara-s-beispiel/details/"}, 0)); err != nil || out.Person.ID != id || !out.Named || !out.Drafting {
		t.Fatalf("paste: %v %+v", err, out)
	}
	a.Drafter.Wait()
	var p personDetail
	into(&p)(a.Person(id))
	if p.Name != "Mara Beispiel" || !strings.Contains(p.Draft, "weil du töpferst.") {
		t.Errorf("person %q, draft %q", p.Name, p.Draft)
	}
	written := p.Draft
	var u store.Undone
	if err := into(&u)(a.Undo()); err != nil || !u.Done || u.Shows.Kind != "person" {
		t.Fatalf("undo of the paste: %v %+v", err, u)
	}
	into(&p)(a.Person(id))
	if p.Draft != "" || p.ProfileReadAt != nil || p.Name == "Mara Beispiel" {
		t.Errorf("after undo: person %q, draft %q, profile read at %v", p.Name, p.Draft, p.ProfileReadAt)
	}
	if err := into(&u)(a.Redo()); err != nil || !u.Done {
		t.Fatalf("redo of the paste: %v %+v", err, u)
	}
	into(&p)(a.Person(id))
	if p.Draft != written || p.ProfileReadAt == nil || p.Name != "Mara Beispiel" {
		t.Errorf("after redo: person %q, draft %q, profile read at %v", p.Name, p.Draft, p.ProfileReadAt)
	}
	if err := into(&u)(a.Undo()); err != nil || !u.Done {
		t.Fatalf("undo of the paste again: %v %+v", err, u)
	}
	// The page of someone new adds them under the link in it, connected
	// as it says, drafts their first message, and Undo takes them out.
	if err := into(&out)(a.PastePage(context.Background(), "Ida Neu\n· 1st\nCoach in Bonn\nAbout\nIch coache.", []string{"/in/ida-neu-9/", "/in/ida-neu-9/details/"}, id)); err != nil || out.Person.ID == id || out.Person.Name != "Ida Neu" || !out.Person.Connected || !out.Drafting || !out.Named {
		t.Fatalf("someone new: %v %+v", err, out)
	}
	a.Drafter.Wait()
	// One Undo in the Edit menu takes them out, their draft with them.
	if err := into(&u)(a.Undo()); err != nil || !u.Done || u.Said != "Took out 1 person you added" {
		t.Fatalf("undo of adding: %v %+v", err, u)
	}
	if _, err := a.Person(out.Person.ID); !Missing(err) {
		t.Errorf("someone new is still there after the undo: %v", err)
	}
	// Pasted as text alone, Exa is asked for the link by the name and
	// headline, and knows only another name, so it says what is missing.
	var refused struct{ Error string }
	if err := into(&refused)(a.PastePage(context.Background(), "Ida Neu\n· 2nd\nCoach", nil, 0)); !Refused(err) || !strings.HasPrefix(refused.Error, "The page came without the link to their profile") {
		t.Errorf("no link: %v %v", err, refused)
	}
	if _, err := a.PastePage(context.Background(), " ", nil, 0); !Refused(err) {
		t.Errorf("an empty paste: %v", err)
	}
}

// Undo in the Edit menu of the page whose paste started a draft stops
// the draft, as the paste's Undo toast did. An undo of the notes typed
// meanwhile leaves it running.
func TestUndoOfAPasteStopsTheDraftItStarted(t *testing.T) {
	a, st, e := newAPI(t)
	var added struct{ New []int64 }
	into(&added)(a.AddPeople("https://www.linkedin.com/in/mara-s-beispiel"))
	e.Wait()
	id := added.New[0]
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	asked := make(chan context.Context, 1)
	a.Drafter = &draft.Drafter{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		// The model writes until the draft is stopped.
		Ask: func(ctx context.Context, _ *language.Server, _ []language.Message, _ json.RawMessage, _ func(string)) (language.Answer, error) {
			asked <- ctx
			<-ctx.Done()
			return language.Answer{}, ctx.Err()
		},
		Pick: func(int) int { return 0 },
	}
	page := "Home\nMara Beispiel\n· 1st\nGründerin | Probe Keramik\nDortmund, North Rhine-Westphalia, Germany\nAbout\nIch töpfere."
	var out struct{ Drafting bool }
	if err := into(&out)(a.PastePage(context.Background(), page, []string{"/in/mara-s-beispiel/details/"}, 0)); err != nil || !out.Drafting {
		t.Fatalf("paste: %v %+v", err, out)
	}
	writing := <-asked
	// Whatever the test finds, the draft ends with it.
	t.Cleanup(func() { _ = a.Drafter.Cancel(id); a.Drafter.Wait() })
	a.PatchPerson(id, personPatch{Notes: ptr("Töpfert")})
	a.Undo()
	if writing.Err() != nil {
		t.Error("the undo of the notes stopped the draft")
	}
	// The page, from two requests at once: one takes it back, the other
	// finds nothing left.
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { a.Undo() })
	}
	wg.Wait()
	// Cancel stops it before the undo answers.
	if writing.Err() == nil {
		t.Fatal("the undo of the page left the draft running")
	}
	a.Drafter.Wait()
	var p personDetail
	into(&p)(a.Person(id))
	if p.Draft != "" || p.ProfileReadAt != nil || p.Notes != "" {
		t.Errorf("after undo: draft %q, profile read at %v, notes %q", p.Draft, p.ProfileReadAt, p.Notes)
	}
}

// Undo of a run takes out whom it found, and stops a first message still
// being written for one of them, since nobody is left to keep it for.
func TestUndoOfARunStopsTheDraftOfWhomItTakesOut(t *testing.T) {
	a, st, _ := newAPI(t)
	var id, run int64
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Töpferin Dortmund", 0, t0)
		run = d.NewID()
		d.Runs = append(d.Runs, &store.Run{ID: run, Kind: "manual", StartedAt: t0})
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-s-beispiel", Name: "Mara Beispiel", Text: "# Mara Beispiel\nIch töpfere."}, s, run, t0)
		p.Connected, id = true, p.ID
		return nil
	})
	if err := st.EndRun(run, func(d *store.Data) error {
		d.Run(run).FinishedAt = t0
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	asked := make(chan context.Context, 1)
	a.Drafter = &draft.Drafter{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		// The model writes until the draft is stopped.
		Ask: func(ctx context.Context, _ *language.Server, _ []language.Message, _ json.RawMessage, _ func(string)) (language.Answer, error) {
			asked <- ctx
			<-ctx.Done()
			return language.Answer{}, ctx.Err()
		},
		Pick: func(int) int { return 0 },
	}
	if _, err := a.PatchPerson(id, personPatch{Connected: ptr(true)}); err != nil {
		t.Fatalf("draft: %v", err)
	}
	writing := <-asked
	t.Cleanup(func() { _ = a.Drafter.Cancel(id); a.Drafter.Wait() })
	var u store.Undone
	if err := into(&u)(a.Undo()); err != nil || !u.Done || u.Said != "Took out 1 person the run found" {
		t.Fatalf("undo: %v %+v", err, u)
	}
	// Cancel stops it before the undo answers.
	if writing.Err() == nil {
		t.Error("the undo of the run left the draft running")
	}
}

// countedFinder is the invented index of finder, holding every read of a
// profile until gate is closed and counting the reads of each link.
type countedFinder struct {
	finder
	gate chan struct{}
	mu   sync.Mutex
	read map[string]int
}

func (f *countedFinder) Profile(ctx context.Context, link string) (search.Profile, error) {
	f.mu.Lock()
	f.read[link]++
	f.mu.Unlock()
	select {
	case <-f.gate:
	case <-ctx.Done():
		return search.Profile{}, ctx.Err()
	}
	return f.finder.Profile(ctx, link)
}

func (f *countedFinder) reads(link string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read[link]
}

// newDraftingAPI is an API that drafts, with Exa's reads held at gate
// and every state of a draft told on states.
func newDraftingAPI(t *testing.T) (*API, *engine.Engine, *countedFinder, chan draft.Job) {
	t.Helper()
	a, st, _ := newAPI(t)
	f := &countedFinder{gate: make(chan struct{}), read: map[string]int{}}
	e := &engine.Engine{Store: st, Finder: func() (engine.Finder, error) { return f, nil }}
	a.Engine = e
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	states := make(chan draft.Job, 256)
	a.Drafter = &draft.Drafter{Store: st, Host: host, Await: e.AwaitRead,
		Model:  func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		Finder: func() (draft.Finder, error) { return f, nil },
		Ask: func(context.Context, *language.Server, []language.Message, json.RawMessage, func(string)) (language.Answer, error) {
			return language.Answer{Text: `{"reason":"du ein Studio hast.","portrait":"Inhaberin"}`, Finish: "stop"}, nil
		},
		Pick: func(int) int { return 0 },
		Told: func(j draft.Job) { states <- j },
	}
	// Nothing writes the test's folder once it ends, as nothing writes
	// the app's once it closed (#169): the drafts stop first, since one
	// that waits on the run's read goes on once the run stops.
	t.Cleanup(e.Close)
	t.Cleanup(a.Drafter.Close)
	return a, e, f, states
}

// reading waits until the draft reads the profile, and so waits on the
// run, or asks Exa itself.
func reading(t *testing.T, states chan draft.Job) {
	t.Helper()
	for j := range states {
		if j.State == "reading" {
			return
		}
		if j.Ended {
			t.Fatalf("the draft ended before it read: %+v", j)
		}
	}
}

// One link that adds one new person opens them and starts their first
// message at once (Tim, 27 November 2026, #115). The draft waits for the
// run's read of the profile rather than ask Exa for it a second time,
// and greets the name the read found.
func TestOneLinkOpensThePersonAndDrafts(t *testing.T) {
	a, e, f, states := newDraftingAPI(t)
	var added struct {
		New      []int64
		Open     int64
		Drafting bool
	}
	if err := into(&added)(a.AddPeople("https://www.linkedin.com/in/ida-probe")); err != nil ||
		len(added.New) != 1 || added.Open != added.New[0] || !added.Drafting {
		t.Fatalf("add: %v %+v", err, added)
	}
	reading(t, states)
	close(f.gate)
	e.Wait()
	a.Drafter.Wait()
	if n := f.reads("https://www.linkedin.com/in/ida-probe"); n != 1 {
		t.Errorf("Exa was asked %d times for the profile, want once", n)
	}
	var p personDetail
	into(&p)(a.Person(added.Open))
	if p.Name != "Ida Probe" || !strings.HasPrefix(p.Draft, "Hallo Ida,") || !strings.Contains(p.Draft, "weil du ein Studio hast.") {
		t.Errorf("person %q, draft %q", p.Name, p.Draft)
	}
}

// A link Exa's index lacks ends the draft with what to do, without asking
// Exa again for what the run just found missing.
func TestOneLinkNotInTheIndexAsksExaOnce(t *testing.T) {
	a, e, f, states := newDraftingAPI(t)
	var added struct {
		Open     int64
		Drafting bool
	}
	into(&added)(a.AddPeople("https://www.linkedin.com/in/neu-hier-3"))
	if added.Open == 0 || !added.Drafting {
		t.Fatalf("add: %+v", added)
	}
	reading(t, states)
	close(f.gate)
	e.Wait()
	a.Drafter.Wait()
	if n := f.reads("https://www.linkedin.com/in/neu-hier-3"); n != 1 {
		t.Errorf("Exa was asked %d times for the profile, want once", n)
	}
	var jobs []draft.Job
	into(&jobs)(a.DraftJobs(), nil)
	if len(jobs) != 1 || jobs[0].State != "failed" || jobs[0].Error != draft.Sentence(draft.ErrNoCopy.Error()) || !jobs[0].NoCopy {
		t.Errorf("jobs %+v", jobs)
	}
}

// Several links, or one new person with any other link, land on People
// under Connected, and start no draft. Without the Exa key the one
// person still opens, and no draft starts, since their profile waits
// for the next run.
func TestManyLinksOpenNobodyAndDraftNothing(t *testing.T) {
	a, _, f, _ := newDraftingAPI(t)
	close(f.gate)
	for _, text := range []string{
		"https://www.linkedin.com/in/ida-probe linkedin.com/in/neu-hier-3",
		"https://www.linkedin.com/in/mara-probe https://www.linkedin.com/company/probe-gmbh",
		"https://www.linkedin.com/in/ida-probe linkedin.com/in/lea-probe",
	} {
		var added struct {
			Open     int64
			Drafting bool
		}
		if err := into(&added)(a.AddPeople(text)); err != nil || added.Open != 0 || added.Drafting {
			t.Errorf("%s: %v %+v", text, err, added)
		}
	}
	a.Engine.Wait()
	a.Drafter.Wait()
	if jobs := a.Drafter.Jobs(); len(jobs) != 0 {
		t.Errorf("drafts %+v", jobs)
	}
	a.Engine.Finder = func() (engine.Finder, error) { return nil, engine.ErrNoKey }
	var added struct {
		New      []int64
		Open     int64
		Drafting bool
		Wait     string
	}
	into(&added)(a.AddPeople("https://www.linkedin.com/in/ohne-schluessel"))
	if len(added.New) != 1 || added.Open != added.New[0] || added.Drafting || added.Wait == "" {
		t.Errorf("without a key: %+v", added)
	}
}

// Undo of the link, from several goroutines at once, takes the person
// out and stops their draft while it waits for the run, and the run
// keeps nothing of them.
func TestUndoOfOneLinkStopsItsDraft(t *testing.T) {
	a, e, f, states := newDraftingAPI(t)
	var added struct {
		Open     int64
		Drafting bool
	}
	into(&added)(a.AddPeople("https://www.linkedin.com/in/ida-probe"))
	if !added.Drafting {
		t.Fatalf("add: %+v", added)
	}
	reading(t, states)
	var wg sync.WaitGroup
	took := make(chan bool, 4)
	for range 4 {
		wg.Go(func() {
			var u store.Undone
			into(&u)(a.Undo())
			took <- u.Done && u.Said == "Took out 1 person you added"
		})
	}
	wg.Wait()
	close(took)
	removed := 0
	for ok := range took {
		if ok {
			removed++
		}
	}
	if removed != 1 {
		t.Errorf("%d of the undos took them out, want 1", removed)
	}
	a.Drafter.Wait()
	if jobs := a.Drafter.Jobs(); len(jobs) != 1 || jobs[0].State != "cancelled" {
		t.Errorf("jobs %+v", jobs)
	}
	close(f.gate)
	e.Wait()
	if _, err := a.Person(added.Open); !Missing(err) {
		t.Errorf("after undo: %v", err)
	}
}

// here adds someone found by a search, not connected, with the profile
// text Exa gave and no first message, and gives their id.
func here(t *testing.T, a *API, link, name, text string) int64 {
	t.Helper()
	var id int64
	if err := a.Store.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Studio Köln "+name, 0, t0)
		p, _ := d.AddFound(store.Found{URL: link, Name: name, Text: text}, s, 1, t0)
		id = p.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// One link to someone here already opens them and drafts their first
// message too, from the profile the app has, without asking Exa (Tim, 2
// December 2026). A first message there stays as Tim left it. Without
// the Exa key, someone whose profile the app has still gets a draft,
// and someone whose profile waits for the next run gets none.
func TestOneLinkToSomeoneHereDrafts(t *testing.T) {
	a, e, f, _ := newDraftingAPI(t)
	close(f.gate)
	link := "https://www.linkedin.com/in/ida-probe"
	id := here(t, a, link, "Ida Probe", "# Ida Probe\n\nInhaberin eines Studios in Köln.")
	type answer struct {
		New      []int64
		Here     []int64
		Open     int64
		Drafting bool
		Wait     string
	}
	var added answer
	if err := into(&added)(a.AddPeople(link)); err != nil ||
		len(added.New) != 0 || added.Open != id || !added.Drafting {
		t.Fatalf("add: %v %+v", err, added)
	}
	e.Wait()
	a.Drafter.Wait()
	var p personDetail
	into(&p)(a.Person(id))
	if !p.Connected || !strings.HasPrefix(p.Draft, "Hallo Ida,") || !strings.Contains(p.Draft, "weil du ein Studio hast.") {
		t.Errorf("connected %v, draft %q", p.Connected, p.Draft)
	}
	if n := f.reads(link); n != 0 {
		t.Errorf("Exa was asked %d times for a profile the app has", n)
	}
	// One Undo takes back the link and the draft it started, and Redo
	// does both again (#161).
	written := p.Draft
	var u store.Undone
	if err := into(&u)(a.Undo()); err != nil || !u.Done {
		t.Fatalf("undo of the link: %v %+v", err, u)
	}
	into(&p)(a.Person(id))
	if p.Connected || p.Draft != "" {
		t.Errorf("after undo: connected %v, draft %q", p.Connected, p.Draft)
	}
	if err := into(&u)(a.Redo()); err != nil || !u.Done {
		t.Fatalf("redo of the link: %v %+v", err, u)
	}
	into(&p)(a.Person(id))
	if !p.Connected || p.Draft != written {
		t.Errorf("after redo: connected %v, draft %q", p.Connected, p.Draft)
	}
	// What Tim made of it stays when he looks them up again.
	a.PatchPerson(id, personPatch{Draft: ptr("Hallo Ida, mein eigener Text.")})
	added = answer{}
	if err := into(&added)(a.AddPeople(link)); err != nil || added.Open != id || added.Drafting {
		t.Fatalf("again: %v %+v", err, added)
	}
	a.Drafter.Wait()
	into(&p)(a.Person(id))
	if p.Draft != "Hallo Ida, mein eigener Text." {
		t.Errorf("a link drafted over Tim's first message: %q", p.Draft)
	}

	a.Engine.Finder = func() (engine.Finder, error) { return nil, engine.ErrNoKey }
	known := here(t, a, "https://www.linkedin.com/in/lea-probe", "Lea Probe", "# Lea Probe\n\nYoga in Bonn.")
	added = answer{}
	into(&added)(a.AddPeople("https://www.linkedin.com/in/lea-probe"))
	if added.Open != known || !added.Drafting || added.Wait == "" {
		t.Errorf("without a key, a profile the app has: %+v", added)
	}
	unread := here(t, a, "https://www.linkedin.com/in/jonas-probe", "Jonas Probe", "")
	added = answer{}
	into(&added)(a.AddPeople("https://www.linkedin.com/in/jonas-probe"))
	if added.Open != unread || added.Drafting || added.Wait == "" {
		t.Errorf("without a key, a profile still to read: %+v", added)
	}
	a.Drafter.Wait()
}

// Undo of a link to someone here already, from several goroutines at
// once, marks them open again and stops the draft the link started.
// They stay, since the link did not bring them in.
func TestUndoOfALinkToSomeoneHereStopsItsDraft(t *testing.T) {
	a, e, f, _ := newDraftingAPI(t)
	close(f.gate)
	asked := make(chan context.Context, 1)
	// The model writes until the draft is stopped.
	a.Drafter.Ask = func(ctx context.Context, _ *language.Server, _ []language.Message, _ json.RawMessage, _ func(string)) (language.Answer, error) {
		asked <- ctx
		<-ctx.Done()
		return language.Answer{}, ctx.Err()
	}
	link := "https://www.linkedin.com/in/ida-probe"
	id := here(t, a, link, "Ida Probe", "# Ida Probe\n\nInhaberin eines Studios in Köln.")
	var added struct{ Drafting bool }
	if err := into(&added)(a.AddPeople(link)); err != nil || !added.Drafting {
		t.Fatalf("add: %v %+v", err, added)
	}
	writing := <-asked
	t.Cleanup(func() { _ = a.Drafter.Cancel(id); a.Drafter.Wait() })
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { a.Undo() })
	}
	wg.Wait()
	if writing.Err() == nil {
		t.Fatal("the undo of the link left the draft running")
	}
	a.Drafter.Wait()
	e.Wait()
	if jobs := a.Drafter.Jobs(); len(jobs) != 1 || jobs[0].State != "cancelled" {
		t.Errorf("jobs %+v", jobs)
	}
	var p personDetail
	if err := into(&p)(a.Person(id)); err != nil || p.Connected || p.Draft != "" {
		t.Errorf("after undo: %v, connected %v, draft %q", err, p.Connected, p.Draft)
	}
}

// Rejecting the profile of someone whose draft is under way stops it, so
// the next person's draft need not wait for it, and connecting with them
// again drafts nothing (Tim, 4 December 2026).
func TestARejectStopsTheDraft(t *testing.T) {
	a, st, _ := newAPI(t)
	var id int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-beispiel", Name: "Mara Beispiel",
			Text: "# Mara Beispiel\n\n## About\n\nKeramik"}, s, 1, t0)
		p.Connected, id = true, p.ID
		return nil
	})
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	asked := make(chan context.Context, 1)
	a.Drafter = &draft.Drafter{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		// The model writes until the draft is stopped.
		Ask: func(ctx context.Context, _ *language.Server, _ []language.Message, _ json.RawMessage, _ func(string)) (language.Answer, error) {
			asked <- ctx
			<-ctx.Done()
			return language.Answer{}, ctx.Err()
		},
		Pick: func(int) int { return 0 },
	}
	t.Cleanup(func() { _ = a.Drafter.Cancel(id); a.Drafter.Wait() })
	if _, err := a.PatchPerson(id, personPatch{Connected: ptr(true)}); err != nil {
		t.Fatalf("connect: %v", err)
	}
	writing := <-asked
	if err := a.PatchProfile(id, "rejected"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	// Cancel stops it before the reject answers.
	if writing.Err() == nil {
		t.Fatal("the reject left the draft running")
	}
	a.Drafter.Wait()
	// Marked connected again, someone rejected gets no draft.
	a.PatchPerson(id, personPatch{Connected: ptr(true)})
	if jobs := a.Drafter.Jobs(); len(jobs) != 1 || jobs[0].State != "cancelled" {
		t.Errorf("connected once rejected: %+v", jobs)
	}
}

// A message Tim emptied and drafted anew as he marks them connected
// again comes back with Undo in the Edit menu, and the steps before stay (review of
// #167: an Undo found the message changed since and lost them all).
func TestUndoAfterAnEmptiedMessageIsDraftedAgain(t *testing.T) {
	a, st, _ := newAPI(t)
	var id, other int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-beispiel", Name: "Mara Beispiel",
			Text: "# Mara Beispiel\n\n## About\n\nKeramik"}, s, 1, t0)
		o, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/jonas-probe", Name: "Jonas Probe",
			Text: "# Jonas Probe\n\n## About\n\nHolz"}, s, 1, t0)
		p.Connected, o.Connected, id, other = true, true, p.ID, o.ID
		return nil
	})
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	a.Drafter = &draft.Drafter{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		Ask: func(context.Context, *language.Server, []language.Message, json.RawMessage, func(string)) (language.Answer, error) {
			return language.Answer{Text: `{"reason":"du töpferst.","portrait":"Töpferin"}`, Finish: "stop"}, nil
		},
		Pick: func(int) int { return 0 },
	}
	a.PatchPerson(other, personPatch{Notes: ptr("Messe Köln")})
	// Marked connected again, as Tim can with the button, they are
	// drafted when they have no message.
	connect := func() {
		t.Helper()
		if _, err := a.PatchPerson(id, personPatch{Connected: ptr(true)}); err != nil {
			t.Fatalf("connect: %v", err)
		}
		a.Drafter.Wait()
	}
	connect()
	var p personDetail
	into(&p)(a.Person(id))
	first := p.Draft
	a.PatchPerson(id, personPatch{Draft: ptr("")})
	a.Drafter.Pick = func(n int) int { return n - 1 }
	connect()
	into(&p)(a.Person(id))
	if p.Draft == "" || p.Draft == first {
		t.Fatalf("drafted again: %q, the first was %q", p.Draft, first)
	}
	// The drafts Connect wrote are no step: the one Undo takes back is
	// Tim's emptying, and it brings back the message he emptied.
	var u store.Undone
	if err := into(&u)(a.Undo()); err != nil || !u.Done {
		t.Fatalf("undo of the emptying: %v %+v", err, u)
	}
	into(&p)(a.Person(id))
	if p.Draft != first || p.DraftedAt == nil {
		t.Errorf("after the undo the draft is %q, want the one emptied, %q", p.Draft, first)
	}
	// And Redo empties it again.
	if err := into(&u)(a.Redo()); err != nil || !u.Done {
		t.Fatalf("redo of the emptying: %v %+v", err, u)
	}
	into(&p)(a.Person(id))
	if p.Draft != "" {
		t.Errorf("after the redo the draft is %q, want it empty", p.Draft)
	}
	if err := into(&u)(a.Undo()); err != nil || !u.Done {
		t.Fatalf("undo of the emptying again: %v %+v", err, u)
	}
	// The note on someone else, from before, is still a step to take back.
	if err := into(&u)(a.Undo()); err != nil || !u.Done {
		t.Fatalf("undo of the note: %v %+v", err, u)
	}
	into(&p)(a.Person(other))
	if p.Notes != "" {
		t.Errorf("the note is %q after its undo", p.Notes)
	}
}

// Rejecting a person opens the next, which drafts their message. Undo
// then takes back the reject, not the draft the app wrote by itself.
func TestUndoAfterARejectTakesBackTheReject(t *testing.T) {
	a, st, _ := newAPI(t)
	var id, next int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-beispiel", Name: "Mara Beispiel",
			Text: "# Mara Beispiel\n\n## About\n\nKeramik"}, s, 1, t0)
		o, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/jonas-probe", Name: "Jonas Probe",
			Text: "# Jonas Probe\n\n## About\n\nHolz"}, s, 1, t0)
		p.Connected, o.Connected, id, next = true, true, p.ID, o.ID
		return nil
	})
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	a.Drafter = &draft.Drafter{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		Ask: func(context.Context, *language.Server, []language.Message, json.RawMessage, func(string)) (language.Answer, error) {
			return language.Answer{Text: `{"reason":"du schreinerst.","portrait":"Schreiner"}`, Finish: "stop"}, nil
		},
		Pick: func(int) int { return 0 },
	}
	if err := a.PatchProfile(id, "rejected"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if _, err := a.PatchPerson(next, personPatch{Connected: ptr(true)}); err != nil {
		t.Fatalf("connect: %v", err)
	}
	a.Drafter.Wait()
	var u store.Undone
	if err := into(&u)(a.Undo()); err != nil || !u.Done {
		t.Fatalf("undo: %v %+v", err, u)
	}
	var p personDetail
	into(&p)(a.Person(id))
	if len(p.Profiles) == 0 || p.Profiles[0].Review == "rejected" {
		t.Error("the reject is still there after Undo")
	}
	into(&p)(a.Person(next))
	if !strings.HasPrefix(p.Draft, "Hallo Jonas") {
		t.Errorf("the next person's draft is %q after Undo, want it kept", p.Draft)
	}
}

// Connecting with a person drafts their first message, and taking it
// back, with the button or with Undo in the Edit menu, stops a draft
// still under way (Tim, 4 December 2026).
func TestConnectDraftsAndTakingItBackStops(t *testing.T) {
	a, st, _ := newAPI(t)
	var id int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-beispiel", Name: "Mara Beispiel",
			Text: "# Mara Beispiel\n\n## About\n\nKeramik"}, s, 1, t0)
		id = p.ID
		return nil
	})
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	asked := make(chan context.Context, 1)
	a.Drafter = &draft.Drafter{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		// The model writes until the draft is stopped.
		Ask: func(ctx context.Context, _ *language.Server, _ []language.Message, _ json.RawMessage, _ func(string)) (language.Answer, error) {
			asked <- ctx
			<-ctx.Done()
			return language.Answer{}, ctx.Err()
		},
		Pick: func(int) int { return 0 },
	}
	t.Cleanup(func() { _ = a.Drafter.Cancel(id); a.Drafter.Wait() })
	for _, takeBack := range []string{"button", "undo"} {
		if _, err := a.PatchPerson(id, personPatch{Connected: ptr(true)}); err != nil {
			t.Fatalf("connect: %v", err)
		}
		// A draft is under way, or the model would never be asked.
		if jobs := a.Drafter.Jobs(); len(jobs) == 0 || jobs[len(jobs)-1].Ended {
			t.Fatalf("connecting started no draft, before the %s: %+v", takeBack, jobs)
		}
		writing := <-asked
		if takeBack == "button" {
			a.PatchPerson(id, personPatch{Connected: ptr(false)})
		} else {
			var u store.Undone
			if err := into(&u)(a.Undo()); err != nil || !u.Done {
				t.Fatalf("undo: %v %+v", err, u)
			}
		}
		// It stops before the answer.
		if writing.Err() == nil {
			t.Fatalf("taking the connect back with the %s left the draft running", takeBack)
		}
		a.Drafter.Wait()
	}
	var p personDetail
	into(&p)(a.Person(id))
	if p.Connected || p.Draft != "" {
		t.Errorf("connected %v, draft %q", p.Connected, p.Draft)
	}
}
