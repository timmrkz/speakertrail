package store

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/timmrkz/speakertrail/internal/rubric"
)

// Shared is one person as Report a Problem takes them along when Tim
// switches People on, so Claude can read the data behind what People
// shows without screenshots, and score a profile again from its text.
// Only what is listed here goes, never the name, the profile link or the
// handle. The person's name and handle
// are taken out of every text that goes, the profile text too, see
// unnamed. Tim chose this on 22 November 2026, over the same without
// the profile texts and over numbers alone, issue #73. Tim's notes on a
// person go too, with names and links taken out, since they say in his
// words why someone is not right, which a round with Claude needs (29
// November 2026, issue #68), and so does the draft of the first message,
// since Tim puts the message he sent into his notes, and how they differ
// can tune the template and the language model.
type Shared struct {
	ID       int64  `json:"id"`
	Headline string `json:"headline"`
	City     string `json:"city"`
	Roles    string `json:"roles,omitempty"`
	// BornAbout is the likely year of birth, zero when unknown, and
	// AgeReason why, as the app uses it, see Person.Born. StepsBornAbout
	// and StepsAgeReason are what the dated steps on the profile give,
	// see rubric.BornAbout, when the language model's age differs, so a
	// round can set the two side by side.
	BornAbout      int        `json:"born_about,omitempty"`
	AgeReason      string     `json:"age_reason,omitempty"`
	StepsBornAbout int        `json:"steps_born_about,omitempty"`
	StepsAgeReason string     `json:"steps_age_reason,omitempty"`
	LastActive     *time.Time `json:"last_active,omitempty"`
	// Score and Signals are the fit rubric's, as the person screen shows
	// them, and Rubric the version that scored them.
	Score   int      `json:"score"`
	Rubric  int      `json:"rubric"`
	Signals []Signal `json:"signals"`
	// Fit and FitParts are the fit People orders by, as the person shows
	// it on the day of the report, see Data.Fit. LastWrote is the newest
	// post of their own the profile text shows, and Wrote whether its
	// activity says what kind it is.
	Fit       int          `json:"fit"`
	FitParts  []SharedPart `json:"fit_parts"`
	LastWrote *time.Time   `json:"last_wrote,omitempty"`
	Wrote     bool         `json:"wrote"`
	// Connected says Tim marked that he connected with them, Review is
	// confirmed or rejected, and HiddenBy the exclusion that leaves them
	// out of People, if one does.
	Connected   bool       `json:"connected"`
	ConnectedAt *time.Time `json:"connected_at,omitempty"`
	// ConnectedFit and ConnectedPlace are the fit and the place in the
	// order of open people when Tim connected, see Person.
	ConnectedFit   int    `json:"connected_fit,omitempty"`
	ConnectedPlace int    `json:"connected_place,omitempty"`
	Review         string `json:"review"`
	HiddenBy       string `json:"hidden_by,omitempty"`
	// SnoozedUntil is when someone Tim snoozed comes back, see
	// Person.SnoozedUntil.
	SnoozedUntil *time.Time `json:"snoozed_until,omitempty"`
	// Text is the whole profile as Exa's index had it at TextAt, empty
	// while the app has none.
	Text   string     `json:"text,omitempty"`
	TextAt *time.Time `json:"text_at,omitempty"`
	// Notes are what Tim wrote on the person, names and links taken out.
	Notes string `json:"notes,omitempty"`
	// Draft is the first message as the app drafted it and Tim changed it
	// since, names and links taken out, empty when there is none.
	Draft string `json:"draft,omitempty"`
	// Verdict and VerdictWhy are the language model's judgement of
	// them, see Judgement, names and links taken out of why.
	Verdict    string `json:"verdict,omitempty"`
	VerdictWhy string `json:"verdict_why,omitempty"`
	// Checks are the model's answers to the five questions, as the model
	// gave them, so a report shows what its verdict came from. Nil before
	// it answered them.
	Checks *Checks `json:"checks,omitempty"`
	// NoPostLately says Talks about what they built counts as no in the
	// fit, whatever the model answered, since Active lately gives no
	// points, see rubric.NoPostLately.
	NoPostLately bool `json:"no_post_lately,omitempty"`
	// JudgingRejected says the language model or the app rejected them,
	// see JudgingRejected, and RejectedBecause why, when it was the app,
	// like "Likely 45, over 40". Judged says how many judgements the verdict comes
	// from, see Together.
	JudgingRejected bool   `json:"judging_rejected,omitempty"`
	RejectedBecause string `json:"rejected_because,omitempty"`
	Judged          int    `json:"judged,omitempty"`
	// HasDraft says a first message was drafted for them.
	HasDraft  bool          `json:"has_draft"`
	FirstSeen time.Time     `json:"first_seen"`
	FoundBy   []SharedFound `json:"found_by"`
}

