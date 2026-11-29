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

	"github.com/timmrkz/speakertrail/internal/place"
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
	// TakenBack is when Tim took the round back, zero while it holds.
	TakenBack time.Time `json:"taken_back,omitzero"`
}

// RoundText is what a block asks for, read before anything changes.
type RoundText struct {
	N int
	// Add are the searches to add, Pause the kinds of person to pause in
	// every city, as written.
	Add   []string
	Pause []string
}

// The limits on a block. A round is a few lines Claude wrote, so anything
// longer is not one.
const (
	roundMaxBytes = 4000
	roundMaxLines = 40
	roundMaxLine  = 120
	// RoundMaxAdd is how many searches one round adds at most. Each
	// costs a call to Exa when it runs.
	RoundMaxAdd = 10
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
	if len(text) > roundMaxBytes {
		return out, fmt.Errorf("a round has at most %d characters", roundMaxBytes)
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
		default:
			return out, &LineError{n, "the app does not know this line"}
		}
	}
	if len(out.Add) > RoundMaxAdd {
		return out, fmt.Errorf("a round adds at most %d searches", RoundMaxAdd)
	}
	if len(out.Add)+len(out.Pause) == 0 {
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
	r := &Round{N: rt.N, At: at, Text: strings.TrimSpace(text)}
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
}

// ErrNotNewest refuses to take back a round a later one builds on.
var ErrNotNewest = errors.New("only the newest round can be taken back")

// TakeBackRound undoes the newest round. A search it added goes, unless a
// run found people with it or is taking it now, and then it is paused. A
// search it paused runs again, unless Tim changed it since.
func (d *Data) TakeBackRound(n int, at time.Time) (TakenBack, error) {
	var out TakenBack
	r := d.NewestRound()
	if r == nil || r.N != n {
		if d.HeldRound(n) == nil {
			return out, fmt.Errorf("round %d is not in place", n)
		}
		return out, ErrNotNewest
	}
	for _, id := range r.Added {
		s := d.Search(id)
		if s == nil {
			continue
		}
		if err := d.remove(SearchThing(id)); err == nil {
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
	r.TakenBack = at
	return out, nil
}
