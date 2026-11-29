package engine

import (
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
