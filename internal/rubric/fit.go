package rubric

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/unknown"
)

// The fit is a number from 0 to 100 that orders People, best first. It
// adds up parts, each with the reason it gave its points, so every point
// has a reason Tim can read. Four parts, in the order of how much they
// count: who they are, how lately active on LinkedIn, how near, and how
// young. See docs/fit-score.md, which Tim agreed on 21 November 2026.

// Part is one part of the fit, with the points it gave and why.
type Part struct {
	Key    string
	Label  string
	Points int
	Why    string
	// Mark says whether the part speaks for the person, 1, against, -1,
	// or neither, 0, which colours its name.
	Mark int
}

// PartOf is the key of the part of the fit a signal shows under: Likely
// under 30 under Younger, the activity on LinkedIn under Active lately,
// and every other signal under Who they are, whether it counts there or
// not, like Runs their own business.
func PartOf(key string) string {
	switch key {
	case "young":
		return "younger"
	case "active_on_linkedin", "quiet_on_linkedin":
		return "active"
	}
	return "who"
}

// mark is for with half of a part or more, against with less than a
// quarter, and neither between them, when it is not known or when the
// part gives nothing.
func mark(pts, most int, known bool) int {
	switch {
	case !known || most <= 0:
		return 0
	case 2*pts >= most:
		return 1
	case 4*pts < most:
		return -1
	}
	return 0
}

// Level is how good a fit is, read off its number.
type Level string

const (
	// Strong is a fit worth opening first.
	Strong Level = "strong"
	// Fair is a fit in the middle.
	Fair Level = "fair"
	// Weak is every fit under that.
	Weak Level = "weak"
)

// A fit of StrongFrom or more is strong, of FairFrom or more fair.
const (
	StrongFrom = 60
	FairFrom   = 40
)

// LevelOf is the level of a fit from 0 to 100, which the badge at the end
// of a person's row in People is coloured by, so the strong ones are seen
// before a number is read.
func LevelOf(fit int) Level {
	switch {
	case fit >= StrongFrom:
		return Strong
	case fit >= FairFrom:
		return Fair
	}
	return Weak
}

// What each part gives at most where the points start, before any round
// changed them. Tim, 22 November 2026: "the most important thing is that
// they are doing something. And then the next most important thing is
// that they're actually active on doing that thing and that they are
// talking about it. And then I think the next important thing is that
// they are close to me. And then the next important thing at the end is
// that they are younger."
const (
	WhoPoints     = 40
	ActivePoints  = 30
	NearPoints    = 20
	YoungerPoints = 10
)

