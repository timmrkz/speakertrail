package store

import (
	"testing"
	"time"
)

// A draft keeps the greeting it was made with. One made when the app
// read a family name as the first name, like "Hallo Probe," for "Jonas
// Probe" at /in/probejonas, greets the first name the person page shows,
// and nothing else in it changes (Tim's report of 15 December 2026, #222).
func TestAnOldDraftNoLongerGreetsTheFamilyName(t *testing.T) {
	const rest = "\n\nich freu mich, Probe Holz ist toll.\n\nViele Grüße\nTim"
	for _, c := range []struct{ about, name, link, draft, want string }{
		{"the report", "Jonas Probe", "https://www.linkedin.com/in/probejonas/",
			"Hallo Probe," + rest, "Hallo Jonas," + rest},
		{"another greeting word", "Jonas Probe", "https://www.linkedin.com/in/probe-jonas-1a2b3c4",
			"Hi Probe!" + rest, "Hi Jonas!" + rest},
		{"two greeting words", "Jonas Probe", "",
			"Guten Morgen Probe," + rest, "Guten Morgen Jonas," + rest},
		{"in capitals", "JONAS PROBE", "",
			"Hallo PROBE," + rest, "Hallo Jonas," + rest},
		{"a title and the name", "Dr. med. Mara Beispiel", "https://www.linkedin.com/in/beispiel-mara",
			"Hallo Beispiel," + rest, "Hallo Mara," + rest},
		{"no first name for sure greets without one", "Dr. Beispiel", "",
			"Hallo Beispiel," + rest, "Hallo," + rest},
		{"a family name of two words", "Jonas von Probe", "",
			"Hallo Probe," + rest, "Hallo Jonas," + rest},
	} {
		if got := Regreet(c.draft, c.name, c.link); got != c.want {
			t.Errorf("%s: %q, want %q", c.about, got, c.want)
		}
	}
}

// What Tim wrote himself, and a greeting that is right, stay as they are.
func TestAGreetingThatIsNoFamilyNameStays(t *testing.T) {
	const rest = "\n\nich freu mich.\n\nViele Grüße\nTim"
	for _, c := range []struct{ about, name, draft string }{
		{"the first name", "Jonas Probe", "Hallo Jonas," + rest},
		{"no name", "Jonas Probe", "Hallo," + rest},
		{"a nickname Tim wrote", "Jonas Probe", "Hey Jo," + rest},
		{"formal, as Tim may write", "Jonas Probe", "Hallo Herr Probe," + rest},
		{"formal with a title", "Dr. Jonas Probe", "Hallo Dr. Probe," + rest},
		{"Frau", "Mara Beispiel", "Liebe Frau Beispiel," + rest},
		{"the family name later in the text", "Jonas Probe", "Hallo Jonas,\n\nHallo Probe, " + rest},
		{"the family name inside the first line", "Jonas Probe", "Hallo, Probe Holz hat mich begeistert." + rest},
		{"the family name in a sentence on the first line", "Jonas Probe", "Ich kenne Probe Holz schon lange." + rest},
		{"a name written family name first, as the page shows it", "Probe Jonas", "Hallo Probe," + rest},
		{"one word alone", "Probe", "Hallo Probe," + rest},
		{"the whole name", "Jonas Probe", "Hallo Jonas Probe," + rest},
		{"the whole name after two words", "Jonas Probe", "Lieber Jonas Probe," + rest},
		{"first and family name the same", "Thomas Thomas", "Hallo Thomas," + rest},
		{"no draft", "Jonas Probe", ""},
	} {
		if got := Regreet(c.draft, c.name, ""); got != c.draft {
			t.Errorf("%s: %q became %q", c.about, c.draft, got)
		}
	}
}

// Opening the app's file mends every draft that greets a family name,
// and says whom it changed, by id.
func TestRegreetMendsEveryDraftAndSaysWhom(t *testing.T) {
	at := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	d := &Data{People: []*Person{
		{ID: 1, Name: "Jonas Probe", LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/probejonas"}, Draft: "Hallo Probe,\n\nText", DraftedAt: at},
		{ID: 2, Name: "Mara Beispiel", Draft: "Hallo Mara,\n\nText", DraftedAt: at},
		{ID: 3, Name: "Lea Muster", Draft: "Hallo Muster,\n\nText", DraftedAt: at},
		{ID: 4, Name: "Tom Testmann"},
	}}
	ids := d.Regreet()
	if len(ids) != 2 || ids[0] != 1 || ids[1] != 3 {
		t.Fatalf("changed %v, want [1 3]", ids)
	}
	for id, want := range map[int64]string{1: "Hallo Jonas,\n\nText", 2: "Hallo Mara,\n\nText", 3: "Hallo Lea,\n\nText", 4: ""} {
		if got := d.Person(id).Draft; got != want {
			t.Errorf("person %d: %q, want %q", id, got, want)
		}
	}
	if !d.Person(1).DraftedAt.Equal(at) {
		t.Error("the draft's time changed")
	}
	// It mends once. A greeting written afterwards stays, whatever it
	// is, so a start never undoes what Tim wrote.
	d.Person(2).Draft = "Hallo Beispiel,\n\nText"
	if again := d.Regreet(); len(again) != 0 || d.Person(2).Draft != "Hallo Beispiel,\n\nText" {
		t.Errorf("a second time changed %v: %q", again, d.Person(2).Draft)
	}
	if !d.Regreeted {
		t.Error("not marked as mended")
	}
}

// A name written family name first, with no comma or capitals, is greeted
// as the person page shows it, as a draft made now greets it. An old
// draft that greeted the other word, which a build before 7 December
// 2026 took from the link, is mended to match, once.
func TestAnOldDraftGreetsTheNameAsThePageShowsIt(t *testing.T) {
	got := Regreet("Hallo Jonas,\n\nText", "Probe Jonas", "https://www.linkedin.com/in/jonas-probe")
	if got != "Hallo Probe,\n\nText" {
		t.Errorf("%q", got)
	}
}
