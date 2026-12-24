package rubric_test

import (
	"testing"

	"github.com/timmrkz/speakertrail/internal/rubric"
)

// An age or a year of birth a person gives counts for sure, and what is
// about others, or about work, never does. The cases of #232, with
// invented people.
func TestStated(t *testing.T) {
	about := func(s string) string { return "# Erika Beispiel\n\n## About\n\n" + s + "\n\n## Experience\n" }
	for _, c := range []struct {
		headline, text string
		born           int
		reason         string
	}{
		{"19 year old founder", "", 2007, "Headline says 19 in 2026"},
		{"Gründerin, 23 Jahre alt", "", 2003, "Headline says 23 in 2026"},
		{"Gründerin (17), Probe Labs", "", 2009, "Headline says 17 in 2026"},
		{"52 | Keramikerin", "", 1974, "Headline says 52 in 2026"},
		{"Fitness für Frauen 40+", "", 0, ""},
		{"20 years of experience in design", "", 0, ""},
		{"30-jährige Erfahrung im Handwerk", "", 0, ""},
		{"Geschäftsführer (40 Mitarbeiter)", "", 0, ""},
		{"Forbes 30 under 30", "", 0, ""},
		{"Keramikerin", about("Erika Beispiel (*1981) lebt und töpfert in Köln."), 1981, "Profile says born in 1981"},
		{"Keramikerin", about("Erika Beispiel (\\* 7. Juni 1992 in Bonn) ist Keramikerin."), 1992, "Profile says born in 1992"},
		{"Keramikerin", about("Ich bin 1990 in Köln geboren."), 1990, "Profile says born in 1990"},
		{"Keramikerin", about("Ich wurde am 7. Juni 1992 in Köln geboren."), 1992, "Profile says born in 1992"},
		{"Keramikerin", about("Rike Probe, geb. 1986, töpfert."), 1986, "Profile says born in 1986"},
		{"Keramikerin", about("Rike Probe, Jahrgang 1986."), 1986, "Profile says born in 1986"},
		{"Keramikerin", about("Über mich Geboren 1994 in Essen, dann Köln"), 1994, "Profile says born in 1994"},
		{"Keramikerin", about("Erika Beispiel (born 4 March 1986) is a potter."), 1986, "Profile says born in 1986"},
		{"Keramikerin", about("Jahrgang 1988, Mutter, Keramikerin."), 1988, "Profile says born in 1988"},
		{"Keramikerin", about("| Fact | Value |\n| Date of birth | (1987-03-11) 11 March 1987 |"), 1987, "Profile says born in 1987"},
		// A year of birth beats an age.
		{"Keramikerin, 30 Jahre alt", about("Geboren am 3. Mai 1988."), 1988, "Profile says born in 1988"},
		// A child's, a firm's, and an idea's.
		{"Keramikerin", about("Meine Tochter wurde 2015 geboren."), 0, ""},
		{"Keramikerin", about("Mein Sohn, geboren am 3. Mai 2006, hilft im Laden."), 0, ""},
		{"Keramikerin", about("Mein Vater (*1950) war Töpfer."), 0, ""},
		{"Keramikerin", about("Mama von Emma (*2010) und Töpferin."), 0, ""},
		{"Keramikerin", about("Probe GmbH (*1985) macht Tassen."), 0, ""},
		{"Keramikerin", about("Hinter dem Studio Probe steht die Keramikerin Rike Probe (*1981)."), 1981, "Profile says born in 1981"},
		{"Keramikerin", about("Studio Probe (*1985) macht Tassen."), 0, ""},
		{"Keramikerin", about("Studio Probe Beispielstadt (*1985) macht Tassen."), 0, ""},
		{"Keramikerin", about("Ich leite mein Studio in Beispielstadt, geboren am 7. Juli 1984."), 1984, "Profile says born in 1984"},
		{"Keramikerin", about("Tanzschule Probe, geboren 2010 aus einer Idee."), 0, ""},
		{"Keramikerin", about("Abitur, Jahrgang 2005."), 0, ""},
		{"Keramikerin", about("Jahrgang 2005 der Akademie Beispiel."), 0, ""},
		{"Keramikerin", about("Mein Sohn, geb. 2006, hilft im Laden."), 0, ""},
		{"Keramikerin", about("The idea for Probe Studio was born in 2010."), 0, ""},
		{"Keramikerin", about("An der Akademie habe ich den Jahrgang 2005 begleitet."), 0, ""},
		{"Keramikerin", about("Unsere Firma, 1985 in Köln geboren."), 0, ""},
		{"Keramikerin", about("Die Idee wurde 2019 in Köln geboren."), 0, ""},
	} {
		if born, reason := rubric.Stated(c.headline, c.text, 2026); born != c.born || reason != c.reason {
			t.Errorf("%q %q: %d %q, want %d %q", c.headline, c.text, born, reason, c.born, c.reason)
		}
	}
}

