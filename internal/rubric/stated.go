package rubric

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Ages and years of birth people give themselves, #232. Tim's report of
// 9 December 2026 had 8 people whose own words said how old they were
// while the app guessed something else, a pupil of 16 at 28 among them,
// because only a few wordings in the headline were read.

// headlineAge finds an age a headline gives, like "19 year old student",
// "23 Jahre alt", "Gründerin (17)" or "52 | Keramikerin". Not "20 years of
// experience", not "30-jährige Erfahrung", which is about experience,
// and not "Frauen 40+" or "(40 Mitarbeiter)", which is about others. A
// bare number counts only alone in brackets or alone before the first
// divider, where nothing but an age stands.
var headlineAge = []*regexp.Regexp{
	saidAge,
	regexp.MustCompile(`\((1[4-9]|[2-6]\d)\)`),
	regexp.MustCompile(`^\s*(1[4-9]|[2-6]\d)\s*[|•·]`),
}

// saidAge finds an age said in words, "33 Jahre alt" or "23 years old".
var saidAge = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(1[4-9]|[2-6]\d)[ -]?(?:years?[ -](?:old|young)|y/?o|jahre (?:alt|jung))(?:$|[^\pL\pN])`)

// ageWords are the words one of which every match of iAm holds.
var ageWords = []string{"jahre alt", "jahre jung", "year", "y/o"}

// StatedAge is the age a headline gives, or zero. It beats any guess from
// the years on the profile. Tim saw "19 year old student" shown as about
// 25 on 10 November 2026.
func StatedAge(headline string) int {
	for _, r := range headlineAge {
		if m := r.FindStringSubmatch(headline); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}

// iAm finds a person saying their age: themselves, up to four words and
// the age, "Ich bin Erika, 33 Jahre alt" or "Mein Name ist Max und ich
// bin 19 Jahre alt", or in English with an article, only right after "I'm"
// or a name with a comma, "I'm Erika, a 22-year-old student", never "I'm
// CEO at a 50 year old firm". The first group is what stands between,
// which others must not.
var iAm = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:ich bin|ich heiße|i am|i'm|i’m|mein name ist|my name is)((?: [\pL.'’-]+){0,4})[ ,–—-]{1,3}(?:(?:und |and )?(?:ich |i )?(?:bin |am )?)?` + anAge),
	regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:i am|i'm|i’m|my name is)(?:((?: [\pL.'’-]+){1,4}) ?[,–—-])? an? (?:[\pL-]+ )?` + anAge),
}

// anAge is an age said in words, up to the next one.
const anAge = `(1[4-9]|[2-6]\d)[ -]?(?:years?[ -](?:old|young)|y/o|jahre (?:alt|jung))(?:$|[^\pL\pN])`

// aFirms finds that an age was a firm's, by what follows it, "60-year-old
// family business". Its group is the word after, as in "22-year-old
// business owner".
var aFirms = regexp.MustCompile(`(?i)^\W*(?:[\pL-]+ )?(?:business|firm|company|brand|studio|agency|startup|unternehmen|firma|familienbetrieb|betrieb)(?: (\pL+))?`)

// ownerWords are what follows "business" where a person is meant.
var ownerWords = words(`owner|founder|designer|manager|student|graduate|woman|man|girl|boy|coach`)

// others finds words that make an age or a birth someone else's, or one
// of long ago, like "Frauen, die 50 Jahre alt sind", "mein Vater (*1950)"
// or "als ich 17 Jahre alt war".
var others = words(`die|der|das|den|für|for|who|with|mit|von|of|als|war|waren|when|was|were|since|seit|until|bis|bevor|before|turned|tochter|sohn|kind|daughter|son|child|vater|mutter|father|mother|bruder|schwester|brother|sister|opa|oma|großvater|großmutter|grandfather|grandmother|mann|frau|husband|wife|a|an|at|to|the`)

// ownAge is the age a person gives themselves in their own words on the
// profile, see iAm, or zero, the oldest when there are several. Such words
// carry no date and are often years old, so they say only that the person
// is at least that old: someone of Tim's report of 9 December 2026 said
// 26 beside a business that ended three years before.
func ownAge(text string) int {
	oldest := 0
	for _, sec := range ownSections(text) {
		for line := range strings.Lines(sec) {
			// Few lines hold these, and only those take the time.
			if low := strings.ToLower(line); !slices.ContainsFunc(ageWords, func(w string) bool { return strings.Contains(low, w) }) {
				continue
			}
			for _, r := range iAm {
				for _, at := range r.FindAllStringSubmatchIndex(line, -1) {
					between := ""
					if at[2] >= 0 {
						between = line[at[2]:at[3]]
					}
					if others.MatchString(between) || notOwn.MatchString(between) {
						continue
					}
					if m := aFirms.FindStringSubmatch(line[at[1]:]); m != nil && !ownerWords.MatchString(m[1]) {
						continue
					}
					n, _ := strconv.Atoi(line[at[4]:at[5]])
					oldest = max(oldest, n)
				}
			}
		}
	}
	return oldest
}

// ownSections are the sections of a profile text the person fills in
// themselves: not their activity, which quotes others, and not what
// others recommend them for.
func ownSections(text string) []string {
	if i := strings.Index(text, "\nActivity\n"); i >= 0 && !strings.HasPrefix(text, "# ") {
		text = text[:i]
	}
	var out []string
	for i, sec := range strings.Split(text, "\n## ") {
		if i > 0 && (strings.HasPrefix(sec, "Social") || strings.HasPrefix(sec, "Activity") || strings.HasPrefix(sec, "Recommendations")) {
			continue
		}
		out = append(out, sec)
	}
	return out
}

// bornIn finds a year of birth that is clearly a person's: a year or a day
// after a star, "(*1991)" or "(* 7. Juni 1992 in Köln)", a day, "geboren
// am 7. Juni 1992" or "born 4 March 1990", "Geboren 1991 in Köln" with
// the capital of a sentence's start, and a line of facts, "| Date of
// birth | 7 June 1992 |".
var bornIn = []*regexp.Regexp{
	regexp.MustCompile(`\(\\?\*\s?(?:\d{1,2}\. ?(?:\pL{3,9}|\d{1,2}\.) ?)?((?:19|20)\d\d)(?:$|\PN)`),
	regexp.MustCompile(`(?i)(?:^|[^\pL])(?:geboren|geb\.|born)(?: (?:am|on))? (?:\d{1,2}\.? ?(?:\pL{3,9}|\d{1,2}\.)|\pL{3,9} \d{1,2},) ?((?:19|20)\d\d)(?:$|\PN)`),
	regexp.MustCompile(`(?:^|[^\pL])Geboren (?:im Jahr )?((?:19|20)\d\d) in `),
	regexp.MustCompile(`(?i)\| *(?:date of birth|born|geburtsdatum|geboren) *\|[^|\n]*?((?:19|20)\d\d)`),
}

// iWasBorn finds the year of birth at the start of a sentence, after "ich"
// or a name, like "Ich wurde am 7. Juni 1992 in Köln geboren", "Rike
// Probe, geb. 1992" or "Jahrgang 1992", since an idea, a firm or a class
// has such years too.
var iWasBorn = regexp.MustCompile(`(?:^|\n|[.!?] )[^\pL\pN(\n]*(?:(?i:ich bin |ich wurde |ich, |i was |i am )|(?:\p{Lu}[\pL.'’-]+ ){0,3}\p{Lu}[\pL.'’-]+, )?(?i:` +
	`(?:im )?jahrgang ((?:19|20)\d\d)|` +
	`(?:am \d{1,2}\. ?(?:\pL{3,9}|\d{1,2}\.) ?|im jahr )?((?:19|20)\d\d) in \pL[\pL -]* geboren|` +
	`(?:geboren|geb\.|born) (?:im jahr |in )?((?:19|20)\d\d))(?:$|\PN)`)

// bornWord is what stands between whose birth it was and its year.
var bornWord = regexp.MustCompile(`(?i)[^\pL]*(?:geboren|geb\.|born|jahrgang)[^\n]*$`)

// aClass finds a school's "Jahrgang 2005 der Akademie".
var aClass = regexp.MustCompile(`(?i)jahrgang (?:19|20)\d\d (?:der|des|vom|von|an|am|im)(?:$|\PL)`)

// Ages a guest can have, for a year of birth to be a person's rather
// than a child's or a firm's.
const (
	leastAge = 14
	mostAge  = 99
)

// birthWords are the marks one of which every match of bornIn and iWasBorn
// holds.
var birthWords = []string{"(*", `(\*`, "geb", "born", "jahrgang", "of birth"}

// birthYear is the year of birth the headline or the About gives, or
// zero.
func birthYear(headline, text string, year int) int {
	for _, part := range []string{headline, aboutOf(text)} {
		// Few hold one of these, and only those take the time.
		if low := strings.ToLower(part); !slices.ContainsFunc(birthWords, func(w string) bool { return strings.Contains(low, w) }) {
			continue
		}
		for _, r := range append(bornIn[:len(bornIn):len(bornIn)], iWasBorn) {
			for _, at := range r.FindAllStringSubmatchIndex(part, -1) {
				// The one group that holds the year.
				from, to := 0, 0
				for i := 2; i < len(at); i += 2 {
					if at[i] >= 0 {
						from, to = at[i], at[i+1]
					}
				}
				n, _ := strconv.Atoi(part[from:to])
				if age := year - n; age < leastAge || age > mostAge || notOwn.MatchString(sentenceAt(part, from)) {
					continue
				}
				// Whose birth it was stands before it in the sentence.
				start := sentenceStart(part, at[0]+1)
				if notMe.MatchString(part[start:to]) || aFirm.MatchString(bornWord.ReplaceAllString(part[start:from], "")) || aClass.MatchString(sentenceAt(part, from)) {
					continue
				}
				return n
			}
		}
	}
	return 0
}

// notMe finds that a birth in a sentence was a relative's or an idea's,
// like "Mama von Emma (*2012)".
var notMe = words(`tochter|töchter|sohn|söhne|kind|daughter|son|child|vater|mutter|father|mother|mama|mami|papa|papi|mom|mum|dad|bruder|schwester|brother|sister|opa|oma|großvater|großmutter|grandfather|grandmother|idee|idea|abi|abitur`)

// aFirm finds a firm right before its year, "Probe GmbH (*1985)", with up
// to two words of its name between, "Studio Probe Köln (*1985)", and not
// the one a person beside it runs.
var aFirm = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:gmbh|ug|ag|e\.k\.?|\pL*studio|\pL*schule|marke|brand|projekt|project)(?: (?-i:\p{Lu})\pL*){0,2}[^\pL]*$`)

// sentenceAt is the sentence of text around the byte at i.
func sentenceAt(text string, i int) string {
	from := sentenceStart(text, i)
	if at := sentence.FindStringIndex(text[i:]); at != nil {
		return text[from : i+at[0]]
	}
	return text[from:]
}

// sentenceStart is where the sentence around the byte at i begins.
func sentenceStart(text string, i int) int {
	return strings.LastIndexAny(text[:i], ".!?\n") + 1
}

// How the reasons of an age a person states begin.
const (
	headlineSays = "Headline says "
	bornSays     = "Profile says born in "
	saysAge      = "Profile says "
)

// Stated is the year of birth a person's own words give for sure: a year
// of birth, or an age in the headline read in year. Zero when they never
// said, see Said for an age they give further down.
func Stated(headline, text string, year int) (born int, reason string) {
	if n := birthYear(headline, text, year); n > 0 {
		return n, fmt.Sprintf("%s%d", bornSays, n)
	}
	if n := StatedAge(headline); n > 0 {
		return year - n, fmt.Sprintf("%s%d in %d", headlineSays, n, year)
	}
	return 0, ""
}

// Newer is the age that counts of one the app has and one read since.
// Words that still give the same age say nothing new, so they keep the
// year they were first read in, else nobody would grow older. An age the
// headline gave stays when it no longer gives one, since people grow out
// of such a headline, not of their age.
func Newer(born int, reason string, now int, nowReason string) (int, string) {
	age, _, dated := strings.Cut(reason, " in ")
	nowAge, _, _ := strings.Cut(nowReason, " in ")
	switch {
	case now == 0,
		dated && age == nowAge && !strings.HasPrefix(reason, bornSays),
		strings.HasPrefix(reason, headlineSays) && !IsStated(nowReason):
		return born, reason
	}
	return now, nowReason
}

// IsStated tells whether a reason for an age is one the person states
// for sure, see Stated, which beats every guess and the language model.
func IsStated(reason string) bool {
	return strings.HasPrefix(reason, headlineSays) || strings.HasPrefix(reason, bornSays)
}

// Said is the year of birth the age in a person's own words points to,
// see ownAge, where it says better than born, the guess from their steps.
// The words carry no date, so the person is that old or older. But they
// were written once the profile had begun, at its first dated step,
// first, so nobody is older than that age and the years since. A guess
// between the two stays, zero, as nothing better is known.
func Said(born, first int, text string, year int) (int, string) {
	n := ownAge(text)
	if n == 0 {
		return 0, ""
	}
	latest := year - n
	if born > 0 && born <= latest && (first == 0 || first > year || born >= first-n) {
		return 0, ""
	}
	return latest, fmt.Sprintf("%s%d in %d", saysAge, n, year)
}

// Likely is the year a person was likely born in, and why, from all their
// profile says: what they state themselves, see Stated, or else the jobs
// and the education in its text, see BornAbout, the years they have
// worked, see WorkedSince, and an age in their own words, see Said. found
// are the steps a search answered beside the text, which are not kept,
// and born and reason what the app had before. year is when the text was
// read, which its "seit 20 Jahren" counts from.
//
// The step the reason names counts beside those of the text, when the
// text does not show it, see Shown, so what the search knew is not lost.
// Everything else is read again from the text, so a better rubric makes a
// person younger as well as older.
func Likely(found []Step, born int, reason, headline, text string, year int) (int, string) {
	was, wasReason := born, reason
	if n, why := Stated(headline, text, year); n > 0 {
		return Newer(born, reason, n, why)
	}
	if strings.HasPrefix(reason, headlineSays) {
		return born, reason
	}
	steps := StepsOf(text)
	for _, s := range found {
		// A step the text shows too counts once.
		if !slices.ContainsFunc(steps, func(t Step) bool {
			return t.Education == s.Education && t.From == s.From && (t.From > 0 || t.To == s.To)
		}) {
			steps = append(steps, s)
		}
	}
	if FromWork(reason) || strings.HasPrefix(reason, saysAge) || Shown(reason, steps) {
		born, reason = 0, ""
	}
	if s, ok := lost(born, reason); ok {
		steps = append(steps, s)
	}
	if b, why := BornAbout(steps); b > 0 {
		born, reason = b, why
	}
	taught := born > 0 && !OnlyYounger(reason)
	if b, why := WorkedSince(text, year, !taught); b > 0 && (born == 0 || b < born) && !strings.HasPrefix(reason, "School ") {
		born, reason = b, why
	}
	// Jobs begun after studies say nothing more, but many more years of
	// them than the steps show mean the profile leaves out what was first.
	// Not where the text does show it, a business of their own.
	if taught && !strings.HasPrefix(reason, "School ") {
		if b, why := WorkedSince(text, year, true); b > 0 && born-b >= yearsLeftOut && !strings.HasSuffix(why, ownYears) {
			born, reason = b, why
		}
	}
	first := 0
	for _, s := range steps {
		if s.From > 0 && (first == 0 || s.From < first) {
			first = s.From
		}
	}
	if b, why := Said(born, first, text, year); b > 0 {
		return Newer(was, wasReason, b, why)
	}
	return born, reason
}

// yearsLeftOut is by how many years the summed years of jobs must make
// someone older than their studies or training to count beside them.
const yearsLeftOut = 5

// lost is the step a reason names, as the kind it was read as, for when
// the text does not show it.
func lost(born int, reason string) (Step, bool) {
	kind, from, to := stepOf(reason)
	if _, ok := stageNamed(kind, from, to, born); ok {
		return Step{Education: true, From: from, To: to, kept: kind, keptBorn: born}, true
	}
	if _, ok := jobKinds[kind]; !ok {
		return Step{}, false
	}
	s := Step{From: from, kept: kind}
	if strings.HasPrefix(kind, "Own business") {
		s.Title = "Founder"
	}
	return s, true
}