// SharedPart is one part of the fit, with its points and why.
type SharedPart struct {
	Key    string `json:"key"`
	Points int    `json:"points"`
	Why    string `json:"why"`
}

// SharedFound is a search that found a person, by its words, and when it
// last did.
type SharedFound struct {
	Search string    `json:"search"`
	At     time.Time `json:"at"`
}

// Share gives every person the way Report a Problem takes them along,
// in the order they were found. What it gives is copied under the lock,
// and the names are taken out after, since that reads every profile text
// and the window and a run would wait on it: 1.5 s for 1000 people of
// 8000 characters on a 4-core build runner.
func (s *Store) Share() []Shared {
	var out []Shared
	var names [][2]string
	now := s.now()
	s.Read(func(d *Data) { out, names = d.share(now) })
	for i := range out {
		clean := unnamed(names[i][0], names[i][1])
		sh := &out[i]
		sh.Headline, sh.Roles, sh.AgeReason, sh.Text, sh.Notes = clean(sh.Headline), clean(sh.Roles), clean(sh.AgeReason), clean(sh.Text), clean(sh.Notes)
		sh.StepsAgeReason = clean(sh.StepsAgeReason)
		if sh.Checks != nil {
			c := *sh.Checks
			c.AgeWhy, c.Unknown = clean(c.AgeWhy), nil
			sh.Checks = &c
		}
		sh.Draft, sh.VerdictWhy = clean(sh.Draft), clean(sh.VerdictWhy)
		for j := range sh.Signals {
			sh.Signals[j].Label, sh.Signals[j].Passage = clean(sh.Signals[j].Label), clean(sh.Signals[j].Passage)
		}
		for j := range sh.FitParts {
			sh.FitParts[j].Why = clean(sh.FitParts[j].Why)
		}
	}
	return out
}

// share copies every person as Shared, names and all, with each one's
// name and handle beside it for Share to take out.
func (d *Data) share(now time.Time) ([]Shared, [][2]string) {
	hidden := d.Hidden()
	out := make([]Shared, 0, len(d.People))
	names := make([][2]string, 0, len(d.People))
	for _, p := range d.People {
		l := p.LinkedIn
		s := Shared{
			ID: p.ID, Headline: p.Headline, City: p.City, Roles: l.Roles,
			LastActive: when(l.LastActive),
			Score:      p.Score, Rubric: p.Rubric, Signals: append(make([]Signal, 0, len(p.Signals)), p.Signals...),
			Connected: p.Connected, ConnectedAt: when(p.ConnectedAt), Review: l.Review, HiddenBy: hidden[p.ID],
			SnoozedUntil: when(p.SnoozedUntil),
			ConnectedFit: p.ConnectedFit, ConnectedPlace: p.ConnectedPlace,
			Text: l.Text, TextAt: when(l.TextAt), Notes: p.Notes, Draft: p.Draft, HasDraft: p.Draft != "",
			FirstSeen: p.FirstSeen, FoundBy: make([]SharedFound, 0, len(p.FoundBy)),
		}
		if j := p.Judgement; j != nil {
			s.Verdict, s.VerdictWhy, s.Checks = j.Verdict, j.Why, j.Checks
			s.Judged = max(len(j.Each), 1)
		}
		s.BornAbout, s.AgeReason = p.Born()
		if s.AgeReason != l.AgeReason {
			s.StepsBornAbout, s.StepsAgeReason = l.BornAbout, l.AgeReason
		}
		s.JudgingRejected, s.RejectedBecause = JudgingRejected(p), AutoRejectedBecause(p)
		fit, parts := d.Fit(p, now)
		s.Fit, s.FitParts, s.LastWrote, s.Wrote = fit, make([]SharedPart, 0, len(parts)), when(l.LastWrote), l.Wrote
		for _, pt := range parts {
			s.FitParts = append(s.FitParts, SharedPart{Key: pt.Key, Points: pt.Points, Why: pt.Why})
			if pt.Key == "active" && s.Checks != nil {
				s.NoPostLately = rubric.NoPostLately(s.Checks.TellsStory, pt.Points)
			}
		}
		for _, f := range p.FoundBy {
			if search := d.Search(f.SearchID); search != nil {
				s.FoundBy = append(s.FoundBy, SharedFound{Search: search.Query, At: f.At})
			}
		}
		out = append(out, s)
		names = append(names, [2]string{p.Name, l.Handle})
	}
	return out, names
}

