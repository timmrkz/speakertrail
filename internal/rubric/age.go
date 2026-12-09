package rubric

import (
	"fmt"
	"regexp"
	"strconv"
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
// a course or a certificate can come at any age and says nothing. A
// Diplom, a Magister or a Staatsexamen is a first degree, begun after
// school like a bachelor's and ended at about 25, not begun after one
// like a master's: a Diplom from 2001 was a person of about 20 then, not
// 23. A Fachwirt, Betriebswirt or Kommunikationswirt is trained after
// school too, and a Meister after an apprenticeship and some years of
// work.
var schooling = []stage{
	{"Doctorate", words(`ph\.? ?d\.?|dr\.|doktor\w*|promotion|doctor\w*`), 26, 29},
	{"Diplom", words(`diplom\w*|dipl\.|magister\w*|staatsexamen`), 20, 25},
	{"Master", words(`master\w*|m\.? ?sc\.?|msc|m\.? ?a\.?|m\.? ?eng\.?`), 23, 25},
	{"Bachelor", words(`bachelor\w*|b\.? ?sc\.?|bsc|b\.? ?a\.?|b\.? ?eng\.?|studium|undergraduate|\w+wirt(?:in)?`), 19, 22},
	{"Meister", words(`\w*meister(?:in)?|meisterschule|meisterprüfung`), 22, 25},
	// Not "Ausbildung" alone, which is also a yoga teacher's training at 40.
	{"Apprenticeship", words(`apprenticeship|berufsausbildung|duale? ausbildung|lehre|\w*kauf(?:mann|frau)|geselle|gesellin|ihk|merchant|vocational training`), 17, 20},
	{"School", words(`abitur|fachabitur|\w*hochschulreife|abi|gymnasium|realschule|gesamtschule|hauptschule|mittlere reife|high school|secondary school|a-levels?|schule`), 0, 19},
}

// Jobs people usually start younger than a first proper job. A job
// titled with studies, like "Studium" or "Bachelor-Student", is a student
// job, and one titled "Ausbildung zum Koch" an apprenticeship, unless it
// is a training people take later in life, like a yoga teacher's or a
// coach's. Tim's report of 9 December 2026 had a cook whose "Ausbildung
// zum Koch" from 2007 counted as a first job at 22, so about 41 and
// rejected, where it began at about 17.
var (
	studentJob    = words(`praktikant\w*|praktikum|intern|internship|werkstudent\w*|working student|studentische hilfskraft|student assistant|aushilfe|minijob|ferienjob|studium|student(?:in)?|bachelor-student\w*`)
	apprenticeJob = words(`azubi|auszubildende[rn]?|apprentice|lehrling|ausbildung`)
	studying      = words(`werkstudent\w*|working student|studentische hilfskraft|student assistant|studium|student(?:in)?|bachelor-student\w*`)
	laterTraining = words(`\w*yoga\w*|\w*coach\w*|heilprakt\w*|\w*trainer\w*|\w*therap\w*|pilates\w*|\w*meister\w*|\w*lehrer\w*|\w*techniker\w*|\w*fachwirt\w*|weiterbildung\w*`)
	// doctoral is a doctorate's student, about 26, not a student of 19.
	doctoral = words(`ph\.? ?d\.?|doktorand\w*|doctoral|promotion\w*`)
)

// mba is a master's that says nothing of age, since people take it at
// any age, often beside a job. Tim's report of 9 December 2026 had a
// product designer guessed at 44 from an MBA, with a bachelor's from
// 2010 that makes her about 35.
var mba = words(`mba|executive master\w*|master of business administration`)

// vocational is a school where an apprenticeship is taught, so an
// "Ausbildung" there is one, unlike a yoga teacher's training at 40.
// The Fachabitur a Berufskolleg also teaches is a school, not one.
var vocational = words(`\w*beruf\w*schule\w*|berufskolleg\w*|berufsbildende\w*|ihk|handwerkskammer`)

// BeforeStudies is how many years before a first degree or a student
// job a job can begin and still be one held before or beside studying,
// begun at about 17 rather than at 22: an apprenticeship, or work after
// school. A job longer before stays a first job, since people also go
// back to study later in life.
const BeforeStudies = 4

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
	firstJob, studies := 0, firstStudies(steps)
	for _, s := range steps {
		if s.Education {
			for _, st := range schooling {
				matched := st.pattern.MatchString(s.Title)
				if st.name == "Apprenticeship" && !matched && vocational.MatchString(s.Org) && apprenticeJob.MatchString(s.Title) && !laterTraining.MatchString(s.Title) {
					matched = true
				}
				if !matched {
					continue
				}
				if st.name == "Master" && mba.MatchString(s.Title) {
					break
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
		case apprenticeJob.MatchString(s.Title) && !laterTraining.MatchString(s.Title):
			try(s.From-17, fmt.Sprintf("Apprenticeship from %d", s.From))
		case studentJob.MatchString(s.Title) && !doctoral.MatchString(s.Title):
			try(s.From-19, fmt.Sprintf("Student job from %d", s.From))
		case studies > 0 && s.From <= studies && s.From >= studies-BeforeStudies:
			try(s.From-17, fmt.Sprintf("Job before studying from %d", s.From))
		default:
			if firstJob == 0 || s.From < firstJob {
				firstJob = s.From
			}
		}
	}
	if firstJob > 0 {
		if OwnFirst(steps) {
			try(firstJob-OwnStart, fmt.Sprintf("Own business from %d", firstJob))
		} else {
			try(firstJob-22, fmt.Sprintf("First job from %d", firstJob))
		}
	}
	return year, reason
}

// firstStudies is the year the person's first studies or training began,
// by the start of a bachelor's, a Diplom or an apprenticeship, or a job
// held as a student, the earliest. An internship or a minijob does not
// count, since people take those later in life too. Zero when the
// profile shows none.
func firstStudies(steps []Step) int {
	first := 0
	for _, s := range steps {
		if s.From == 0 {
			continue
		}
		ok := false
		if s.Education {
			for _, st := range schooling {
				if st.pattern.MatchString(s.Title) {
					ok = st.name == "Bachelor" || st.name == "Diplom" || st.name == "Apprenticeship"
					break
				}
			}
		} else {
			ok = studying.MatchString(s.Title) && !doctoral.MatchString(s.Title)
		}
		if ok && (first == 0 || s.From < first) {
			first = s.From
		}
	}
	return first
}

// reasonStep reads the step a reason BornAbout gave names: whether it is
// a school or a degree, and its year, like "Master from 2005".
var reasonStep = regexp.MustCompile(`^(.+) (from|until) ((?:19|20)\d\d)$`)

// Shown tells whether the steps hold the step a reason BornAbout gave
// names, a job or an education of that year. An age is guessed when a
// person is found, from the jobs and the education the search answered,
// which are not kept, and read again from the profile text whenever the
// rubric changes. Where the text shows the step the age came from, the
// text decides, so a newer rubric can make a person younger too, not
// only older.
func Shown(reason string, steps []Step) bool {
	m := reasonStep.FindStringSubmatch(reason)
	if m == nil {
		return false
	}
	year, _ := strconv.Atoi(m[3])
	education := false
	for _, st := range schooling {
		if st.name == m[1] {
			education = true
		}
	}
	job := !education || m[1] == "Apprenticeship"
	for _, s := range steps {
		if s.Education && !education || !s.Education && !job {
			continue
		}
		if m[2] == "from" && s.From == year || m[2] == "until" && s.To == year {
			return true
		}
	}
	return false
}

// Slack is how many years younger than its guess a person may be by the
// reason the guess gives, since the guess takes the age most people are
// at that step: a first job at 22, though an apprenticeship begins at
// about 17, a business of their own at 25, though some begin one at 20,
// and years of work from 20, though an apprenticeship counts in them
// from 17. A degree, a school or a job of a student or an apprentice
// says the age itself and has none. Tim, 9 December 2026: the guess and
// the real age lie apart widely, so an age near the line crosses it
// "all of the time". So the app rejects for age only whom even the
// youngest the profile allows is over the line, see store.OverAge.
func Slack(reason string) int {
	switch {
	case strings.HasPrefix(reason, "First job from"), strings.HasPrefix(reason, "Own business from"),
		strings.HasSuffix(reason, "from a business of their own"):
		return 5
	case FromWork(reason):
		return 3
	}
	return 0
}

// OwnStart is the age a person is taken to have started a business of
// their own at, when it is the first step their profile shows, with no
// years of a school or a degree before it. Few start one at 20, and
// whoever did shows a school, a degree or a student job beside it. In
// Germany founders were 34 on average in 2025, and 37 to 38 around 2000,
// says the KfW-Gründungsmonitor. Tim, 5 December 2026, on people whose
// profile begins with their own studio years ago: "Too old".
const OwnStart = 25

// ownBusiness finds a role in a business of one's own.
var ownBusiness = words(`\w*gründer\w*|founder|co-founder|owner|\w*inhaber\w*|selbst(?:st)?ändig\w*|geschäftsführ\w*|ceo|freelance\w*|freiberuf\w*|self-employed|unternehmer\w*`)

// OwnFirst says whether the first job a profile shows, by its year, is
// in a business of their own, and no school or degree with a year comes
// before it, see OwnStart.
func OwnFirst(steps []Step) bool {
	_, ok := ownFirst(steps)
	return ok
}

// ownFirst is the year of the first job a profile shows, when OwnFirst
// holds.
func ownFirst(steps []Step) (from int, ok bool) {
	first := Step{}
	for _, s := range steps {
		if s.Education && (s.From > 0 || s.To > 0) {
			return 0, false
		}
		if !s.Education && s.From > 0 && (first.From == 0 || s.From < first.From) {
			first = s
		}
	}
	return first.From, first.From > 0 && (ownBusiness.MatchString(first.Title) || ownBusiness.MatchString(first.Org))
}

// WorkStart is the age most people start working at, which years of
// work a profile states are counted from.
const WorkStart = 20

// totalExperience is how long the profile's jobs span as Exa's index
// sums them, like "Total Experience: 18 years and 5 months".
var totalExperience = regexp.MustCompile(`(?i)total experience: (\d{1,2}) years?`)

// yearsOfWork finds years of work a person states about themselves, like
// "23 Jahre war ich bei IKEA", "seit 15 Jahren bei", "Seit über 30
// Jahren stehe ich auf der Matte", "seit 20 Jahren selbstständig", "20 years at",
// "über 20 Jahre Führungserfahrung", "mit 20 Jahren Erfahrung" or
// "25-jährige Berufserfahrung". Its second group is a word before the
// number that makes it something else: "mit 20 Jahren" alone is an age,
// "vor 10 Jahren" is when, "in 10 Jahren will ich" is to come, and "von
// 4 bis 12 Jahren" or "ab 10 Jahren" are the ages of others. Its fourth group is the experience after it.
var yearsOfWork = regexp.MustCompile(`(?i)(^|[^\pL\pN])((?:mit|vor|von|bis|ab|für|in|nach|from|to|ages?|aged|under) )?(\d{1,2})\+?[ -]?(?:jahre|jahren|years?|-?jährige[rn]?)\b(?: lang)?` +
	`(?: (?:\pL+ ich|bei|at|with|in der|im|als|as|in leadership|selbst(?:st)?ändig|tätig)\b| ((?:\pL+ )?\pL*(?:erfahrung|experience))\b)`)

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
//
// Where the first job the text shows is a business of their own, see
// OwnFirst, and it began as long ago as the years of jobs say, the years
// are counted from OwnStart instead. Where they say more, the text leaves
// out jobs before it, which the years count from WorkStart.
func WorkedSince(text string, year int) (born int, reason string) {
	most, why, start := 0, "", WorkStart
	if m := totalExperience.FindStringSubmatch(text); m != nil {
		n := 0
		fmt.Sscan(m[1], &n)
		most, why = n, fmt.Sprintf("%d years of jobs on the profile", n)
		if from, ok := ownFirst(StepsOf(text)); ok && from <= year-n+1 {
			why, start = fmt.Sprintf("%d years of jobs on the profile, from a business of their own", n), OwnStart
		}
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
				most, why, start = n, fmt.Sprintf("About says %d years of work", n), WorkStart
			}
		}
	}
	if most < 10 {
		return 0, ""
	}
	return year - most - start, why
}

// FromWork tells whether a reason for an age is one WorkedSince gave.
func FromWork(reason string) bool {
	return strings.HasSuffix(reason, " years of work") || strings.Contains(reason, " years of jobs on the profile")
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
