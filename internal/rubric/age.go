package rubric

import (
	"fmt"
	"regexp"
	"strings"
)

// Step is one job or one education on a person's profile, with its years,
// zero where the profile does not say.
type Step struct {
	Education  bool
	Title, Org string
	From, To   int
}

// YoungUntil is the age below which a person counts as younger.
const YoungUntil = 30

// A step's kind, and the age most people are when it starts and ends.
type stage struct {
	name     string
	pattern  *regexp.Regexp
	from, to int
}

// Degrees and schools by how old people usually are, in Germany. An MBA,
// a course or a certificate can come at any age and says nothing.
var schooling = []stage{
	{"Doctorate", words(`ph\.? ?d\.?|dr\.|doktor\w*|promotion|doctor\w*`), 26, 29},
	{"Master", words(`master\w*|m\.? ?sc\.?|msc|m\.? ?a\.?|m\.? ?eng\.?|diplom\w*|dipl\.|magister|staatsexamen`), 23, 25},
	{"Bachelor", words(`bachelor\w*|b\.? ?sc\.?|bsc|b\.? ?a\.?|b\.? ?eng\.?|studium|undergraduate`), 19, 22},
	// Not "Ausbildung" alone, which is also a yoga teacher's training at 40.
	{"Apprenticeship", words(`apprenticeship|berufsausbildung|duale? ausbildung|lehre|\w*kauf(?:mann|frau)|geselle|gesellin|ihk`), 17, 20},
	{"School", words(`abitur|fachabitur|abi|gymnasium|realschule|gesamtschule|hauptschule|mittlere reife|high school|secondary school|a-levels?|schule`), 0, 19},
}

// Jobs people usually start younger than a first proper job.
var (
	studentJob    = words(`praktikant\w*|praktikum|intern|internship|werkstudent\w*|working student|studentische hilfskraft|student assistant|aushilfe|minijob|ferienjob`)
	apprenticeJob = words(`azubi|auszubildende[rn]?|apprentice|lehrling`)
)

// BornAbout guesses the year a person was born from their profile: from
// each step that says something about age, the year they would have been
// born in if they were as old as most people are at that step. The
// earliest of these counts, because a late degree makes a person look
// younger than they are, and an early start never does. Jobs count only
// when there are two or more, since one job held now is no first job. The
// reason names the step that decided it. Without any such step, the year
// is zero.
func BornAbout(steps []Step) (year int, reason string) {
	jobs := 0
	for _, s := range steps {
		if !s.Education && s.From > 0 {
			jobs++
		}
	}
	try := func(born int, why string) {
		if year == 0 || born < year {
			year, reason = born, why
		}
	}
	firstJob := 0
	for _, s := range steps {
		if s.Education {
			for _, st := range schooling {
				if !st.pattern.MatchString(s.Title) {
					continue
				}
				switch {
				case s.From > 0 && st.from > 0:
					try(s.From-st.from, fmt.Sprintf("%s from %d", st.name, s.From))
				case s.To > 0:
					try(s.To-st.to, fmt.Sprintf("%s until %d", st.name, s.To))
				}
				break
			}
			continue
		}
		if jobs < 2 || s.From == 0 {
			continue
		}
		switch {
		case apprenticeJob.MatchString(s.Title):
			try(s.From-17, fmt.Sprintf("Apprenticeship from %d", s.From))
		case studentJob.MatchString(s.Title):
			try(s.From-19, fmt.Sprintf("Student job from %d", s.From))
		default:
			if firstJob == 0 || s.From < firstJob {
				firstJob = s.From
			}
		}
	}
	if firstJob > 0 {
		try(firstJob-22, fmt.Sprintf("First job from %d", firstJob))
	}
	return year, reason
}

// WorkStart is the age most people start working at, which years of
// work a profile states are counted from.
const WorkStart = 20

// totalExperience is how long the profile's jobs span as Exa's index
// sums them, like "Total Experience: 18 years and 5 months".
var totalExperience = regexp.MustCompile(`(?i)total experience: (\d{1,2}) years?`)