// SharedSearch is one search as a report with People on takes it along,
// so Claude writes a round from the searches as they are, issue #68: its
// words, whether it runs, where it came from, and how many people it
// found and Tim connected with. Never its notes.
type SharedSearch struct {
	Query     string     `json:"query"`
	Status    string     `json:"status"`
	From      string     `json:"from,omitempty"`
	Round     int        `json:"round,omitempty"`
	People    int        `json:"people"`
	Connected int        `json:"connected"`
	LastRun   *time.Time `json:"last_run,omitempty"`
}

// SharedRounds are the rounds and the points of the fit as a report with
// People on takes them along, so the next round builds on what is in
// place: its number, the points now and every round, taken back or not.
type SharedRounds struct {
	Points rubric.Points `json:"points"`
	// PointsAtStart says no round changed the points, or Tim set them
	// back to the start since.
	PointsAtStart bool    `json:"points_at_start"`
	Rounds        []Round `json:"rounds"`
}

// ShareTuning gives the searches and the rounds as a report takes them
// along. Neither names a person. What a newer build saved in them stays
// here, as for Share, since this build cannot tell what it says.
func (s *Store) ShareTuning() ([]SharedSearch, SharedRounds) {
	var searches []SharedSearch
	var rounds SharedRounds
	s.Read(func(d *Data) {
		found := map[int64][2]int{}
		for _, p := range d.People {
			for _, f := range p.FoundBy {
				n := found[f.SearchID]
				n[0]++
				if p.Connected {
					n[1]++
				}
				found[f.SearchID] = n
			}
		}
		searches = make([]SharedSearch, 0, len(d.Searches))
		for _, x := range d.Searches {
			n := found[x.ID]
			searches = append(searches, SharedSearch{Query: x.Query, Status: x.Status, From: x.From, Round: x.Round, People: n[0], Connected: n[1], LastRun: when(x.LastRun)})
		}
		points := d.pointsNow()
		points.Unknown = nil
		rounds = SharedRounds{Points: points, PointsAtStart: d.Points == nil, Rounds: make([]Round, 0, len(d.Rounds))}
		for _, r := range d.Rounds {
			c := *r
			c.Added, c.Paused, c.Points = slices.Clone(r.Added), slices.Clone(r.Paused), slices.Clone(r.Points)
			if r.PointsBefore != nil {
				pt := r.PointsBefore.Copy()
				pt.Unknown, c.PointsBefore = nil, &pt
			}
			if r.PointsAfter != nil {
				pt := r.PointsAfter.Copy()
				pt.Unknown, c.PointsAfter = nil, &pt
			}
			c.Unknown = nil
			for i := range c.Points {
				c.Points[i].Unknown = nil
			}
			rounds.Rounds = append(rounds.Rounds, c)
		}
	})
	return searches, rounds
}

func when(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// links are the addresses in a text, like the link to each post in the
// activity of a profile text, which lead to the person. Each is written
// [link].
var links = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s)\]>"]+`)

