package store

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/timmrkz/speakertrail/internal/place"
	"github.com/timmrkz/speakertrail/internal/rubric"
	"github.com/timmrkz/speakertrail/internal/unknown"
)

// ---------------------------------------------------------------------------
// Rounds
//
// A round is one pass of tuning the searches with Claude, in the project
// at claude.ai, from a report with People on. Claude ends it with a block
// of text Tim pastes into Rounds in Settings, and the app applies it whole
// or not at all. Tim chose rounds with Claude over the app learning by
// itself on 29 November 2026, issue #68, and asked for a place in Settings
// that keeps every round, so the history of how the searches and the fit
// changed is in one place.
//
// A block reads, one change to a line:
//
//	Speaker Trail round 2
//	add search: Jungunternehmerin Köln
//	pause: Fitnessstudio Inhaber
//	points: Works with people 5
//	reject: 285 286 302
//
// A points line sets what a part of the fit gives at most, or what a
// signal of Who they are gives, by its name as Why shows it. The points
// live in the file, Data.Points, so a round changes them without a build.
//
// A reject line names people by their id in the report, and rejects each
// who is open, as Not this person on the person would. Tim, 1 December
// 2026, with almost 400 people: "How can we automate this, or how can we
// just remove the rather weak profiles". Claude sorts the report's people
// into groups, Tim says which groups go, and one paste rejects them all.
// Whom Tim connected with, rejected or snoozed stays as it is.
//
// The text comes from Claude, who read profile texts anyone can write, so
// the app takes only the lines it knows, within limits, and refuses the
// whole block for any line it does not, see ReadRound. A round never adds
// an exclusion, since one word can hide almost everyone.
//
// Take back undoes the newest round, also after a restart, because the
// round keeps what it changed. It is not a step of Undo in the Edit menu,
// whose history is gone when the app closes.
// ---------------------------------------------------------------------------

