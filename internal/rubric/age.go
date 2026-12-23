package rubric

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Step is one job or one education on a person's profile, with its years,
// zero where the profile does not say.
type Step struct {
	Education  bool
	Title, Org string
	From, To   int
	// kept is the kind of step it is known to be, like "Bachelor", when
	// only a reason still names it, and keptBorn the year of birth it
	// gave, see lost.
	kept     string
	keptBorn int
}

// YoungUntil is the age below which a person counts as younger.
const YoungUntil = 30

// A stage is a kind of school, training or degree, with the age most
// people are when it starts and ends, and the least they can be then,
// which an age that makes them younger cannot be right for, see Latest.
type stage struct {
	name               string
	pattern            *regexp.Regexp
	from, to           int
	leastFrom, leastTo int
}

// Degrees and schools by how old people usually are, in Germany. An MBA,
// a course or a certificate can come at any age and says nothing. A
// Diplom, a Magister or a Staatsexamen is a first degree, begun after
// school like a bachelor's and ended at about 25, not begun after one
// like a master's: a Diplom from 2001 was a person of about 20 then, not
// 23. An English diploma is none of them: one of a high school or an
// International Baccalaureate is a school, any other says nothing
// (#209). A Fachwirt, Betriebswirt or Kommunikationswirt is trained after
// school too, and a Meister after an apprenticeship and some years of
// work. A Realschule ends three years before the Abitur.
var schooling = []stage{
	{"School", words(`(?:high school|ib|international baccalaureate) diploma|international baccalaureate`), 0, 19, 0, 16},
	{"Doctorate", words(`ph\.? ?d\.?|dr\.|doktor\w*|promotion|doctor\w*`), 26, 29, 22, 24},
	{"Diplom", words(`diplom(?:[b-zäöü]\w*)?|dipl\.\w*|magist\w*|staatsexamen`), 20, 25, 17, 20},
	{"Master", words(`master\w*|m\.? ?sc\.?|msc|m\.? ?a\.?|m\.? ?eng\.?`), 23, 25, 20, 21},
	{"Bachelor", words(`bachelor\w*|bachlor\w*|b\.? ?sc\.?|bsc|b\.? ?a\.?|b\.? ?eng\.?|studium|undergraduate|vordiplom|\w+wirt(?:in)?`), 19, 22, 17, 19},
	{"Meister", words(`\w*meister(?:in)?|meisterschule|meisterprüfung`), 22, 25, 19, 20},
	// Not "Ausbildung" alone, which is also a yoga teacher's training at
	// 40, see trained.
	{"Apprenticeship", words(`apprenticeship|berufsausbildung|duale? ausbildung|lehre|\w*kauf(?:mann|frau)|geselle|gesellin|merchant|vocational training`), 17, 20, 15, 17},
	{"School", words(`abitur|fachabitur|\w*hochschulreife|abi|gymnasium|gesamtschule|\w*waldorfschule|lycée|high school|secondary school|a-levels?`), 0, 19, 0, 16},
	{"School", words(`realschule|hauptschule|mittlere reife|realschulabschluss|hauptschulabschluss`), 0, 16, 0, 14},
	{"School", words(`grundschule|primary school|elementary school`), 0, 10, 0, 9},
	{"Voluntary service", service, 19, 20, 17, 17},
}

// service is a year or two of service after school, as a job or an
// education. It counted as a first job at 22 (#232).
var service = words(`fsj|föj|bfd|\w*wehrdienst\w*|zivildienst\w*|bundesfreiwilligendienst\w*|freiwillige[rsn]? (?:soziale|ökologische|kulturelle)[rsn]? jahr|voluntary (?:social|ecological) year|voluntary military service|military service`)

