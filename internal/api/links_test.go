package api

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/store"
)

type linksPeople struct {
	People []personJSON
	Counts map[string]int
	Links  *linksJSON
}

// Links pasted into the search say what Add would do with them, Add adds
// the people as connected, and the run reads their profiles.
func TestAddPeopleFromLinks(t *testing.T) {
	a, _, e := newAPI(t)
	text := "Vom Frühstück: https://www.linkedin.com/in/ida-probe/ linkedin.com/in/neu-hier-3 https://www.linkedin.com/company/probe-gmbh"

	var before linksPeople
	into(&before)(a.People(PeopleQuery{Q: text}))
	if before.Links == nil || before.Links.New != 2 || len(before.Links.Here) != 0 || before.Links.Other != 1 || before.Links.Act != "add" || len(before.People) != 0 {
		t.Fatalf("before = %+v", before)
	}

	var added struct {
		Run  int64
		New  []int64
		Here []int64
		Wait string
	}
	if err := into(&added)(a.AddPeople(text)); err != nil || added.Run == 0 || len(added.New) != 2 || added.Wait != "" {
		t.Fatalf("add: %v %+v", err, added)
	}
	e.Wait()

	var after linksPeople
	into(&after)(a.People(PeopleQuery{Q: text, Filter: "new"}))
	if after.Links == nil || after.Links.New != 0 || len(after.Links.Here) != 2 || after.Links.Act != "none" || len(after.People) != 2 {
		t.Fatalf("after = %+v", after)
	}
	// One link of someone here opens them.
	var one linksPeople
	into(&one)(a.People(PeopleQuery{Q: "https://www.linkedin.com/in/ida-probe"}))
	if one.Links == nil || one.Links.Act != "open" || len(one.People) != 1 {
		t.Fatalf("one here = %+v", one)
	}
	var opened struct{ Open int64 }
	if err := into(&opened)(a.AddPeople("https://www.linkedin.com/in/ida-probe")); err != nil || opened.Open != one.People[0].ID {
		t.Fatalf("add one here: %v %+v", err, opened)
	}
	// Added, they are connected, so they are under Connected and never
	// under New, which holds whom Tim has still to go through.
	var newOnes linksPeople
	into(&newOnes)(a.People(PeopleQuery{Filter: "connected"}))
	if len(newOnes.People) != 2 || newOnes.Counts["new"] != 0 || newOnes.Counts["connected"] != 2 {
		t.Fatalf("connected = %+v", newOnes)
	}
	for _, p := range newOnes.People {
		if !p.Connected {
			t.Errorf("%s is not connected", p.Name)
		}
		switch p.Name {
		case "Ida Probe":
			if p.Read != "" || p.City != "Essen" {
				t.Errorf("read %+v", p)
			}
		case "neu-hier-3":
			if p.Read != "not_indexed" {
				t.Errorf("not in the index %+v", p)
			}
		default:
			t.Errorf("who is %q", p.Name)
		}
	}
	// Words alone are a search, never links.
	var words linksPeople
	into(&words)(a.People(PeopleQuery{Q: "ida", Filter: "connected"}))
	if words.Links != nil || len(words.People) != 1 {
		t.Errorf("words = %+v", words)
	}
	if _, err := a.AddPeople("Yogalehrerin Köln"); !Refused(err) {
		t.Errorf("words to add: %v", err)
	}
}

// Without a key the people are added, and wait says why their profiles
// wait for the next run.
func TestAddPeopleWithoutAKey(t *testing.T) {
	a, _, _ := newAPI(t)
	if err := a.KeyStore.Remove(); err != nil {
		t.Fatal(err)
	}
	var added struct {
		New  []int64
		Wait string
	}
	if err := into(&added)(a.AddPeople("linkedin.com/in/ida-probe")); err != nil || len(added.New) != 1 || added.Wait == "" {
		t.Fatalf("add: %v %+v", err, added)
	}
	var people linksPeople
	into(&people)(a.People(PeopleQuery{Filter: "connected"}))
	if len(people.People) != 1 || people.People[0].Read != "next" || people.People[0].Name != "ida-probe" {
		t.Errorf("people = %+v", people)
	}
}

