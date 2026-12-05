package rubric_test

import (
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/rubric"
)

// Every person, company and passage here is invented.
func TestSignals(t *testing.T) {
	for _, c := range []struct {
		name   string
		person rubric.Person
		want   []string
	}{{
		name: "a coach who hosts her own workshops",
		person: rubric.Person{
			Headline: "Life Coach und Autorin, Praxis Musterfrau",
			Appearances: []rubric.Appearance{
				{Role: "host", Event: "Atem-Workshop im Beispielhaus", Evidence: "Durch den Abend führt Lena Musterfrau, die den Workshop seit 2019 anbietet."},
				{Role: "host", Event: "Atem-Workshop im Beispielhaus", Evidence: ""},
			},
		},
		want: []string{
			"+works_with_people: Life Coach und Autorin, Praxis Musterfrau",
			"+runs_events: Durch den Abend führt Lena Musterfrau, die den Workshop seit 2019 anbietet.",
			"+author: Life Coach und Autorin, Praxis Musterfrau",
			"-coaching: Life Coach und Autorin, Praxis Musterfrau",
		},
	}, {
		name: "the owner of a jiu-jitsu gym, by its imprint, whose site changed lately",
		person: rubric.Person{
			Headline:    "Owner, Beispiel BJJ Academy",
			FitEvidence: "Owner of Beispiel BJJ Academy, by its imprint",
			Companies:   []rubric.Company{{Name: "Beispiel BJJ Academy", Activity: "active", ActivityNote: "the website changed August 2026, by its sitemap", Founders: 1}},
		},
		want: []string{
			"+works_with_people: Owner, Beispiel BJJ Academy",
			"+owner_operator: Owner, Beispiel BJJ Academy",
			"+brings_together: Owner, Beispiel BJJ Academy",
			"+still_active: Beispiel BJJ Academy: the website changed August 2026, by its sitemap",
		},
	}, {
		name: "a managing director of a portfolio startup that raised money",
		person: rubric.Person{
			Headline:    "Managing director, Probe Robotics GmbH",
			FitEvidence: "Managing director of Probe Robotics GmbH, by its imprint. In the portfolio of Beispiel Hub",
			Appearances: []rubric.Appearance{{Role: "pitch", Event: "Pitch Abend", Evidence: "Probe Robotics hat eine Seed-Runde über 2 Millionen Euro abgeschlossen und verkauft SaaS an Logistiker."}},
			Companies:   []rubric.Company{{Name: "Probe Robotics GmbH", Founders: 2, Portfolio: "Beispiel Hub"}},
		},
		want: []string{
			"+owner_operator: Managing director of Probe Robotics GmbH, by its imprint. In the portfolio of Beispiel Hub",
			"-funded: Probe Robotics hat eine Seed-Runde über 2 Millionen Euro abgeschlossen und verkauft SaaS an Logistiker.",
			"-enterprise: Probe Robotics hat eine Seed-Runde über 2 Millionen Euro abgeschlossen und verkauft SaaS an Logistiker.",
			"-backed: In the portfolio of Beispiel Hub",
		},
	}, {
		name: "a corporate title, and a company that is gone",
		person: rubric.Person{
			Headline:  "Head of Innovation, Beispiel Versicherung",
			Companies: []rubric.Company{{Name: "Kontrolle Labs GmbH", Activity: "gone", ActivityNote: "the website no longer answers"}},
		},
		want: []string{
			"-corporate: Head of Innovation, Beispiel Versicherung",
			"-inactive: Kontrolle Labs GmbH: the website no longer answers",
		},
	}, {
		name: "a psychotherapist is out for now, a physiotherapist is not",
		person: rubric.Person{
			Headline: "Psychologische Psychotherapeutin in eigener Praxis",
		},
		want: []string{
			"+owner_operator: Psychologische Psychotherapeutin in eigener Praxis",
			"-therapist: Psychologische Psychotherapeutin in eigener Praxis",
		},
	}, {
		name:   "a physiotherapist",
		person: rubric.Person{Headline: "Physiotherapeut und Triathlet"},
		want: []string{
			"+works_with_people: Physiotherapeut und Triathlet",
			"+athlete: Physiotherapeut und Triathlet",
			"-coaching: Physiotherapeut und Triathlet",
		},
	}, {
		name: "pitching to investors is not raising money, a head coach is no corporate title",
		person: rubric.Person{
			Headline:    "Head Coach, TV Beispielstadt",
			Appearances: []rubric.Appearance{{Role: "pitch", Event: "Investor Night", Evidence: "Tom Testmann pitcht vor Investoren und Business-Angel-Netzwerken."}},
		},
		want: []string{
			"+works_with_people: Head Coach, TV Beispielstadt",
			"-coaching: Head Coach, TV Beispielstadt",
		},
	}, {
		name: "a career switch and a bootstrapped company",
		person: rubric.Person{
			Appearances: []rubric.Appearance{{Role: "speaker", Event: "Gründergeschichten", Evidence: "Mara Beispielfrau, Quereinsteigerin aus der IT, hat ihr Putzteam ohne Investoren aufgebaut."}},
		},
		want: []string{
			"+bootstrapped: Mara Beispielfrau, Quereinsteigerin aus der IT, hat ihr Putzteam ohne Investoren aufgebaut.",
			"+career_switch: Mara Beispielfrau, Quereinsteigerin aus der IT, hat ihr Putzteam ohne Investoren aufgebaut.",
		},
	}, {
		name: "the model's signals count when their passage is there, once per signal",
		person: rubric.Person{
			Headline: "Coach",
			Found: []rubric.Signal{
				{Key: "works_with_people", Passage: "begleitet Menschen durch Umbrüche", Where: rubric.FromModel},
				{Key: "author", Passage: "ihr erstes Buch erschien 2024", Where: rubric.FromModel},
				{Key: "no_such_signal", Passage: "irgendwas", Where: rubric.FromModel},
				{Key: "athlete", Passage: "", Where: rubric.FromModel},
			},
		},
		want: []string{
			"+works_with_people: Coach",
			"+author: ihr erstes Buch erschien 2024",
			"-coaching: Coach",
		},
	}, {
		name: "a founder of a fashion label and a café",
		person: rubric.Person{
			Headline:     "Gründerin von Probe Sleepwear-Label",
			CurrentRoles: "Inhaberin, Café Beispiel",
		},
		want: []string{
			"+owner_operator: Gründerin von Probe Sleepwear-Label",
			"+makes_things: Gründerin von Probe Sleepwear-Label",
		},
	}, {
		name:   "a ceramics club that brings people together",
		person: rubric.Person{CurrentRoles: "Co-Founder, Klub Keramik Beispielstadt"},
		want:   []string{"+owner_operator: Co-Founder, Klub Keramik Beispielstadt", "+makes_things: Co-Founder, Klub Keramik Beispielstadt", "+brings_together: Co-Founder, Klub Keramik Beispielstadt"},
	}, {
		name:   "the owner of a dance school",
		person: rubric.Person{Headline: "Inhaberin der Tanzschule Beispiel"},
		want: []string{
			"+works_with_people: Inhaberin der Tanzschule Beispiel",
			"+owner_operator: Inhaberin der Tanzschule Beispiel",
			"+brings_together: Inhaberin der Tanzschule Beispiel",
		},
	}, {
		name: "a community manager, a club member and a product owner make and gather nothing",
		person: rubric.Person{
			Headline:     "Community Manager bei Probe GmbH",
			CurrentRoles: "Mitglied, Beispiel Business Club · Product Owner, Probe Software",
		},
		want: []string{"-social_media: Community Manager bei Probe GmbH"},
	}, {
		name:   "a personal trainer",
		person: rubric.Person{Headline: "Personal Trainer für Unternehmer in Beispielstadt"},
		want: []string{
			"+works_with_people: Personal Trainer für Unternehmer in Beispielstadt",
			"-coaching: Personal Trainer für Unternehmer in Beispielstadt",
		},
	}, {
		name:   "nobody known yet",
		person: rubric.Person{},
		want:   nil,
	}} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, s := range rubric.Signals(c.person) {
				sign := "+"
				if !s.For {
					sign = "-"
				}
				got = append(got, sign+s.Key+": "+s.Passage)
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("signals:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

func TestScoreCountsReasons(t *testing.T) {
	signals := rubric.Signals(rubric.Person{Headline: "Yoga-Lehrerin und Inhaberin, Studio Beispiel", FitEvidence: "Series A"})
	if got := rubric.Score(signals); got != 1 {
		t.Errorf("score %d, want two for and one against", got)
	}
}

// A long passage is cut around what shows the signal, and stays a quote
// from the text.
func TestPassagesStayShortQuotes(t *testing.T) {
	long := strings.Repeat("Viel Text über das Programm des Abends und die Sponsoren. ", 3)
	text := strings.TrimSpace(long) + " Am Ende spricht eine Autorin über ihren Weg, " + strings.Repeat("mit vielen Umwegen und Geschichten ", 6)
	s := rubric.Signals(rubric.Person{Appearances: []rubric.Appearance{{Role: "speaker", Evidence: text}}})
	if len(s) != 1 || s[0].Key != "author" {
		t.Fatalf("signals %+v", s)
	}
	p := strings.Trim(s[0].Passage, "…")
	if len([]rune(s[0].Passage)) > 170 || !strings.Contains(text, p) || !strings.Contains(p, "Autorin") {
		t.Errorf("passage %q", s[0].Passage)
	}
}

// An about page says what the named person does. When they run it alone,
// a page speaking as "ich" is theirs, and says they run it themselves.
// Sentences with contact details are never read. All invented.
func TestAbout(t *testing.T) {
	page := `Über mich
Ich bin Mara Beispielfrau. Seit 2015 gebe ich Yoga-Kurse in Dortmund.
Unser Team: Tom Testmann ist Head of Sales.
Schreib mir an mara@studio-beispiel.test, ich bin Autorin.`
	var got []string
	for _, s := range rubric.About(page, "Mara Beispielfrau", true) {
		got = append(got, s.Key+" ("+s.Where+"): "+s.Passage)
	}
	want := []string{
		"works_with_people (about page): Seit 2015 gebe ich Yoga-Kurse in Dortmund.",
		"owner_operator (about page): Ich bin Mara Beispielfrau.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("about Mara:\n%s", strings.Join(got, "\n"))
	}
	// Not alone, only the sentences that name him count.
	got = nil
	for _, s := range rubric.About(page, "Tom Testmann", false) {
		got = append(got, s.Key+": "+s.Passage)
	}
	if strings.Join(got, "\n") != "corporate: Unser Team: Tom Testmann ist Head of Sales.\nadvisor: Unser Team: Tom Testmann ist Head of Sales." {
		t.Errorf("about Tom: %v", got)
	}
}

func TestNoContactDetailsInPassages(t *testing.T) {
	s := rubric.Signals(rubric.Person{Headline: "Coach, Telefon 0221 1234567", Found: []rubric.Signal{{Key: "author", Passage: "Buch bestellen: buch@example.test"}}})
	if len(s) != 0 {
		t.Errorf("signals with contact details: %+v", s)
	}
}

// A dated post says whether someone writes on LinkedIn now. Without a
// known post nothing is said either way. All invented.
func TestLinkedInPosts(t *testing.T) {
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		post *rubric.Post
		want string
	}{
		{"no post known", nil, ""},
		{"a post without a date", &rubric.Post{Title: "Ein Jahr selbstständig"}, ""},
		{"a post this autumn", &rubric.Post{Title: "Ein Jahr selbstständig", Published: time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)},
			"+active_on_linkedin (LinkedIn post): Last post on 14 September 2026: “Ein Jahr selbstständig”"},
		{"a post just under six months old", &rubric.Post{Title: "Mein Weg zum Coach", Published: now.Add(-182 * 24 * time.Hour)},
			"+active_on_linkedin (LinkedIn post): Last post on 29 April 2026: “Mein Weg zum Coach”"},
		{"a post more than six months old", &rubric.Post{Title: "Mein Weg zum Coach", Published: time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC)},
			"-quiet_on_linkedin (LinkedIn post): Last post on 1 August 2025: “Mein Weg zum Coach”"},
		{"a first line with a number like a phone's", &rubric.Post{Title: "Kurse 2025 / 2026 im Studio", Published: time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)},
			"+active_on_linkedin (LinkedIn post): Last post on 14 September 2026"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, s := range rubric.Signals(rubric.Person{LastPost: c.post, Now: now}) {
				sign := "+"
				if !s.For {
					sign = "-"
				}
				got = append(got, sign+s.Key+" ("+s.Where+"): "+s.Passage)
			}
			if strings.Join(got, "\n") != c.want {
				t.Errorf("signals %q, want %q", got, c.want)
			}
		})
	}
	long := &rubric.Post{Title: strings.Repeat("Was ich im ersten Jahr gelernt habe ", 8), Published: now}
	s := rubric.Signals(rubric.Person{LastPost: long, Now: now})
	if len(s) != 1 || len([]rune(s[0].Passage)) > 160 || !strings.HasSuffix(s[0].Passage, "…”") {
		t.Errorf("a long first line: %+v", s)
	}
}