// Training and studies whose names a course can carry too, so they count
// only when they took some years, see trained: a trade is learned in two
// or more, and so is a job in health, while a course "mit
// IHK-Zertifikat" takes weeks, at any age.
var (
	trade  = words(`\w*(?:fachfrau|fachmann|fachkraft|fachangestellter?|gesellin|gesellen?|schneiderin|schneider|optikerin|optiker|mechanikerin|mechaniker|mechatronikerin|mechatroniker|elektronikerin|elektroniker|elektrikerin|elektriker|fachinformatikerin|fachinformatiker|tischlerin|tischler|schreinerin|schreiner|friseurin|friseur|floristin|florist|konditorin|konditor|bäckerin|bäcker|köchin|koch|drogistin|drogist|mediengestalterin|mediengestalter|verkäuferin|verkäufer|facharbeiterin|facharbeiter|werkstoffprüferin|werkstoffprüfer|zeichnerin|zeichner|laborantin|laborant)|\w*assistent(?:in)?|\w*korrespondent(?:in)?|goldschmied\w*|ihk|ausbildung`)
	health = words(`physiotherap\w*|krankengymnast\w*|ergotherap\w*|logopäd\w*|diätassist\w*|krankenpflege\w*|krankenschwester|pflegefach\w*|hebamme|erzieher(?:in)?`)
	// university is where someone studied when no degree is named.
	university = words(`universit\w*|university|uni|\w*hochschule|fh|th|tu|rwth|htw`)
	// school is one named after a place or a person, "Schule am Park",
	// attended for some years, and never a jobSchool, which people go to
	// later, like a "Schule für Schauspiel" or a "Business School".
	school    = words(`schule|school`)
	jobSchool = words(`school of|graduate school|business|management|economics|design|arts?|music|dance|acting|drama|film|für|for|beruf\w*|fachschule|akademie|academy`)
	// international is taken off before that, since the "International
	// School of Beispielstadt" is a school, and one of Management is not.
	international = regexp.MustCompile(`(?i)\binternational school of\b`)
	noStudies     = words(`volkshochschule|vhs|executive|zertifi\w*|certifi\w*|exchange|abroad|auslandssemester`)

	// teaching is what someone studies to teach at a school, "Lehramt
	// Gymnasium", which is no school of theirs.
	teaching = words(`lehramt|lehramts\w*`)

	schooled    = stage{"School", school, 0, 19, 0, 16}
	apprenticed = stage{"Apprenticeship", trade, 17, 20, 15, 17}
	training    = stage{"Training", health, 19, 22, 16, 18}
	studies     = stage{"Studies", university, 19, 22, 17, 19}

	// stages are all of them, for the name of one in a reason.
	stages = append(slices.Clone(schooling), apprenticed, training, studies)
)

// stageNamed is the stage a reason names, by the year of birth it gave,
// since schools end at three ages, or else the first of the name.
func stageNamed(name string, from, to, born int) (st stage, ok bool) {
	for _, x := range stages {
		switch {
		case x.name != name || from > 0 && x.from == 0:
		case from > 0 && from-x.from == born, from == 0 && to-x.to == born:
			return x, true
		case !ok:
			st, ok = x, true
		}
	}
	return st, ok
}

// trained is the stage of an education that schooling does not name, by
// what it is called, where it was and how long it took: a trade or a job
// in health from two years on, three years or more at a university with
// no degree named, and five or more at a school. 265 of the 664 dated
// educations in Tim's report of 9 December 2026 said nothing to the app,
// many of them such ones, so people looked up to 9 years too young
// (#232). A training people take later in life, like a coach's, never
// counts, see laterTraining.
func trained(s Step) (stage, bool) {
	years := s.To - s.From
	switch {
	case s.From == 0 || s.To == 0 || mba.MatchString(s.Title):
	case years >= 5 && s.Title == "" && school.MatchString(s.Org) && !jobSchool.MatchString(international.ReplaceAllString(s.Org, "")) && !laterTraining.MatchString(s.Org):
		return schooled, true
	case years >= 2 && health.MatchString(s.Title) && !laterHealth.MatchString(s.Title):
		return training, true
	case years >= 2 && trade.MatchString(s.Title) && !laterTraining.MatchString(s.Title) && !psychology.MatchString(s.Title):
		return apprenticed, true
	case years >= 3 && university.MatchString(s.Org) && !noStudies.MatchString(s.Org+" "+s.Title) && !laterTraining.MatchString(s.Title):
		return studies, true
	}
	return stage{}, false
}

// stageOf is the stage of an education, false when it says nothing of
// age. One with no title is read by the name of its school, like
// "Beispiel-Gymnasium".
func stageOf(s Step) (stage, bool) {
	if s.kept != "" {
		return stageNamed(s.kept, s.From, s.To, s.keptBorn)
	}
	name := s.Title
	if name == "" {
		name = s.Org
	}
	// At a vocational school an Ausbildung is an apprenticeship.
	if vocational.MatchString(s.Org) && apprentice(s.Title) {
		return apprenticed, true
	}
	for _, st := range schooling {
		if st.pattern.MatchString(name) && !(st.name == "School" && teaching.MatchString(name)) {
			return st, st.name != "Master" || !mba.MatchString(name)
		}
	}
	return trained(s)
}

