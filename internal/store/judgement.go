package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"time"

	"github.com/timmrkz/speakertrail/internal/rubric"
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
	// Because says why the judging rejected someone whose verdict is not
	// no, like "Likely 45, over 40" or "A fit of 12, under 15", see
	// RejectedBecause. Empty when the model's no rejected them.
	Because string `json:"because,omitempty"`
}

// OverAge is the age from which judging rejects a person, by the age
// the profile points to. Tim, 5 December 2026: "chances are I don't
// need to talk to anyone who's over 40. So those profiles don't have to
// be thrown away, but they can be automatically rejected."
const OverAge = 40

// FitFloor is the fit below which judging rejects a person. Tim, 5
// December 2026: "I think the drop-off is somewhere around the fit
// score of 15 based on the current algorithm, where those people can
// just be automatically rejected." Of the 45 people he connected with
// whose fit the app kept at the time, 2 stood below it.
const FitFloor = 15

// RejectedBecause says why judging rejects a person whose verdict is not
// no, once j is on them: they are likely older than OverAge, or their
// fit is below FitFloor. Empty when neither holds.
func (d *Data) RejectedBecause(p *Person, now time.Time) string {
	if b := p.LinkedIn.BornAbout; b > 0 && now.Year()-b > OverAge {
		return fmt.Sprintf("Likely %d, over %d", now.Year()-b, OverAge)
	}
	if fit, _ := d.Fit(p, now); fit < FitFloor {
		return fmt.Sprintf("A fit of %d, under %d", fit, FitFloor)
	}
	return ""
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
// December. A change to Questions, judge.Format or the verdict they make
// raises it.
const JudgeVersion = "7"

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

// JudgingRejected says whether the person is rejected because judging
// turned them down, the language model's no or RejectedBecause, and Tim
// has not taken it back. It lives on the judgement alone, never in the
// profile's review, so a build that drops judgements when it saves
// leaves them open rather than rejected by Tim.
func JudgingRejected(p *Person) bool {
	j := p.Judgement
	return !p.Connected && p.LinkedIn.Review != "rejected" && j != nil && j.Rejected && !j.TakenBack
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
	return Checks{OwnBusiness: out[0], RealThing: out[1], LivesFromIt: out[2], TellsStory: out[3], ShowsIt: out[4], Excluded: 2*excluded > len(each)}
}

// Judge keeps the language model's judgement on the person. A no
// rejects someone open at once, and so does an age over OverAge or a fit
// under FitFloor with the judgement in place, RejectedBecause, unless Tim
// took back an earlier rejection of the judging. Whom he connected with,
// rejected or snoozed meanwhile keeps that. Judged again, whom it
// rejected before is open again unless it still rejects them. It says
// whether it rejected them.
//
// Judged again on the same brief and text, the answers add to those
// before, and the verdict is what they come to together, see Together.
// Why stays the one before when only it agrees with that verdict.
func (d *Data) Judge(p *Person, j Judgement, now time.Time) bool {
	old := p.Judgement
	if old != nil && old.TakenBack {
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
	j.Rejected, j.Because = false, ""
	p.Judgement = &j
	if j.TakenBack || p.Connected || p.LinkedIn.Review == "rejected" || p.Snoozed(now) {
		return false
	}
	if j.Verdict != No {
		j.Because = d.RejectedBecause(p, now)
	}
	j.Rejected = j.Verdict == No || j.Because != ""
	if j.Rejected {
		p.UpdatedAt = now
	}
	return j.Rejected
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

// TakeBackJudged opens again everyone the language model rejected, and
// says how many. It never rejects them again.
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

// takeBack marks the model's rejection of p taken back, so they are open
// and it never rejects them again.
func takeBack(p *Person, now time.Time) {
	j := *p.Judgement
	j.TakenBack = true
	p.Judgement, p.UpdatedAt = &j, now
}

// Reviewed is Tim saying by hand whether a profile is the person's own.
// Opening one the model rejected takes that back, so it is never rejected
// again.
func (d *Data) Reviewed(p *Person, review string, now time.Time) {
	if review != "rejected" && JudgingRejected(p) {
		takeBack(p, now)
	}
	p.LinkedIn.Review, p.UpdatedAt = review, now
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
// All shows, not connected, rejected, snoozed or hidden by an exclusion,
// with a profile text, and not judged on the brief and text there are
// now. hidden is what Hidden gives.
// Whom the model rejected itself is judged again on a new brief, so a
// looser brief opens them again.
func (d *Data) Judgeable(p *Person, now time.Time, hidden map[int64]string) bool {
	return openToAll(p, now, hidden) && p.LinkedIn.Text != "" && !d.Judged(p)
}

// NotJudged says the model cannot judge the person, though they are open:
// the app has no profile text of them, so their row says Not judged
// rather than nothing. Tim, 4 December 2026: "Why is then there no label
// even though the judgment process processed this profile."
func NotJudged(p *Person, now time.Time, hidden map[int64]string) bool {
	return openToAll(p, now, hidden) && p.LinkedIn.Text == ""
}

// openToAll says whether the person is open, whom All shows: not connected,
// rejected, snoozed or hidden by an exclusion.
func openToAll(p *Person, now time.Time, hidden map[int64]string) bool {
	return !p.Connected && p.LinkedIn.Review != "rejected" && !p.Snoozed(now) && hidden[p.ID] == ""
}

// InListOrder puts the ids in the order People shows them by sort, from
// the top, the open first, then the rejected, so the model judges from
// the top down where Tim watches it. Tim, 2 December 2026: "why does it
// not take top to bottom". An id People does not list goes last.
func (d *Data) InListOrder(ids []int64, sort string, now time.Time) []int64 {
	at := map[int64]int{}
	for _, filter := range []string{"all", "rejected"} {
		list, _, err := d.ListPeople(PeopleQuery{Sort: sort, Filter: filter, Now: now})
		if err != nil {
			list, _, _ = d.ListPeople(PeopleQuery{Filter: filter, Now: now})
		}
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

// ToJudgeAgain is every open person with a profile text judged on the
// brief and text there are now, by id, whom Judge on People judges once
// more after ToJudge, so their answers add up, see Together. Whom
// judging rejected is among them, unless Tim took it back, so one stray
// no of the model's is outvoted, and an age or a fit that changed since
// is read again.
func (d *Data) ToJudgeAgain(now time.Time) []int64 {
	hidden := d.Hidden()
	var out []int64
	for _, p := range d.People {
		if openToAll(p, now, hidden) && p.LinkedIn.Text != "" && d.Judged(p) {
			out = append(out, p.ID)
		}
	}
	return out
}

// ToJudge is every person Judgeable now, by id, the people Judge on
// People judges first.
func (d *Data) ToJudge(now time.Time) []int64 {
	hidden := d.Hidden()
	var out []int64
	for _, p := range d.People {
		if d.Judgeable(p, now, hidden) {
			out = append(out, p.ID)
		}
	}
	return out
}
