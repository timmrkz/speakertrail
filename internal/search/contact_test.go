package search

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

// A profile's text keeps everything but the ways to reach the person:
// email addresses and phone numbers go, the dates of jobs stay.
func TestWithoutContact(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Schreib mir: mara@beispiel-keramik.de oder ruf an.", "Schreib mir: oder ruf an."},
		{"Tel. +49 221 1234567\nKeramik", "Tel.\nKeramik"},
		{"Mobil 0171-1234567, Studio 0221 / 123 45 67.", "Mobil , Studio ."},
		{"Schreib an info@bäckerei-probe.example oder jörg@probe.example.", "Schreib an oder ."},
		{"Inhaberin @ Beispiel Keramik", "Inhaberin @ Beispiel Keramik"},
		{"Keramikerin\n2019 - 2023 · 4 Jahre", "Keramikerin\n2019 - 2023 · 4 Jahre"},
		{"01.03.2020 - 31.12.2022", "01.03.2020 - 31.12.2022"},
		{"10/2019 - 03/2023", "10/2019 - 03/2023"},
		{"50667 Köln, 1.200 Follower", "50667 Köln, 1.200 Follower"},
	} {
		if got := WithoutContact(tc.in); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
		}
	}
}

// A line loses the marks that stood around what was taken out, and one
// with nothing to take out keeps every character.
func TestLineWithoutContact(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Keramikerin | lea@studio-probe.example | 0171 2345678", "Keramikerin"},
		{"Keramikerin | lea@studio-probe.example | Köln", "Keramikerin | Köln"},
		{"0171 2345678 • Keramikerin · Köln", "Keramikerin · Köln"},
		{"Keramikerin, +49 171 2345678", "Keramikerin"},
		{"lea@studio-probe.example", ""},
		{"Bäckerin | info@bäckerei-probe.example", "Bäckerin"},
		{"Keramikerin (0171 2345678)", "Keramikerin"},
		{"Keramikerin (lea@studio-probe.example), Köln", "Keramikerin, Köln"},
		{"Inhaberin, 0171 2345678, Köln", "Inhaberin, Köln"},
		{"Inhaberin @ Studio Probe |  Köln |", "Inhaberin @ Studio Probe |  Köln |"},
		{"Inhaberin seit 01.03.2020 - 31.12.2022", "Inhaberin seit 01.03.2020 - 31.12.2022"},
	} {
		if got := LineWithoutContact(tc.in); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Every field of a profile Exa answers comes in without a way to reach
// the person, not only its text (#260). The link stays, since it is who
// they are, digits and all.
func TestExaProfilesComeInWithoutContact(t *testing.T) {
	var r exaProfile
	if err := json.Unmarshal([]byte(`{"title":"Lea Probe","url":"https://www.linkedin.com/in/lea-probe-012345678",
		"text":"# Lea Probe\n\nKeramikerin | lea@studio-probe.example | 0171 2345678\n\nCologne, Germany (DE)\n\n300 connections",
		"entities":[{"type":"person","properties":{"name":"Lea Probe | 0171 2345678","location":"Cologne, Germany",
		"workHistory":[{"title":"Inhaberin, 0221 1234567","dates":{"from":"2023"},"company":{"name":"Studio Probe | lea@studio-probe.example"}}],
		"educationHistory":[{"degree":"Lehre | lea@studio-probe.example","dates":{"from":"2015","to":"2018"},"institution":{"name":"Beispielschule +49 221 1234567"}}]}}]}`), &r); err != nil {
		t.Fatal(err)
	}
	got := profilesOf([]exaProfile{r})
	if len(got) != 1 {
		t.Fatalf("%d profiles", len(got))
	}
	p := got[0]
	if p.URL != "https://www.linkedin.com/in/lea-probe-012345678" || p.Name != "Lea Probe" || p.Headline != "Keramikerin" || p.Location != "Cologne, Germany" {
		t.Errorf("read %q, %q, %q, %q", p.URL, p.Name, p.Headline, p.Location)
	}
	want := []Step{{Title: "Inhaberin", Org: "Studio Probe", From: 2023}, {Education: true, Title: "Lehre", Org: "Beispielschule", From: 2015, To: 2018}}
	if !slices.Equal(p.Career, want) {
		t.Errorf("career %+v, want %+v", p.Career, want)
	}
	if strings.Contains(p.Text, "@") || strings.Contains(p.Text, "2345678") {
		t.Errorf("text %q", p.Text)
	}
}

// So does a page Tim pasted.
func TestAPastedPageComesInWithoutContact(t *testing.T) {
	p, _ := Pasted("Lea Probe\nKeramikerin | lea@studio-probe.example | 0171 2345678\nKöln, Nordrhein-Westfalen, Deutschland\nInfo\nIch töpfere.", "https://www.linkedin.com/in/lea-probe", time.Time{})
	if p.Name != "Lea Probe" || p.Headline != "Keramikerin" || p.Location != "Köln, Nordrhein-Westfalen, Deutschland" {
		t.Errorf("read %q, %q, %q", p.Name, p.Headline, p.Location)
	}
}
