package store

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"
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
	// from before 3 December 2026, which gave the verdict alone.
	Checks *Checks `json:"checks,omitempty"`
	// Rejected says the model rejected their profile with this verdict,
	// as Tim chose on 2 December 2026: whom it turns down goes to
	// Rejected at once, undone with a click. TakenBack says Tim took that
	// back, so the model never rejects them again, also on a new brief.
	Rejected  bool `json:"rejected,omitempty"`
	TakenBack bool `json:"taken_back,omitempty"`
}

// JudgeBrief is the setting that holds the brief: whom Tim looks for,
// as the language model is told it when it judges a person.
const JudgeBrief = "judge_brief"

// DefaultJudgeBrief is the brief until Tim writes his own, in his words
// of 1, 2 and 3 December 2026 and his notes on the people he rejected.
// The model answers its four questions, see Checks. How it answers, the
// JSON and the German why, is judge.Format, so a brief Tim writes cannot
// break it. Tim, 3 December 2026: with three verdicts alone "the top
// twenty, thirty people here just have plus forty".
const DefaultJudgeBrief = `You help Tim find guests for his podcast "My First Memory". Each episode tells the story of one person in North Rhine-Westphalia who built something of their own. You read one LinkedIn profile and answer four questions about the person.

1. Own business: do they run a business of their own? An employee whose own business comes second, a student with an idea but no business yet, or someone open to work or looking for a job does not.
2. Something real: does the business make something real you can touch, wear, experience or enjoy, like a fashion label, a café, a brewery, ceramics, jewellery, a sports product, hardware or food, or bring people together, like a dance school, a sports club, a martial arts school, a festival, a community or events? Software, apps and services for other businesses are not.
3. Lives from it: does the business carry them, so they need no job elsewhere? It does not have to sell for millions. It has to work.
4. Talks about it: do they talk about what they built, how they started, what they make or what drives them, in posts of their own or in their About? Comments, likes and reposts are not posts of their own.

Not for the podcast, whatever else is true: personal trainers, coaches, consultants, therapists and treatments of every kind, marketing, social media, influencers and agencies, and big claims and sensations without a business that works.`

// Answers a question of the brief can have, besides No.
const (
	Yes     = "yes"
	Unclear = "unclear"
)

// Checks are the model's answers to the four questions of the brief,
// each Yes, No or Unclear, and whether the person is one of those not
// for the podcast whatever else is true. The verdict and the points come
// from them, so Tim sees what decided it.
type Checks struct {
	OwnBusiness string `json:"own_business"`
	RealThing   string `json:"real_thing"`
	LivesFromIt string `json:"lives_from_it"`
	TellsStory  string `json:"tells_story"`
	Excluded    bool   `json:"excluded"`
}

// Verdict is what the answers come to: no for someone excluded or without
// a business of their own, ask when they run one that makes something
// real or brings people together and carries them, maybe for the rest.
func (c Checks) Verdict() string {
	switch {
	case c.Excluded || c.OwnBusiness == No:
		return No
	case c.OwnBusiness == Yes && c.RealThing == Yes && c.LivesFromIt == Yes:
		return Ask
	}
	return Maybe
}

// Share is how much of Who they are the answers give, from 0 to 1: a
// quarter for each yes, an eighth for each unclear.
func (c Checks) Share() float64 {
	sum := 0.0
	for _, a := range []string{c.OwnBusiness, c.RealThing, c.LivesFromIt, c.TellsStory} {
		switch a {
		case Yes:
			sum += 1
		case Unclear:
			sum += 0.5
		}
	}
	return sum / 4
}

// JudgeVersion is how the model is asked, part of every Judgement.Of, so
// a change to it judges everyone again. 2 is the four questions of 3
// December 2026.
const JudgeVersion = "2"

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
// model's never touch the profile, see ModelRejected.
func (d *Data) Decided(p *Person) bool {
	return p.Connected || p.LinkedIn.Review == "rejected" && !d.RoundRejected(p.ID)
}

// ModelRejected says whether the person is rejected because the language
// model turned them down, and Tim has not taken it back. It lives on the
// judgement alone, never in the profile's review, so a build that drops
// judgements when it saves leaves them open rather than rejected by Tim.
func ModelRejected(p *Person) bool {
	j := p.Judgement
	return !p.Connected && p.LinkedIn.Review != "rejected" && j != nil && j.Verdict == No && j.Rejected && !j.TakenBack
}

// Judge keeps the language model's judgement on the person. A no rejects
// someone open at once, unless Tim took back an earlier rejection of the
// model's. Whom he connected with, rejected or snoozed meanwhile keeps
// that. Judged again on a new brief, whom it rejected before is open
// again unless it still says no. It says whether it rejected them.
func (d *Data) Judge(p *Person, j Judgement, now time.Time) bool {
	if old := p.Judgement; old != nil && old.TakenBack {
		j.TakenBack = true
	}
	j.Rejected = j.Verdict == No && !j.TakenBack && !p.Connected && p.LinkedIn.Review != "rejected" && !p.Snoozed(now)
	if j.Rejected {
		p.UpdatedAt = now
	}
	p.Judgement = &j
	return j.Rejected
}

// ModelRejectedPeople is everyone the language model rejected, which Tim
// has not taken back, as Undo names them.
func (d *Data) ModelRejectedPeople() []Thing {
	var out []Thing
	for _, p := range d.People {
		if ModelRejected(p) {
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
		if ModelRejected(p) {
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
	if review != "rejected" && ModelRejected(p) {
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
	return !p.Connected && p.LinkedIn.Review != "rejected" && !p.Snoozed(now) && hidden[p.ID] == "" && p.LinkedIn.Text != "" && !d.Judged(p)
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

// ToJudge is every person Judgeable now, by id, the people Judge on
// People judges.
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