// People reads the list again every second or two while a run goes, and
// links are added meanwhile, by Enter or a drop. The two never wait on
// each other for good: the list asks the engine before it reads the
// store, and adding takes them the other way round.
func TestPeopleListedWhileLinksAreAddedFromSeveralGoroutines(t *testing.T) {
	a, _, e := newAPI(t)
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for j := range 20 {
				link := fmt.Sprintf("https://www.linkedin.com/in/probe-%d-%d", i, j)
				if _, err := a.AddPeople(link); err != nil {
					t.Errorf("add %s: %v", link, err)
				}
			}
		})
		wg.Go(func() {
			for range 40 {
				a.People(PeopleQuery{Filter: "connected"})
				a.Person(1)
				a.RunNow()
			}
		})
	}
	// Should listing and adding wait on each other, go test's -timeout
	// ends the test with the stack of every goroutine.
	wg.Wait()
	e.Wait()
	var list linksPeople
	into(&list)(a.People(PeopleQuery{Filter: "connected"}))
	if list.Counts["connected"] != 80 {
		t.Errorf("%d people are connected, want the 80 added", list.Counts["connected"])
	}
}

// Adding links is one step: Undo in the Edit menu takes out again whom
// it brought in, opens again whom it marked connected, and leaves
// everyone else. Redo does it again.
func TestUndoAddingPeople(t *testing.T) {
	a, st, e := newAPI(t)
	var found int64
	_ = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Gründerin Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/jo-muster", Name: "Jo Muster"}, s, 1, t0)
		found = p.ID
		return nil
	})
	var added struct{ New, Connected []int64 }
	into(&added)(a.AddPeople("https://www.linkedin.com/in/neu-hier-3 https://www.linkedin.com/in/jo-muster"))
	e.Wait()
	if len(added.New) != 1 || !slices.Equal(added.Connected, []int64{found}) {
		t.Fatalf("added %+v", added)
	}
	var u store.Undone
	if err := into(&u)(a.Undo()); err != nil || !u.Done || u.Said != "Took out 1 person you added" || u.Shows.Kind != "people" {
		t.Fatalf("undo: %v %+v", err, u)
	}
	if _, err := a.Person(added.New[0]); !Missing(err) {
		t.Errorf("the person taken out is still there: %v", err)
	}
	var jo personDetail
	if into(&jo)(a.Person(found)); jo.Connected {
		t.Error("Jo is still connected after the undo")
	}
	if err := into(&u)(a.Redo()); err != nil || !u.Done || u.Said != "Put back 1 person you added" {
		t.Fatalf("redo: %v %+v", err, u)
	}
	var back personDetail
	if err := into(&back)(a.Person(added.New[0])); err != nil || back.Name != "neu-hier-3" || !back.Connected {
		t.Errorf("after the redo: %v %+v", err, back)
	}
	if into(&jo)(a.Person(found)); !jo.Connected {
		t.Error("Jo is open after the redo")
	}
}

// A LinkedIn page Tim pasted becomes the profile of someone Exa has no
// copy of, with their name, headline and city, and Undo puts back what
// they were.
func TestPastingAProfile(t *testing.T) {
	a, st, e := newAPI(t)
	var added struct{ New []int64 }
	into(&added)(a.AddPeople("https://www.linkedin.com/in/neu-hier-3"))
	e.Wait()
	page := "Startseite\nNeu Hier\nGründerin | Hier Studio\nDortmund, Nordrhein-Westfalen, Deutschland\nInfo\nIch gründe in Dortmund. neu@hier.example"
	var out struct {
		Person struct {
			Name, Headline, City string
			Read                 string     `json:"read"`
			ProfileReadAt        *time.Time `json:"profile_read_at"`
		}
		Named bool
	}
	if err := into(&out)(a.PasteProfile(added.New[0], page)); err != nil {
		t.Fatalf("paste: %v", err)
	}
	if out.Person.Name != "Neu Hier" || out.Person.Headline != "Gründerin | Hier Studio" || out.Person.City != "Dortmund" || out.Person.ProfileReadAt == nil || !out.Named {
		t.Errorf("pasted %+v", out)
	}
	if out.Person.Read != "" {
		t.Errorf("still says %q", out.Person.Read)
	}
	st.Read(func(d *store.Data) {
		p := d.Person(added.New[0])
		if p.ToRead || p.ReadError != "" || strings.Contains(p.LinkedIn.Text, "Startseite") || strings.Contains(p.LinkedIn.Text, "neu@") {
			t.Errorf("kept %+v, text %q", p, p.LinkedIn.Text)
		}
	})
	// Undo in the Edit menu puts back what they were.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("undo: %v", err)
	}
	st.Read(func(d *store.Data) {
		p := d.Person(added.New[0])
		if p.Name != "neu-hier-3" || p.City != "" || p.LinkedIn.Text != "" || p.ReadError != engine.NotIndexed {
			t.Errorf("after Undo %+v", p)
		}
	})
	if _, err := a.PasteProfile(added.New[0], "  \n "); !Refused(err) {
		t.Errorf("an empty paste: %v", err)
	}
	if _, err := a.PasteProfile(999999, page); !Missing(err) {
		t.Errorf("nobody: %v", err)
	}
}
