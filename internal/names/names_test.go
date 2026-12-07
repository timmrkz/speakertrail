package names_test

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/timmrkz/speakertrail/internal/names"
)

// row is one line of testdata/names.tsv.
type row struct {
	name, handle, first, family string
}

// rows reads the invented names in testdata: names.tsv, written with the
// rules, and blind.tsv and realistic.tsv, written blind to measure them.
func rows(t *testing.T) []row {
	t.Helper()
	var out []row
	for _, file := range []string{"testdata/names.tsv", "testdata/blind.tsv", "testdata/realistic.tsv"} {
		out = append(out, read(t, file)...)
	}
	if len(out) < 600 {
		t.Fatalf("only %d names", len(out))
	}
	return out
}

func read(t *testing.T, file string) []row {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []row
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		c := strings.Split(line, "\t")
		if len(c) != 4 {
			t.Fatalf("%q has %d columns, want 4", line, len(c))
		}
		out = append(out, row{c[0], c[1], c[2], c[3]})
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func link(handle string) string {
	if handle == "" {
		return ""
	}
	return "https://www.linkedin.com/in/" + handle
}

func TestFirst(t *testing.T) {
	for _, r := range rows(t) {
		if got := names.First(r.name, link(r.handle)); got != r.first {
			t.Errorf("First(%q, %q) = %q, want %q", r.name, r.handle, got, r.first)
		}
	}
}

func TestFamily(t *testing.T) {
	for _, r := range rows(t) {
		if r.family == "?" {
			continue
		}
		if got := names.Family(r.name); got != r.family {
			t.Errorf("Family(%q) = %q, want %q", r.name, got, r.family)
		}
	}
}

// The link says the order of a name only where it joins two of its
// words, so a link made from a business that holds one of them changes
// nothing.
func TestALinkWithOneWordOfTheNameSaysNothing(t *testing.T) {
	for handle, want := range map[string]string{
		"beispiel-coaching":     "Mara",
		"coach-mara":            "Mara",
		"mara-beispiel":         "Mara",
		"%C3%B6rnek-mara":       "Mara",
	} {
		if got := names.First("Mara Beispiel", link(handle)); got != want {
			t.Errorf("Mara Beispiel at /in/%s: %q, want %q", handle, got, want)
		}
	}
	for _, l := range []string{"", "not a link", "https://www.linkedin.com/company/beispiel", "https://www.linkedin.com/in/"} {
		if got := names.First("Mara Beispiel", l); got != "Mara" {
			t.Errorf("Mara Beispiel at %q: %q", l, got)
		}
	}
}

// A link that holds the name the other way round from how the person
// writes it says nothing for sure, since a handle can be written either
// way. A family name in a greeting reads as an insult in German, so the
// draft leaves … for Tim rather than guess (Tim, 7 December 2026).
func TestALinkTheOtherWayRoundGreetsNobody(t *testing.T) {
	for _, c := range []struct{ name, handle string }{
		{"Fabian Probe", "probe-fabian-1a2b3c4"},
		{"Fabian Probe", "probefabian"},
		{"Fabian Probe | Gründer", "probe-fabian"},
		{"Dr. Fabian Probe", "probe-fabian-1a2b3c4"},
		{"Fabian Probe, MBA", "probe-fabian-1a2b3c4"},
		{"Fabian von Probe", "probe-fabian-1a2b3c4"},
		{"Probe Fabian", "fabian-probe-1a2b3c4"},
		{"PROBE Fabian", "probe-fabian-1a2b3c4"},
		{"FABIAN Probe", "fabian-probe-1a2b3c4"},
	} {
		if got := names.First(c.name, link(c.handle)); got != "" {
			t.Errorf("%s at /in/%s is greeted %q, want nobody", c.name, c.handle, got)
		}
	}
}

// One word alone may be a first or a family name, "Weber" as much as
// "Mara", so it greets nobody. LinkedIn's own short form, the first name
// and the initial of the family name, does.
func TestOneWordAloneGreetsNobody(t *testing.T) {
	for name, want := range map[string]string{
		"Weber":         "",
		"Probe 🚀":       "",
		"Probe, MBA":    "",
		"Probe MBA":     "",
		"Mara B.":       "Mara",
		"Dr. Probe":     "",
		"Kröger | Yoga": "",
	} {
		if got := names.First(name, ""); got != want {
			t.Errorf("First(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestSame(t *testing.T) {
	for _, c := range []struct {
		a, b        string
		same, first bool
	}{
		{"Mara Beispiel", "mara beispiel", true, true},
		{"Dr. Mara Beispiel, MBA", "Mara Beispiel", true, true},
		{"Jörg Probe", "Joerg Probe", true, true},
		{"Mara Beispiel", "Mara Muster", false, true},
		{"Mara Beispiel", "Lea Beispiel", false, false},
		{"Beispiel", "Beispiel", false, true},
		{"", "", false, false},
	} {
		if got := names.Same(c.a, c.b); got != c.same {
			t.Errorf("Same(%q, %q) = %v", c.a, c.b, got)
		}
		if got := names.SameFirst(c.a, c.b); got != c.first {
			t.Errorf("SameFirst(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
