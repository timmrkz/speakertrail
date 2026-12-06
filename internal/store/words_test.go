package store

import (
	"errors"
	"testing"
	"time"
)

// TestWordsFindProfileAndNotes holds what Tim asked for on 4 December
// 2026: the search on People finds someone by anything their profile
// says and by his own notes, also with a slip, the closest first.
func TestWordsFindProfileAndNotes(t *testing.T) {
	d := &Data{}
	d.fill()
	d.Exclusions = []*Exclusion{}
	s, _ := d.AddSearch("Gründerin Bonn", 0, t0)
	add := func(name, headline, text string) *Person {
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/" + name, Name: name, Headline: headline, City: "Bonn", Text: text}, s, 0, t0)
		return p
	}
	jonas := add("Jonas Töpfer", "Keramiker", "Keramiker in Bonn.")
	vera, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/vera-beispiel", Name: "Vera Beispiel", Headline: "Gründerin", City: "Bonn",
		Roles: "Inhaberin, Studio Wolkenweiß"}, s, 0, t0)
	mara := add("Mara Probe", "Gründerin, Studio Probe", "Über mich\nIch gebe Keramikkurse für Kinder in Ehrenfeld.\n\nLeadership und Teams")
	ida := add("Ida Probe", "Inhaberin, Laden Probe", "Laden für Wolle")
	ida.Notes = "Sprach auf dem Markt über Keramik und ihr Atelier."
	ole := add("Ole Muster", "Inhaber, Atelier Muster", "Kurse in Keranik und Glas")
	lea := add("Lea Muster", "Yogalehrerin", "Yoga in Bonn")

	list := func(q string) []*Person {
		t.Helper()
		out, _, err := d.ListPeople(PeopleQuery{Q: q, Now: t0})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	same := func(what string, got []*Person, want ...*Person) {
		t.Helper()
		if len(got) != len(want) {
			var names []string
			for _, p := range got {
				names = append(names, p.Name)
			}
			t.Errorf("%s: %q, want %d people", what, names, len(want))
			return
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: %d is %s, want %s", what, i, got[i].Name, want[i].Name)
			}
		}
	}
	// Work first, then profile and notes in New's order, the best fit
	// first, then whom a run found last, then the slip.
	same("a word of the profile and the notes", list("keramik"), jonas, ida, mara, ole)
	same("without its accent", list("topfer"), jonas)
	// Two letters swapped is a slip, so all three are found with one,
	// in New's order. Keranik is a second slip away.
	same("with a slip", list("kreamik"), ida, mara, jonas)
	// Every word has to be found, in any field.
	same("a name and a word of the profile", list("mara keramik"), mara)
	same("a word of the notes and the city", list("atelier bonn"), ole, ida)
	// A short word in a profile only as a whole word, so a search by
	// a first name does not find every leadership.
	same("a short name", list("lea"), lea)
	// Those with every word in their name come first.
	same("a name that is also work", list("probe"), ida, mara)
	same("nothing", list("keramik wolle glas"))
	// The roles hold the name of the business, which Tim remembers.
	same("a word of the roles", list("wolkenweiss"), vera)

	// The row says where a word was found that name, work and city do
	// not show.
	if m := MatchOf(mara, "Keramik"); m == nil || m.In != "profile" || m.Before != "Über mich Ich gebe " || m.Hit != "Keramik" || m.After != "kurse für Kinder in Ehrenfeld. Leadership und Teams" {
		t.Errorf("mara: %+v", m)
	}
	if m := MatchOf(ida, "keramik"); m == nil || m.In != "notes" || m.Hit != "Keramik" {
		t.Errorf("ida: %+v", m)
	}
	if m := MatchOf(ole, "keramik"); m == nil || m.In != "profile" || m.Hit != "Keranik" {
		t.Errorf("ole: %+v", m)
	}
	// The roles are on no row, so the row shows them.
	if m := MatchOf(vera, "wolkenweiss"); m == nil || m.In != "roles" || m.Before != "Inhaberin, Studio " || m.Hit != "Wolkenweiß" {
		t.Errorf("vera: %+v", m)
	}
	if m := MatchOf(jonas, "keramik bonn"); m != nil {
		t.Errorf("jonas, whose work shows it: %+v", m)
	}
}

