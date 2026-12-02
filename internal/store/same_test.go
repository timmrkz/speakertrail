package store

import (
	"encoding/json/jsontext"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// A file of a build before 29 November 2026 can hold one person two or
// three times, under spellings of their link, a run's copy open and New
// beside the one Tim connected with and wrote to. Opening it makes them
// one person again, with all Tim did on each, the profile read last, and
// the runs that read them pointing at them. The texts file loses the
// copies' texts.
func TestOpeningJoinsSomeoneKeptUnderTwoSpellings(t *testing.T) {
	dir := t.TempDir()
	old := `{"version":1,"last_id":9,"people":[
	{"id":2,"name":"Lea Beispiel","connected":true,"connected_at":"2026-11-12T10:00:00Z","notes":"Wrote her on 12 November","draft":"Hallo Lea","evidence":"Added by hand","first_seen":"2026-11-12T10:00:00Z","linkedin":{"url":"https://www.linkedin.com/in/Lea-Beispiel-71","handle":"Lea-Beispiel-71","review":"confirmed"},"found_by":[]},
	{"id":3,"name":"Udo Berater","first_seen":"2026-11-13T10:00:00Z","linkedin":{"url":"https://www.linkedin.com/in/udo-berater","handle":"udo-berater","review":"confirmed"},"found_by":[]},
	{"id":5,"name":"Lea Beispiel","headline":"Gründerin, Studio Beispiel","city":"Köln","notes":"Seen again","evidence":"Found by the profile search Gründerin Köln","first_seen":"2026-11-20T10:00:00Z","first_run_id":4,"linkedin":{"url":"https://www.linkedin.com/in/lea-beispiel-71","handle":"lea-beispiel-71","review":"confirmed","roles":"Gründerin, Studio Beispiel","last_active":"2026-11-18T00:00:00Z"},"score":40,"rubric":7,"found_by":[{"search_id":1,"at":"2026-11-20T10:00:00Z"}]},
	{"id":8,"name":"Lea Beispiel","draft":"Hi Lea, noch einmal","first_seen":"2026-11-28T10:00:00Z","linkedin":{"url":"https://www.linkedin.com/in/lea-beispiel-71","handle":"lea-beispiel-71","review":"confirmed"},"found_by":[{"search_id":1,"at":"2026-11-28T10:00:00Z"},{"search_id":6,"at":"2026-11-28T10:00:00Z"}]}
	],"runs":[{"id":4,"kind":"manual","searches":[1],"checks":[],"links":[2,8,5],"reads":[{"person_id":5,"at":"2026-11-20T10:00:00Z","duration_ms":1}]}]}`
	texts := `{"version":1,"texts":{"https://www.linkedin.com/in/lea-beispiel-71":{"text":"# Lea Beispiel\n\nGründerin","at":"2026-11-20T10:00:00Z"}}}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, TextsName), []byte(texts), 0o600); err != nil {
		t.Fatal(err)
	}
	st := open(t, dir)
	if st.Joined() != 2 {
		t.Errorf("joined %d, want 2", st.Joined())
	}
	check := func(d *Data) {
		t.Helper()
		if len(d.People) != 2 || d.People[0].ID != 2 || d.People[1].ID != 3 {
			t.Fatalf("%d people after opening, want Lea and Udo", len(d.People))
		}
		lea := d.People[0]
		at := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
		if !lea.Connected || !lea.ConnectedAt.Equal(at) || !lea.FirstSeen.Equal(at) || lea.Evidence != AddedByHand {
			t.Errorf("Lea is not the one Tim connected with: %+v", lea)
		}
		if lea.Notes != "Wrote her on 12 November\n\nSeen again\n\nHi Lea, noch einmal" || lea.Draft != "Hallo Lea" {
			t.Errorf("notes %q, draft %q", lea.Notes, lea.Draft)
		}
		l := lea.LinkedIn
		if l.URL != "https://www.linkedin.com/in/Lea-Beispiel-71" || l.Text != "# Lea Beispiel\n\nGründerin" || l.Roles == "" || lea.City != "Köln" || lea.Score != 40 || l.LastActive.IsZero() {
			t.Errorf("Lea's profile %+v, %+v", lea, l)
		}
		if len(lea.FoundBy) != 2 || !lea.FoundBy[0].At.Equal(time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)) {
			t.Errorf("found by %+v", lea.FoundBy)
		}
		r := d.Run(4)
		if !slices.Equal(r.Links, []int64{2}) || r.Reads[0].PersonID != 2 {
			t.Errorf("run %+v", r)
		}
	}
	st.Read(check)
	// It is written at once, and the next opening finds nothing to join.
	again := open(t, dir)
	if again.Joined() != 0 {
		t.Errorf("joined %d on the second opening", again.Joined())
	}
	again.Read(check)
	got, _ := os.ReadFile(filepath.Join(dir, TextsName))
	if strings.Count(string(got), "Gründerin") != 1 {
		t.Errorf("texts file %s", got)
	}
}

// What a run finds under another spelling of a link Tim added is the
// person he added.
func TestAddFoundUnderAnotherSpelling(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Gründerin Köln", 0, t0)
	tim, _ := d.AddPage("https://www.linkedin.com/in/Eva-Beispiel", "Eva Beispiel", true, t0)
	tim.Notes = "Wrote her"
	p, isNew := d.AddFound(Found{URL: "https://www.linkedin.com/in/eva-beispiel", Name: "Eva Beispiel"}, s, 1, t0.Add(time.Hour))
	if isNew || p != tim || len(d.People) != 1 || !p.Connected || p.Notes != "Wrote her" || p.LinkedIn.URL != "https://www.linkedin.com/in/Eva-Beispiel" {
		t.Errorf("found %+v, new %v", p, isNew)
	}
}

// A profile page Tim pasted, for someone Exa's index lacked under his
// link, stays when a run finds them under another spelling with Exa's
// older copy. What the copy adds, like when they were last active, is
// kept.
func TestARunKeepsAPastedProfile(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Gründerin Köln", 0, t0)
	p, _ := d.AddPage("https://www.linkedin.com/in/Eva-Beispiel", "Eva Beispiel", true, t0)
	d.Paste(p, Pasted{Text: "Eva Beispiel\nGründerin, Studio Neu\nKöln", Name: "Eva Beispiel", Headline: "Gründerin, Studio Neu", City: "Köln"}, t0)
	later := t0.Add(24 * time.Hour)
	d.AddFound(Found{URL: "https://de.linkedin.com/in/eva-beispiel", Name: "Eva Beispiel", Headline: "Angestellte, Studio Alt",
		Text: "# Eva Beispiel\n\nAngestellte, Studio Alt", LastActive: later, Roles: "Gründerin, Studio Neu"}, s, 1, later)
	l := p.LinkedIn
	if !strings.HasPrefix(l.Text, "Eva Beispiel\nGründerin") || p.Headline != "Gründerin, Studio Neu" || !l.LastActive.Equal(later) || l.Roles == "" {
		t.Errorf("after the run %+v, %+v", p, l)
	}
	// A text Exa gave is replaced by the newer one Exa gives.
	q, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/udo-berater", Name: "Udo Berater", Text: "# Udo Berater\n\nAlt"}, s, 1, t0)
	d.AddFound(Found{URL: "https://www.linkedin.com/in/udo-berater", Name: "Udo Berater", Text: "# Udo Berater\n\nNeu", Headline: "Neu"}, s, 2, later)
	if q.LinkedIn.Text != "# Udo Berater\n\nNeu" || q.Headline != "Neu" {
		t.Errorf("Exa's newer text %q, headline %q", q.LinkedIn.Text, q.Headline)
	}
}

// join names every field of a person, so one a later change adds, like
// when a person is snoozed until, is not lost when copies are joined.
// A new field is added to join first, then here.
func TestJoinNamesEveryField(t *testing.T) {
	joined := []string{"ID", "Name", "Headline", "City", "Connected", "ConnectedAt", "ConnectedFit", "ConnectedPlace", "SnoozedUntil",
		// Read and dropped when the file opens, before the join.
		"Decision", "DecidedAt",
		"Notes", "Evidence", "FirstSeen", "UpdatedAt", "FirstRunID", "LinkedIn", "Draft", "DraftedAt",
		"Signals", "Score", "Rubric", "FoundBy", "ToRead", "ReadError", "Unknown"}
	for f := range reflect.TypeFor[Person]().Fields() {
		if !slices.Contains(joined, f.Name) {
			t.Errorf("Person.%s is new: take it into Person.join, then name it here", f.Name)
		}
	}
}

// A snooze on either copy stays, the later one when both have one, so
// a copy a run made does not bring back someone Tim set aside. Someone
// he connected with on one copy waits for nothing, as Connect has it.
func TestOpeningKeepsASnooze(t *testing.T) {
	d := &Data{}
	d.fill()
	p := &Person{ID: 1, Name: "Ida Muster", LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/ida-muster"}}
	o := &Person{ID: 2, Name: "Ida Muster", SnoozedUntil: t0.AddDate(0, 6, 0), LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/Ida-Muster"}}
	d.People = []*Person{p, o}
	if n := d.joinCopies(); n != 1 {
		t.Fatalf("joined %d", n)
	}
	if !p.SnoozedUntil.Equal(t0.AddDate(0, 6, 0)) || !p.Snoozed(t0) {
		t.Errorf("the snooze went: %v", p.SnoozedUntil)
	}
	q := &Person{ID: 3, SnoozedUntil: t0.AddDate(0, 3, 0), LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/jan-muster"}}
	r := &Person{ID: 4, SnoozedUntil: t0.AddDate(0, 12, 0), LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/Jan-Muster"}}
	d.People = []*Person{q, r}
	d.joinCopies()
	if !q.SnoozedUntil.Equal(t0.AddDate(0, 12, 0)) {
		t.Errorf("not the later snooze: %v", q.SnoozedUntil)
	}
	// A snooze that ended, or that Tim took back, gives way to one that
	// still runs on the other copy.
	x := &Person{ID: 7, SnoozedUntil: t0.Add(-time.Hour), LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/kai-muster"}}
	y := &Person{ID: 8, SnoozedUntil: t0.AddDate(0, 3, 0), LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/Kai-Muster"}}
	d.People = []*Person{x, y}
	d.joinCopies()
	if !x.Snoozed(t0) {
		t.Errorf("an ended snooze won: %v", x.SnoozedUntil)
	}
	u := &Person{ID: 5, SnoozedUntil: t0.AddDate(0, 3, 0), LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/uwe-muster"}}
	v := &Person{ID: 6, Connected: true, ConnectedAt: t0, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/Uwe-Muster"}}
	d.People = []*Person{u, v}
	d.joinCopies()
	if !u.Connected || !u.SnoozedUntil.IsZero() {
		t.Errorf("connected %v, snoozed until %v", u.Connected, u.SnoozedUntil)
	}
}

// What a newer build wrote on either copy stays when they are joined,
// the kept copy's where both have it, and on the profile that of the
// copy whose profile stays.
func TestJoiningKeepsWhatANewerBuildWrote(t *testing.T) {
	v := func(s string) jsontext.Value { return jsontext.Value(s) }
	for _, otherBetter := range []bool{false, true} {
		p := &Person{ID: 1, Name: "Ida Muster", Unknown: map[string]jsontext.Value{"a": v("1"), "both": v(`"p"`)},
			LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/ida-muster", Unknown: map[string]jsontext.Value{"pl": v("1"), "both": v(`"p"`)}}}
		o := &Person{ID: 2, Name: "Ida Muster", Unknown: map[string]jsontext.Value{"b": v("2"), "both": v(`"o"`)},
			LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/Ida-Muster", Unknown: map[string]jsontext.Value{"ol": v("2"), "both": v(`"o"`)}}}
		if otherBetter {
			o.LinkedIn.Text = "# Ida Muster\n\nKeramikerin"
		}
		d := &Data{}
		d.fill()
		d.People = []*Person{p, o}
		if n := d.joinCopies(); n != 1 {
			t.Fatalf("joined %d", n)
		}
		if len(p.Unknown) != 3 || string(p.Unknown["both"]) != `"p"` {
			t.Errorf("person kept %v", p.Unknown)
		}
		want := `"p"`
		if otherBetter {
			want = `"o"`
		}
		if l := p.LinkedIn.Unknown; len(l) != 3 || string(l["both"]) != want {
			t.Errorf("other profile better %v: profile kept %v", otherBetter, l)
		}
	}
}

// A page Tim pasted on one copy stays when the other copy has a profile
// Exa gave later, headline and all.
func TestOpeningKeepsAPastedPage(t *testing.T) {
	d := &Data{}
	d.fill()
	p := &Person{ID: 1, Name: "Eva Beispiel", Headline: "Gründerin, Studio Neu", LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/Eva-Beispiel"}}
	d.SetProfileText(p, "Eva Beispiel\nGründerin, Studio Neu", t0)
	o := &Person{ID: 2, Name: "Eva Beispiel", LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/eva-beispiel", Roles: "Angestellte"}}
	d.SetProfileText(o, "# Eva Beispiel\n\nAngestellte", t0.Add(24*time.Hour))
	d.People = []*Person{p, o}
	if n := d.joinCopies(); n != 1 || len(d.People) != 1 {
		t.Fatalf("joined %d", n)
	}
	if p.LinkedIn.Text != "Eva Beispiel\nGründerin, Studio Neu" || p.Headline != "Gründerin, Studio Neu" {
		t.Errorf("the pasted page went: %q, %q", p.LinkedIn.Text, p.Headline)
	}
	// The other way round, the pasted page comes over.
	q := &Person{ID: 3, Headline: "Alt", LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/udo-berater"}}
	d.SetProfileText(q, "# Udo Berater\n\nAlt", t0.Add(48*time.Hour))
	r := &Person{ID: 4, Headline: "Neu", LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/Udo-Berater"}}
	d.SetProfileText(r, "Udo Berater\nNeu", t0)
	d.People = []*Person{q, r}
	d.joinCopies()
	if q.LinkedIn.Text != "Udo Berater\nNeu" || q.Headline != "Neu" {
		t.Errorf("the pasted page did not come over: %q, %q", q.LinkedIn.Text, q.Headline)
	}
}

// A profile under a link with another name is the person here whose
// name and work it shares: LinkedIn gives a profile a new link when the
// name in it changes, and Exa's index can hold the old one. The link
// joins theirs, so the next run knows them by it.
func TestAddFoundKnowsSomeoneUnderAnotherLink(t *testing.T) {
	known := Found{URL: "https://www.linkedin.com/in/mara-beispiel", Name: "Mara Beispiel", Headline: "Gründerin, Studio Beispiel",
		City: "Köln", Roles: "Gründerin, Studio Beispiel", BornAbout: 1994}
	for _, c := range []struct {
		why   string
		found Found
		same  bool
	}{
		{"a new link", Found{URL: "https://www.linkedin.com/in/mara-beispiel-koeln", Name: "Mara Beispiel", Roles: "Gründerin, Studio Beispiel", City: "Köln"}, true},
		{"the same headline, a title", Found{URL: "https://www.linkedin.com/in/mb-1", Name: "Dr. Mara Beispiel", Headline: "Gründerin,  Studio Beispiel", City: "Köln"}, true},
		{"no city", Found{URL: "https://www.linkedin.com/in/mb-2", Name: "Mara Beispiel", Roles: "Gründerin, Studio Beispiel"}, false},
		// Only likely, so none: a wrong match is a person lost under
		// another's name.
		{"married", Found{URL: "https://www.linkedin.com/in/mara-muster", Name: "Mara Muster", Roles: "Gründerin, Studio Beispiel", City: "Köln", BornAbout: 1995}, false},
		{"a namesake", Found{URL: "https://www.linkedin.com/in/mara-beispiel-2", Name: "Mara Beispiel", Headline: "Yogalehrerin", Roles: "Inhaberin, Yoga Nord", City: "Köln"}, false},
		{"a namesake elsewhere", Found{URL: "https://www.linkedin.com/in/mara-beispiel-3", Name: "Mara Beispiel", Roles: "Gründerin, Studio Beispiel", City: "Bonn"}, false},
		{"a namesake older", Found{URL: "https://www.linkedin.com/in/mara-beispiel-4", Name: "Mara Beispiel", Roles: "Gründerin, Studio Beispiel", BornAbout: 1970}, false},
		{"her partner", Found{URL: "https://www.linkedin.com/in/udo-beispiel", Name: "Udo Beispiel", Roles: "Gründerin, Studio Beispiel", City: "Köln"}, false},
	} {
		t.Run(c.why, func(t *testing.T) {
			d := &Data{}
			d.fill()
			s, _ := d.AddSearch("Gründerin Köln", 0, t0)
			p, _ := d.AddFound(known, s, 1, t0)
			p.Connect(true, t0)
			p.Notes = "Wrote her"
			q, isNew := d.AddFound(c.found, s, 2, t0.Add(time.Hour))
			if c.same != (q == p) || isNew == c.same || len(d.People) != map[bool]int{true: 1, false: 2}[c.same] {
				t.Fatalf("same %v, new %v, %d people", q == p, isNew, len(d.People))
			}
			if !c.same {
				return
			}
			if !p.Connected || p.Notes != "Wrote her" || p.LinkedIn.URL != known.URL || !slices.Equal(p.LinkedIn.Also, []string{c.found.URL}) {
				t.Errorf("after the run %+v", p)
			}
			if d.PersonByProfile(c.found.URL) != p {
				t.Error("the other link does not lead to her")
			}
		})
	}
}

// When two people here fit a profile, its facts do not tell whose it
// is, and it is someone new. So is a profile Tim rejected.
// Work many have, a role with no organisation or a headline of a word
// or two, tells nobody apart, even under one name in one city.
func TestCommonWorkTellsNobodyApart(t *testing.T) {
	for _, c := range []struct{ name, roles, headline string }{
		{"Anna Schmitz", "Yogalehrerin, Selbstständig", ""},
		{"Anna Schmitz", "Yogalehrerin", ""},
		{"Anna Schmitz", "", "Yogalehrerin"},
		{"Anna Schmitz", "", "Yoga · Köln"},
	} {
		d := &Data{}
		d.fill()
		s, _ := d.AddSearch("Yogalehrerin Köln", 0, t0)
		f := Found{URL: "https://www.linkedin.com/in/anna-schmitz-1", Name: c.name, Roles: c.roles, Headline: c.headline, City: "Köln"}
		d.AddFound(f, s, 1, t0)
		f.URL = "https://www.linkedin.com/in/anna-schmitz-2"
		if _, isNew := d.AddFound(f, s, 2, t0); !isNew {
			t.Errorf("%q, %q: two of one name were one", c.roles, c.headline)
		}
	}
}

func TestAProfileTwoFitIsSomeoneNew(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Gründerin Köln", 0, t0)
	f := Found{Name: "Mara Beispiel", Roles: "Gründerin, Studio Beispiel", City: "Köln"}
	for i, link := range []string{"mara-beispiel-1", "mara-beispiel-2"} {
		d.People = append(d.People, &Person{ID: int64(10 + i), Name: f.Name, City: f.City, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/" + link, Roles: f.Roles}})
	}
	f.URL = "https://www.linkedin.com/in/mara-beispiel-3"
	if _, isNew := d.AddFound(f, s, 2, t0); !isNew {
		t.Error("a profile two fit went to one of them")
	}
	e := &Data{}
	e.fill()
	f.URL = "https://www.linkedin.com/in/mara-beispiel-1"
	p, _ := e.AddFound(f, s, 1, t0)
	p.LinkedIn.Review = "rejected"
	f.URL = "https://www.linkedin.com/in/mara-beispiel-2"
	if _, isNew := e.AddFound(f, s, 2, t0); !isNew {
		t.Error("a profile went to someone whose profile Tim rejected")
	}
}

// Someone Tim added from a link with no name in it, /in/ACoAAB12345,
// whose page he pasted, is the profile a run finds under their name.
// They take that link, which LinkedIn opens and Exa knows, and keep the
// pasted page.
func TestALinkWithNoNameTakesTheirs(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Gründerin Köln", 0, t0)
	nameless := "https://www.linkedin.com/in/ACoAAB12345"
	p, _, _ := d.AddLink(nameless, "ACoAAB12345", 0, t0)
	d.Paste(p, Pasted{Text: "Mara Beispiel\nGründerin, Studio Beispiel", Name: "Mara Beispiel", Headline: "Gründerin, Studio Beispiel", City: "Köln"}, t0)
	link := "https://de.linkedin.com/in/mara-beispiel-71"
	q, isNew := d.AddFound(Found{URL: link, Name: "Mara Beispiel", Headline: "Gründerin, Studio Beispiel", City: "Köln", Text: "# Mara Beispiel"}, s, 1, t0.Add(time.Hour))
	if isNew || q != p || p.LinkedIn.URL != link || p.LinkedIn.Handle != "mara-beispiel-71" || !slices.Equal(p.LinkedIn.Also, []string{nameless}) {
		t.Fatalf("found %+v, new %v", q.LinkedIn, isNew)
	}
	if !p.Connected || !strings.HasPrefix(p.LinkedIn.Text, "Mara Beispiel\n") || d.PersonByProfile(nameless) != p {
		t.Errorf("after the run %+v", p)
	}
	if !d.textsChanged {
		t.Error("the text is kept under the old link")
	}
}

// Opening a file joins copies under two links by their facts, where each
// is the other's one match, and keeps both links.
func TestOpeningJoinsCopiesUnderTwoLinks(t *testing.T) {
	d := &Data{}
	d.fill()
	add := func(id int64, link, name, roles, city string) *Person {
		p := &Person{ID: id, Name: name, City: city, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/" + link, Roles: roles, Review: "confirmed"}}
		d.People = append(d.People, p)
		return p
	}
	mara := add(1, "mara-beispiel", "Mara Beispiel", "Gründerin, Studio Beispiel", "Köln")
	mara.Connected, mara.Notes = true, "Wrote her"
	add(2, "mara-beispiel-koeln", "Mara Beispiel", "Gründerin, Studio Beispiel", "Köln")
	// Three namesakes with one role: none is told from the others.
	add(3, "eva-probe-1", "Eva Probe", "Inhaberin, Probe Atelier", "Essen")
	add(4, "eva-probe-2", "Eva Probe", "Inhaberin, Probe Atelier", "Essen")
	add(5, "eva-probe-3", "Eva Probe", "Inhaberin, Probe Atelier", "Essen")
	// Two Tim worked on both are two to him.
	add(6, "ida-neu-1", "Ida Neu", "Inhaberin, Neu Keramik", "Bonn").Connected = true
	add(7, "ida-neu-2", "Ida Neu", "Inhaberin, Neu Keramik", "Bonn").Notes = "Not her"
	if n := d.joinCopies(); n != 1 || len(d.People) != 6 {
		t.Fatalf("joined %d, %d people", n, len(d.People))
	}
	if !mara.Connected || mara.Notes != "Wrote her" || !slices.Equal(mara.LinkedIn.Also, []string{"https://www.linkedin.com/in/mara-beispiel-koeln"}) {
		t.Errorf("Mara %+v", mara)
	}
}

// The texts are kept by link, so Undo of a step that gave someone their
// link keeps their text under the link it puts back.
func TestUndoOfANewLinkKeepsTheText(t *testing.T) {
	dir := t.TempDir()
	st := open(t, dir)
	nameless := "https://www.linkedin.com/in/ACoAAB12345"
	var id int64
	if err := st.Update(func(d *Data) error {
		p, _, _ := d.AddLink(nameless, "ACoAAB12345", 0, t0)
		d.Paste(p, Pasted{Text: "Mara Beispiel\nGründerin", Name: "Mara Beispiel"}, t0)
		id = p.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Edit(func(d *Data) error {
		d.KnownAs(d.Person(id), "https://www.linkedin.com/in/mara-beispiel")
		return nil
	}, PersonThing(id)); err != nil {
		t.Fatal(err)
	}
	if u, err := st.Undo(); err != nil || !u.Done {
		t.Fatalf("undo %+v, %v", u, err)
	}
	open(t, dir).Read(func(d *Data) {
		if l := d.Person(id).LinkedIn; l.URL != nameless || l.Text != "Mara Beispiel\nGründerin" {
			t.Errorf("after the undo, opened again: %q, %q", l.URL, l.Text)
		}
	})
}