// Words that still say the same age are as old as when they were first
// read, so someone who says 23 in 2026 is 25 in 2028.
func TestNewer(t *testing.T) {
	for _, c := range []struct {
		name          string
		born          int
		reason        string
		now           int
		nowReason     string
		want          int
		wantedBecause string
	}{
		{"the same age read later", 2003, "Headline says 23 in 2026", 2005, "Headline says 23 in 2028", 2003, "Headline says 23 in 2026"},
		{"another age", 2003, "Headline says 23 in 2026", 2004, "Headline says 24 in 2028", 2004, "Headline says 24 in 2028"},
		{"the headline drops it", 2003, "Headline says 23 in 2026", 1998, "First job from 2020", 2003, "Headline says 23 in 2026"},
		{"nothing read", 1998, "First job from 2020", 0, "", 1998, "First job from 2020"},
		{"a better guess", 1998, "First job from 2020", 1996, "Bachelor from 2015", 1996, "Bachelor from 2015"},
		{"stated now", 1998, "First job from 2020", 2003, "Headline says 23 in 2026", 2003, "Headline says 23 in 2026"},
		{"another year of birth", 1983, "Profile says born in 1983", 1984, "Profile says born in 1984", 1984, "Profile says born in 1984"},
	} {
		if born, reason := rubric.Newer(c.born, c.reason, c.now, c.nowReason); born != c.want || reason != c.wantedBecause {
			t.Errorf("%s: %d %q, want %d %q", c.name, born, reason, c.want, c.wantedBecause)
		}
	}
}