// Points are what each part of the fit gives at most, and what a signal
// of Who they are gives, as rounds with Claude set them, see Rounds with
// Claude in docs/fit-score.md. They live in the app's file, nil there
// while they are where they start, StartPoints.
type Points struct {
	Who     int `json:"who"`
	Active  int `json:"active"`
	Near    int `json:"near"`
	Younger int `json:"younger"`
	// Signals are the points of a signal of Who they are, by its key,
	// where a round set them. A signal not here gives a third of Who.
	Signals map[string]int `json:"signals,omitempty"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// StartPoints are the points before any round changed them.
func StartPoints() Points {
	return Points{Who: WhoPoints, Active: ActivePoints, Near: NearPoints, Younger: YoungerPoints}
}

// Same says whether two sets of points give the same.
func (pt Points) Same(o Points) bool {
	return pt.Who == o.Who && pt.Active == o.Active && pt.Near == o.Near && pt.Younger == o.Younger && maps.Equal(pt.Signals, o.Signals)
}

// Copy is pt with a map of its own.
func (pt Points) Copy() Points {
	pt.Signals = maps.Clone(pt.Signals)
	return pt
}

// signal is what a signal of Who they are gives, for or against.
func (pt Points) signal(key string) float64 {
	if n, ok := pt.Signals[key]; ok {
		return float64(n)
	}
	return float64(pt.Who) / 3
}

// Signal is what a signal of Who they are gives, rounded, and whether a
// round set it.
func (pt Points) Signal(key string) (int, bool) {
	n, ok := pt.Signals[key]
	if !ok {
		n = int(math.Round(float64(pt.Who) / 3))
	}
	return n, ok
}

// Part is what the part with the key gives at most.
func (pt Points) Part(key string) int {
	switch key {
	case "who":
		return pt.Who
	case "active":
		return pt.Active
	case "near":
		return pt.Near
	case "younger":
		return pt.Younger
	}
	return 0
}

// SetPart sets what the part with the key gives at most.
func (pt *Points) SetPart(key string, n int) {
	switch key {
	case "who":
		pt.Who = n
	case "active":
		pt.Active = n
	case "near":
		pt.Near = n
	case "younger":
		pt.Younger = n
	}
}

// PartKeys are the parts of the fit in the order Tim set, and partLabels
// their names, as Why shows them.
var (
	PartKeys   = []string{"who", "active", "near", "younger"}
	partLabels = map[string]string{"who": "Who they are", "active": "Active lately", "near": "Near you", "younger": "Younger"}
)

// WhoKeys are the signals Who they are counts, in the order of the
// rubric, the ones a round can give points.
func WhoKeys() []string {
	var out []string
	for _, d := range Defs {
		if who[d.Key] {
			out = append(out, d.Key)
		}
	}
	return out
}

// PointsName is the name of a part or a signal of Who they are, by key.
func PointsName(key string) string {
	if l, ok := partLabels[key]; ok {
		return l
	}
	if d := byKey[key]; d != nil {
		return d.Label
	}
	return key
}

// PointsKey finds a part of the fit or a signal of Who they are by its
// name, as Why shows it, in any case.
func PointsKey(name string) (key string, ok bool) {
	for _, k := range PartKeys {
		if strings.EqualFold(partLabels[k], name) {
			return k, true
		}
	}
	for k := range who {
		if strings.EqualFold(byKey[k].Label, name) {
			return k, true
		}
	}
	return "", false
}

// Problem says what keeps the points from being the fit's, empty when
// nothing does. The parts add up to 100, so the fit stays from 0 to 100,
// each gives more than the next, in the order Tim set, and a signal gives
// at most what Who they are gives.
func (pt Points) Problem() string {
	total := 0
	for i, k := range PartKeys {
		n := pt.Part(k)
		total += n
		if n < 0 {
			return fmt.Sprintf("%s gives from 0 points", partLabels[k])
		}
		if i > 0 && pt.Part(PartKeys[i-1]) <= n {
			return fmt.Sprintf("%s has to give more than %s, as you set the order", partLabels[PartKeys[i-1]], partLabels[k])
		}
	}
	if total != 100 {
		return fmt.Sprintf("the four parts add up to %d, not 100", total)
	}
	for _, k := range WhoKeys() {
		if n, ok := pt.Signals[k]; ok && (n < 0 || n > pt.Who) {
			return fmt.Sprintf("%s gives from 0 to %d points, what Who they are gives", byKey[k].Label, pt.Who)
		}
	}
	for k := range pt.Signals {
		if !who[k] {
			return fmt.Sprintf("Who they are does not count %s", PointsName(k))
		}
	}
	return ""
}

// ActiveHalf is after how long the points for being active on LinkedIn
// halve, and NearHalfKm after how many kilometres the points for being
// near halve.
const (
	ActiveHalf = 30 * 24 * time.Hour
	NearHalfKm = 40.0
)

// OldUntil is the age from which Younger gives nothing. From YoungUntil
// on, the part falls by a fifth a year, and past OldUntil it goes on
// falling below none, down to minus twice the part at 45. Tim, 27
// November 2026: people around 50 should not make it to the top. Tim, 4
// December 2026, after rejecting people of about 39 and 58 as too old,
// picked none from 35, where it was none from 40 and minus twice the
// part at 60.
const OldUntil = 35

// FitPerson is what the fit reads of a person.
type FitPerson struct {
	Signals []Signal
	// Age is how old they likely are now, zero when not known, and
	// AgeReason what shows it.
	Age       int
	AgeReason string
	// LastActive is the newest post, comment or reaction, zero when none
	// is known. LastWrote is the newest post of their own, and Wrote says
	// whether the kinds of their activity are known at all.
	LastActive time.Time
	LastWrote  time.Time
	Wrote      bool
	// Posts are the dates of every post of their own the profile lists,
	// the newest first, see Posts. Empty with LastWrote set, only the
	// newest post is known, and how often they post counts nothing.
	Posts []time.Time
	// ActiveSince and ActiveUntil are the dates of the oldest and the
	// newest entry of activity of any kind the profile lists, how far
	// back and up to when Posts can tell, zero when not known.
	ActiveSince, ActiveUntil time.Time
	// City is where they are, and Km how far that is from Where you are,
	// when Near is true. Home is Where you are, empty until Tim sets it.
	City, Home string
	Km         float64
	Near       bool
	Now        time.Time
	// Points are what the parts and signals give, nil where they start.
	Points *Points
	// Verdict is the language model's judgement of them, ask, maybe or
	// no, empty until it judged them, and VerdictWhy its line on why.
	// Once there, Who they are reads it rather than the signals, see
	// whoPart.
	Verdict, VerdictWhy string
	// Answers are the model's answers to the five questions, in the order
	// of store.Questions, yes, no or unclear, all empty on a verdict alone
	// from before them, and the fifth empty on one from before it. How
	// much of Who they are they give is Share.
	Answers [5]string
}

// VerdictOf is the verdict as it counts now, the model's, but Worth
// asking needs a post of their own lately: one whose Talks about what
// they built counts as no, NoPostLately, is a maybe, as Verdict makes of
// such answers. The label and the points both follow it.
func VerdictOf(p FitPerson) string {
	v, _ := p.judged()
	return v
}

// judged is the verdict as it counts now, VerdictOf, and the share of
// Who they are the answers give as they count, Talks about what they
// built as no where NoPostLately says so. A verdict from before the
// questions gives all of it.
func (p FitPerson) judged() (verdict string, share float64) {
	a := p.Answers
	if a == ([5]string{}) {
		return p.Verdict, 1
	}
	verdict = p.Verdict
	if NoPostLately(a[3], activePart(p, false).Points) {
		a[3] = "no"
		if verdict == "ask" {
			verdict = "maybe"
		}
	}
	return verdict, Share(a)
}

// Verdict is what the answers to the five questions come to: no for
// someone excluded, without a business of their own, or whose profile
// does not show what they built, Worth asking for a yes to all five,
// Maybe for the rest. Tim, 4 December 2026, on people Worth asking with
// an empty profile: "if there is no activity or only comments being made
// and the profile is generally empty. Then this should maybe even get
// demoted." And on 5 December: "People that have an empty profile don't
// make the cut", nor those who do not say what they do or do not link
// their website.
func Verdict(answers [5]string, excluded bool) string {
	if excluded || answers[0] == "no" || answers[4] == "no" {
		return "no"
	}
	for _, a := range answers {
		if a != "yes" {
			return "maybe"
		}
	}
	return "ask"
}

// points are the points the fit gives this person by.
func (p FitPerson) points() Points {
	if p.Points == nil {
		return StartPoints()
	}
	return *p.Points
}

// who counts the signals the part Who they are reads. Age, activity and
// running their own business are not counted here: the first two have
// parts of their own, and everyone kept runs their own business.
var who = map[string]bool{
	"works_with_people": true, "makes_things": true, "brings_together": true,
	"bootstrapped": true, "runs_events": true, "author": true, "coaching": true,
	"athlete": true, "career_switch": true, "funded": true, "enterprise": true, "backed": true,
	"studies": true, "employed": true, "social_media": true, "ai": true,
}

// Fit is a person's fit and its parts, in the order Why shows them. The
// fit is the sum of the parts' points. Who they are and Younger can take
// points away, but never more than the other parts give, so the fit is
// never below 0.
func Fit(p FitPerson) (int, []Part) {
	parts := []Part{whoPart(p, true), activePart(p, true), nearPart(p, true), youngerPart(p, true)}
	pts := [4]int{parts[0].Points, parts[1].Points, parts[2].Points, parts[3].Points}
	fit := sum(&pts)
	for i := range parts {
		parts[i].Points = pts[i]
	}
	return fit, parts
}

// FitPoints is the fit alone, the same as Fit gives, without writing why,
// so a list of thousands is sorted by it quickly.
func FitPoints(p FitPerson) int {
	pts := [4]int{whoPart(p, false).Points, activePart(p, false).Points, nearPart(p, false).Points, youngerPart(p, false).Points}
	return sum(&pts)
}

// sum adds up the points of the parts, after a part below none, in the
// order of the parts, takes away no more than the others have left.
func sum(pts *[4]int) int {
	left := 0
	for _, n := range pts {
		left += max(n, 0)
	}
	for i, n := range pts {
		if n < 0 {
			pts[i] = max(n, -left)
			left += pts[i]
		}
	}
	return left
}

// points is a share of most, from none to all of it.
func points(most int, share float64) int {
	return int(math.Round(float64(most) * math.Max(0, math.Min(1, share))))
}

// Each part says why only when say is true.
func whoPart(p FitPerson, say bool) Part {
	pt := p.points()
	// The language model's verdict, once there, is the whole part, and
	// all of it is taken away for no, so whom it turns down sinks far,
	// below everyone worth asking. The fit never goes below 0, so it can
	// meet a maybe there. Tim, 2 December 2026: matching words "is not
	// good enough. There needs to be an element of intelligence".
	//
	// The verdict sets how much the part can give, all of it for ask,
	// half for maybe, and the share of the answers to the five questions
	// places the person within it, so the people worth asking
	// are told apart too, and a maybe never gives more than an ask. A
	// verdict from before the questions gives all of what it can. Tim, 3
	// December 2026: "all of the top twenty, thirty people here just have
	// plus forty for who they are". The verdict is VerdictOf, as it
	// counts now.
	if p.Verdict != "" {
		part := Part{Key: "who", Label: "Who they are", Why: p.VerdictWhy}
		verdict, share := p.judged()
		switch verdict {
		case "no":
			part.Points, part.Mark = -pt.Who, -1
		case "ask":
			part.Points, part.Mark = points(pt.Who, share), 1
		default:
			part.Points = points(pt.Who, share/2)
		}
		return part
	}
	// Each signal gives a third of the part, unless a round set its points.
	total := 0.0
	var pro, contra []string
	for _, s := range p.Signals {
		d := byKey[s.Key]
		if d == nil || !who[s.Key] {
			continue
		}
		switch {
		case s.For:
			total += pt.signal(s.Key)
		default:
			total -= pt.signal(s.Key)
		}
		if say && s.For {
			pro = append(pro, d.Label)
		} else if say {
			contra = append(contra, d.Label)
		}
	}
	// Each signal against takes its points away, below none too, so a
	// student or someone employed elsewhere falls behind an owner who
	// shows nothing more (Tim, 22 November 2026).
	pts := int(math.Round(math.Max(-float64(pt.Who), math.Min(float64(pt.Who), total))))
	if !say {
		return Part{Points: pts}
	}
	// What counts against says so by its name, like Employed elsewhere,
	// and by the points, so it needs no "Against" (Tim, 22 November 2026).
	// Opened, where each signal has a line, the line says it.
	why := strings.Join(append(pro, contra...), ", ")
	if why == "" {
		why = "Nothing beyond running their own business"
	}
	// A signal gives only a third of the part, or less once a round lowered
	// it, so few points say little is known. Only points taken away speak
	// against someone here.
	m := mark(pts, pt.Who, true)
	if pts >= 0 {
		m = max(m, 0)
	}
	return Part{Key: "who", Label: "Who they are", Points: pts, Why: why, Mark: m}
}

func youngerPart(p FitPerson, say bool) Part {
	part := Part{Key: "younger", Label: "Younger"}
	most := p.points().Younger
	if p.Age == 0 {
		// An unknown gives nothing, so every point has a reason Tim can
		// read, issue #91. It gave half until 27 November 2026.
		part.Why = "Age not known"
		return part
	}
	// Points whole first, so no fraction near a half rounds the wrong way.
	part.Points = int(math.Round(math.Max(float64(-2*most), math.Min(float64(most), float64(most*(OldUntil-p.Age))/float64(OldUntil-YoungUntil)))))
	if OnlyYounger(p.AgeReason) {
		// They are at least that old, so it never speaks for them (#208).
		part.Points = min(part.Points, 0)
	}
	part.Mark = mark(part.Points, most, true)
	if !say {
		return part
	}
	part.Why = fmt.Sprintf("About %d", p.Age)
	if p.AgeReason != "" {
		part.Why = agePassage(p.Age, p.AgeReason)
	}
	return part
}

// fading is what is left of something after it halves every half.
func fading(since time.Duration, half time.Duration) float64 {
	if since < 0 {
		since = 0
	}
	return math.Pow(0.5, float64(since)/float64(half))
}

// Share is how much of Who they are the model's answers give, from 0 to
// 1: a fifth for each yes, a tenth for each unclear. A question the
// model was not asked yet, empty in a judgement from before it, does not
// count, so such a judgement keeps its points until it is judged again.
func Share(answers [5]string) float64 {
	sum, asked := 0.0, 0
	for _, a := range answers {
		switch a {
		case "":
			continue
		case "yes":
			sum += 1
		case "unclear":
			sum += 0.5
		}
		asked++
	}
	if asked == 0 {
		return 0
	}
	return sum / float64(asked)
}

// NoPostLately says whether Talks about what they built counts as no,
// whatever the model answered, tells: Active lately gives no points, so
// no post of their own counts. The model reads dates poorly. Tim, 4
// December 2026, on a tick there beside no points for Active lately, for
// a last post 19 months old: "a little bit of a contradiction".
func NoPostLately(tells string, active int) bool {
	return tells != "" && tells != "no" && active <= 0
}

// RegularMonths is in how many of the last PostMonths months someone
// must have posted to post regularly, and PostMonths how many months
// back Active lately looks, as long as profile_active_days. A month is
// 30 days, counted back from the newest entry of the profile's activity,
// see postMonths.
const (
	RegularMonths = 3
	PostMonths    = 6
)

// postsShare is how much of Active lately someone keeps for posting in
// months of the last PostMonths: posting regularly keeps all of it, one
// month short of it 0.8, two months short 0.6. Tim, 6 December 2026:
// "sometimes there's like just one post that they made and then that
// counts full, even though they're not posting regularly". In his report
// of that day he connected with 54 % of the decided people 40 or younger
// who post regularly, read as postMonths does, 34 % of the others who
// posted in the last 6 months, 27 % of those who stopped and 13 % of
// those who never posted. Posting in 2 months against 1, 26 against 39
// %, is too few people to tell apart, so 0.8 above 0.6 follows Tim's
// words, see docs/fit-score.md.
var postsShare = [RegularMonths + 1]float64{0, 0.6, 0.8, 1}

const month = 30 * 24 * time.Hour

// postMonths is in how many of the last PostMonths months someone
// posted, how many posts they are, and how many of those months are
// known. A profile lists only its newest 8 to 17 entries of activity,
// so a list of someone who posts and likes a lot can end weeks back. A
// month is known when the list reaches its end, or when it holds a post.
// A month the list reaches only partly, with no post in it, is not
// known, never a month without a post. Without since, the list is taken
// to reach back all PostMonths.
//
// The months count back from until, the newest entry of any kind, not
// from now or from when the text was read: Exa's copy of a profile can
// be weeks older than the reading, and the weeks after it are not known
// either. How long ago they posted is Active lately's fading, from now.
func postMonths(posts []time.Time, since, until, now time.Time) (months, n, known int) {
	end := until
	if end.IsZero() {
		end = now
	}
	var seen [PostMonths]bool
	for _, t := range posts {
		m := int(max(end.Sub(t), 0) / month)
		if m >= PostMonths {
			continue
		}
		n++
		if !seen[m] {
			seen[m] = true
			months++
		}
	}
	if since.IsZero() {
		return months, n, PostMonths
	}
	full := min(PostMonths, int(max(end.Sub(since), 0)/month))
	known = full
	if full < PostMonths && seen[full] {
		known++
	}
	return months, n, known
}

func activePart(p FitPerson, say bool) Part {
	part := Part{Key: "active", Label: "Active lately"}
	most := p.points().Active
	day := func(t time.Time) string {
		if !say {
			return ""
		}
		return t.Format("2 January 2006")
	}
	switch {
	case p.LastActive.IsZero() && p.LastWrote.IsZero():
		part.Why = "No activity on LinkedIn known"
	case !p.Wrote:
		// Activity of a kind not known is no post, so it counts nothing.
		// Tim, 3 December 2026: "I don't need somebody who's writing
		// comments. I need somebody who talks about their business."
		part.Why = "Last active on " + day(p.LastActive) + ", not known whether they posted"
	case p.LastWrote.IsZero():
		// Only a post of their own counts. A comment, a repost or a
		// reaction counts nothing. Tim, 2 December 2026: "comments
		// don't count".
		part.Why = "Commented or reacted on " + day(p.LastActive) + ", posted nothing"
	default:
		share := 1.0
		months, n, known := postMonths(p.Posts, p.ActiveSince, p.ActiveUntil, p.Now)
		// A month not known counts as one with a post, so a short list
		// with a post in each of its months is regular.
		regular := min(months+RegularMonths-min(known, RegularMonths), RegularMonths)
		if len(p.Posts) > 0 {
			share = postsShare[regular]
		}
		part.Points = points(most, fading(p.Now.Sub(p.LastWrote), ActiveHalf)*share)
		if !say {
			break
		}
		last := day(p.LastWrote)
		// "1 of the 1 month" says nothing, so the months are named only
		// when two or more are known. Below regular they always are.
		of := fmt.Sprintf("the last %d months", PostMonths)
		if known < PostMonths {
			of = fmt.Sprintf("the %d months the profile shows", known)
		}
		switch {
		case len(p.Posts) == 0:
			// Only the newest post is known, not how often they post.
			part.Why = "Posted on " + last
		case months == 0:
			part.Why = "Stopped posting, last post on " + last
		case p.Now.Sub(p.LastWrote) > 3*month:
			part.Why = "Quiet since " + last
			if known >= 2 {
				part.Why += fmt.Sprintf(", posted in %d of %s", months, of)
			}
		case regular == RegularMonths && known < RegularMonths:
			part.Why = "Posts regularly as far as the profile shows"
			if p.ActiveSince.Before(p.LastWrote) {
				part.Why += ", back to " + day(p.ActiveSince)
			}
			part.Why += ", last on " + last
		case regular == RegularMonths:
			part.Why = fmt.Sprintf("Posts regularly, in %d of %s, last on %s", months, of, last)
		case n == 1:
			part.Why = fmt.Sprintf("Posted once in %s, on %s", of, last)
		default:
			part.Why = fmt.Sprintf("Posted in %d of %s, last on %s", months, of, last)
		}
		if p.LastActive.After(p.LastWrote) {
			part.Why += ", commented or reacted since"
		}
	}
	part.Mark = mark(part.Points, most, true)
	return part
}

func nearPart(p FitPerson, say bool) Part {
	// Where you are, the city or its distance not known gives nothing,
	// as an age not known does, issue #91.
	part := Part{Key: "near", Label: "Near you"}
	most := p.points().Near
	switch {
	case p.Home == "":
		part.Why = "Where you are is not set in Settings"
	case !p.Near && p.City == "":
		part.Why = "City not known"
	case !p.Near:
		part.Why = p.City + ", distance not known"
	case p.Km < 1:
		part.Points, part.Why = points(most, 1), p.City+", where you are"
	default:
		part.Points = points(most, math.Pow(0.5, p.Km/NearHalfKm))
		if say {
			part.Why = fmt.Sprintf("%s, about %.0f km", p.City, p.Km)
		}
	}
	part.Mark = mark(part.Points, most, p.Home != "" && p.Near)
	return part
}

// activityLine finds one entry of a profile's activity as Exa's index
// writes it, like "- [2026-10-30 · Kommentar: Starker Kurs!](…)", with its
// date and what kind of entry it is.
var activityLine = regexp.MustCompile(`\[(20\d\d-\d\d-\d\d) · ([^\]\n]*)`)

// reaction finds an entry that is only a reaction, a like and its kin,
// with the kind first, like "Gefällt mir: …", or after the person's name,
// as Exa's index writes it, like "Erika Beispiel liked this" or "…
// reacted on this" (Tim's report of 27 November 2026), and as LinkedIn
// heads a reaction in Activity on a page Tim pasted, like "… likes
// this", "… finds this insightful" or "… gefällt das". Anything else, a
// post, a comment or a share, counts as writing, so a word this misses
// makes a reaction count as much as writing, as all activity did before.
var reaction = regexp.MustCompile(`(?i)^(?:gefällt (?:mir|\w+)|likes?\b|liked\b|loves\b|celebrates\b|supports\b|reagiert\w*|reacted\b|reaction\b|reaktion\b)` +
	`|\b(?:likes|liked|loves|celebrates|supports|reacted (?:on|to)|finds) this(?: \pL+)?$` +
	`|\b(?:gefällt|feiert|unterstützt|liebt|findet) das(?: \pL+)?$`)

// Reaction says whether an entry of a profile's activity, the words that
// say what kind it is, is only a reaction, see reaction. One rule for
// Exa's text and for a page Tim pasted, see search.Pasted.
func Reaction(kind string) bool { return reaction.MatchString(strings.TrimSpace(kind)) }

// notPost finds an entry that is their activity but not a post of their
// own: a comment, a reply or a repost of someone else's post, as Exa's
// index writes it, like "Erika Beispiel commented on a post" or
// "Reshared · 4 reactions", and as a page Tim pasted is dated, a
// "Comment". Tim, 2 December 2026: "the profiles that we are interested
// in post themselves", and "comments don't count".
var notPost = regexp.MustCompile(`(?i)^(?:kommentar|comment|reshared|reposted|repost)\b` +
	`|\b(?:commented on|replied to|reposted|reshared|kommentiert|repostet)\b`)

// Posted says whether an entry of a profile's activity, the words that
// say what kind it is, is a post of their own, one they wrote or shared
// themselves, like "posted this", "shared this" or "Posted · 3
// reactions". A reaction, a comment and a repost are not, see Reaction
// and notPost.
func Posted(kind string) bool {
	kind = strings.TrimSpace(kind)
	return !Reaction(kind) && !notPost.MatchString(kind)
}

// Writing reads a profile's text for the newest entry of its activity that
// is a post of their own, see Posted. Known is false when the text lists
// no activity, so nothing is known of what kind it is.
func Writing(text string) (newest time.Time, known bool) {
	posts, _, _, known := Posts(text)
	if len(posts) > 0 {
		newest = posts[0]
	}
	return newest, known
}

// Posts reads a profile's text for the dates of the entries of its
// activity that are posts of their own, see Posted, the newest first,
// and the dates of its oldest and its newest entry of any kind, since and
// until, how far back and up to when the list reaches. Known is false
// when the text lists no activity, so nothing is known of what kind it
// is.
func Posts(text string) (posts []time.Time, since, until time.Time, known bool) {
	for _, m := range activityLine.FindAllStringSubmatch(text, -1) {
		t, err := time.Parse("2006-01-02", m[1])
		if err != nil {
			continue
		}
		known = true
		if since.IsZero() || t.Before(since) {
			since = t
		}
		if t.After(until) {
			until = t
		}
		if Posted(m[2]) {
			posts = append(posts, t)
		}
	}
	slices.SortFunc(posts, func(a, b time.Time) int { return b.Compare(a) })
	return posts, since, until, known
}

// Age is about how old someone born about bornAbout is now, for reason,
// or 0 when it is not known. A year alone does not say the birthday, so a
// new year counts from July on, when half of all birthdays are past:
// counted from 1 January, everyone of 40 turned 41 in one night, and the
// app rejected them as over 40 (the audit of 24 December 2026). An age
// someone gave this year, like "Headline says 40 in 2026", is theirs now.
func Age(bornAbout int, reason string, now time.Time) int {
	if bornAbout <= 0 {
		return 0
	}
	age := now.Year() - bornAbout
	if now.Month() < time.July && !saidIn(reason, now.Year()) {
		age--
	}
	return age
}

// saidIn tells whether a reason is an age the person gave in year, see
// Stated and Said.
func saidIn(reason string, year int) bool {
	return !strings.HasPrefix(reason, bornSays) && (strings.HasPrefix(reason, headlineSays) || strings.HasPrefix(reason, saysAge)) &&
		strings.HasSuffix(reason, fmt.Sprintf(" in %d", year))
}
