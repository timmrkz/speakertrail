package store

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProfileKey(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.linkedin.com/in/lea-beispiel":         "lea-beispiel",
		"https://de.linkedin.com/in/Lea-Beispiel/":         "lea-beispiel",
		"https://LinkedIn.com/in/LEA-BEISPIEL?trk=x":       "lea-beispiel",
		"https://www.linkedin.com/in/J%C3%B6rg-Probe":      "jörg-probe",
		"https://www.linkedin.com/in/jörg-probe":          "jörg-probe",
		"https://www.linkedin.com/in/j%C3%B6rg-probe/de":   "jörg-probe",
		"https://www.linkedin.com/company/studio-beispiel": "",
		"https://www.xing.com/in/lea-beispiel":             "",
		"https://www.linkedin.com/in/%zz":                  "",
	} {
		if got := ProfileKey(in); got != want {
			t.Errorf("ProfileKey(%q) = %q, want %q", in, got, want)
		}
	}
}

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