// Likely puts all a profile says together: what they state, then their
// steps, then the years they worked, and an age in their own words, which
// has no date, so it is the least they are. All invented.
func TestLikely(t *testing.T) {
	jobs := func(about, from string) string {
		return "# Erika Beispiel\n\n## About\n\n" + about + "\n\n## Experience\n\n### Inhaberin - Probe Studio (Current)\n\n2024 - Present\n\n### Verkäuferin - Muster Mode\n\n" + from + " - 2024\n\n## Education\n"
	}
	school := "\n### Abitur at Beispiel-Gymnasium\n\n1997 - 2006\n"
	for _, c := range []struct {
		name           string
		born           int
		reason         string
		headline, text string
		want           int
		because        string
	}{
		{"the steps", 0, "", "", jobs("Ich nähe.", "2018"), 1996, "First job shown from 2018"},
		{"the headline before the steps", 0, "", "Founder (19)", jobs("Ich nähe.", "2018"), 2007, "Headline says 19 in 2026"},
		// Their own words say more than the steps.
		{"at least 33", 0, "", "", jobs("Ich bin Erika, 33 Jahre alt, und nähe.", "2020"), 1993, "Profile says 33 in 2026"},
		// Said 26, in a text of years ago: 31 now is as good.
		{"said long ago", 0, "", "", jobs("Ich bin 26 Jahre alt und nähe.", "2017"), 1995, "First job shown from 2017"},
		// 17, with a first step in 2024, is 19 at most, never 24.
		{"no older than the words allow", 0, "", "", "# Erika Beispiel\n\n## About\n\nIch bin 17 Jahre alt.\n\n## Experience\n\n### Gründerin - Probe Labs (Current)\n\n2025 - Present\n\n### Praktikantin - Muster GmbH\n\n2024 - 2025\n", 2009, "Profile says 17 in 2026"},
		{"the age of whom they work with", 0, "", "", jobs("Ich begleite Frauen, die 50 Jahre alt sind. Ich bin für Frauen da, 50 Jahre alt oder mehr.", "2018"), 1996, "First job shown from 2018"},
		{"the age of a family firm", 0, "", "", jobs("I'm leading a 60-year-old family business. I'm CEO at a 50 year old firm. I'm Erika, a 60-year-old family business is mine.", "2018"), 1996, "First job shown from 2018"},
		{"a child's age", 0, "", "", jobs("I'm mom to a 36-year-old.", "2018"), 1996, "First job shown from 2018"},
		{"in English", 0, "", "", jobs("I'm Erika Beispiel, a 34-year-old business owner.", "2020"), 1992, "Profile says 34 in 2026"},
		{"in English, with a word before", 0, "", "", jobs("I'm a curious 34-year-old brand designer.", "2020"), 1992, "Profile says 34 in 2026"},
		{"in English, at once", 0, "", "", jobs("I'm a 34-year-old potter.", "2020"), 1992, "Profile says 34 in 2026"},
		{"in one sentence", 0, "", "", jobs("Mein Name ist Erika und ich bin 34 Jahre alt.", "2020"), 1992, "Profile says 34 in 2026"},
		{"their mother's age", 0, "", "", jobs("Meine Mutter ist 60 Jahre alt, und ich pflege sie.", "2018"), 1996, "First job shown from 2018"},
		{"what others say of them", 0, "", "", jobs("Ich nähe.", "2018") + "\n## Recommendations\n\nIch bin Max, 45 Jahre alt, und kaufe bei ihr.", 1996, "First job shown from 2018"},
		// A year of birth is read anew each time, so a better rubric can
		// take back a wrong one.
		{"a year of birth no longer read", 1950, "Profile says born in 1950", "", jobs("Mein Vater (*1950) war Töpfer.", "2018"), 1996, "First job shown from 2018"},
		// Years of jobs after an apprenticeship say nothing more.
		{"summed years beside a training", 0, "", "", jobs("Total Experience: 17 years", "2010") + "\n### Bürokauffrau at Muster GmbH\n\n2007 - 2010\n", 1990, "Apprenticeship from 2007"},
		{"many more summed years than the studies allow", 0, "", "", "# Erika Beispiel\n\n## About\n\nTotal Experience: 25 years\n\n## Experience\n\n### Inhaberin - Probe Studio (Current)\n\n2018 - Present\n\n### Designerin - Muster Mode\n\n2019 - 2021\n\n## Education\n\n### Master of Arts at Hochschule Beispiel\n\n2019 - 2021\n", 1981, "25 years of jobs on the profile"},
		// The first job is shown, so no year is left out before it.
		{"a student with a business", 0, "", "", "# Erika Beispiel\n\n## About\n\nTotal Experience: 18 years\n\n## Experience\n\n### Gründerin - Probe Studio (Current)\n\n2008 - Present\n\n### Werkstudentin - Muster GmbH\n\n2010 - 2013\n", 1991, "Job before studying from 2008"},
		{"an age they had once", 0, "", "", jobs("Als ich 17 Jahre alt war, nähte ich schon.", "2018"), 1996, "First job shown from 2018"},
		{"a post about someone else", 0, "", "", jobs("Ich nähe.", "2018") + "\n## Social\n\n- Ich bin 45 Jahre alt, sagt mein Gast.", 1996, "First job shown from 2018"},
		{"the same words read later", 1994, "Profile says 31 in 2025", "", jobs("Ich bin 31 Jahre alt.", "2021"), 1994, "Profile says 31 in 2025"},
		// The step only the search answered counts beside the text's.
		{"a step the text lost", 1979, "Diplom from 1999", "", jobs("Ich nähe.", "2018"), 1979, "Diplom from 1999"},
		// Where the text shows it, the text decides, in both ways.
		{"a pupil once guessed at 28", 1998, "First job from 2020", "", "# Erika Beispiel\n\n## Experience\n\n### Gründerin - Probe Labs (Current)\n\n2025 - Present\n\n### Schülerin - Beispiel-Gymnasium (Current)\n\n2020 - Present\n", 0, ""},
		// When school ended says more than years of jobs beside it.
		{"school before years of work", 0, "", "", jobs("Total Experience: 21 years", "2005") + school, 1987, "School until 2006"},
		{"no text", 1990, "Bachelor from 2009", "", "", 1990, "Bachelor from 2009"},
	} {
		born, reason := rubric.Likely(nil, c.born, c.reason, c.headline, c.text, 2026)
		if born != c.want || reason != c.because {
			t.Errorf("%s: %d %q, want %d %q", c.name, born, reason, c.want, c.because)
		}
		// Read again, it stays, or every new rubric would move them.
		if b, r := rubric.Likely(nil, born, reason, c.headline, c.text, 2026); b != born || r != reason {
			t.Errorf("%s, read again: %d %q, was %d %q", c.name, b, r, born, reason)
		}
	}
}

// The latest year someone can be born in for a step to be theirs, which
// the language model's age is held to (#232).
func TestLatest(t *testing.T) {
	for _, c := range []struct {
		born   int
		reason string
		want   int
	}{
		{1958, "Apprenticeship from 1975", 1960},
		{1977, "Diplom from 1997", 1980},
		{1987, "School until 2006", 1990},
		{1988, "School until 2004", 1990},
		{1991, "First job shown from 2013", 1998},
		{1984, "Studies from 2003", 1986},
		{1975, "Training from 1994", 1978},
		// It has no date, and the model reads the same words.
		{1993, "Profile says 33 in 2026", 0},
		{1988, "13 years of jobs on the profile, from a business of their own", 1998},
		{1988, "Own business shown from 2013", 1997},
		{1993, "13 years of jobs on the profile", 1998},
		{0, "", 0},
		{1980, "Something else", 0},
	} {
		if got := rubric.Latest(c.born, c.reason); got != c.want {
			t.Errorf("%q: %d, want %d", c.reason, got, c.want)
		}
	}
}