// unnamed gives what takes a person's own name out of a text, as the
// app has it: each word of the name of three letters or more that starts
// with a capital, and the profile's handle whole, are written [name]
// wherever they stand as a word of their own, in any case, also with an
// s after them, "Annas Studio", and in the letters of a keyboard without
// umlauts, "Mueller" for "Müller". A business named after its owner,
// "Studio Lea Probe", so leaves no name behind in the roles or a
// passage. Every link is taken out too, see links. Other people's names
// in a text go along, as Tim accepted.
//
// "von" and "der" in "Anna von der Heide" stay, since they are words of
// every German text. A surname that is a word too, like Koch, is taken
// out everywhere, since a name left in is worse than a word lost. The
// words of a handle are not taken one by one, since one like yoga-mit-lea
// would take out "yoga" and "mit" everywhere.
func unnamed(name, handle string) func(string) string {
	var words []string
	add := func(w string) {
		if w = strings.ToLower(w); !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	if len([]rune(handle)) >= 3 {
		add(handle)
	}
	for _, w := range nameWords(name, false) {
		add(w)
	}
	if len(words) == 0 {
		return func(s string) string { return links.ReplaceAllString(s, "[link]") }
	}
	// Longest first, so a longer word is never cut by a shorter one.
	slices.SortFunc(words, func(a, b string) int { return len(b) - len(a) })
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	// A word of letters alone, with an s after it or not: no letter or
	// digit on either side.
	re := regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])(?:` + strings.Join(words, "|") + `)(s?)($|[^\p{L}\p{N}])`)
	return func(s string) string {
		s = links.ReplaceAllString(s, "[link]")
		// Twice, since two names next to each other share the space
		// between them and the first match takes it.
		for range 2 {
			s = re.ReplaceAllString(s, "${1}[name]${2}${3}")
		}
		return s
	}
}

// plain writes a name in the letters of a keyboard without umlauts.
var plain = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "Ä", "Ae", "Ö", "Oe", "Ü", "Ue", "ß", "ss", "é", "e", "è", "e")

// nameWords are the words of a person's name that are taken out of a
// text, in lower case, each also in the letters of a keyboard without
// umlauts. What a report takes along loses each word of three letters or
// more that starts with a capital, so "von" and "der" in "Anna von der
// Heide" stay. The app's log loses every word of two letters or more,
// whatever its case, but those particles, since Exa may give a name as
// "lea probe" or "Bo Li", and a word lost from the log costs little.
func nameWords(name string, log bool) []string {
	var out []string
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) }) {
		n, upper := len([]rune(w)), unicode.IsUpper([]rune(w)[0])
		lower := strings.ToLower(w)
		if log && (n < 2 || particles[lower]) || !log && (n < 3 || !upper) {
			continue
		}
		out = append(out, lower, strings.ToLower(plain.Replace(w)))
	}
	return out
}

// particles are the small words of names that are words of every text,
// which no name takes out of the log.
var particles = map[string]bool{
	"von": true, "vom": true, "van": true, "der": true, "den": true, "de": true, "del": true, "da": true, "di": true,
	"du": true, "la": true, "le": true, "zu": true, "zum": true, "zur": true, "ten": true, "ter": true, "y": true,
}

// Unnamed gives what takes every person's own name out of a line of the
// app's log: each word of a name, see nameWords, in any case, also with
// an s after it, and every profile's handle whole, are written [name]. The
// window marks what shows a person's words, but a tooltip outside that
// mark once carried the name of the person a run read, so the Go side
// holds the rule too, issue #104. Links stay, since the log names the
// app's own addresses, and a profile link loses its handle.
//
// It reads the names as they are when it is called, so a person found
// later is taken out by the next call. Only the names are copied under
// the store's lock, and what takes them out is made after it is let go,
// as Share does. That costs about half a millisecond for a thousand
// people, once for a click or a batch of the window's lines.
func (s *Store) Unnamed() func(string) string {
	var names, handleList []string
	s.Read(func(d *Data) {
		names = make([]string, 0, len(d.People))
		handleList = make([]string, 0, len(d.People))
		for _, p := range d.People {
			names = append(names, p.Name)
			handleList = append(handleList, p.LinkedIn.Handle)
		}
	})
	words := map[string]bool{}
	handles := map[string]bool{}
	for i, name := range names {
		if h := strings.ToLower(handleList[i]); len([]rune(h)) >= 3 {
			handles[h] = true
		}
		for _, w := range nameWords(name, true) {
			words[w] = true
		}
	}
	if len(words) == 0 && len(handles) == 0 {
		return func(s string) string { return s }
	}
	// A handle is letters, digits and dashes, so such a run is taken
	// whole when it is one, and else word by word.
	handle := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '%'
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return func(s string) string {
		var b strings.Builder
		runs(s, handle, func(run string, in bool) {
			if !in {
				b.WriteString(run)
				return
			}
			if handles[strings.ToLower(run)] {
				b.WriteString("[name]")
				return
			}
			runs(run, word, func(w string, in bool) {
				lower := strings.ToLower(w)
				switch {
				case !in:
					b.WriteString(w)
				case words[lower]:
					b.WriteString("[name]")
				// An s after a word of two letters makes words like "als"
				// of "Al", so only longer ones take it.
				case strings.HasSuffix(lower, "s") && len([]rune(lower)) > 3 && words[lower[:len(lower)-1]]:
					b.WriteString("[name]s")
				default:
					b.WriteString(w)
				}
			})
		})
		return b.String()
	}
}

// runs hands each longest run of a text whose letters are all in, or
// all not in, to each, in order, so the runs put together are the text.
func runs(s string, in func(rune) bool, each func(run string, in bool)) {
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		was, j := in(r), i+n
		for j < len(s) {
			r, n := utf8.DecodeRuneInString(s[j:])
			if in(r) != was {
				break
			}
			j += n
		}
		each(s[i:j], was)
		i = j
	}
}
