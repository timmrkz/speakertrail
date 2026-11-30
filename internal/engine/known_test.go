package engine

import (
	"errors"
	"slices"
	"testing"

	"github.com/timmrkz/speakertrail/internal/linkedin"
	"github.com/timmrkz/speakertrail/internal/search"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Someone Tim connected with, wrote to and took notes on is the same
// person when a run finds their profile under another spelling of its
// link, as Exa's index holds many: other capitals, an umlaut escaped or
// in two code points, de.linkedin.com, a slash at the end. Before 29
// November 2026 each spelling was a new person, open and New, with no
// notes and no message, and Tim met the same woman three times.
func TestARunKnowsSomeoneUnderAnotherSpellingOfTheirLink(t *testing.T) {
	for _, c := range []struct{ tim, exa string }{
		{"https://www.linkedin.com/in/Lea-Beispiel-71", "https://de.linkedin.com/in/lea-beispiel-71/"},
		{"https://www.linkedin.com/in/lea-beispiel-71", "https://www.linkedin.com/in/Lea-Beispiel-71"},
		{"https://www.linkedin.com/in/J%C3%B6rg-Probe", "https://de.linkedin.com/in/j%c3%b6rg-probe"},
		{"https://www.linkedin.com/in/jörg-probe", "https://www.linkedin.com/in/jörg-probe"},
		{"https://www.linkedin.com/in/jörg-probe", "https://www.linkedin.com/in/J%C3%96RG-PROBE/de"},
	} {
		t.Run(c.exa, func(t *testing.T) {
			found := invented[0]
			found.URL = c.exa
			e, st := newEngine(t, &finder{profiles: []search.Profile{found}})
			var id int64
			if err := st.Update(func(d *store.Data) error {
				p, _ := d.AddPage(linkedin.Link(c.tim), "Lea Beispiel", true, t0)
				p.Notes, p.Draft = "Wrote her on 20 November", "Hallo Lea, ..."
				id = p.ID
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			run, _, err := e.Start("manual", 0)
			if err != nil {
				t.Fatal(err)
			}
			e.Wait()
			st.Read(func(d *store.Data) {
				if len(d.People) != 1 {
					t.Fatalf("%d people after the run, want Lea once", len(d.People))
				}
				p := d.People[0]
				if p.ID != id || !p.Connected || p.Notes == "" || p.Draft == "" || len(p.FoundBy) != 1 {
					t.Errorf("Lea after the run: %+v", p)
				}
				if r := d.Run(run); r.Checks[0].PeopleNew != 0 || r.Checks[0].PeopleFound != 1 {
					t.Errorf("the check says %+v", r.Checks[0])
				}
			})
		})
	}
}

// Two spellings of one profile in one answer of Exa are one person
// found, and two in one paste are one person added.
func TestTwoSpellingsAtOnceAreOnePerson(t *testing.T) {
	a, b := invented[0], invented[0]
	a.URL, b.URL = "https://www.linkedin.com/in/Lea-Beispiel", "https://de.linkedin.com/in/lea-beispiel/"
	e, st := newEngine(t, &finder{profiles: []search.Profile{a, b}})
	run, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		if c := d.Run(run).Checks[0]; len(d.People) != 1 || c.PeopleFound != 1 || c.PeopleNew != 1 {
			t.Errorf("%d people, check %+v", len(d.People), c)
		}
	})
	if links, _ := Links("linkedin.com/in/Ida-Probe https://de.linkedin.com/in/ida-probe/"); len(links) != 1 {
		t.Errorf("Links = %q, want one", links)
	}
}

// Someone Tim added from a link with no name in it, /in/ACoAAB12345, as
// LinkedIn gives in a list of connections, is known to no search. A page
// of theirs he pastes while they are open gives them the link with
// their name, and a run that finds them under it knows them.
func TestAPastedPageGivesALinkWithNoNameTheirs(t *testing.T) {
	found := invented[0]
	found.URL = "https://de.linkedin.com/in/Lea-Beispiel-9/"
	e, st := newEngine(t, &finder{profiles: []search.Profile{found}})
	nameless := "https://www.linkedin.com/in/ACoAAB12345"
	var id int64
	_ = st.Update(func(d *store.Data) error {
		p, _, _ := d.AddLink(nameless, "ACoAAB12345", 0, t0)
		p.ToRead, p.Notes, id = false, "Wrote her", p.ID
		return nil
	})
	page := "Home\n\nLea Beispiel\n· 1st\n\nGründerin, Studio Beispiel\nKöln, Nordrhein-Westfalen, Deutschland\nAbout\nIch gestalte."
	links := []string{"https://www.linkedin.com/in/lea-beispiel-9/overlay/contact-info/", "/in/lea-beispiel-9/recent-activity/all/", "/in/otto-muster/"}
	if got, err := e.Whose(page, links, id); err != nil || got != id {
		t.Fatalf("Whose = %d, %v, want %d", got, err, id)
	}
	if _, err := e.Whose(page, links, 0); !errors.Is(err, ErrNobodyPasted) {
		t.Errorf("with nobody open: %v", err)
	}
	// Someone else's page while she is open, once she has a name, is not
	// hers.
	_ = st.Update(func(d *store.Data) error { d.Person(id).Name = "Lea Beispiel"; return nil })
	otto := "Home\n\nOtto Muster\n· 1st\n\nInhaber, Muster Bau\nAbout\nIch baue."
	if _, err := e.Whose(otto, []string{"/in/otto-muster/", "/in/otto-muster/details/"}, id); !errors.Is(err, ErrNobodyPasted) {
		t.Errorf("Otto's page while she is open: %v", err)
	}
	if _, err := e.Paste(id, page, links, false); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		l := d.Person(id).LinkedIn
		if l.URL != "https://www.linkedin.com/in/lea-beispiel-9" || !slices.Equal(l.Also, []string{nameless}) {
			t.Errorf("after the paste %+v", l)
		}
	})
	run, _, err := e.Start("manual", 0)
	if err != nil {
		t.Fatal(err)
	}
	e.Wait()
	st.Read(func(d *store.Data) {
		if p := d.Person(id); len(d.People) != 1 || !p.Connected || p.Notes != "Wrote her" || d.Run(run).Checks[0].PeopleNew != 0 {
			t.Errorf("%d people after the run, %+v", len(d.People), p)
		}
	})
	// Undo of the paste puts the link back, with the text under it.
	for {
		u, err := st.Undo()
		if err != nil || !u.Done {
			t.Fatalf("undo %+v, %v", u, err)
		}
		if u.Shows != nil && *u.Shows == store.PersonThing(id) {
			break
		}
	}
	st.Read(func(d *store.Data) {
		if l := d.Person(id).LinkedIn; l.URL != nameless || len(l.Also) != 0 {
			t.Errorf("after the undo %+v", l)
		}
	})
}