// yearsOfWork finds years of work a person states about themselves, like
// "23 Jahre war ich bei IKEA", "seit 15 Jahren bei", "20 years at",
// "über 20 Jahre Führungserfahrung", "mit 20 Jahren Erfahrung" or
// "25-jährige Berufserfahrung". Its second group is a word before the
// number that makes it something else: "mit 20 Jahren" alone is an age,
// "vor 10 Jahren" is when, and "von 4 bis 12 Jahren" or "ab 10 Jahren"
// are the ages of others. Its fourth group is the experience after it.
var yearsOfWork = regexp.MustCompile(`(?i)(^|[^\pL\pN])((?:mit|vor|von|bis|ab|für|from|to|ages?|aged|under) )?(\d{1,2})\+?[ -]?(?:jahre|jahren|years?|-?jährige[rn]?)\b(?: lang)?` +
	`(?: (?:war ich|habe ich|bei|at|with|in der|im|als|as|in leadership)\b| ((?:\pL+ )?\pL*(?:erfahrung|experience))\b)`)

// notOwn finds a sentence whose years are not the person's own: those of
// a team, a firm, its clients or children, like "Gemeinsam bringen wir
// über 40 Jahre Erfahrung mit", "Unsere Agentur hat 30 Jahre" or
// "Celebrating 25 years as a family business". Such a sentence counts for
// nothing, since a young founder of an old family firm is still young
// (the review of 29 November 2026).
var notOwn = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:wir|uns|unser\w*|we|us|our|gemeinsam|together|team\w*|kunden|clients?|kinder\w*|kids|children|unternehmen|firma|company|business|betrieb|familienbetrieb|familienunternehmen|agentur|agency|generation)(?:[^\pL]|$)`)

// sentence splits a text into its sentences, at a full stop, a question
// or exclamation mark, or a line's end.
var sentence = regexp.MustCompile(`[.!?\n]+`)

// WorkedSince reads a profile text for how long the person has worked:
// the years Exa's index sums, and the years they state in their About.
// It gives the year they would have been born in had they started at
// WorkStart, zero when the text says nothing of ten years or more, since
// fewer say little about age. A profile often lists only its latest
// jobs, so a person 23 years at one company before them looked 25 (Tim's
// report of 29 November 2026). Only the About counts of what they wrote,
// since the activity quotes other people's posts, and in it only a
// sentence about the person, see notOwn.
func WorkedSince(text string, year int) (born int, reason string) {
	most, why := 0, ""
	if m := totalExperience.FindStringSubmatch(text); m != nil {
		n := 0
		fmt.Sscan(m[1], &n)
		most, why = n, fmt.Sprintf("%d years of jobs on the profile", n)
	}
	for _, s := range sentence.Split(aboutOf(text), -1) {
		if notOwn.MatchString(s) {
			continue
		}
		for _, m := range yearsOfWork.FindAllStringSubmatch(s, -1) {
			if before := strings.ToLower(strings.TrimSpace(m[2])); before != "" && (before != "mit" || m[4] == "") {
				continue
			}
			n := 0
			fmt.Sscan(m[3], &n)
			if n > most && n <= 50 {
				most, why = n, fmt.Sprintf("About says %d years of work", n)
			}
		}
	}
	if most < 10 {
		return 0, ""
	}
	return year - most - WorkStart, why
}

// FromWork tells whether a reason for an age is one WorkedSince gave.
func FromWork(reason string) bool {
	return strings.HasSuffix(reason, " years of work") || strings.HasSuffix(reason, " years of jobs on the profile")
}

// aboutOf is the About of a profile text as Exa's index writes it, from
// its heading to the next, or the whole text of a profile written
// otherwise, like a page Tim pasted, up to its activity.
func aboutOf(text string) string {
	if i := strings.Index(text, "## About"); i >= 0 {
		text = text[i+len("## About"):]
		if j := strings.Index(text, "\n## "); j >= 0 {
			text = text[:j]
		}
		return text
	}
	if j := strings.Index(text, "\n## "); j >= 0 {
		return text[:j]
	}
	return text
}

// agePassage says how old a person likely is and why.
func agePassage(born int, reason string, year int) string {
	return fmt.Sprintf("%s, so about %d", reason, year-born)
}

// statedAge finds an age a person gives themselves, like "19 year old
// student" or "23 Jahre alt". Not "20 years of experience", and not
// "30-jährige Erfahrung", which is about experience, not age.
var statedAge = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(1[4-9]|[2-6]\d)[ -]?(?:years?[ -]old|y/?o|jahre (?:alt|jung))(?:$|[^\pL\pN])`)

// StatedAge is the age a headline gives, or zero. It beats any guess from
// the years on the profile. Tim saw "19 year old student" shown as about
// 25 on 10 November 2026.
func StatedAge(headline string) int {
	m := statedAge.FindStringSubmatch(headline)
	if m == nil {
		return 0
	}
	n := 0
	fmt.Sscan(m[1], &n)
	return n
}