// Round is one round pasted into Rounds in Settings.
type Round struct {
	// N is the round's number, from its first line.
	N  int       `json:"n"`
	At time.Time `json:"at"`
	// Text is the block as Tim pasted it, kept so Rounds shows it.
	Text string `json:"text"`
	// Added are the searches the round added, and Paused those it paused,
	// by id, so Take back knows what to undo.
	Added  []int64 `json:"added,omitempty"`
	Paused []int64 `json:"paused,omitempty"`
	// Rejected are the people it rejected, by id, those that were open.
	Rejected []int64 `json:"rejected,omitempty"`
	// Recorded says Rejected was kept by a build that knows it, so an
	// empty one means the round rejected nobody. A build that drops
	// Rejected drops this too, and Data.fill then rebuilds Rejected once
	// from the round's reject lines.
	Recorded bool `json:"recorded,omitempty"`
	// Points are the points lines it set, in its order, and PointsBefore
	// and PointsAfter the points of the fit before and after, nil where
	// they start, so Take back puts them back.
	Points       []PointsLine   `json:"points,omitempty"`
	PointsBefore *rubric.Points `json:"points_before,omitempty"`
	PointsAfter  *rubric.Points `json:"points_after,omitempty"`
	// TakenBack is when Tim took the round back, zero while it holds.
	TakenBack time.Time `json:"taken_back,omitzero"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// RoundText is what a block asks for, read before anything changes.
type RoundText struct {
	N int
	// Add are the searches to add, Pause the kinds of person to pause in
	// every city, as written.
	Add   []string
	Pause []string
	// Points are the points lines, in their order.
	Points []PointsLine
	// Reject are the ids of the people to reject, each once.
	Reject []int64
}

// PointsLine is one points line of a round: the key of a part of the fit
// or a signal of Who they are, and the points it gives.
type PointsLine struct {
	Key    string `json:"key"`
	Points int    `json:"points"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// The limits on a block. A round is a few lines Claude wrote, so anything
// longer is not one.
const (
	// RoundMaxReject people with ids of five digits take 56 lines, so
	// there is room for the head of a round and a few lines more.
	roundMaxLines = 60
	roundMaxLine  = 120
	// roundMaxText is every line at its longest, with its line break. The
	// field in Rounds holds more, so a round too long is refused here in
	// words. The field once cut it at 4000 characters without a word, in
	// the middle of an id, and the app rejected whoever had the id left.
	roundMaxText = roundMaxLines * (roundMaxLine + 1) // characters
	// RoundMaxAdd is how many searches one round adds at most. Each
	// costs a call to Exa when it runs.
	RoundMaxAdd = 10
	// RoundMaxReject is how many people one round rejects at most.
	RoundMaxReject = 1000
)

// ErrNoRound says the text is not a round at all.
var ErrNoRound = errors.New("a round starts with a line like Speaker Trail round 2")

// LineError is a line of a round the app cannot take, which refuses the
// whole round.
type LineError struct {
	Line int
	Msg  string
}

func (e *LineError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

var roundHead = regexp.MustCompile(`(?i)^speaker trail round ([1-9][0-9]{0,3})$`)

// ReadRound reads a block line by line, without the file. Empty lines
// are left out. It refuses a block with a line it does not know, a search
// with anything but letters, digits, spaces and hyphens, one that names
// LinkedIn or no city of NRW, and more than RoundMaxAdd searches.
func ReadRound(text string) (RoundText, error) {
	var out RoundText
	if utf8.RuneCountInString(text) > roundMaxText {
		return out, fmt.Errorf("a round has at most %d characters", roundMaxText)
	}
	var lines []string
	var numbers []int
	for i, l := range strings.Split(text, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines, numbers = append(lines, l), append(numbers, i+1)
		}
	}
	if len(lines) == 0 {
		return out, ErrNoRound
	}
	if len(lines) > roundMaxLines {
		return out, fmt.Errorf("a round has at most %d lines", roundMaxLines)
	}
	m := roundHead.FindStringSubmatch(lines[0])
	if m == nil {
		return out, ErrNoRound
	}
	out.N, _ = strconv.Atoi(m[1])
	for i, l := range lines[1:] {
		n := numbers[i+1]
		if len([]rune(l)) > roundMaxLine {
			return out, &LineError{n, fmt.Sprintf("a line has at most %d characters", roundMaxLine)}
		}
		verb, value, ok := strings.Cut(l, ":")
		value = strings.TrimSpace(value)
		if !ok || value == "" {
			return out, &LineError{n, "the app does not know this line"}
		}
		switch strings.ToLower(strings.TrimSpace(verb)) {
		case "add search":
			if err := plainSearch(value); err != "" {
				return out, &LineError{n, err}
			}
			if slices.ContainsFunc(out.Add, func(q string) bool { return strings.EqualFold(q, value) }) {
				return out, &LineError{n, "this search is in the round twice"}
			}
			out.Add = append(out.Add, value)
		case "pause":
			if err := plainWords(value); err != "" {
				return out, &LineError{n, err}
			}
			out.Pause = append(out.Pause, value)
		case "points":
			pl, msg := readPoints(value)
			if msg == "" && slices.ContainsFunc(out.Points, func(o PointsLine) bool { return o.Key == pl.Key }) {
				msg = "these points are in the round twice"
			}
			if msg != "" {
				return out, &LineError{n, msg}
			}
			out.Points = append(out.Points, pl)
		case "reject":
			for _, f := range strings.FieldsFunc(value, func(r rune) bool { return r == ' ' || r == ',' }) {
				id, err := strconv.ParseInt(f, 10, 64)
				if err != nil || id <= 0 {
					return out, &LineError{n, "a reject line holds the ids of people, like reject: 285 286"}
				}
				if !slices.Contains(out.Reject, id) {
					out.Reject = append(out.Reject, id)
				}
			}
		default:
			return out, &LineError{n, "the app does not know this line"}
		}
	}
	if len(out.Add) > RoundMaxAdd {
		return out, fmt.Errorf("a round adds at most %d searches", RoundMaxAdd)
	}
	if len(out.Reject) > RoundMaxReject {
		return out, fmt.Errorf("a round rejects at most %d people", RoundMaxReject)
	}
	if len(out.Add)+len(out.Pause)+len(out.Points)+len(out.Reject) == 0 {
		return out, errors.New("this round changes nothing")
	}
	return out, nil
}

// plainWords says what is wrong with the words of a search or a kind,
// empty when nothing is. Only letters, digits, spaces and hyphens, so no
// link, quote or operator reaches Exa, and never LinkedIn, which the app
// never asks for.
func plainWords(s string) string {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' {
			return "only letters, digits, spaces and hyphens"
		}
	}
	if strings.Contains(strings.ToLower(s), "linkedin") {
		return "a search never names LinkedIn"
	}
	return ""
}

