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
	return all(t, "")
}

// unsure are the names marked "# unsure" in testdata: the first name a
// careful person greets them by is in the line, but nothing in the name
// and its link says it for sure, so the draft greets without one.
func unsure(t *testing.T) []row {
	return all(t, "# unsure\t")
}

func all(t *testing.T, mark string) []row {
	t.Helper()
	var out []row
	for _, file := range []string{"testdata/names.tsv", "testdata/blind.tsv", "testdata/realistic.tsv"} {
		out = append(out, read(t, file, mark)...)
	}
	if mark == "" && len(out) < 600 || mark != "" && len(out) < 10 {
		t.Fatalf("only %d names", len(out))
	}
	return out
}

// read reads the lines of a file that start with mark, or the lines
// that are no comment where mark is empty.
func read(t *testing.T, file, mark string) []row {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []row
	s := bufio.NewScanner(f)
	for s.Scan() {
		line, ok := strings.CutPrefix(s.Text(), mark)
		if line == "" || !ok || mark == "" && strings.HasPrefix(line, "#") {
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

// Where the name and its link leave the first name open, the greeting
// goes without one rather than guess.
func TestFirstUnsure(t *testing.T) {
	for _, r := range unsure(t) {
		if got := names.First(r.name, link(r.handle)); got != "" {
			t.Errorf("First(%q, %q) = %q, want none", r.name, r.handle, got)
		}
	}
}

func TestFamily(t *testing.T) {
	for _, r := range append(rows(t), unsure(t)...) {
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
		"beispiel-coaching": "Mara",
		"coach-mara":        "Mara",
		"mara-beispiel":     "Mara",
		"%C3%B6rnek-mara":   "Mara",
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

// The name as the app shows it says which word is the first name,
// also where its link has the family name first, as a handle can be
// written either way. The link only finds the name among other words,
// like a role before it. Tim, 15 December 2026, of a draft that greeted
// "Hallo Probe," while the person page showed "Jonas Probe": "The app
// already knows the first name."
func TestTheNameAsWrittenSaysTheOrderNotItsLink(t *testing.T) {
	for _, c := range []struct{ name, handle, want string }{
		{"Jonas Probe", "probejonas", "Jonas"},
		{"Jonas Probe", "probe-jonas-1a2b3c4", "Jonas"},
		{"Jonas Probe", "probe.jonas", "Jonas"},
		{"Jonas Probe | Gründer", "probe-jonas", "Jonas"},
		{"Jonas Probe – Co-Founder @ Probe GmbH | Netzwerk", "probejonas", "Jonas"},
		{"Dr. Jonas Probe", "probe-jonas-1a2b3c4", "Jonas"},
		{"Jonas Probe, MBA", "probe-jonas-1a2b3c4", "Jonas"},
		{"Jonas Probe 🚀", "probejonas", "Jonas"},
		{"JONAS PROBE", "probejonas", "Jonas"},
		{"Jonas von Probe", "probe-jonas-1a2b3c4", "Jonas"},
		{"Jonas von Probe", "von-probe-jonas", "Jonas"},
		{"Jonas van der Probe", "vanderprobe-jonas", "Jonas"},
		{"Jörg Probe", "probe-joerg", "Jörg"},
		// The name written family name first, with a comma or in
		// capitals, says so itself.
		{"Probe, Jonas", "jonas-probe", "Jonas"},
		{"PROBE Jonas", "probe-jonas-1a2b3c4", "Jonas"},
		{"Probe, Jonas", "probe-jonas", "Jonas"},
		// The same name with its link in its own order reads the same.
		{"Jonas Probe", "jonas-probe", "Jonas"},
		{"Coach Jonas Probe", "jonas-probe-1a2b3c4", "Jonas"},
		{"Tischlerei Probe – Jonas Probe", "jonas-probe", "Jonas"},
		// A link the other way round is the name's only where its two
		// words are the first the name writes, side by side. Otherwise it
		// may join the family name with a trade or a role, and nothing
		// is sure, so the draft greets without a name, never "Hallo
		// Probe," or "Hallo Coach,".
		{"Jonas Probe | Coaching", "coaching-probe", ""},
		{"Jonas Probe – Fotografie", "fotografie-probe", ""},
		{"Jonas Probe | Yoga", "yoga-probe-1a2b3c4", ""},
		{"Coach Jonas Probe", "probe-coach", ""},
		{"Fotograf Jonas Probe", "probe-fotografie", ""},
		{"Coach Jonas Probe", "probe-jonas-1a2b3c4", ""},
		{"Fotograf Jonas Probe", "probejonas", ""},
		{"Jonas Max Probe", "probe-max", ""},
		{"Tischlerei Probe – Jonas Probe", "probe-jonas", ""},
	} {
		if got := names.First(c.name, link(c.handle)); got != c.want {
			t.Errorf("%s at /in/%s is greeted %q, want %q", c.name, c.handle, got, c.want)
		}
	}
}

// A name in other letters takes its first name in Latin letters from the
// link only where the link holds it in the name's own order. Otherwise
// it is greeted as written.
func TestANameInOtherLettersTakesTheLinkInItsOrder(t *testing.T) {
	for _, c := range []struct{ name, handle, want string }{
		{"Олена Бондар", "olena-bondar-8e7d6c5b", "Olena"},
		{"Олена Бондар", "bondar-olena-8e7d6c5b", "Олена"},
		{"Юрий Пробов", "yuriy-probov", "Yuriy"},
		{"Юрий Пробов", "probov-yuriy", "Юрий"},
		{"Νίκος Παππάς", "nikos-pappas-1a2b", "Nikos"},
		{"Νίκος Παππάς", "pappas-nikos-1a2b", "Νίκος"},
		{"Олег Олексенко", "oleg-oleksenko", "Олег"},
		{"Олена", "olena-bondar", ""},
		{"سارة يوسف", "sara-youssef-1a2b", "سارة"},
	} {
		if got := names.First(c.name, link(c.handle)); got != c.want {
			t.Errorf("%s at /in/%s is greeted %q, want %q", c.name, c.handle, got, c.want)
		}
	}
}

// A role or a business before a title is no name, and a business with
// its legal form or "& Partner" greets nobody.
func TestARoleOrABusinessGreetsNobody(t *testing.T) {
	for name, want := range map[string]string{
		"Praxis Dr. Mara Beispiel":            "Mara",
		"Dr. Mara Beispiel | Coach":           "Mara",
		"Zahnarzt Dr. med. Jonas Probe":       "Jonas",
		"Mara Beispiel, Dr.":                  "Mara",
		"Kanzlei Probe & Partner":             "",
		"Beispiel GmbH":                       "",
		"Mara Beispiel e.K.":                  "Mara",
		"Mara Beispiel – Beispiel GmbH":       "Mara",
		"Mara Beispiel, Inhaberin Probe AG":   "Mara",
		"Mara Beispiel 🚀 CEO Probe & Partner": "Mara",
		"Mara Beispiel Dr. med.":              "Mara",
		"Mara Beispiel Prof Dr":               "Mara",
		"Mara Beispiel, Prof. Dr.":            "Mara",
		"Dr. Jonas Probe Dr. med.":            "Jonas",
		"Mara Beispiel & Partner":             "",
		"Probe & Co. KG":                      "",
		"Mara Ek":                             "Mara",
		"Mara Beispiel | Beispiel GmbH":       "Mara",
		"Jonas & Lea | Hochzeitsfotografie":   "",
	} {
		if got := names.First(name, ""); got != want {
			t.Errorf("First(%q) = %q, want %q", name, got, want)
		}
	}
	for _, c := range [][3]string{
		{"Praxis Dr. Mara Beispiel", "praxis-beispiel-1a2b", "Mara"},
		{"Dr. Mara Beispiel | Coach", "coach-beispiel", "Mara"},
		{"Mara Beispiel e.K.", "mara-beispiel-1a2b", "Mara"},
		{"Kanzlei Probe & Partner", "kanzlei-probe", ""},
		{"Praxis Dr. Beispiel", "praxis-beispiel", ""},
		{"Zahnärztin Dr. Beispiel", "zahnaerztin-beispiel", ""},
		{"Dr. Beispiel", "annette-beispiel", "Annette"},
	} {
		if got := names.First(c[0], link(c[1])); got != c[2] {
			t.Errorf("%s at /in/%s is greeted %q, want %q", c[0], c[1], got, c[2])
		}
	}
	// A title at the end keeps the name for finding a person twice.
	if f, l := names.Parts("Mara Beispiel Dr. med."); f != "mara" || l != "beispiel" {
		t.Errorf("Parts of a title at the end: %q %q", f, l)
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