// Whatever reason a search's steps gave, it reads back the same once only
// the reason is left, as the steps are not kept and the text may show
// none of them. A Realschule came back as an Abitur and so 3 years older,
// and studies not at all (the review of #233).
func TestAReasonReadsBackAsItWas(t *testing.T) {
	edu := func(title, org string, from, to int) rubric.Step {
		return rubric.Step{Education: true, Title: title, Org: org, From: from, To: to}
	}
	job := func(title string, from int) rubric.Step {
		return rubric.Step{Title: title, Org: "Muster GmbH", From: from}
	}
	texts := map[string]string{
		"no text":    "",
		"no steps":   "# Erika Beispiel\n\n## About\n\nIch nähe.\n",
		"later jobs": "# Erika Beispiel\n\n## About\n\nTotal Experience: 11 years\n\n## Experience\n\n### Inhaberin - Probe Studio (Current)\n\n2022 - Present\n\n### Verkäuferin - Muster Mode\n\n2015 - 2022\n",
	}
	seen := map[string]bool{}
	for name, steps := range map[string][]rubric.Step{
		"Doctorate from 2012":           {edu("Promotion", "", 2012, 2014)},
		"Diplom from 2001":              {edu("Diplom-Kauffrau", "", 2001, 2006)},
		"Diplom until 2006":             {edu("Diplom-Kauffrau", "", 0, 2006)},
		"Master from 2013":              {edu("Master of Arts", "", 2013, 2015)},
		"Bachelor from 2010":            {edu("Bachelor of Arts", "", 2010, 2013)},
		"Bachelor until 2013":           {edu("Bachelor of Arts", "", 0, 2013)},
		"Meister from 2009":             {edu("Tischlermeisterin", "", 2009, 2010)},
		"Apprenticeship from 2005":      {edu("Bürokauffrau", "", 2005, 2008)},
		"Apprenticeship until 1999":     {edu("Geselle", "", 0, 1999)},
		"Apprenticeship from 2004":      {job("Azubi", 2004), job("Köchin", 2007)},
		"Training from 1998":            {edu("Physiotherapeutin", "", 1998, 2001)},
		"Studies from 1997":             {edu("Anglistik", "Universität Beispiel", 1997, 2003)},
		"Voluntary service from 2008":   {edu("Zivildienst", "", 2008, 2009)},
		"Voluntary service until 2009":  {edu("Zivildienst", "", 0, 2009)},
		"School until 2007":             {edu("Abitur", "", 1998, 2007)},
		"School until 2004":             {edu("Realschule Beispielstadt", "", 1998, 2004)},
		"School until 2003":             {edu("Grundschule Beispielstadt", "", 1999, 2003)},
		"Student job from 2006":         {job("Praktikantin", 2006), job("Köchin", 2010)},
		"Student job from 2007":         {job("Werkstudentin", 2007), job("Designerin", 2009)},
		"Job before studying from 2007": {job("Verkäuferin", 2007), edu("Bachelor of Arts", "", 2010, 2013), job("Designerin", 2013)},
		"First job from 1998":           {job("Verkäuferin", 1998), edu("Bachelor of Arts", "", 2010, 2013), job("Designerin", 2013)},
		"First job shown from 2005":     {job("Verkäuferin", 2005), job("Designerin", 2013)},
		"Own business from 2000":        {job("Gründerin", 2000), job("Praktikantin", 2010)},
		"Own business shown from 2005":  {job("Gründerin", 2005), job("Designerin", 2013)},
	} {
		born, reason := rubric.BornAbout(steps)
		if reason != name {
			t.Errorf("%s: read as %d %q", name, born, reason)
			continue
		}
		seen[reason] = true
		for which, text := range texts {
			n, why := rubric.Likely(steps, 0, "", "", text, 2026)
			if n != born || why != reason {
				t.Errorf("%s, found with %s: %d %q, want %d", name, which, n, why, born)
			}
			if n, why := rubric.Likely(nil, n, why, "", text, 2026); n != born || why != reason {
				t.Errorf("%s, read again with %s: %d %q, want %d", name, which, n, why, born)
			}
		}
	}
	if len(seen) < 24 {
		t.Errorf("only %d kinds of reasons tried", len(seen))
	}
}

// A reason of a rubric before 11 did not say that a first job was only
// the first shown.
func TestOnlyShown(t *testing.T) {
	for reason, want := range map[string]string{
		"First job from 2010":       "First job shown from 2010",
		"Own business from 2010":    "Own business shown from 2010",
		"First job shown from 2010": "First job shown from 2010",
		"Bachelor from 2010":        "Bachelor from 2010",
		"":                          "",
	} {
		if got := rubric.OnlyShown(reason); got != want {
			t.Errorf("%q: %q, want %q", reason, got, want)
		}
	}
}