// plainSearch is plainWords for a search, which ends in a place in NRW.
func plainSearch(s string) string {
	if err := plainWords(s); err != "" {
		return err
	}
	kind, city := place.Split(s)
	if city == "" || kind == "" {
		return "a search ends in a city of NRW, like Köln"
	}
	return ""
}

// readPoints reads the value of a points line, a name and a number, like
// "Works with people 5", and says what is wrong with it, empty when
// nothing is.
func readPoints(value string) (PointsLine, string) {
	words := strings.Fields(value)
	n, err := strconv.Atoi(words[len(words)-1])
	if len(words) < 2 || err != nil {
		return PointsLine{}, "a points line ends in a number, like points: Younger 15"
	}
	if n < 0 || n > 100 {
		return PointsLine{}, "points are from 0 to 100"
	}
	key, ok := rubric.PointsKey(strings.Join(words[:len(words)-1], " "))
	if !ok {
		return PointsLine{}, "the fit has no part or signal of Who they are by that name"
	}
	return PointsLine{Key: key, Points: n}, ""
}

// pointsNow are the points of the fit as they are now.
func (d *Data) pointsNow() rubric.Points {
	if d.Points == nil {
		return rubric.StartPoints()
	}
	return d.Points.Copy()
}

// setPoints puts pt in place, nil when they are where they start.
func (d *Data) setPoints(pt rubric.Points) {
	if pt.Same(rubric.StartPoints()) {
		d.Points = nil
		return
	}
	pt = pt.Copy()
	d.Points = &pt
}

// personKind is the kind of person a search asks for, in lower case, like
// "gründer unter 30" of "Gründer unter 30 Köln".
func personKind(query string) string {
	kind, _ := place.Split(query)
	return strings.ToLower(kind)
}

// ApplyRound applies a block whole, or changes nothing and says why. It
// refuses a round whose number holds already, a search that is there
// already and a kind no search asks for.
func (d *Data) ApplyRound(text string, at time.Time) (*Round, error) {
	rt, err := ReadRound(text)
	if err != nil {
		return nil, err
	}
	if r := d.HeldRound(rt.N); r != nil {
		return nil, fmt.Errorf("round %d is in place already. Take it back first to paste it again", rt.N)
	}
	for _, q := range rt.Add {
		q = strings.Join(strings.Fields(q), " ")
		if slices.ContainsFunc(d.Searches, func(s *Search) bool { return strings.EqualFold(s.Query, q) }) {
			return nil, fmt.Errorf("%s is a search already", q)
		}
	}
	for _, k := range rt.Pause {
		lower := strings.ToLower(k)
		if !slices.ContainsFunc(d.Searches, func(s *Search) bool { return personKind(s.Query) == lower }) {
			return nil, fmt.Errorf("no search asks for %s", k)
		}
	}
	r := &Round{Recorded: true, N: rt.N, At: at, Text: strings.TrimSpace(text), Points: rt.Points}
	if len(rt.Points) > 0 {
		before := d.pointsNow()
		next := before.Copy()
		for _, pl := range rt.Points {
			if slices.Contains(rubric.PartKeys, pl.Key) {
				next.SetPart(pl.Key, pl.Points)
				continue
			}
			if next.Signals == nil {
				next.Signals = map[string]int{}
			}
			next.Signals[pl.Key] = pl.Points
		}
		if msg := next.Problem(); msg != "" {
			return nil, errors.New(msg)
		}
		r.PointsBefore = d.Points
		d.setPoints(next)
		r.PointsAfter = d.Points
	}
	for _, q := range rt.Add {
		s, err := d.AddSearch(q, 0, at)
		if err != nil {
			return nil, err
		}
		s.Round = rt.N
		r.Added = append(r.Added, s.ID)
	}
	for _, k := range rt.Pause {
		k = strings.ToLower(k)
		for _, s := range d.Searches {
			if personKind(s.Query) == k && s.Status != "retired" && !slices.Contains(r.Added, s.ID) {
				s.Pause(at)
				r.Paused = append(r.Paused, s.ID)
			}
		}
	}
	// Only who is open: whom Tim connected with, rejected or snoozed is
	// his. Take back sets confirmed again, so only a confirmed profile.
	for _, id := range rt.Reject {
		p := d.Person(id)
		if p == nil || p.Connected || p.LinkedIn.Review != "confirmed" || JudgingRejected(p) || p.LinkedIn.URL == "" || p.Snoozed(at) {
			continue
		}
		p.LinkedIn.Review, p.UpdatedAt = "rejected", at
		r.Rejected = append(r.Rejected, id)
	}
	d.Rounds = append(d.Rounds, r)
	return r, nil
}

