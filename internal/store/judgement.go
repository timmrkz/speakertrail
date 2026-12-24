package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/rubric"
	"github.com/timmrkz/speakertrail/internal/unknown"
)

// The language model judges a person: whether Tim should ask them onto
// the podcast, from the brief in Settings, his own decisions so far and
// their profile text. Tim, 2 December 2026: "There needs to be an
// element of intelligence, and this is exactly why we have the local
// language model for". The fit then reads the verdict rather than the
// words of the rubric, see rubric.FitPerson. See internal/judge.

// Verdicts a judgement can have: Tim should ask them, the profile shows
// too little to tell, or they are not for the podcast.
const (
	Ask   = "ask"
	Maybe = "maybe"
	No    = "no"
)

// Judgement is what the language model made of a person.
type Judgement struct {
	// Verdict is Ask, Maybe or No, and Why one line on what in the
	// profile decides it. Why is the model's, untrusted, and shown as
	// text.
	Verdict string `json:"verdict"`
	Why     string `json:"why"`
	// Model is the file of the model that judged, At when.
	Model string    `json:"model"`
	At    time.Time `json:"at"`
	// Of is a short hash of the brief and the profile text it read, so a
	// person whose brief or text changed since is judged again, see
	// JudgedOf. Tim's decisions since do not count: each one would ask
	// for everyone again.
	Of string `json:"of"`
	// Checks are the answers the verdict comes from, nil on a judgement
	// from before 3 December 2026, which gave the verdict alone. Judged
	// more than once on the same brief and text, they are what the
	// answers of each come to together, see Together.
	Checks *Checks `json:"checks,omitempty"`
	// Each holds the answers of every judgement on the same brief and
	// text, oldest first, the last KeptJudgements, once there are two or
	// more. Tim, 5 December 2026, on judging again: "it just judges from
	// different angles, and my hope would be that it just improves the
	// results."
	Each []Checks `json:"each,omitempty"`
	// Rejected says the judging rejected their profile, as Tim chose on
	// 2 December 2026: whom it turns down goes to Rejected at once,
	// undone with a click. TakenBack says Tim took that back, so judging
	// never rejects them again, also on a new brief.
	Rejected  bool `json:"rejected,omitempty"`
	TakenBack bool `json:"taken_back,omitempty"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// AutoRejection is the app rejecting a person for their age or their
// fit, the long tail Tim no longer wants to sort by hand, see
// Data.CutLongTail. Because says why, like "Likely 45, over 40" or "A
// fit of 12, 15 or less", empty while nothing rejects them. TakenBack
// says Tim opened them again, so the app never rejects them again.
type AutoRejection struct {
	Because   string    `json:"because,omitempty"`
	At        time.Time `json:"at,omitzero"`
	TakenBack bool      `json:"taken_back,omitempty"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// OverAge is the age from which the app rejects a person, by the age
// the profile points to. Tim, 5 December 2026: "chances are I don't
// need to talk to anyone who's over 40. So those profiles don't have to
// be thrown away, but they can be automatically rejected."
const OverAge = 40

// FitCut is the fit at or below which the app rejects a person. Tim, 5
// December 2026: "I think the drop-off is somewhere around the fit
// score of 15 based on the current algorithm, where those people can
// just be automatically rejected", and that evening: "if all of this is
// considered in the algorithm, and the number checks out to be a fit
// score 15 or below, then it's automatically rejected." Of the 53
// people he connected with whose fit the app kept at the time, 2 stood
// at 15 or less.
const FitCut = 15

// RejectedBecause says why the app rejects a person: they are likely
// older than OverAge, or their fit is FitCut or less. Empty when neither
// holds.
func (d *Data) RejectedBecause(p *Person, now time.Time) string {
	if age := overAge(p, now); age > 0 {
		return fmt.Sprintf("Likely %d, over %d", age, OverAge)
	}
	if fit, _ := d.Fit(p, now); fit <= FitCut {
		return fmt.Sprintf("A fit of %d, %d or less", fit, FitCut)
	}
	return ""
}

// overAge is the age the person likely has when it is over OverAge, and
// 0 when it is not or nobody knows.
func overAge(p *Person, now time.Time) int {
	if age := p.Age(now); age > OverAge {
		return age
	}
	return 0
}

// cutForAge says whether the app rejects the person for their age and
// Tim did not take that back. No verdict opens them again, only the age
// the language model reads, see judgeable.
func cutForAge(p *Person, now time.Time) bool {
	tookBack := p.AutoRejected != nil && p.AutoRejected.TakenBack || p.Judgement != nil && p.Judgement.TakenBack
	return overAge(p, now) > 0 && !tookBack
}

// CutLongTail rejects every open person RejectedBecause holds for, and
// opens again whom it rejected once it no longer holds, unless Tim took
// it back. Tim, 5 December 2026: "Let's be strict about the age, and
// then the points in general, and the empty profile piece, and no link".
// The empty profile and the missing link reach the fit through the
// model's answers, see rubric.Verdict. Whom the model cannot judge, with
// no profile text, is cut by the fit the rubric gives them: Tim, 5
// December 2026, of three such people at 13, 5 and 2 still open: "I'm
// not sure if the judgment didn't happen or whether the rejection didn't
// happen because I thought that's the requirement now." Whom the model
// is still to judge, with a text and no judgement yet, waits for it, so
// they do not leave and come back. It runs when the app opens, after a
// run and after each judgement, and says how many it rejected.
func (d *Data) CutLongTail(now time.Time) int {
	hidden := d.Hidden()
	n := 0
	for _, p := range d.People {
		if !isOpen(p, now, hidden) {
			continue
		}
		if p.LinkedIn.Text != "" && p.Judgement == nil && !cutForAge(p, now) {
			// Whom an age rejected that no longer holds, since a newer
			// rubric reads it younger, is open again, for the language
			// model to judge like anyone new.
			if a := p.AutoRejected; a != nil && !a.TakenBack && strings.HasPrefix(a.Because, "Likely ") {
				p.AutoRejected, p.UpdatedAt = nil, now
				p.BackAt = now
			}
			continue
		}
		was := JudgingRejected(p)
		if d.cut(p, now) {
			n++
		}
		if was && !JudgingRejected(p) {
			p.BackAt = now
		}
	}
	return n
}

// cut rejects p when RejectedBecause holds, or opens them again when it
// no longer does, and says whether it rejected them now.
func (d *Data) cut(p *Person, now time.Time) bool {
	a := p.AutoRejected
	if a != nil && a.TakenBack || p.Judgement != nil && p.Judgement.TakenBack {
		return false
	}
	why := d.RejectedBecause(p, now)
	switch {
	case why != "" && (a == nil || a.Because != why):
		was := a != nil && a.Because != ""
		p.AutoRejected, p.UpdatedAt = &AutoRejection{Because: why, At: now}, now
		return !was
	case why == "" && a != nil:
		p.AutoRejected, p.UpdatedAt = nil, now
	}
	return false
}

// JudgeBrief is the setting that holds the brief: whom Tim looks for,
// as the language model is told it when it judges a person.
const JudgeBrief = "judge_brief"

// DefaultJudgeBrief is the brief until Tim writes his own, in his words
// of 1 to 4 December 2026 and his notes on the people he rejected: whom
// he looks for and who is never for the podcast. A real service counts
// as something real: "If there is a real business doing a real service,
// then that's fine" (Tim, 4 December 2026, of a guest who clears out
// homes). In combat sports only the four he named count, and boxing:
// a martial arts school that names none of them "should have been
// ranked lower or maybe even rejected automatically" (Tim, 4 December
// 2026, evening). Talkers and prizes are out: a moderator with an award
// "for doing like video days moderation" was "complete bullshit", and
// "Awards don't matter. Unless it's something that's provably
// competitive, like a World Cup in some sport" (Tim, 5 December 2026).
// So are people open to work, on a career break or abroad, and profiles
// of a studio rather than a person, from his notes on whom he rejected
// that week. The questions the
// model answers about a person are Questions, and how it answers is
// judge.Format, both in the code, so a brief Tim writes cannot break them.
const DefaultJudgeBrief = `You help Tim find guests for his podcast "My First Memory". Each episode tells the story of one person in North Rhine-Westphalia who built something of their own.

Tim looks for:
- People who build real products you can touch, wear, experience or enjoy, like a fashion label, a café, a brewery, ceramics, jewellery, a sports product, food, or hardware like lamps or a light switch thought anew. A real service, like clearing out homes, counts too. Software and apps for other businesses are not what he means.
- People who bring people together, like a dance school, a sports club, a school for BJJ, wrestling, judo, Muay Thai or boxing, a festival, a community or events.
- People at the very top of their sport, at the Olympic Games, world championships or the best in Germany, won in real competition against others.
- A business of their own that carries them, so they need no job elsewhere. It does not have to sell for millions. It has to work.
- People who talk about what they built, how they started, what they make or what drives them.

Not for the podcast, whatever else is true:
- Personal trainers, coaches, consultants, therapists and treatments of every kind.
- Martial arts and combat sports schools that do not name BJJ, wrestling, judo, Muay Thai or boxing as what they teach, like a school for karate, taekwondo, kung fu or Krav Maga, or a Kampfkunstschule that does not say what it teaches, unless they themselves compete at the very top.
- Marketing, social media, influencers and agencies.
- Politics and activism, like gender equality or queer topics, when their work or their posts are about it.
- Big claims and sensations without a business that works.
- People whose work is talking rather than building, like moderators, presenters, hosts and speakers.
- Awards, prizes, rankings and titles that organisations hand out count for nothing, and neither does someone known mostly for them. Only a win in real competition counts, like a world championship in a sport.
- People who are open to work, look for a job, take a career break or no longer live in Germany.
- A profile of a company, a studio or a brand rather than of one person.`

// oldBriefAnswer is how the brief of 2 December 2026 asked for the
// answer, a verdict, which judge.Format asks for now. A brief Tim saved
// then still ends with it, see fill.
const oldBriefAnswer = "\n\nAnswer with JSON:\n- verdict:"

// Question is one of the questions the model answers about a person:
// Key in its answer, judge.Schema, Ask as the model is asked it, and
// Label as the person's page lists the answer.
type Question struct{ Key, Ask, Label string }

// Questions are the five questions, in the order of Checks.Answers. Tim
// agreed to the first four on 3 December 2026, the fourth as "are they
// talking about their story". The fifth is from his report of 4
// December, on profiles that were "generally empty": "the way the
// website or the company or the startup et cetera are actually linked
// and displayed. Often I have an empty profile where it's just not
// possible to find anything further".
var Questions = [5]Question{
	{"own_business", "Do they run a business of their own? An employee whose own business comes second, a student with an idea but no business yet, or someone open to work or looking for a job does not.", "Runs a business of their own"},
	{"real_thing", "Does their business make something real that people can touch, wear, experience or enjoy, do a real service, or bring people together, as the brief describes whom Tim looks for? Software and apps for other businesses are not.", "Makes something real or brings people together"},
	{"lives_from_it", "Does the business carry them, so they need no job elsewhere?", "Lives from it"},
	{"tells_story", "Do they talk about what they built, how they started, what they make or what drives them, in posts of their own from the last months? Their About alone is not enough. Comments, likes and reposts are not posts of their own.", "Talks about what they built"},
	{"shows_it", "Does their profile show what they built? Yes needs both: an About in their own words or the business described under Experience, and a link to the business, to its website or to its company page on LinkedIn, which Experience shows as [Name](https://www.linkedin.com/company/...). A headline repeated as the About, a business named with nothing about it, or a business with no link, is a no.", "Their profile shows what they built"},
}

// Answers a question can have, besides No.
const (
	Yes     = "yes"
	Unclear = "unclear"
)

// Checks are the model's answers to the five Questions,
// each Yes, No or Unclear, and whether the person is one of those not
// for the podcast whatever else is true. The verdict and the points come
// from them, so Tim sees what decided it.
type Checks struct {
	OwnBusiness string `json:"own_business"`
	RealThing   string `json:"real_thing"`
	LivesFromIt string `json:"lives_from_it"`
	TellsStory  string `json:"tells_story"`
	ShowsIt     string `json:"shows_it,omitempty"`
	Excluded    bool   `json:"excluded"`
	// Age is how old the model takes the person to be on the day it
	// judged, zero when the profile hints at no age, and AgeWhy what in
	// the profile shows it, untrusted and shown as text. Tim, 9 December
	// 2026: "The estimation just has to be as good as possible in an
	// automated fashion." See Person.Born. Always written, so nil says a
	// build without it saved the judgement and lost the age, and the
	// person is judged again, see judgedOn.
	Age    *int   `json:"age"`
	AgeWhy string `json:"age_why,omitempty"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// Verdict is what the answers come to, see rubric.Verdict: no for
// someone excluded or without a business of their own, ask for a yes to
// all five questions, maybe for the rest.
func (c Checks) Verdict() string { return rubric.Verdict(c.Answers(), c.Excluded) }

// Answers are the answers to Questions, in their order. Checks from
// before the fifth question have it empty.
func (c Checks) Answers() [5]string {
	return [5]string{c.OwnBusiness, c.RealThing, c.LivesFromIt, c.TellsStory, c.ShowsIt}
}

// Share is how much of Who they are the answers give, see rubric.Share.
func (c Checks) Share() float64 { return rubric.Share(c.Answers()) }

// JudgeVersion is how the model is asked, part of every Judgement.Of, so
// a change to it judges everyone again. 2 is the four questions of 3
// December 2026, 3 their sharper wording of 4 December, 4 the fifth
// question and the brief of that afternoon, 5 the link it asks for
// again and the martial arts schools Tim rules out that evening, 6
// excluded only for whom the brief lists as not for the podcast, after
// the model rejected software and people without posts that way, 7 the
// talkers, prizes, career breaks and company profiles Tim ruled out on 5
// December, 8 the age it estimates since 9 December. A change to
// Questions, judge.Format or the verdict they make raises it.
const JudgeVersion = "8"

// JudgedOf is the hash a judgement keeps of the brief and the profile
// text it read, see Judgement.Of.
func JudgedOf(brief, text string) string {
	sum := sha256.Sum256([]byte(JudgeVersion + "\x00" + brief + "\x00" + text))
	return hex.EncodeToString(sum[:6])
}

// Brief is the brief as Settings holds it now.
func (d *Data) Brief() string { return d.Text(JudgeBrief) }

// Judged says whether the person has a judgement of the brief and the
// profile text there are now.
func (d *Data) Judged(p *Person) bool {
	return p.Judgement != nil && p.Judgement.Of == JudgedOf(d.Brief(), p.LinkedIn.Text)
}

// Decided says whether Tim decided on the person himself: he connected
// with them, or rejected their profile by his own hand. A round's
// rejections were Claude's guesses, see RoundRejected, and the language
// model's never touch the profile, see JudgingRejected.
func (d *Data) Decided(p *Person) bool {
	return p.Connected || p.LinkedIn.Review == "rejected" && !d.RoundRejected(p.ID)
}

// JudgingRejected says whether the person is rejected because the
// language model turned them down or the app cut them, see CutLongTail,
// and Tim has not taken it back. It lives on the judgement and on
// AutoRejected, never in the profile's review, so a build that drops
// them when it saves leaves them open rather than rejected by Tim.
func JudgingRejected(p *Person) bool {
	if p.Connected || p.LinkedIn.Review == "rejected" {
		return false
	}
	j, a := p.Judgement, p.AutoRejected
	return j != nil && j.Rejected && !j.TakenBack || a != nil && a.Because != "" && !a.TakenBack
}

// AutoRejectedBecause is why the app rejected the person, empty unless it
// holds now, see CutLongTail.
// The language model's no goes first: it says its own why.
func AutoRejectedBecause(p *Person) string {
	if j := p.Judgement; j != nil && j.Rejected && !j.TakenBack {
		return ""
	}
	if a := p.AutoRejected; a != nil && !a.TakenBack && JudgingRejected(p) {
		return a.Because
	}
	return ""
}

// KeptJudgements is how many judgements on the same brief and text
// count together, see Judgement.Each.
const KeptJudgements = 5

// Together is what the answers of several judgements come to: for each
// question the answer most of them gave, and where two answers are given
// as often, yes for a mean of three quarters or more, counting yes as 1,
// unclear as a half and no as 0, no for a quarter or less, and unclear
// between. Excluded when more than half of them say so. So a single
// stray answer of the model no longer decides a verdict, once a person
// is judged a few times.
func Together(each []Checks) Checks {
	if len(each) == 0 {
		return Checks{}
	}
	var out [5]string
	for q := range out {
		count := map[string]int{}
		sum, n := 0.0, 0
		for _, c := range each {
			a := c.Answers()[q]
			if a == "" {
				continue
			}
			count[a]++
			n++
			switch a {
			case Yes:
				sum++
			case Unclear:
				sum += 0.5
			}
		}
		if n == 0 {
			continue
		}
		best, tie := "", false
		for _, a := range []string{Yes, Unclear, No} {
			switch {
			case best == "" || count[a] > count[best]:
				best, tie = a, false
			case count[a] == count[best]:
				tie = true
			}
		}
		if tie {
			switch mean := sum / float64(n); {
			case mean >= 0.75:
				best = Yes
			case mean <= 0.25:
				best = No
			default:
				best = Unclear
			}
		}
		out[q] = best
	}
	excluded := 0
	for _, c := range each {
		if c.Excluded {
			excluded++
		}
	}
	c := Checks{OwnBusiness: out[0], RealThing: out[1], LivesFromIt: out[2], TellsStory: out[3], ShowsIt: out[4], Excluded: 2*excluded > len(each)}
	if age, why, asked := middleAge(each); asked {
		c.Age, c.AgeWhy = &age, why
	}
	return c
}

// AgeOf is the age the model gave, zero when it gave none.
func (c Checks) AgeOf() int {
	if c.Age == nil {
		return 0
	}
	return *c.Age
}

// middleAge is the age the judgements give together: the middle one of
// those that give one, the younger of the two in the middle when they
// are even, with the why of the newest judgement that gave it. So one
// stray age does not decide, as one stray answer does not. asked says
// any of them was asked the age, so an age of 0 is the model's.
func middleAge(each []Checks) (age int, why string, asked bool) {
	var ages []int
	for _, c := range each {
		asked = asked || c.Age != nil
		if c.AgeOf() > 0 {
			ages = append(ages, c.AgeOf())
		}
	}
	if len(ages) == 0 {
		return 0, "", asked
	}
	slices.Sort(ages)
	age = ages[(len(ages)-1)/2]
	for i := len(each) - 1; i >= 0; i-- {
		if each[i].AgeOf() == age {
			return age, each[i].AgeWhy, true
		}
	}
	return age, "", true
}

// ModelSays is how a reason of an age the language model gave begins, see
// Person.Born.
const ModelSays = "The language model: "

// AgeFromModel says the age that counts, see Born, is the language
// model's, so People can say so.
func (p *Person) AgeFromModel() bool {
	_, why := p.Born()
	return strings.HasPrefix(why, ModelSays)
}

// Born is the year the person was likely born, zero when nobody knows,
// and why. The language model's age wins once it judged them, since it
// reads the whole profile, the About, the posts and what the years leave
// out, where the rules read only the dated steps, see rubric.BornAbout.
// An age they state themselves beats both, see rubric.IsStated, and an
// age of the model's that a dated step rules out does not count, see
// rubric.Latest: it once made someone 2 when their training began
// (#232). Tim, 9 December 2026: "We just need to get better at getting
// the age right."
func (p *Person) Born() (int, string) {
	l := p.LinkedIn
	if rubric.IsStated(l.AgeReason) {
		return l.BornAbout, l.AgeReason
	}
	if j := p.Judgement; j != nil && j.Checks != nil && j.Checks.AgeOf() > 0 {
		born, latest := j.At.Year()-j.Checks.AgeOf(), rubric.Latest(l.BornAbout, l.AgeReason)
		if latest == 0 || born <= latest {
			return born, ModelSays + j.Checks.AgeWhy
		}
	}
	return l.BornAbout, l.AgeReason
}

// Age is about how old the person is now, zero when nobody knows, which
// the fit counts, the age cut goes by and People shows. The language
// model says how old they are on the day it judges, so a year counts once
// it has passed since then. Any other age is a year of birth alone, see
// rubric.Age.
func (p *Person) Age(now time.Time) int {
	born, why := p.Born()
	if !p.AgeFromModel() {
		return rubric.Age(born, why, now)
	}
	at := p.Judgement.At
	years := now.Year() - at.Year()
	if at.AddDate(years, 0, 0).After(now) {
		years--
	}
	return p.Judgement.Checks.AgeOf() + max(years, 0)
}

// Judge keeps the language model's judgement on the person. A no
// rejects someone open at once, unless Tim took back an earlier
// rejection of the judging, and so does an age over OverAge or a fit of
// FitCut or less with the judgement in place, see cut. Whom he connected
// with, rejected or snoozed meanwhile keeps that. Judged again, whom it
// rejected before is open again unless it still rejects them. It says
// whether it rejected them.
//
// Judged again on the same brief and text, the answers add to those
// before, and the verdict is what they come to together, see Together.
// Why stays the one before when only it agrees with that verdict.
func (d *Data) Judge(p *Person, j Judgement, now time.Time) bool {
	old, was := p.Judgement, JudgingRejected(p)
	defer func() {
		if was && !JudgingRejected(p) && !p.Connected && p.LinkedIn.Review != "rejected" && !p.Snoozed(now) {
			p.BackAt = now
		}
	}()
	if old != nil && old.TakenBack || p.AutoRejected != nil && p.AutoRejected.TakenBack {
		j.TakenBack = true
	}
	if j.Checks != nil {
		own := j.Checks.Verdict()
		each := []Checks{*j.Checks}
		if old != nil && old.Of == j.Of && old.Checks != nil {
			before := old.Each
			if len(before) == 0 {
				before = []Checks{*old.Checks}
			}
			each = append(slices.Clone(before), each...)
		}
		if len(each) > KeptJudgements {
			each = each[len(each)-KeptJudgements:]
		}
		c := Together(each)
		j.Checks, j.Verdict, j.Each = &c, c.Verdict(), nil
		if len(each) > 1 {
			j.Each = each
		}
		if own != j.Verdict && old != nil && old.Of == j.Of && old.Verdict == j.Verdict {
			j.Why = old.Why
		}
	}
	j.Rejected = false
	p.Judgement = &j
	if j.TakenBack || p.Connected || p.LinkedIn.Review == "rejected" || p.Snoozed(now) {
		return false
	}
	j.Rejected = j.Verdict == No
	if j.Rejected {
		p.UpdatedAt = now
	}
	d.cut(p, now)
	return JudgingRejected(p)
}

// JudgingRejectedPeople is everyone judging rejected, which Tim
// has not taken back, as Undo names them.
func (d *Data) JudgingRejectedPeople() []Thing {
	var out []Thing
	for _, p := range d.People {
		if JudgingRejected(p) {
			out = append(out, PersonThing(p.ID))
		}
	}
	return out
}

// TakeBackJudged opens again everyone the language model or the app
// rejected, and says how many. Neither rejects them again.
func (d *Data) TakeBackJudged(now time.Time) int {
	n := 0
	for _, p := range d.People {
		if JudgingRejected(p) {
			takeBack(p, now)
			n++
		}
	}
	return n
}

// takeBack marks the rejection of p by the model and by the app taken
// back, so they are open and neither rejects them again.
func takeBack(p *Person, now time.Time) {
	if p.Judgement != nil {
		j := *p.Judgement
		j.TakenBack = true
		p.Judgement = &j
	}
	a := AutoRejection{}
	if p.AutoRejected != nil {
		a = *p.AutoRejected
	}
	a.TakenBack = true
	p.AutoRejected, p.UpdatedAt = &a, now
}

// Reviewed is Tim saying by hand whether a profile is the person's own.
// Opening one the model rejected takes that back, so it is never rejected
// again.
func (d *Data) Reviewed(p *Person, review string, now time.Time) {
	if review != "rejected" && JudgingRejected(p) {
		takeBack(p, now)
	}
	p.LinkedIn.Review, p.UpdatedAt = review, now
	keepOwnRejection(p)
}

// keepOwnRejection takes the model's no off whom Tim rejected himself,
// so his is the one that counts, wherever a person is written or read:
// Reviewed, Person.join, fill and readJudgements. Left on, the model's
// no would stand once he takes his own back, and until 8 December 2026
// opening the file read the two together as the model's and opened him.
// Tim, 8 December 2026: "the people that I rejected don't have to be
// suggested again because I made the decision."
func keepOwnRejection(p *Person) {
	if j := p.Judgement; j != nil && j.Rejected && p.LinkedIn.Review == "rejected" {
		c := *j
		c.Rejected = false
		p.Judgement = &c
	}
}

// KeptJudgeTimes is how many of the last judgements are kept to tell the
// time left by.
const KeptJudgeTimes = 20

// JudgedIn keeps how long a judgement took, so the next says how long is
// left.
func (d *Data) JudgedIn(ms int64) {
	d.JudgeTimes = append(d.JudgeTimes, ms)
	if n := len(d.JudgeTimes); n > KeptJudgeTimes {
		d.JudgeTimes = slices.Clone(d.JudgeTimes[n-KeptJudgeTimes:])
	}
}

// RoundRejected says whether a round rejected the person, one that holds,
// rather than Tim by his own hand. A round's rejections were Claude's
// guesses, so they are no decision of his to learn from.
func (d *Data) RoundRejected(id int64) bool {
	for _, r := range d.Rounds {
		if r.TakenBack.IsZero() && slices.Contains(r.Rejected, id) {
			return true
		}
	}
	return false
}

// Judgeable says whether the language model should judge p now: someone
// open, not connected, rejected, snoozed or hidden by an exclusion,
// with a profile text, and not judged on the brief and text there are
// now. hidden is what Hidden gives.
// Whom the model rejected itself is judged again on a new brief, so a
// looser brief opens them again. Whom the app rejects for their age is
// judged too, once on the brief and text, so the age the model reads can
// open them again. Not again with each Judge: Tim, 9 December 2026, when
// a Judge under Rejected asked 240 people once more: "why is it starting
// at the top? Like we've been here already."
func (d *Data) Judgeable(p *Person, now time.Time, hidden map[int64]string) bool {
	return judgeable(p, now, hidden, d.Brief())
}

// judgeable is Judgeable with the brief read once for many people, since
// reading it walks every setting.
func judgeable(p *Person, now time.Time, hidden map[int64]string, brief string) bool {
	return isOpen(p, now, hidden) && p.LinkedIn.Text != "" && !judgedOn(p, brief)
}

// judgedOn says whether the person is judged on the brief and their
// text as they are now, see Judged. Not when a build without the age
// saved the judgement and lost it, see Checks.Age.
func judgedOn(p *Person, brief string) bool {
	j := p.Judgement
	return j != nil && j.Of == JudgedOf(brief, p.LinkedIn.Text) && (j.Checks == nil || j.Checks.Age != nil)
}

// judgeAgain says whether Judge on People judges the person once more,
// see ToJudgeAgain.
func judgeAgain(p *Person, now time.Time, hidden map[int64]string, brief string) bool {
	return isOpen(p, now, hidden) && !JudgingRejected(p) && p.LinkedIn.Text != "" && judgedOn(p, brief)
}

// NotJudged says the model cannot judge the person, though they are open:
// the app has no profile text of them, so their row says Not judged
// rather than nothing. Tim, 4 December 2026: "Why is then there no label
// even though the judgment process processed this profile."
func NotJudged(p *Person, now time.Time, hidden map[int64]string) bool {
	return isOpen(p, now, hidden) && p.LinkedIn.Text == ""
}

// isOpen says whether the person is open, someone New can show: not
// connected, rejected by Tim, snoozed or hidden by an exclusion.
func isOpen(p *Person, now time.Time, hidden map[int64]string) bool {
	return !p.Connected && p.LinkedIn.Review != "rejected" && !p.Snoozed(now) && hidden[p.ID] == ""
}

// InListOrder puts the ids in the order People shows them, from the top,
// New first, then Rejected, so the model judges from the top down where
// Tim watches it. Tim, 2 December 2026: "why does it not take top to
// bottom". An id People does not list goes last.
func (d *Data) InListOrder(ids []int64, now time.Time) []int64 {
	at := map[int64]int{}
	for _, filter := range []Filter{FilterNew, FilterRejected} {
		list, _, _ := d.ListPeople(PeopleQuery{Filter: filter, Now: now})
		for _, p := range list {
			if _, ok := at[p.ID]; !ok {
				at[p.ID] = len(at)
			}
		}
	}
	out := slices.Clone(ids)
	slices.SortStableFunc(out, func(a, b int64) int {
		x, okx := at[a]
		y, oky := at[b]
		switch {
		case okx && oky:
			return x - y
		case okx:
			return -1
		case oky:
			return 1
		}
		return 0
	})
	return out
}

// ToJudgeAgain is everyone open with a profile text judged on the
// brief and text there are now, by id, whom Judge on People judges once
// more, so their answers add up, see Together.
func (d *Data) ToJudgeAgain(now time.Time) []int64 {
	hidden, brief := d.Hidden(), d.Brief()
	var out []int64
	for _, p := range d.People {
		if judgeAgain(p, now, hidden, brief) {
			out = append(out, p.ID)
		}
	}
	return out
}

// ToJudge is every person Judgeable now, by id, whom Judge on People
// judges for the first time on this brief and text.
func (d *Data) ToJudge(now time.Time) []int64 {
	hidden, brief := d.Hidden(), d.Brief()
	var out []int64
	for _, p := range d.People {
		if judgeable(p, now, hidden, brief) {
			out = append(out, p.ID)
		}
	}
	return out
}

// JudgeOnPeople is whom Judge on People judges under New, in one pass
// down New as People shows it: everyone there with a profile text,
// judged already or not, each once, see ToJudge and ToJudgeAgain. Tim, 5
// December 2026, of a Judge that went through whom it had not judged and
// then started at the top again: "I would really prefer if that would be
// deterministic in a way, so that there's just one list and it goes
// through it and then it's done", and that evening he chose "Only the
// list I'm on". Whom the model or the app rejected is judged again only
// from Rejected, see JudgeUnderRejected. Tim, 8 December 2026, of a Judge
// on New that counted 191 with 92 under New, since it went on to Rejected
// after them: "So where does the one hundred ninety one come from?"
func (d *Data) JudgeOnPeople(now time.Time) []int64 {
	want := map[int64]bool{}
	for _, id := range append(d.ToJudge(now), d.ToJudgeAgain(now)...) {
		want[id] = true
	}
	return d.judgeDown("new", now, func(p *Person) bool { return want[p.ID] })
}

// JudgeUnderRejected is whom Judge on People judges under Rejected, down
// the list as People shows it: whom the model or the app rejected and the
// model has not judged on the brief and text there are now, so a looser
// brief opens whom it no longer turns down, and whom the age cut, for
// the age it reads, see judgeable. Whom Tim rejected himself it never
// judges.
func (d *Data) JudgeUnderRejected(now time.Time) []int64 {
	hidden, brief := d.Hidden(), d.Brief()
	return d.judgeDown("rejected", now, func(p *Person) bool {
		return JudgingRejected(p) && judgeable(p, now, hidden, brief)
	})
}

// judgeDown is the ids of whom the list of filter shows and judge holds
// for, from the top.
func (d *Data) judgeDown(filter Filter, now time.Time, judge func(p *Person) bool) []int64 {
	var out []int64
	list, _, _ := d.ListPeople(PeopleQuery{Filter: filter, Now: now})
	for _, p := range list {
		if judge(p) {
			out = append(out, p.ID)
		}
	}
	return out
}

// JudgeListOf is the list Judge on People goes down when People shows
// filter: Rejected under Rejected, New under any other. Tim chose "The
// list I'm on" on 8 December 2026, and under Connected and Snoozed it
// goes down New, as it did since 6 December 2026.
func JudgeListOf(filter Filter) Filter {
	if filter == FilterRejected {
		return FilterRejected
	}
	return FilterNew
}

// JudgeList is whom Judge on People judges when People shows filter, see
// JudgeListOf, JudgeOnPeople and JudgeUnderRejected.
func (d *Data) JudgeList(filter Filter, now time.Time) []int64 {
	if JudgeListOf(filter) == FilterRejected {
		return d.JudgeUnderRejected(now)
	}
	return d.JudgeOnPeople(now)
}

// JudgeCount is how many people JudgeList gives, and how many of them
// for the first time on this brief and text, without sorting, since
// People asks for it with every read.
func (d *Data) JudgeCount(filter Filter, now time.Time) (total, first int) {
	fresh, again, rejected := d.JudgeCounts(now)
	if JudgeListOf(filter) == FilterRejected {
		return rejected, rejected
	}
	return fresh + again, fresh
}

// JudgeCounts is how many people Judge on People judges, as
// JudgeOnPeople and JudgeUnderRejected do, in one pass without sorting,
// since People asks for it with every read: under New for the first time
// on this brief and text and once more, and under Rejected.
func (d *Data) JudgeCounts(now time.Time) (first, again, rejected int) {
	hidden, brief := d.Hidden(), d.Brief()
	for _, p := range d.People {
		if hidden[p.ID] != "" {
			continue
		}
		switch {
		case judgeAgain(p, now, hidden, brief):
			again++
		case !judgeable(p, now, hidden, brief):
		case JudgingRejected(p):
			rejected++
		default:
			first++
		}
	}
	return first, again, rejected
}