// Jobs people usually start younger than a first proper job. A job
// titled with studies, like "Studium" or "Bachelor-Student", is a student
// job, and one titled "Ausbildung zum Koch" an apprenticeship, unless it
// is a training people take later in life, like a yoga teacher's or a
// coach's. Tim's report of 9 December 2026 had a cook whose "Ausbildung
// zum Koch" counted as a first job at 22, so about 41 and
// rejected, where it began at about 17.
var (
	studentJob    = words(`praktikant\w*|praktikum|intern|internship|werkstudent\w*|working student|studentische hilfskraft|student assistant|aushilfe|minijob|ferienjob|studium|student(?:in)?|bachelor-student\w*`)
	apprenticeJob = words(`azubi|auszubildende[rn]?|apprentice|lehrling|ausbildung`)
	studying      = words(`werkstudent\w*|working student|studentische hilfskraft|student assistant|studium|student(?:in)?|bachelor-student\w*`)
	laterTraining = words(`\w*yoga\w*|\w*coach\w*|heilprakt\w*|\w*trainer\w*|\w*therap\w*|pilates\w*|\w*meister\w*|\w*lehrer\w*|\w*techniker\w*|\w*fachwirt\w*|weiterbildung\w*|fortbildung\w*|mediat\w*|osteopath\w*|systemisch\w*|psychologische[rn]? berat\w*|\w*(?:ernährungs|gesundheits|stil|farb|typ|lebens|paar|ehe|familien|schlaf|still|trauer|sexual)berat\w*`)
	// psychology is studied after school, but an "Ausbildung in Positiver
	// Psychologie" comes later in life.
	psychology  = words(`psycholog\w*`)
	laterHealth = words(`\w*yoga\w*|\w*coach\w*|heilprakt\w*|\w*trainer\w*|pilates\w*|weiterbildung\w*|fortbildung\w*|osteopath\w*|master\w*`)
	// doctoral is a doctorate's student, about 26, not a student of 19.
	doctoral = words(`ph\.? ?d\.?|doktorand\w*|doctoral|promotion\w*`)
	// pupil is someone at school, which LinkedIn lists as a job, and not
	// "Lerncoach für Schüler" or "Schüler-Nachhilfe". In Tim's report of 9
	// December 2026 7 pupils had a first job at 22, one of them 16 by the
	// headline and guessed at 28 (#232).
	pupil = regexp.MustCompile(`(?i)^\s*(?:schüler(?:(?:[:*/]?in)?)|pupil|high school student)(?:$|\s*[,|(]|\s+(?:[-–]|am|an|at|der|des|in)\s)`)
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

// The kinds of jobs a reason names, with the age most people are when
// they start one and the least they can be, as for a stage.
var jobKinds = map[string]struct{ from, least int }{
	"Apprenticeship":      {17, 15},
	"Student job":         {19, 15},
	"Voluntary service":   {19, 17},
	"Job before studying": {17, 15},
	"First job":           {22, 15},
	"First job shown":     {22, 15},
	"Own business":        {OwnStart, 16},
	"Own business shown":  {OwnStart, 16},
}

// BornAbout guesses the year a person was born from their profile: from
// each step that says something about age, the year they would have been
// born in if they were as old as most people are at that step. The
// earliest of these counts, because a late degree makes a person look
// younger than they are, and an early start never does. Jobs count only
// when there are two or more, since one job held now is no first job. The
// reason names the step that decided it. Without any such step, the year
// is zero.
//
// Better evidence comes before worse. When school ended says it best, so
// it decides alone, unless another step would have come before 14: then
// they went back to school later, see youngest. When studies or training
// began says it next, so a job begun after says nothing more: a founder in the second year of a bachelor's is not 22
// then. A first job says the least, since a profile often leaves out what
// came before. With no school, training or studies shown at all, the
// person can only be older than it says, so the reason is the first job
// "shown", see OnlyYounger (#208).
func BornAbout(steps []Step) (year int, reason string) {
	jobs, atSchool, taught := 0, false, false
	school, schoolWhy, attended := 0, "", false
	for _, s := range steps {
		if !s.Education && s.kept != "" {
			// It counted beside another job, and those that say it is not
			// just the first shown had school or studies beside them.
			jobs, taught = 2, taught || !strings.HasSuffix(s.kept, shown)
		}
		if !s.Education && s.From > 0 {
			if !pupil.MatchString(s.Title) {
				jobs++
				continue
			}
			// A pupil's jobs beside school are no first jobs.
			if s.To == 0 {
				atSchool = true
				continue
			}
		}
		st, ok := schoolOf(s)
		if ok && st.from == 0 && s.To > 0 && (school == 0 || s.To-st.to < school) {
			school, schoolWhy = s.To-st.to, fmt.Sprintf("School until %d", s.To)
			attended = s.From > 0 && s.To-s.From >= 5
		}
	}
	first := 0 // the first year of any other step
	try := func(from, born int, why string) {
		if year == 0 || born < year {
			year, reason = born, why
		}
		if first == 0 || from < first {
			first = from
		}
	}
	job := func(kind string, from int) {
		try(from, from-jobKinds[kind].from, fmt.Sprintf("%s from %d", kind, from))
	}
	firstJob, began := 0, firstStudies(steps)
	taught = taught || school > 0
	for _, s := range steps {
		if s.Education {
			st, ok := stageOf(s)
			if !ok || st.from == 0 {
				continue
			}
			switch {
			case s.From > 0:
				taught = true
				try(s.From, s.From-st.from, fmt.Sprintf("%s from %d", st.name, s.From))
			case s.To > 0:
				taught = true
				try(s.To, s.To-st.to, fmt.Sprintf("%s until %d", st.name, s.To))
			}
			continue
		}
		kind := jobKind(s)
		if jobs < 2 && kind != "Voluntary service" || s.From == 0 || pupil.MatchString(s.Title) || atSchool {
			continue
		}
		switch {
		case kind != "":
			job(kind, s.From)
		case began > 0 && s.From > began:
			// When they began to study or to train says it better.
			if first == 0 || s.From < first {
				first = s.From
			}
			continue
		case began > 0 && s.From >= began-BeforeStudies:
			job("Job before studying", s.From)
		default:
			if firstJob == 0 || s.From < firstJob {
				firstJob = s.From
			}
			continue
		}
		taught = true
	}
	if firstJob > 0 {
		kind := "First job"
		if OwnFirst(steps) {
			kind = "Own business"
		}
		if !taught {
			kind += shown
		}
		job(kind, firstJob)
	}
	least := youngest
	if attended {
		least = youngestBeside
	}
	if school > 0 && (first == 0 || first-school >= least) {
		return school, schoolWhy
	}
	return year, reason
}

// shown ends the kind of a first job with nothing before it, see
// OnlyYounger.
const shown = " shown"

// apprentice says if a title is that of an apprenticeship.
func apprentice(title string) bool {
	return apprenticeJob.MatchString(title) && !laterTraining.MatchString(title) && !psychology.MatchString(title)
}

// jobKind is the kind of a job that began younger than a first proper
// one, or empty. "Wissenschaftliche Hilfskraft" is a first job: most have
// their bachelor's by then and are about 22, unlike a "Studentische
// Hilfskraft".
func jobKind(s Step) string {
	switch {
	case s.kept == "Student job", s.kept == "Job before studying":
		return s.kept
	case s.kept != "":
		return ""
	case service.MatchString(s.Title):
		return "Voluntary service"
	case apprentice(s.Title):
		return "Apprenticeship"
	case studentJob.MatchString(s.Title) && !doctoral.MatchString(s.Title):
		return "Student job"
	}
	return ""
}

// youngest is the age from which a step beside school is one, a job of
// a pupil's. One before it says the school came later in life. Beside a
// school of 5 years or more it is youngestBeside, since some founders
// begin at 12, and few go back to school for that long.
const youngest, youngestBeside = 14, 10

// schoolOf is the stage of a school, as an education or as a pupil's
// "job".
func schoolOf(s Step) (stage, bool) {
	if s.Education {
		return stageOf(s)
	}
	return stage{name: "School", to: 19, leastTo: 16}, pupil.MatchString(s.Title)
}

// firstStudies is the year the person's first studies or training began,
// by the start of a bachelor's, a Diplom, a training or an
// apprenticeship, of a service after school, or of a job held as a
// student, the earliest. An internship or a minijob does not count,
// since people take those later in life too. Zero when the profile shows
// none.
func firstStudies(steps []Step) int {
	first := 0
	for _, s := range steps {
		if s.kept != "" {
			// It was weighed against the jobs once and won, so those after
			// it say nothing more. One known by its end began before.
			from := s.From
			if st, ok := stageOf(s); ok && s.From == 0 && st.from > 0 {
				from = s.To - (st.to - st.from)
			}
			if from > 0 && (s.Education || jobKind(s) != "") && (first == 0 || from < first) {
				first = from
			}
			continue
		}
		if s.From == 0 {
			continue
		}
		ok := false
		if s.Education {
			st, is := stageOf(s)
			ok = is && st.from > 0 && st.from <= 20
		} else {
			ok = studying.MatchString(s.Title) && !doctoral.MatchString(s.Title) || service.MatchString(s.Title) ||
				apprentice(s.Title)
		}
		if ok && (first == 0 || s.From < first) {
			first = s.From
		}
	}
	return first
}

// OnlyYounger tells whether a reason for an age says only how old a
// person is at least: it rests on the first job their profile shows, with
// no school, training or studies before it, on the years of such jobs, or
// on an age in their own words, which has no date. In Tim's report of 9
// December 2026 people of about 50 were guessed at 31 to 38 from the last
// years they list (#208). Such an age can speak against a person, never
// for them.
func OnlyYounger(reason string) bool {
	return strings.Contains(reason, shown+" from ") || strings.Contains(reason, " years of jobs on the profile") ||
		strings.HasPrefix(reason, saysAge) && !strings.HasPrefix(reason, bornSays)
}

// OnlyShown is a reason of a rubric before 11, which did not say whether
// a first job had school or studies beside it. Where the text no longer
// shows that job either, it is only how old they are at least.
func OnlyShown(reason string) string {
	if kind, year, ok := strings.Cut(reason, " from "); ok && (kind == "First job" || kind == "Own business") {
		return kind + shown + " from " + year
	}
	return reason
}

// Latest is the latest year a person can be born in for the step a
// reason names to be theirs, zero when the reason sets no limit. Nobody
// begins an apprenticeship at 13, so an age that makes them so is wrong,
// whoever gave it: the language model put 6 of the 134 people in Tim's
// report of 9 December 2026 at 14 or younger at such a step, and one at 2
// (#232).
func Latest(born int, reason string) int {
	if FromWork(reason) {
		start := WorkStart
		if strings.HasSuffix(reason, ownYears) {
			start = OwnStart
		}
		return born + start - jobKinds["First job"].least
	}
	kind, from, to := stepOf(reason)
	if k, ok := jobKinds[kind]; ok && from > 0 {
		return from - k.least
	}
	st, ok := stageNamed(kind, from, to, born)
	switch {
	case !ok:
		return 0
	case from > 0:
		return from - st.leastFrom
	}
	return to - st.leastTo
}

// reasonStep reads the step a reason BornAbout gave names: whether it is
// a school or a degree, and its year, like "Master from 2005".
var reasonStep = regexp.MustCompile(`^(.+) (from|until) ((?:19|20)\d\d)$`)

// stepOf is the kind of step a reason names, with the year it began or
// ended, empty when it names none.
func stepOf(reason string) (kind string, from, to int) {
	m := reasonStep.FindStringSubmatch(reason)
	if m == nil {
		return "", 0, 0
	}
	year, _ := strconv.Atoi(m[3])
	if m[2] == "from" {
		return m[1], year, 0
	}
	return m[1], 0, year
}

// Shown tells whether the steps hold the step a reason BornAbout gave
// names, a job or an education of that year. An age is guessed when a
// person is found, from the jobs and the education the search answered,
// which are not kept, and read again from the profile text whenever the
// rubric changes. Where the text shows the step the age came from, the
// text decides, so a newer rubric can make a person younger too, not
// only older.
func Shown(reason string, steps []Step) bool {
	kind, from, to := stepOf(reason)
	_, education := stageNamed(kind, from, to, 0)
	_, job := jobKinds[kind]
	job = job || kind == "School"
	for _, s := range steps {
		if s.Education && !education || !s.Education && !job {
			continue
		}
		if from > 0 && s.From == from || to > 0 && s.To == to {
			return true
		}
	}
	return false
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

// ownYears ends the reason of years of jobs that begin with a business
// of their own, counted from OwnStart.
const ownYears = ", from a business of their own"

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
// out jobs before it, which the years count from WorkStart. Without
// summed only the About counts: where school, studies or training is
// shown, the years of the jobs after it say nothing more.
func WorkedSince(text string, year int, summed bool) (born int, reason string) {
	most, why, start := 0, "", WorkStart
	if m := totalExperience.FindStringSubmatch(text); m != nil && summed {
		n := 0
		fmt.Sscan(m[1], &n)
		most, why = n, fmt.Sprintf("%d years of jobs on the profile", n)
		if from, ok := ownFirst(StepsOf(text)); ok && from <= year-n+1 {
			why, start = fmt.Sprintf("%d years of jobs on the profile%s", n, ownYears), OwnStart
		}
	}
	for _, s := range sentence.Split(aboutOf(text), -1) {
		// Few sentences hold a number, and only those take the time.
		if !strings.ContainsAny(s, "0123456789") || notOwn.MatchString(s) {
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
	if OnlyYounger(reason) {
		return fmt.Sprintf("%s, so at least %d", reason, year-born)
	}
	return fmt.Sprintf("%s, so about %d", reason, year-born)
}