// HeldRound is the round with the number that is in place, nil when none
// is.
func (d *Data) HeldRound(n int) *Round {
	for _, r := range d.Rounds {
		if r.N == n && r.TakenBack.IsZero() {
			return r
		}
	}
	return nil
}

// NewestRound is the round in place that came last, the one Take back
// undoes, nil when none is.
func (d *Data) NewestRound() *Round {
	for i := len(d.Rounds) - 1; i >= 0; i-- {
		if d.Rounds[i].TakenBack.IsZero() {
			return d.Rounds[i]
		}
	}
	return nil
}

// TakenBack is what taking a round back did.
type TakenBack struct {
	// Removed are the searches it added that had not run, Paused those
	// that had found people, which stay, and Resumed those it paused.
	Removed, Paused, Resumed int
	// Unrejected are the people it rejected who are open again.
	Unrejected int
	// Points says the points of the fit are back as they were before
	// the round.
	Points bool
}

// ErrNotNewest refuses to take back a round a later one builds on.
var ErrNotNewest = errors.New("only the newest round can be taken back")

// TakeBackRound undoes the newest round. A search it added goes, unless a
// run found people with it or is taking it now, and then it is paused,
// and so does every search Spread made from it since, in other cities. A
// search it paused runs again, unless Tim changed it since. Whom it
// rejected is open again, unless Tim connected with them since, or took
// the rejection back himself.
func (d *Data) TakeBackRound(n int, at time.Time) (TakenBack, error) {
	var out TakenBack
	r := d.NewestRound()
	if r == nil || r.N != n {
		if d.HeldRound(n) == nil {
			return out, fmt.Errorf("round %d is not in place", n)
		}
		return out, ErrNotNewest
	}
	// The searches it added, then those Spread made from them, and from
	// those, by their words, since From keeps the words.
	ids := slices.Clone(r.Added)
	gone := map[string]bool{}
	for i := 0; i < len(ids); i++ {
		s := d.Search(ids[i])
		if s == nil {
			continue
		}
		q := strings.ToLower(s.Query)
		if !gone[q] {
			gone[q] = true
			for _, x := range d.Searches {
				if x.From != "" && strings.EqualFold(x.From, s.Query) && !slices.Contains(ids, x.ID) {
					ids = append(ids, x.ID)
				}
			}
		}
		if err := d.remove(SearchThing(s.ID)); err == nil {
			out.Removed++
			continue
		}
		if s.Status != "retired" {
			s.Pause(at)
			out.Paused++
		}
	}
	for _, id := range r.Paused {
		s := d.Search(id)
		if s != nil && s.Status == "retired" && s.StatusChanged.Equal(r.At) {
			s.Resume(at)
			out.Resumed++
		}
	}
	for _, id := range r.Rejected {
		if p := d.Person(id); p != nil && p.Rejected() && !p.Connected {
			p.LinkedIn.Review, p.UpdatedAt = "confirmed", at
			out.Unrejected++
		}
	}
	// The points go back unless Tim changed them since, with Back to the
	// start.
	if len(r.Points) > 0 && d.pointsNow().Same(orStart(r.PointsAfter)) {
		d.Points = nil
		if r.PointsBefore != nil {
			d.setPoints(*r.PointsBefore)
		}
		out.Points = true
	}
	r.TakenBack = at
	return out, nil
}

// orStart is pt, or the start points when pt is nil.
func orStart(pt *rubric.Points) rubric.Points {
	if pt == nil {
		return rubric.StartPoints()
	}
	return *pt
}

// PointsToStart sets the points of the fit where they began, Back to the
// start in Rounds. Undo takes it back, see PointsThing.
func (d *Data) PointsToStart() { d.Points = nil }
