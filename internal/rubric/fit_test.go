package rubric

import (
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func part(t *testing.T, parts []Part, key string) Part {
	t.Helper()
	for _, p := range parts {
		if p.Key == key {
			return p
		}
	}
	t.Fatalf("no part %s in %v", key, parts)
	return Part{}
}

// Tim, 21 November 2026: a person who posted 5 days ago comes before one
// who posted 5 months ago, and a person near him before one far away.
// Only a post of their own counts. Tim, 3 December 2026: "I don't need
// somebody who's writing comments."
func TestFitActiveLately(t *testing.T) {
	now := day("2026-11-21")
	for _, tc := range []struct {
		name          string
		active, wrote time.Time
		known         bool
		points        int
		why           string
	}{
		{"5 days ago", day("2026-11-16"), day("2026-11-16"), true, 27, "Posted on 16 November 2026"},
		{"30 days ago", day("2026-10-22"), day("2026-10-22"), true, 15, "Posted on 22 October 2026"},
		{"5 months ago", day("2026-06-24"), day("2026-06-24"), true, 1, "Posted on 24 June 2026"},
		{"kinds not known", day("2026-11-16"), time.Time{}, false, 0, "Last active on 16 November 2026, not known whether they posted"},
		{"only a like", day("2026-11-16"), time.Time{}, true, 0, "Commented or reacted on 16 November 2026, posted nothing"},
		{"a like after a post", day("2026-11-20"), day("2026-11-14"), true, 26, "Posted on 14 November 2026, commented or reacted since"},
		{"a comment after an old post", day("2026-11-20"), day("2026-07-01"), true, 1, "Posted on 1 July 2026, commented or reacted since"},
		{"nothing", time.Time{}, time.Time{}, false, 0, "No activity on LinkedIn known"},
	} {
		_, parts := Fit(FitPerson{LastActive: tc.active, LastWrote: tc.wrote, Wrote: tc.known, Now: now})
		got := part(t, parts, "active")
		if got.Points != tc.points || got.Why != tc.why {
			t.Errorf("%s: %d %q, want %d %q", tc.name, got.Points, got.Why, tc.points, tc.why)
		}
	}
	_, recent := Fit(FitPerson{LastActive: day("2026-11-16"), LastWrote: day("2026-11-16"), Wrote: true, Now: now})
	_, older := Fit(FitPerson{LastActive: day("2026-06-24"), LastWrote: day("2026-06-24"), Wrote: true, Now: now})
	if part(t, recent, "active").Points <= part(t, older, "active").Points {
		t.Error("5 days ago does not count for more than 5 months ago")
	}
}

func TestFitNearYou(t *testing.T) {
	for _, tc := range []struct {
		name   string
		p      FitPerson
		points int
		why    string
	}{
		{"same city", FitPerson{Home: "Köln", City: "Köln", Near: true}, 20, "Köln, where you are"},
		{"25 km", FitPerson{Home: "Köln", City: "Bonn", Km: 25, Near: true}, 13, "Bonn, about 25 km"},
		{"125 km", FitPerson{Home: "Köln", City: "Münster", Km: 125, Near: true}, 2, "Münster, about 125 km"},
		{"no city", FitPerson{Home: "Köln"}, 0, "City not known"},
		{"a city without a centre", FitPerson{Home: "Köln", City: "Hückeswagen"}, 0, "Hückeswagen, distance not known"},
		{"not set", FitPerson{City: "Bonn"}, 0, "Where you are is not set in Settings"},
	} {
		_, parts := Fit(tc.p)
		got := part(t, parts, "near")
		if got.Points != tc.points || got.Why != tc.why {
			t.Errorf("%s: %d %q, want %d %q", tc.name, got.Points, got.Why, tc.points, tc.why)
		}
	}
}

func TestFitYounger(t *testing.T) {
	now := day("2026-11-21")
	for _, tc := range []struct {
		born   int
		points int
	}{
		// Two points a year from 30, none at 35, and below none past
		// it, down to -20 at 45 (Tim, 4 December 2026, picking none from
		// 35 after rejecting people of about 39 and 58 as too old).
		{2002, 10}, {1996, 10}, {1994, 6}, {1991, 0}, {1987, -8}, {1986, -10}, {1982, -18}, {1981, -20}, {1966, -20}, {1950, -20}, {0, 0},
	} {
		// Someone who wrote today, so the other parts have enough to give.
		p := FitPerson{Age: Age(tc.born, "", now), LastActive: now, LastWrote: now, Wrote: true, Now: now}
		fit, parts := Fit(p)
		if got := part(t, parts, "younger"); got.Points != tc.points {
			t.Errorf("born %d: %d points, want %d", tc.born, got.Points, tc.points)
		}
		if want := 30 + tc.points; fit != want || FitPoints(p) != want {
			t.Errorf("born %d: fit %d and %d, want %d", tc.born, fit, FitPoints(p), want)
		}
	}
	// Younger takes away no more than the other parts give, so the fit
	// stays 0 or more, and the points under Why add up to it.
	bonn := FitPerson{Age: 76, Home: "Köln", City: "Bonn", Km: 25, Near: true, Now: now}
	fit, parts := Fit(bonn)
	if got := part(t, parts, "younger").Points; fit != 0 || got != -13 || FitPoints(bonn) != 0 {
		t.Errorf("with only Near you's 13: fit %d, Younger %d, want 0 and -13", fit, got)
	}
	// With Who they are below none too, both take from what is left, in
	// the order of the parts.
	older := FitPerson{Age: 60, Signals: []Signal{{Key: "funded"}}, LastActive: now, LastWrote: now, Wrote: true, Now: now}
	fit, parts = Fit(older)
	if who, younger := part(t, parts, "who").Points, part(t, parts, "younger").Points; fit != 0 || who != -13 || younger != -17 || FitPoints(older) != 0 {
		t.Errorf("fit %d, who %d, younger %d, want 0, -13, -17", fit, who, younger)
	}
	// A 53 year old who shows a third more of Who they are than a 30 year
	// old, alike in all else, comes after.
	at := func(born int, sigs ...Signal) int {
		return FitPoints(FitPerson{Age: Age(born, "", now), Signals: sigs, LastActive: now, LastWrote: now, Wrote: true, Now: now})
	}
	if old, young := at(1973, Signal{Key: "athlete", For: true}), at(1996); old >= young {
		t.Errorf("53 with a signal %d, 30 without %d", old, young)
	}
	_, parts = Fit(FitPerson{Age: 26, AgeReason: "Bachelor from 2019", Now: now})
	if got := part(t, parts, "younger").Why; got != "Bachelor from 2019, so about 26" {
		t.Errorf("why %q", got)
	}
	// A guess that can only be too young speaks against someone, never for
	// them. Tim noted five people of about 50 as "too old" whom the app
	// had at 31 to 39 from the last years they list (#208).
	for _, tc := range []struct {
		born, points int
		reason, why  string
	}{
		{1995, 0, "First job shown from 2017", "First job shown from 2017, so at least 31"},
		{1986, -10, "Own business shown from 2011", "Own business shown from 2011, so at least 40"},
		{1993, 0, "13 years of jobs on the profile", "13 years of jobs on the profile, so at least 33"},
		{1993, 0, "Profile says 33 in 2026", "Profile says 33 in 2026, so at least 33"},
		{1993, 4, "Student job from 2012", "Student job from 2012, so about 33"},
	} {
		_, parts := Fit(FitPerson{Age: Age(tc.born, tc.reason, now), AgeReason: tc.reason, LastActive: now, LastWrote: now, Wrote: true, Now: now})
		if got := part(t, parts, "younger"); got.Points != tc.points || got.Why != tc.why {
			t.Errorf("%s: %d points, %q", tc.reason, got.Points, got.Why)
		}
	}
}

func TestFitWhoTheyAre(t *testing.T) {
	for _, tc := range []struct {
		keys   []string
		points int
		why    string
	}{
		{nil, 0, "Nothing beyond running their own business"},
		// Running their own business, age and activity count elsewhere.
		{[]string{"owner_operator", "young", "active_on_linkedin"}, 0, "Nothing beyond running their own business"},
		{[]string{"works_with_people", "athlete"}, 27, "Works with people, Athlete"},
		{[]string{"works_with_people", "athlete", "author", "runs_events"}, 40, "Works with people, Runs their own events, Author, Athlete"},
		{[]string{"works_with_people", "funded"}, 0, "Works with people, Raised money"},
		// What counts against takes points away below none, but never more than the
		// other parts give.
		{[]string{"funded"}, -13, "Raised money"},
		{[]string{"funded", "enterprise", "backed", "studies", "employed"}, -20, "Raised money, Sells to companies, Backed by a startup programme, Studies or in training, Employed elsewhere"},
	} {
		var sigs []Signal
		for _, d := range Defs {
			for _, k := range tc.keys {
				if d.Key == k {
					sigs = append(sigs, Signal{Key: k, For: d.For})
				}
			}
		}
		// Where Tim is, so Near you has 20 points for what counts against
		// to take away.
		_, parts := Fit(FitPerson{Signals: sigs, Home: "Köln", City: "Köln", Near: true})
		got := part(t, parts, "who")
		if got.Points != tc.points || got.Why != tc.why {
			t.Errorf("%v: %d %q, want %d %q", tc.keys, got.Points, got.Why, tc.points, tc.why)
		}
	}
}

// The model's verdict decides Who they are, and with its answers to the
// five questions the people worth asking are told apart too. Tim,
// 3 December 2026: "all of the top twenty, thirty people here just have
// plus forty".
func TestFitWhoTheyAreFromTheModel(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	y, n, u := "yes", "no", "unclear"
	for _, tc := range []struct {
		verdict string
		answers [5]string
		points  int
		mark    int
	}{
		{"ask", [5]string{y, y, y, y, y}, 40, 1},
		// A judgement from before the fifth question keeps its points
		// until it is judged again.
		{"ask", [5]string{y, y, y, y, ""}, 40, 1},
		{"ask", [5]string{y, y, y, u, ""}, 35, 1},
		// A maybe gives at most half, so never more than an ask.
		{"maybe", [5]string{y, y, y, y, n}, 16, 0},
		{"maybe", [5]string{y, y, u, y, y}, 18, 0},
		{"maybe", [5]string{y, n, y, y, y}, 16, 0},
		{"maybe", [5]string{u, u, u, u, u}, 10, 0},
		{"maybe", [5]string{u, n, n, n, n}, 2, 0},
		{"no", [5]string{y, y, y, y, y}, -40, -1},
		// A verdict from before the questions.
		{"ask", [5]string{}, 40, 1},
		{"maybe", [5]string{}, 20, 0},
	} {
		_, parts := Fit(FitPerson{Verdict: tc.verdict, Answers: tc.answers, VerdictWhy: "Töpfert in Köln.", Home: "Köln", City: "Köln", Near: true, Now: now, LastActive: now.Add(-48 * time.Hour), LastWrote: now.Add(-48 * time.Hour), Wrote: true})
		got := part(t, parts, "who")
		if got.Points != tc.points || got.Mark != tc.mark || got.Why != "Töpfert in Köln." {
			t.Errorf("%s with %v: %d, mark %d, %q, want %d, mark %d", tc.verdict, tc.answers, got.Points, got.Mark, got.Why, tc.points, tc.mark)
		}
	}
}

// Worth asking needs a yes to all five questions: no post of their own
// makes a maybe, and no business of their own, a profile that does not
// show what they built, or an exclusion a no. Tim, 5 December 2026:
// "People that have an empty profile don't make the cut."
func TestVerdictNeedsAllFive(t *testing.T) {
	y, n, u := "yes", "no", "unclear"
	for _, tc := range []struct {
		answers  [5]string
		excluded bool
		want     string
	}{
		{[5]string{y, y, y, y, y}, false, "ask"},
		{[5]string{y, y, y, y, y}, true, "no"},
		{[5]string{n, y, y, y, y}, false, "no"},
		{[5]string{y, y, y, n, y}, false, "maybe"},
		{[5]string{y, y, y, y, n}, false, "no"},
		{[5]string{y, y, y, y, u}, false, "maybe"},
		{[5]string{u, u, u, u, n}, false, "no"},
		{[5]string{u, y, y, y, y}, false, "maybe"},
		{[5]string{y, n, n, n, u}, false, "maybe"},
	} {
		if got := Verdict(tc.answers, tc.excluded); got != tc.want {
			t.Errorf("%v, excluded %v: %s, want %s", tc.answers, tc.excluded, got, tc.want)
		}
	}
}

// Talks about what they built counts as no, whatever the model answered,
// while Active lately gives no points, with the points it really gives,
// also when a round set them, and Worth asking becomes Maybe. Tim, 4
// December 2026, on a tick there beside no points for Active lately, for
// a last post 19 months old: "a little bit of a contradiction".
func TestTalksAboutItCountsOnlyWithActiveLately(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, tc := range []struct {
		name    string
		tells   string
		posted  time.Duration // 0 is no post known
		wrote   bool
		active  int
		who     int
		verdict string
	}{
		{"a post 19 months old, the model says yes", "yes", 580 * day, true, 0, 16, "maybe"},
		{"a post 19 months old, the model says unclear", "unclear", 580 * day, true, 0, 16, "maybe"},
		{"no post known, only reactions", "yes", 0, true, 0, 16, "maybe"},
		{"activity of a kind not known", "yes", 0, false, 0, 16, "maybe"},
		{"a post 10 days old", "yes", 10 * day, true, 30, 40, "ask"},
		{"a post 10 days old, the model says unclear", "unclear", 10 * day, true, 30, 18, "maybe"},
		// A round set Active lately to 24: a post of 170 days gives it
		// nothing, so Talks about it is no too.
		{"a post 170 days old, Active lately at 24", "yes", 170 * day, true, 24, 16, "maybe"},
		// At 35 a post of 180 days still gives a point, so it counts.
		{"a post 180 days old, Active lately at 35", "yes", 180 * day, true, 35, 40, "ask"},
	} {
		answers := [5]string{"yes", "yes", "yes", tc.tells, "yes"}
		p := FitPerson{Verdict: Verdict(answers, false), Answers: answers, VerdictWhy: "Töpfert.", Now: now, Wrote: tc.wrote, LastActive: now.Add(-2 * day)}
		if tc.posted > 0 {
			p.LastWrote = now.Add(-tc.posted)
		}
		if tc.active != 30 && tc.active != 0 {
			pts := StartPoints()
			pts.Active = tc.active
			p.Points = &pts
		}
		_, parts := Fit(p)
		who, active := part(t, parts, "who"), part(t, parts, "active")
		overruled := NoPostLately(tc.tells, active.Points)
		if who.Points != tc.who || VerdictOf(p) != tc.verdict || overruled != (tc.who == 16) || FitPoints(p) != sumOf(parts) {
			t.Errorf("%s: Who they are %d, %s, Active lately %d, want %d, %s", tc.name, who.Points, VerdictOf(p), active.Points, tc.who, tc.verdict)
		}
	}
}

func sumOf(parts []Part) int {
	n := 0
	for _, p := range parts {
		n += p.Points
	}
	return n
}

// The worked example in docs/fit-score.md, without the part that learns:
// a coach in Bonn, about 26, who commented 4 days ago.
func TestFitAddsUp(t *testing.T) {
	now := day("2026-11-21")
	fit, parts := Fit(FitPerson{
		Signals: []Signal{{Key: "works_with_people", For: true}, {Key: "athlete", For: true}},
		Age:     26, AgeReason: "Bachelor from 2019",
		LastActive: day("2026-11-17"), LastWrote: day("2026-11-17"), Wrote: true,
		Home: "Köln", City: "Bonn", Km: 25, Near: true, Now: now,
	})
	sum := 0
	for _, p := range parts {
		sum += p.Points
	}
	if fit != sum || fit != 27+27+13+10 {
		t.Errorf("fit %d, parts %v", fit, parts)
	}
}

func TestWriting(t *testing.T) {
	text := "# Lea Probe\n\n## Activity\n\n" +
		"- [2026-11-02 · Gefällt mir: Ein Beitrag](https://www.linkedin.com/posts/x)\n" +
		"- [2026-10-30 · Kommentar: Starker Kurs!](https://www.linkedin.com/posts/y)\n" +
		"- [2026-11-05 · Likes: A post](https://www.linkedin.com/posts/z)\n" +
		"- [2026-09-01 · Mein erstes Jahr als Trainerin](https://www.linkedin.com/posts/w)\n"
	got, known := Writing(text)
	if !known || !got.Equal(day("2026-09-01")) {
		t.Errorf("Writing = %v, %v, want 1 September, the post, not the comment", got, known)
	}
	if got, known := Writing("- [2026-11-02 · Gefällt mir: Ein Beitrag](x)"); !known || !got.IsZero() {
		t.Errorf("only a like: %v, %v", got, known)
	}
	if _, known := Writing("# Lea Probe\n\nPersonal Trainerin"); known {
		t.Error("a profile without activity says what kind its activity is")
	}
}

// Tim, 2 December 2026: people high up "were just commenting one-liners
// without actually posting themselves". Only a post of their own is
// writing, never a comment, a reply or a repost.
func TestOnlyTheirOwnPostIsWriting(t *testing.T) {
	text := "## Social\n\n### Linkedin\n\n" +
		"- [2026-11-20 · Erika Beispiel commented on a post] [Super!](https://www.linkedin.com/posts/a)\n" +
		"- [2026-11-18 · Erika Beispiel reposted this] [Ein Beitrag...](https://www.linkedin.com/posts/b)\n" +
		"- [2026-11-15 · Reshared · 4 reactions] [Ein Beitrag...](https://www.linkedin.com/posts/c)\n" +
		"- [2026-11-12 · Erika Beispiel liked this] [Ein Beitrag...](https://www.linkedin.com/posts/d)\n" +
		"- [2026-10-01 · Posted · 12 reactions] [Unsere Werkstatt ist offen](https://www.linkedin.com/posts/e)\n"
	got, known := Writing(text)
	if !known || !got.Equal(day("2026-10-01")) {
		t.Errorf("Writing = %v, %v, want 1 October, their own post", got, known)
	}
	only := "## Social\n\n### Linkedin\n\n- [2026-11-20 · Erika Beispiel commented on a post] [Super!](https://www.linkedin.com/posts/a)\n"
	if got, known := Writing(only); !known || !got.IsZero() {
		t.Errorf("only a comment: %v, %v, want no post", got, known)
	}
}

// Exa's index writes an entry with the person's name before what they
// did, like "Erika Beispiel liked this". A like or a reaction there is a
// reaction too. Before, only an entry that starts with the kind was, so
// in Tim's report of 27 November 2026 about 1000 likes of 2400 entries
// counted as writing.
func TestWritingAsExaWritesIt(t *testing.T) {
	for line, wrote := range map[string]bool{
		"Erika Beispiel liked this":            false,
		"Erika Beispiel reacted on this":       false,
		"Dr. med. Erika Beispiel liked this":   false,
		"Erika Beispiel commented on a post":   false,
		"Erika Beispiel replied to a comment":  false,
		"Erika Beispiel posted this":           true,
		"Erika Beispiel shared this":           true,
		"Erika Beispiel reposted this":         false,
		"Posted · 3 reactions, 2 comments":     true,
		"Reshared · 4 reactions":               false,
		"Erika Beispiel loves this":            false,
		"Erika Beispiel finds this insightful": false,
		"Erika Beispiel gefällt das":           false,
		"Erika Beispiel feiert das":            false,
	} {
		got, known := Writing("## Social\n\n### Linkedin\n\n- [2026-11-02 · " + line + "] [Ein Beitrag...](https://www.linkedin.com/posts/x)\n")
		if !known || got.IsZero() != !wrote {
			t.Errorf("%q: wrote %v, known %v, want wrote %v", line, got, known, wrote)
		}
	}
}

// A row shows FitPoints and the person Fit, so the two never disagree.
func TestFitPointsIsFit(t *testing.T) {
	now := day("2026-11-21")
	signals := [][]Signal{nil, {{Key: "works_with_people", For: true}}, {{Key: "athlete", For: true}, {Key: "funded"}}, {{Key: "studies"}, {Key: "employed"}}}
	dates := []time.Time{{}, day("2026-11-20"), day("2026-09-01"), day("2026-05-01")}
	n := 0
	for _, sigs := range signals {
		for _, born := range []int{0, 2001, 1992, 1985} {
			for _, active := range dates {
				for _, wrote := range dates {
					for _, known := range []bool{false, true} {
						for _, near := range []FitPerson{{}, {Home: "Köln", City: "Bonn", Km: 24.3, Near: true}, {Home: "Köln", City: "Köln", Near: true}, {Home: "Köln", City: "Hückeswagen"}} {
							p := near
							p.Signals, p.Age, p.AgeReason, p.LastActive, p.LastWrote, p.Wrote, p.Now = sigs, Age(born, "", now), "Bachelor from 2019", active, wrote, known, now
							if fit, parts := Fit(p); FitPoints(p) != fit {
								t.Fatalf("FitPoints %d, Fit %d %v for %+v", FitPoints(p), fit, parts, p)
							}
							n++
						}
					}
				}
			}
		}
	}
	if n < 1000 {
		t.Errorf("only %d people compared", n)
	}
}

// Tim, 22 November 2026: people who showed nothing beyond running a
// business stood at the top for being young. What they do counts most,
// then that they are active and write, then how near, and last how young.
func TestFitDoingComesBeforeYoung(t *testing.T) {
	now := day("2026-11-22")
	young := FitPerson{Age: 25, AgeReason: "First job from 2023", LastActive: day("2026-11-04"),
		Home: "Köln", City: "Düsseldorf", Km: 36, Near: true, Now: now}
	doing := young
	doing.Age, doing.Signals = 38, []Signal{{Key: "works_with_people", For: true}}
	doing.LastWrote, doing.Wrote = day("2026-11-04"), true
	if a, b := FitPoints(young), FitPoints(doing); a >= b {
		t.Errorf("about 25 and doing nothing known: %d, about 38, coaching and writing: %d", a, b)
	}
	_, parts := Fit(young)
	var order []string
	for _, p := range parts {
		order = append(order, p.Key)
	}
	if got := strings.Join(order, " "); got != "who active near younger" {
		t.Errorf("the parts come as %s", got)
	}
}

// A part speaks for someone with half its points or more, against with
// less than a quarter, and neither when it is not known.
func TestFitMarks(t *testing.T) {
	now := day("2026-11-22")
	for _, tc := range []struct {
		name string
		p    FitPerson
		key  string
		mark int
	}{
		{"active 5 days ago", FitPerson{LastActive: day("2026-11-17"), LastWrote: day("2026-11-17"), Wrote: true, Now: now}, "active", 1},
		{"active in June", FitPerson{LastActive: day("2026-06-22"), Now: now}, "active", -1},
		{"no activity", FitPerson{Now: now}, "active", -1},
		{"near", FitPerson{Home: "Köln", City: "Düsseldorf", Km: 36, Near: true}, "near", 1},
		{"far", FitPerson{Home: "Köln", City: "Bielefeld", Km: 160, Near: true}, "near", -1},
		{"city not known", FitPerson{Home: "Köln"}, "near", 0},
		{"where you are not set", FitPerson{City: "Bonn"}, "near", 0},
		{"about 26", FitPerson{Age: 26, Now: now}, "younger", 1},
		{"about 33", FitPerson{Age: 33, Now: now}, "younger", 0},
		{"about 37", FitPerson{Age: 37, Now: now}, "younger", -1},
		{"about 45", FitPerson{Age: 45, Now: now}, "younger", -1},
		{"age not known", FitPerson{Now: now}, "younger", 0},
		{"two signals for", FitPerson{Signals: []Signal{{Key: "makes_things", For: true}, {Key: "author", For: true}}}, "who", 1},
		{"one signal for", FitPerson{Signals: []Signal{{Key: "author", For: true}}}, "who", 0},
		{"a signal against", FitPerson{Signals: []Signal{{Key: "employed"}}}, "who", -1},
		{"one for and one against", FitPerson{Signals: []Signal{{Key: "author", For: true}, {Key: "employed"}}}, "who", 0},
		{"one signal for that a round lowered", FitPerson{Signals: []Signal{{Key: "works_with_people", For: true}},
			Points: &Points{Who: 40, Active: 30, Near: 20, Younger: 10, Signals: map[string]int{"works_with_people": 5}}}, "who", 0},
		{"no signal that counts", FitPerson{Signals: []Signal{{Key: "owner_operator", For: true}}}, "who", 0},
	} {
		_, parts := Fit(tc.p)
		if got := part(t, parts, tc.key).Mark; got != tc.mark {
			t.Errorf("%s: mark %d, want %d", tc.name, got, tc.mark)
		}
	}
	for key, want := range map[string]string{"young": "younger", "active_on_linkedin": "active", "quiet_on_linkedin": "active", "owner_operator": "who", "studies": "who"} {
		if got := PartOf(key); got != want {
			t.Errorf("%s shows under %s, want %s", key, got, want)
		}
	}
}

// A round with Claude sets the points, docs/fit-score.md. The start
// points give what the constants gave, and a round's points change only
// what they name.
func TestFitByTheRoundsPoints(t *testing.T) {
	now := day("2026-11-29")
	in := FitPerson{
		Signals:    []Signal{{Key: "works_with_people", For: true}, {Key: "author", For: true}, {Key: "employed", For: false}},
		Age:        28,
		LastActive: day("2026-11-20"), LastWrote: day("2026-11-20"), Wrote: true,
		City: "Köln", Home: "Köln", Near: true, Now: now,
	}
	start := StartPoints()
	in.Points = &start
	withStart, _ := Fit(in)
	in.Points = nil
	if fit, parts := Fit(in); fit != withStart || part(t, parts, "who").Points != 13 || part(t, parts, "near").Points != 20 {
		t.Errorf("the start points gave %d, where none gave %d, with %v", withStart, fit, parts)
	}

	pt := Points{Who: 35, Active: 30, Near: 20, Younger: 15, Signals: map[string]int{"works_with_people": 5}}
	in.Points = &pt
	fit, parts := Fit(in)
	// Works with people 5, Author a third of 35, Employed elsewhere a third
	// of 35 against: 5.
	if p := part(t, parts, "who").Points; p != 5 {
		t.Errorf("Who they are gave %d, want 5", p)
	}
	if p := part(t, parts, "younger"); p.Points != 15 || p.Mark != 1 {
		t.Errorf("Younger gave %+v, want 15 and for", p)
	}
	if fit != FitPoints(in) {
		t.Errorf("Fit says %d, FitPoints %d", fit, FitPoints(in))
	}
	// A signal can give the whole of Who they are, never more.
	pt.Signals = map[string]int{"works_with_people": 35, "author": 35}
	if p := part(t, func() []Part { _, ps := Fit(in); return ps }(), "who").Points; p != 35 {
		t.Errorf("two signals of 35 and one against gave %d, want 35", p)
	}
}

func TestPointsKeepTheOrderAndAddUpTo100(t *testing.T) {
	for _, c := range []struct {
		name string
		pt   Points
		says string
	}{
		{"start", StartPoints(), ""},
		{"a round's", Points{Who: 35, Active: 30, Near: 20, Younger: 15, Signals: map[string]int{"works_with_people": 5}}, ""},
		{"not 100", Points{Who: 40, Active: 30, Near: 20, Younger: 15}, "add up to 105, not 100"},
		{"out of order", Points{Who: 30, Active: 40, Near: 20, Younger: 10}, "Who they are has to give more than Active lately"},
		{"a tie", Points{Who: 40, Active: 25, Near: 25, Younger: 10}, "Active lately has to give more than Near you"},
		{"below none", Points{Who: 60, Active: 30, Near: 20, Younger: -10}, "Younger gives from 0 points"},
		{"a signal above Who", Points{Who: 40, Active: 30, Near: 20, Younger: 10, Signals: map[string]int{"author": 41}}, "Author gives from 0 to 40 points"},
		{"a signal Who does not count", Points{Who: 40, Active: 30, Near: 20, Younger: 10, Signals: map[string]int{"corporate": 5}}, "does not count Corporate title"},
	} {
		if got := c.pt.Problem(); (c.says == "") != (got == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: %q, want %q", c.name, got, c.says)
		}
	}
	for name, key := range map[string]string{"works with people": "works_with_people", "Who they are": "who", "YOUNGER": "younger"} {
		if k, ok := PointsKey(name); !ok || k != key {
			t.Errorf("%s is %q", name, k)
		}
	}
	for _, name := range []string{"Likely under 30", "Corporate title", "Runs their own business", "Fit"} {
		if k, ok := PointsKey(name); ok {
			t.Errorf("%s gives points of its own, as %s", name, k)
		}
	}
}

// Who posts regularly keeps all of Active lately, who posted once keeps
// less, and who stopped next to nothing. Tim, 6 December 2026:
// "sometimes there's like just one post that they made and then that
// counts full, even though they're not posting regularly".
func TestActiveLatelyRewardsPostingRegularly(t *testing.T) {
	now := day("2026-11-21")
	for _, tc := range []struct {
		name   string
		posts  []string
		points int
		why    string
	}{
		{"regularly", []string{"2026-11-16", "2026-10-10", "2026-09-01", "2026-07-02"}, 27,
			"Posts regularly, in 4 of the last 6 months, last on 16 November 2026"},
		{"in two months", []string{"2026-11-16", "2026-11-02", "2026-09-01"}, 21,
			"Posted in 2 of the last 6 months, last on 16 November 2026"},
		{"once", []string{"2026-11-16", "2025-02-01"}, 16,
			"Posted once in the last 6 months, on 16 November 2026"},
		{"twice in one month", []string{"2026-11-16", "2026-11-10"}, 16,
			"Posted in 1 of the last 6 months, last on 16 November 2026"},
		{"quiet lately", []string{"2026-07-20", "2026-06-10"}, 1,
			"Quiet since 20 July 2026, posted in 2 of the last 6 months"},
		{"stopped", []string{"2026-03-01", "2026-02-01", "2026-01-01"}, 0,
			"Stopped posting, last post on 1 March 2026"},
	} {
		var posts []time.Time
		for _, d := range tc.posts {
			posts = append(posts, day(d))
		}
		_, parts := Fit(FitPerson{LastActive: posts[0], LastWrote: posts[0], Wrote: true, Posts: posts, Now: now})
		got := part(t, parts, "active")
		if got.Points != tc.points || got.Why != tc.why {
			t.Errorf("%s: %d %q, want %d %q", tc.name, got.Points, got.Why, tc.points, tc.why)
		}
	}
	// A profile lists only its newest entries. Whose list reaches back
	// only weeks is judged on the months it shows: a post in each of them
	// is regular, and the months it does not reach count for nothing
	// against them. A month counts back from the list's newest entry, and
	// one it reaches only partly is known only with a post in it.
	for _, tc := range []struct {
		name         string
		posts        []string
		since, until string
		points       int
		why          string
	}{
		{"a month of many posts", []string{"2026-11-16", "2026-11-09", "2026-11-01"}, "2026-10-30", "", 27,
			"Posts regularly as far as the profile shows, back to 30 October 2026, last on 16 November 2026"},
		{"weekly, the list a day over a month", []string{"2026-11-16", "2026-11-09", "2026-11-02", "2026-10-26"}, "2026-10-16", "", 27,
			"Posts regularly as far as the profile shows, back to 16 October 2026, last on 16 November 2026"},
		{"two months, one with posts", []string{"2026-11-16", "2026-11-09"}, "2026-09-01", "", 21,
			"Posted in 1 of the 2 months the profile shows, last on 16 November 2026"},
		{"three months, one post", []string{"2026-11-16"}, "2026-08-01", "", 16,
			"Posted once in the 3 months the profile shows, on 16 November 2026"},
		{"weekly in an older copy", []string{"2026-09-16", "2026-09-09", "2026-09-02"}, "2026-08-25", "2026-09-20", 7,
			"Posts regularly as far as the profile shows, back to 25 August 2026, last on 16 September 2026"},
	} {
		var posts []time.Time
		for _, d := range tc.posts {
			posts = append(posts, day(d))
		}
		until := posts[0]
		if tc.until != "" {
			until = day(tc.until)
		}
		_, parts := Fit(FitPerson{LastActive: until, LastWrote: posts[0], Wrote: true, Posts: posts, ActiveSince: day(tc.since), ActiveUntil: until, Now: now})
		got := part(t, parts, "active")
		why, _, _ := strings.Cut(got.Why, ", commented or reacted since")
		if got.Points != tc.points || why != tc.why {
			t.Errorf("%s: %d %q, want %d %q", tc.name, got.Points, got.Why, tc.points, tc.why)
		}
	}
	// A like since says so, and takes nothing away.
	posts := []time.Time{day("2026-11-16"), day("2026-10-10"), day("2026-09-01")}
	_, parts := Fit(FitPerson{LastActive: day("2026-11-20"), LastWrote: posts[0], Wrote: true, Posts: posts, Now: now})
	if got := part(t, parts, "active"); got.Points != 27 || got.Why != "Posts regularly, in 3 of the last 6 months, last on 16 November 2026, commented or reacted since" {
		t.Errorf("a like after regular posts: %d %q", got.Points, got.Why)
	}
}

// Posts lists every post of their own, the newest first, never a like,
// a comment or a repost.
func TestPostsListsEveryOwnPost(t *testing.T) {
	text := "## Social\n\n### Linkedin\n\n" +
		"- [2026-09-01 · Posted · 3 reactions] [Ein Jahr Werkstatt](https://www.linkedin.com/posts/a)\n" +
		"- [2026-11-20 · Erika Beispiel commented on a post] [Super!](https://www.linkedin.com/posts/b)\n" +
		"- [2026-11-12 · Erika Beispiel liked this] [Ein Beitrag...](https://www.linkedin.com/posts/c)\n" +
		"- [2026-11-02 · Posted · 12 reactions] [Unsere Werkstatt ist offen](https://www.linkedin.com/posts/d)\n" +
		"- [2026-10-15 · Erika Beispiel reposted this] [Ein Beitrag...](https://www.linkedin.com/posts/e)\n"
	posts, since, until, known := Posts(text)
	if !known || len(posts) != 2 || !posts[0].Equal(day("2026-11-02")) || !posts[1].Equal(day("2026-09-01")) {
		t.Errorf("Posts = %v, %v, want 2 November and 1 September", posts, known)
	}
	if !since.Equal(day("2026-09-01")) || !until.Equal(day("2026-11-20")) {
		t.Errorf("the list reaches from %v to %v, want 1 September to 20 November", since, until)
	}
}

// The badge in People is coloured by the level: 60 and over stand out, 40
// to 59 half, and the rest not at all.
func TestLevelOf(t *testing.T) {
	for _, tc := range []struct {
		fit  int
		want string
	}{{0, "weak"}, {39, "weak"}, {40, "fair"}, {59, "fair"}, {60, "strong"}, {100, "strong"}} {
		if got := string(LevelOf(tc.fit)); got != tc.want {
			t.Errorf("a fit of %d is %s, want %s", tc.fit, got, tc.want)
		}
	}
}

// Nobody turns a year older on 1 January because only the year of their
// birth is known. All invented.
func TestAgeOfAYearOfBirth(t *testing.T) {
	for _, tc := range []struct {
		born   int
		reason string
		now    string
		want   int
	}{
		{1986, "Profile says born in 1986", "2026-12-31", 40},
		{1986, "Profile says born in 1986", "2027-01-01", 40},
		{1986, "Profile says born in 1986", "2027-06-30", 40},
		{1986, "Profile says born in 1986", "2027-07-01", 41},
		{1986, "Abitur from 2005", "2027-01-01", 40},
		// The age they gave this year is theirs, whatever the month.
		{1987, "Headline says 40 in 2027", "2027-02-01", 40},
		{1987, "Profile says 40 in 2027", "2027-02-01", 40},
		{1986, "Headline says 40 in 2026", "2027-02-01", 40},
		{0, "", "2027-02-01", 0},
	} {
		if got := Age(tc.born, tc.reason, day(tc.now)); got != tc.want {
			t.Errorf("born %d, %q, on %s: %d, want %d", tc.born, tc.reason, tc.now, got, tc.want)
		}
	}
}