// TestWordsFindTheProfileAfterAnUndo holds that the words of a profile,
// read from its text and never kept, are there again when the file is
// opened and when a change is taken back.
func TestWordsFindTheProfileAfterAnUndo(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	found := func(s *Store) int {
		var n int
		s.Read(func(d *Data) {
			out, _, err := d.ListPeople(PeopleQuery{Q: "keramikkurse", Now: t0})
			if err != nil {
				t.Fatal(err)
			}
			n = len(out)
		})
		return n
	}
	if err := s.Update(func(d *Data) error {
		search, _ := d.AddSearch("Gründerin Bonn", 0, t0)
		d.AddFound(Found{URL: "https://www.linkedin.com/in/mara-probe", Name: "Mara Probe", City: "Bonn", Text: "Keramikkurse für Kinder"}, search, 0, t0)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(*Data) error { return errors.New("taken back") }); err == nil {
		t.Fatal("the change was not taken back")
	}
	if n := found(s); n != 1 {
		t.Errorf("after an undo: %d found, want 1", n)
	}
	if n := found(open(t, dir)); n != 1 {
		t.Errorf("after opening: %d found, want 1", n)
	}
}

// TestWordsFindTheProfileAfterTimUndoesAChange holds that Undo of a
// change to a person, which puts back their fields, leaves the words of
// their profile to be found.
func TestWordsFindTheProfileAfterTimUndoesAChange(t *testing.T) {
	s := open(t, t.TempDir())
	var id int64
	if err := s.Update(func(d *Data) error {
		search, _ := d.AddSearch("Gründerin Bonn", 0, t0)
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/mara-probe", Name: "Mara Probe", City: "Bonn", Text: "Keramikkurse für Kinder"}, search, 0, t0)
		id = p.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Edit(func(d *Data) error {
		d.Person(id).Connect(true, t0)
		return nil
	}, PersonThing(id)); err != nil {
		t.Fatal(err)
	}
	u, err := s.Undo()
	mustStep(t, "undo", u, err)
	s.Read(func(d *Data) {
		out, _, err := d.ListPeople(PeopleQuery{Q: "keramikkurse", Now: t0})
		if err != nil || len(out) != 1 {
			t.Errorf("after Undo: %d found, %v, want 1", len(out), err)
		}
	})
}

// TestNewWordsShowTheFirstFilterWithSomeone holds what Tim asked for on 4
// December 2026: on All, a search found nobody there, while people he
// connected with had the word in their profile. With First, the list is
// of the first filter, left to right, that has someone.
func TestNewWordsShowTheFirstFilterWithSomeone(t *testing.T) {
	d := &Data{}
	d.fill()
	d.Exclusions = []*Exclusion{}
	s, _ := d.AddSearch("Gründerin Bonn", 0, t0)
	add := func(name, text string) *Person {
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/" + name, Name: name, City: "Bonn", Text: text}, s, 0, t0)
		return p
	}
	open := add("Mara Probe", "Café am Markt")
	connected := add("Ida Probe", "Café im Park")
	connected.Connect(true, t0)
	rejected := add("Ole Muster", "Keramik und Café")
	rejected.LinkedIn.Review = "rejected"
	snoozed := add("Lea Muster", "Keramik im Atelier")
	snoozed.SnoozedUntil = t0.Add(90 * 24 * time.Hour)

	show := func(q, filter string, first bool) ([]*Person, string) {
		t.Helper()
		out, _, shown, err := d.ShowPeople(PeopleQuery{Q: q, Filter: filter, First: first, Now: t0})
		if err != nil {
			t.Fatal(err)
		}
		return out, shown
	}
	for _, c := range []struct {
		what, q, filter string
		first           bool
		want            string
		who             *Person
	}{
		{"New has someone, so it stays", "cafe", "new", true, "new", open},
		{"Rejected has someone, so it stays though New does too", "cafe", "rejected", true, "rejected", rejected},
		{"New has nobody, Connected is the first with someone", "park", "new", true, "connected", connected},
		{"Connected has nobody, Rejected is the first with someone", "keramik", "connected", true, "rejected", rejected},
		{"Only Snoozed has someone", "atelier", "new", true, "snoozed", snoozed},
		{"Without First the filter asked for stays, empty", "park", "new", false, "new", nil},
		{"Nobody anywhere, so it stays", "glas", "new", true, "new", nil},
		{"Without words it stays", "", "snoozed", true, "snoozed", snoozed},
	} {
		out, shown := show(c.q, c.filter, c.first)
		if shown != c.want {
			t.Errorf("%s: shows %s, want %s", c.what, shown, c.want)
		}
		if c.who == nil && len(out) != 0 || c.who != nil && (len(out) != 1 || out[0] != c.who) {
			t.Errorf("%s: %d people", c.what, len(out))
		}
	}
}
