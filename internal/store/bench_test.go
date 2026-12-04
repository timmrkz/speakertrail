package store

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// What a change costs with Tim's people, each with a profile text.
func BenchmarkUpdateWithProfileTexts(b *testing.B) {
	s, err := Open(b.TempDir(), func() time.Time { return t0 })
	if err != nil {
		b.Fatal(err)
	}
	text := strings.Repeat("Ich töpfere in Köln. ", 380)[:8000]
	if err := s.Update(func(d *Data) error {
		search, _ := d.AddSearch("Keramik Köln", 0, t0)
		for i := range 1000 {
			d.AddFound(Found{URL: "https://www.linkedin.com/in/p" + strconv.Itoa(i), Name: "Eva Beispiel", Text: text}, search, 1, t0)
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if err := s.Update(func(d *Data) error { d.People[0].Notes += "x"; return nil }); err != nil {
			b.Fatal(err)
		}
	}
}

// What a change costs that brings a new text, as a check that finds
// someone does.
func BenchmarkUpdateWithANewText(b *testing.B) {
	s, err := Open(b.TempDir(), func() time.Time { return t0 })
	if err != nil {
		b.Fatal(err)
	}
	text := strings.Repeat("Ich töpfere in Köln. ", 380)[:8000]
	if err := s.Update(func(d *Data) error {
		search, _ := d.AddSearch("Keramik Köln", 0, t0)
		for i := range 1000 {
			d.AddFound(Found{URL: "https://www.linkedin.com/in/p" + strconv.Itoa(i), Name: "Eva Beispiel", Text: text}, search, 1, t0)
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	n := 0
	b.ResetTimer()
	for b.Loop() {
		n++
		if err := s.Update(func(d *Data) error { d.SetProfileText(d.People[0], text+strconv.Itoa(n), t0); return nil }); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkListPeople lists 5000 people the way People asks, the best fit
// first, which works out every person's fit on each call.
func BenchmarkListPeople(b *testing.B) {
	d := &Data{}
	d.fill()
	d.Exclusions = []*Exclusion{}
	s, _ := d.AddSearch("Yogalehrerin NRW", 0, t0)
	cities := []string{"Köln", "Bonn", "Essen", "Münster", ""}
	for i := range 5000 {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/p%d", i), Name: fmt.Sprintf("Person %d", i), Headline: "Yogalehrerin",
			City: cities[i%len(cities)], BornAbout: 1980 + i%25, LastActive: t0.Add(-time.Duration(i%180) * 24 * time.Hour)}, s, 0, t0)
		p.Signals = []Signal{{Key: "works_with_people", For: true}}
	}
	_ = d.SetSetting(HomeCity, []byte(`"Köln"`), t0)
	b.ResetTimer()
	for range b.N {
		if _, _, err := d.ListPeople(PeopleQuery{Sort: "", Now: t0}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPersonByProfile looks for someone new among 5000 people, as a
// check does for each profile it keeps, under the lock of Store.Update.
func BenchmarkPersonByProfile(b *testing.B) {
	d := &Data{}
	d.fill()
	for i := range 5000 {
		d.People = append(d.People, &Person{ID: int64(i), LinkedIn: LinkedIn{URL: fmt.Sprintf("https://www.linkedin.com/in/eva-beispiel-%d", i)}})
	}
	for b.Loop() {
		if d.PersonByProfile("https://de.linkedin.com/in/Eva-Neu/") != nil {
			b.Fatal("found someone")
		}
	}
}

// BenchmarkJoinCopies is what opening the file costs to find copies, for
// 5000 people in one city with no copy, a quarter of them of one
// headline and each first name a hundred times.
func BenchmarkJoinCopies(b *testing.B) {
	heads := []string{"Inhaberin", "Gründerin", "Yogalehrerin", "Coach"}
	var firsts, families []string
	for i := range 50 {
		firsts = append(firsts, "Eva"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	for i := range 100 {
		families = append(families, "Beispiel"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	for b.Loop() {
		b.StopTimer()
		d := &Data{}
		d.fill()
		for i := range 5000 {
			d.People = append(d.People, &Person{ID: int64(i), Name: firsts[i%len(firsts)] + " " + families[i/len(firsts)], Headline: heads[i%len(heads)], City: "Köln",
				LinkedIn: LinkedIn{URL: fmt.Sprintf("https://www.linkedin.com/in/eva-beispiel-%d", i), Roles: fmt.Sprintf("Inhaberin, Studio %d", i)}})
		}
		b.StartTimer()
		if d.joinCopies() != 0 {
			b.Fatal("joined")
		}
	}
}

// BenchmarkPersonLike looks among 5000 people for someone a new profile
// is under another link, as a check does for each profile nobody has.
func BenchmarkPersonLike(b *testing.B) {
	d := &Data{}
	d.fill()
	cities := []string{"Köln", "Bonn", "Essen", "Münster", "Düsseldorf", "Dortmund", "Aachen", "Bochum"}
	for i := range 5000 {
		d.People = append(d.People, &Person{ID: int64(i), Name: fmt.Sprintf("Eva Beispiel %d", i), Headline: "Inhaberin", City: cities[i%len(cities)],
			LinkedIn: LinkedIn{URL: fmt.Sprintf("https://www.linkedin.com/in/eva-beispiel-%d", i), Roles: fmt.Sprintf("Inhaberin, Studio %d", i%300)}})
	}
	f := Found{Name: "Ida Neu", Headline: "Inhaberin", City: "Köln", Roles: "Inhaberin, Studio 8"}.facts()
	for b.Loop() {
		g := f
		if d.personLike(g) != nil {
			b.Fatal("found someone")
		}
	}
}

// BenchmarkListPeopleByWords lists 5000 people with a profile of about
// 6000 characters each by words, as the search on People does, with the
// passage of each person listed.
func BenchmarkListPeopleByWords(b *testing.B) {
	d := &Data{}
	d.fill()
	d.Exclusions = []*Exclusion{}
	s, _ := d.AddSearch("Yogalehrerin NRW", 0, t0)
	// Words made of syllables, about half of a profile's words once, the
	// way a profile written in German has them.
	syllables := strings.Fields("ge ber in un ter ma ra ke mik stu dio yo ga leh re rin grün de kur se kin der wer kstatt bon köln ar beit team pro jekt")
	for i := range 5000 {
		var text strings.Builder
		for j := 0; text.Len() < 6000; j++ {
			n := (i*31 + j*17) % 1200
			for k := range 2 + n%3 {
				text.WriteString(syllables[(n+k*7)%len(syllables)])
			}
			text.WriteString(" ")
		}
		d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/p%d", i), Name: fmt.Sprintf("Person %d", i), Headline: "Yogalehrerin",
			City: "Köln", Text: text.String()}, s, 0, t0)
	}
	for _, c := range []struct{ name, q string }{
		// A word nobody has, looked for with a slip in every word of
		// every profile.
		{"nobody", "Töpferwerkstatt"},
		// The beginning of a word every profile has and no name, so
		// everyone is listed with a passage of their profile, as while
		// Tim types.
		{"everyone", "beit"},
	} {
		b.Run(c.name, func(b *testing.B) {
			for range b.N {
				people, _, err := d.ListPeople(PeopleQuery{Q: c.q, Now: t0})
				if err != nil {
					b.Fatal(err)
				}
				for _, p := range people {
					MatchOf(p, c.q)
				}
			}
		})
	}
}
