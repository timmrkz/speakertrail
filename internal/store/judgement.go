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
// of 1 and 2 December 2026 and his notes on the people he rejected.
const DefaultJudgeBrief = `You help Tim find guests for his podcast "My First Memory". Each episode tells the story of one person in North Rhine-Westphalia who built something of their own. You read one LinkedIn profile and judge whether Tim should invite this person.

Tim looks for:
- People who build real products you can touch, wear, experience or enjoy, like a fashion label, a café, a brewery, ceramics, jewellery, a sports product, hardware or food.
- People who bring people together, like a dance school, a sports club, a martial arts school, a festival, a community or events.
- People with a story: someone who found their way and makes a living from what they believe in.
- A business of their own that carries them, so they need no job elsewhere. It does not have to sell for millions. It has to work.
- People who post on LinkedIn themselves, about what they do. Comments, likes and reposts are not posts.

Not for the podcast:
- Personal trainers, coaches, consultants, therapists and treatments of every kind.
- Marketing, social media, influencers and agencies.
- Someone open to work or looking for a job, an employee whose own business comes second, a student with an idea but no business yet.
- Big claims and sensations without a business that works.

Answer with JSON:
- verdict: "ask" when Tim should invite them, "maybe" when the profile shows too little to tell, "no" when they are not for the podcast.
- why: one short English sentence with what in the profile decides it, under 120 characters. Name what they do, never their name.`

// JudgedOf is the hash a judgement keeps of the brief and the profile
// text it read, see Judgement.Of.
func JudgedOf(brief, text string) string {
	sum := sha256.Sum256([]byte(brief + "\x00" + text))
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
// model's its own, see ModelRejected.
func (d *Data) Decided(p *Person) bool {
	return p.Connected || p.Rejected() && !d.RoundRejected(p.ID) && !ModelRejected(p)
}

// ModelRejected says whether the person's profile is rejected because the
// language model turned them down, and Tim has not taken it back.
func ModelRejected(p *Person) bool {
	j := p.Judgement
	return !p.Connected && p.Rejected() && j != nil && j.Rejected && !j.TakenBack
}

// Judge keeps the language model's judgement on the person. A no rejects
// someone open at once, unless Tim took back an earlier rejection of the
// model's. Whom he connected with, rejected or snoozed meanwhile keeps
// that. It says whether it rejected them.
func (d *Data) Judge(p *Person, j Judgement, now time.Time) bool {
	if old := p.Judgement; old != nil && old.TakenBack {
		j.TakenBack = true
	}
	j.Rejected = j.Verdict == No && !j.TakenBack && !p.Connected && !p.Rejected() && !p.Snoozed(now)
	if j.Rejected {
		p.LinkedIn.Review, p.UpdatedAt = "rejected", now
	}
	p.Judgement = &j
	return j.Rejected
}

// TakeBackJudged opens again the person the language model rejected, or
// everyone it rejected when p is nil, and says how many. It never rejects
// them again.
func (d *Data) TakeBackJudged(p *Person, now time.Time) int {
	n := 0
	for _, x := range d.People {
		if (p == nil || x == p) && ModelRejected(x) {
			d.takeBack(x, now)
			n++
		}
	}
	return n
}

// takeBack marks the model's rejection of p taken back, and opens their
// profile again.
func (d *Data) takeBack(p *Person, now time.Time) {
	j := *p.Judgement
	j.TakenBack = true
	p.Judgement = &j
	p.LinkedIn.Review, p.UpdatedAt = "confirmed", now
}

// Reviewed is Tim saying by hand whether a profile is the person's own.
// Opening one the model rejected takes that back, so it is never rejected
// again.
func (d *Data) Reviewed(p *Person, review string, now time.Time) {
	if review != "rejected" && ModelRejected(p) {
		d.takeBack(p, now)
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
func (d *Data) Judgeable(p *Person, now time.Time, hidden map[int64]string) bool {
	return !p.Connected && !p.Rejected() && !p.Snoozed(now) && hidden[p.ID] == "" && p.LinkedIn.Text != "" && !d.Judged(p)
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
