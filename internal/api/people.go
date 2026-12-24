package api

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/rubric"
	"github.com/timmrkz/speakertrail/internal/store"
)

type Profile struct {
	ID       int64  `json:"id"`
	Platform string `json:"platform"`
	URL      string `json:"url"`
	Review   Review `json:"review"`
}

// review is how Tim reviewed a profile: open, confirmed or rejected.
type Review string

// What a profile's review can be.
const (
	reviewOpen      Review = "open"
	reviewConfirmed Review = "confirmed"
	reviewRejected  Review = "rejected"
)

// reviews are what a profile's review can be.
var reviews = []Review{reviewOpen, reviewConfirmed, reviewRejected}

type LinkedInFacts struct {
	// URL is the profile, null with the rest once it is rejected. The
	// LinkedIn button takes its link from Profiles, so it stays.
	URL       string `json:"url"`
	BornAbout *int   `json:"born_about"`
	// Age is about how old they are now, from BornAbout, as the fit
	// counts it, null when not known (#109).
	Age       *int   `json:"age"`
	AgeReason string `json:"age_reason"`
	// AgeFromModel says the age is the language model's estimate, see
	// store.Person.AgeFromModel.
	AgeFromModel bool `json:"age_from_model"`
	// AgeAtLeast says the profile shows only how old they are at least,
	// see rubric.OnlyYounger.
	AgeAtLeast bool       `json:"age_at_least"`
	Roles      string     `json:"roles"`
	LastActive *time.Time `json:"last_active"`
}

// Person is a person in the list.
type Person struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	KnownAs   string    `json:"known_as"`
	Headline  string    `json:"headline"`
	City      string    `json:"city"`
	Fit       string    `json:"fit"`
	FirstSeen time.Time `json:"first_seen"`
	// RunID is the run that brought them in, by a search or by a link,
	// or 0. People marks whom the going run or the one that just ended
	// brought, by its id (#109).
	RunID int64 `json:"run_id"`
	// FitScore is the fit from 0 to 100, see store.Data.Fit.
	FitScore int `json:"fit_score"`
	// FitLevel is how good that fit is, strong, fair or weak, which the
	// badge in the list is coloured by, see rubric.LevelOf.
	FitLevel       rubric.Level   `json:"fit_level"`
	Connected      bool           `json:"connected"`
	Signals        []store.Signal `json:"signals"`
	Appearances    int            `json:"appearances"`
	NextAppearance any            `json:"next_appearance"`
	Profiles       []Profile      `json:"profiles"`
	Activity       any            `json:"activity"`
	LinkedIn       *LinkedInFacts `json:"linkedin"`
	// Read says where the profile of someone added from a link stands:
	// reading now, waiting its turn in the run, next for a run that
	// reads it later, not_indexed when Exa's index does not hold it yet,
	// failed when the last read failed, or empty once read. ReadSince is
	// when the read began, and ReadMS about how long one takes, measured
	// from the last reads, so the row can fill as it goes.
	Read      string     `json:"read"`
	ReadSince *time.Time `json:"read_since"`
	ReadMS    *int64     `json:"read_ms"`
	ReadError string     `json:"read_error,omitempty"`
	// SnoozedUntil is when someone Tim snoozed comes back, null unless
	// they wait under Snoozed now. Back says their snooze ended in the
	// last week, see store.Person.BackFromSnooze, and BackFromRejected
	// that the app or the language model opened them again in the last
	// week, see store.Person.BackFromRejected.
	SnoozedUntil     *time.Time `json:"snoozed_until"`
	Back             bool       `json:"back"`
	BackFromRejected bool       `json:"back_from_rejected"`
	// Judgement is the language model's verdict on them and why, null
	// until it judged them. Why is the model's, untrusted, and shown as
	// text.
	Judgement *Judgement `json:"judgement"`
	// NotJudged says the person is open but the language model cannot
	// judge them, since the app has no profile text of them, until a
	// search finds them again or Tim pastes their page, see
	// store.NotJudged. The row says Not judged, so a row without a
	// verdict is never left unexplained (Tim, 4 December 2026).
	NotJudged bool `json:"not_judged"`
	// RejectedBecause says why the app rejected them, for an age over 40
	// or a fit of 15 or less, like "Likely 45, over 40", empty unless it
	// holds, see store.Data.CutLongTail.
	RejectedBecause string `json:"rejected_because,omitempty"`
	// Day is how many whole days of 24 hours ago they came in, 0 for the
	// last 24 hours, see store.Day. It is set under New without words
	// alone, where People draws a line between one day and the next.
	Day *int `json:"day,omitempty"`
	// Match is the passage of Tim's notes or the profile where a word of
	// the search was found, when name, work and city do not show it, see
	// store.MatchOf. Only in the list, and only with words.
	Match *store.Match `json:"match,omitempty"`
}

type Judgement struct {
	// Verdict is ask, maybe or no, and Label what the window calls it.
	Verdict string `json:"verdict"`
	Label   string `json:"label"`
	Why     string `json:"why"`
	// Rejected says the language model or the app rejected them, and Tim
	// has not taken it back, see the person's rejected_because.
	Rejected bool `json:"rejected"`
	// Times is how many judgements the verdict comes from, see
	// store.Together.
	Times int `json:"times"`
}

// judgementOf is the judgement on p as the window shows it, with the
// verdict as it counts now.
func judgementOf(p *store.Person, verdict string) *Judgement {
	j := p.Judgement
	if j == nil {
		return nil
	}
	return &Judgement{Verdict: verdict, Label: verdicts[verdict], Why: j.Why, Rejected: store.JudgingRejected(p), Times: max(len(j.Each), 1)}
}

// snooze says whether the person is snoozed or back from a snooze, as
// of now.
func (out *Person) snooze(p *store.Person, now time.Time) {
	if p.Snoozed(now) {
		out.SnoozedUntil = ptrTime(p.SnoozedUntil)
	}
	out.Back, out.BackFromRejected = p.BackFromSnooze(now), p.BackFromRejected(now)
}

type Sighting struct {
	SourceID  int64     `json:"source_id"`
	Source    string    `json:"source"`
	CheckedAt time.Time `json:"checked_at"`
}

// PersonDetail is a person on their sheet.
type PersonDetail struct {
	Person
	Appearances  []any      `json:"appearances"`
	Notes        string     `json:"notes"`
	FitEvidence  string     `json:"fit_evidence"`
	Affiliations []any      `json:"affiliations"`
	Sightings    []Sighting `json:"sightings"`
	// Draft is the first message to them, as the language model wrote it
	// at DraftedAt and as Tim changed it since, empty before the first.
	Draft     string     `json:"draft"`
	DraftedAt *time.Time `json:"drafted_at"`
	// ProfileReadAt is when Exa's index gave the profile text a draft is
	// written from, nil while the app has none and a draft reads it first.
	ProfileReadAt *time.Time `json:"profile_read_at"`
	// FitParts are what the fit adds up, each with its points and why.
	FitParts []FitPart `json:"fit_parts"`
}

type FitPart struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Points int    `json:"points"`
	Why    string `json:"why"`
	// Mark is "for", "against" or "neither", which colours the part's
	// name.
	Mark string `json:"mark"`
	// Lines are what the part shows once Fit is opened: the signals of
	// Who they are with their passages, or for the other parts their why.
	Lines []FitLine `json:"lines"`
}

// FitLine is one line under a part of the fit. It says in its own words
// what speaks against someone, since nothing marks it.
type FitLine struct {
	Text    string `json:"text"`
	Passage string `json:"passage"`
	FoundIn string `json:"found_in"`
}

// verdicts are what the window calls a verdict of the language model.
var verdicts = map[string]string{store.Ask: "Worth asking", store.Maybe: "Maybe", store.No: "Not for the podcast"}

// fitParts gives the parts of a fit with the lines under each, so the
// person shows one list: every signal under the part it belongs to, see
// rubric.PartOf. A signal under Active lately or Younger says what the
// part's why says, so only Who they are shows its signals.
//
// verdict is the model's verdict as it counts now, store.Data.VerdictOf.
// posted says some post of their own is known, however old, so the line
// on Talks about what they built says why it counts as no.
func fitParts(parts []rubric.Part, signals []store.Signal, judgement *store.Judgement, verdict string, posted bool) []FitPart {
	marks := map[int]string{1: "for", 0: "neither", -1: "against"}
	out := make([]FitPart, 0, len(parts))
	active := 0
	for _, pt := range parts {
		if pt.Key == "active" {
			active = pt.Points
		}
	}
	for _, pt := range parts {
		f := FitPart{Key: pt.Key, Label: pt.Label, Points: pt.Points, Why: pt.Why, Mark: marks[pt.Mark], Lines: []FitLine{}}
		if pt.Key == "who" && judgement != nil {
			// The verdict is the whole part, so the signals, which no
			// longer count, are not listed under it.
			// Why is the model's own sentence, not a passage of the
			// profile, so it is the line itself, never shown as a quote.
			// Folded, the part shows its why alone, so that says the
			// verdict too.
			f.Why = verdicts[verdict] + ": " + judgement.Why
			f.Lines = append(f.Lines, FitLine{Text: f.Why, FoundIn: "Judged by the language model on this Mac"})
			f.Lines = append(f.Lines, checkLines(judgement.Checks, active, posted)...)
		}
		if pt.Key == "who" && judgement == nil {
			for _, s := range signals {
				if rubric.PartOf(s.Key) == "who" {
					text := s.Label
					if !s.For {
						text += ", against"
					}
					f.Lines = append(f.Lines, FitLine{Text: text, Passage: s.Passage, FoundIn: s.FoundIn})
				}
			}
		}
		if len(f.Lines) == 0 {
			f.Lines = append(f.Lines, FitLine{Text: pt.Why})
		}
		out = append(out, f)
	}
	return out
}

// checkLines are the model's answers to the five questions as they count,
// one line each, labelled as store.Questions says, so Tim sees what the
// verdict and the points come from. Talks about what they built counts as
// no while Active lately gives no points, active, as rubric.NoPostLately
// decides for the points too. A judgement from before the questions has
// none.
func checkLines(c *store.Checks, active int, posted bool) []FitLine {
	if c == nil {
		return nil
	}
	const found = "Answered by the language model on this Mac"
	var out []FitLine
	if c.Excluded {
		out = append(out, FitLine{Text: "Among those the brief rules out", FoundIn: found})
	}
	for i, a := range c.Answers() {
		if a == "" {
			// A question asked only since this judgement, so it has no
			// answer and counts nothing until it is judged again.
			continue
		}
		label := store.Questions[i].Label
		l := FitLine{Text: label + ", not clear", FoundIn: found}
		switch a {
		case store.Yes:
			l.Text = label
		case store.No:
			l.Text = label + ", no"
		}
		if i == 3 && rubric.NoPostLately(a, active) {
			l.Text, l.FoundIn = label+", but no post of their own known", "Only a post of their own counts, and none is known"
			if posted {
				l.Text, l.FoundIn = label+", but no post of their own lately", "Their last post of their own is too old to count in Active lately"
			}
		}
		out = append(out, l)
	}
	return out
}

// listPerson gives a person as the list shows them, with their fit.
func listPerson(p *store.Person, fit int, verdict string, now time.Time) Person {
	out := Person{
		ID: p.ID, Name: p.Name, Headline: p.Headline, City: p.City, Fit: "other", FirstSeen: p.FirstSeen, RunID: p.FirstRunID,
		FitScore: fit, FitLevel: rubric.LevelOf(fit), Connected: p.Connected, Signals: p.Signals, Profiles: []Profile{},
	}
	if out.Signals == nil {
		out.Signals = []store.Signal{}
	}
	out.Judgement = judgementOf(p, verdict)
	out.RejectedBecause = store.AutoRejectedBecause(p)
	if l := p.LinkedIn; l.URL != "" {
		// A person has one profile, so it goes by the person's id.
		// Whom the language model rejected shows rejected, and opening
		// the profile takes that back, see store.Data.Reviewed.
		r := Review(l.Review)
		if store.JudgingRejected(p) {
			r = "rejected"
		}
		out.Profiles = append(out.Profiles, Profile{ID: p.ID, Platform: "linkedin", URL: l.URL, Review: r})
		if !p.Rejected() {
			born, why := p.Born()
			lj := &LinkedInFacts{URL: l.URL, AgeReason: why, AgeFromModel: p.AgeFromModel(), AgeAtLeast: rubric.OnlyYounger(why), Roles: l.Roles, LastActive: ptrTime(l.LastActive)}
			if born != 0 {
				age := rubric.Age(born, now)
				lj.BornAbout, lj.Age = &born, &age
			}
			out.LinkedIn = lj
		}
	}
	return out
}

// reads is where the reads of the going run stand, see Person.Read.
type reads struct {
	reading map[int64]time.Time
	waiting []int64
	ms      *int64
}

// readsNow is whose profiles the engine reads and whose wait, as it said
// before the store was read, with how long a read takes, measured from
// the last ones. The engine is asked first and never inside Store.Read,
// since Engine.Add holds its own lock while it updates the store.
func readsNow(d *store.Data, reading map[int64]time.Time, waiting []int64) reads {
	out := reads{reading: reading, waiting: waiting}
	var total, n int64
	for i := len(d.Runs) - 1; i >= 0 && n < recentChecks; i-- {
		for j := len(d.Runs[i].Reads) - 1; j >= 0 && n < recentChecks; j-- {
			total += d.Runs[i].Reads[j].DurationMS
			n++
		}
	}
	if n > 0 {
		ms := total / n
		out.ms = &ms
	}
	return out
}

// mark says where a person's profile read stands.
func (r reads) mark(p *store.Person, out *Person) {
	out.ReadError = p.ReadError
	if since, ok := r.reading[p.ID]; ok {
		out.Read, out.ReadSince, out.ReadMS = "reading", ptrTime(since), r.ms
		return
	}
	switch {
	case slices.Contains(r.waiting, p.ID):
		out.Read = "waiting"
	case p.ToRead:
		out.Read = "next"
	case p.ReadError == engine.NotIndexed:
		out.Read = "not_indexed"
	case p.ReadError != "":
		out.Read = "failed"
	}
}

func detailPerson(d *store.Data, p *store.Person, now time.Time) PersonDetail {
	fit, parts := d.Fit(p, now)
	verdict := d.VerdictOf(p, now)
	out := PersonDetail{Person: listPerson(p, fit, verdict, now), Appearances: []any{}, Affiliations: []any{},
		Notes: p.Notes, FitEvidence: p.Evidence, Sightings: []Sighting{},
		Draft: p.Draft, DraftedAt: ptrTime(p.DraftedAt)}
	if p.LinkedIn.Text != "" {
		out.ProfileReadAt = ptrTime(p.LinkedIn.TextAt)
	}
	out.FitParts = fitParts(parts, p.Signals, p.Judgement, verdict, !p.LinkedIn.LastWrote.IsZero())
	out.NotJudged = store.NotJudged(p, now, d.Hidden())
	out.snooze(p, now)
	for _, s := range p.FoundBy {
		name := "a search since removed"
		if search := d.Search(s.SearchID); search != nil {
			name = search.Query
		}
		out.Sightings = append(out.Sightings, Sighting{SourceID: s.SearchID, Source: name, CheckedAt: s.At})
	}
	slices.SortFunc(out.Sightings, func(a, b Sighting) int { return b.CheckedAt.Compare(a.CheckedAt) })
	return out
}

// JudgeCount is whom Judge on People judges on the list People shows, so
// the window says the count Go decides. List is new or rejected, the list
// it goes down, see store.JudgeListOf. Total is how many it judges, First
// how many of them for the first time on this brief and text. Tim, 8
// December 2026, of 191 with 92 under New: "So where does the one hundred
// ninety one come from?"
type JudgeCount struct {
	List  store.Filter `json:"list"`
	Total int          `json:"total"`
	First int          `json:"first"`
}

// LinksFound is what a search for links holds: how many profiles are new
// to the app, who is here already, by id, and how many other links,
// like a company page.
type LinksFound struct {
	New   int     `json:"new"`
	Here  []int64 `json:"here"`
	Other int     `json:"other"`
	// Act is what Run turns into: add for profiles new to the app, open
	// for the one person a link leads to who is here, none for links that
	// add nobody, see actOf.
	Act LinkAct `json:"act"`
}

// LinkAct is what Run turns into for links: add, open or none.
type LinkAct string

const (
	actAdd  LinkAct = "add"
	actOpen LinkAct = "open"
	actNone LinkAct = "none"
)

// actOf is what adding links does, the same for the search that holds
// them and for Add.
func actOf(isNew int, here []int64, other int) LinkAct {
	switch {
	case isNew > 0:
		return actAdd
	case len(here) == 1 && other == 0:
		return actOpen
	}
	return actNone
}

// PeopleList is the list People shows.
type PeopleList struct {
	People []Person `json:"people"`
	// Counts are how many people each list holds, by its filter.
	Counts map[store.Filter]int `json:"counts"`
	// Links is set when the search holds links, see LinksFound. The
	// people are then whom the links lead to, under any filter.
	Links *LinksFound `json:"links"`
	// Judge is whom Judge on People judges on the list shown, see
	// JudgeCount.
	Judge JudgeCount `json:"judge"`
	// Filter is the filter the people are of: the one asked for, or
	// with first the first that has someone, see store.ShowPeople.
	Filter store.Filter `json:"filter"`
}

// PeopleQuery is what People asks for, see docs/api.md: the words of the
// search, the filter, and with words, first, the first filter that has
// someone when filter has nobody.
type PeopleQuery struct {
	Q      string       `json:"q,omitempty"`
	Filter store.Filter `json:"filter,omitempty"`
	First  bool         `json:"first,omitempty"`
}

// People is the people People shows, see store.ShowPeople.
func (a *API) People(q PeopleQuery) (PeopleList, error) {
	var out PeopleList
	var err error
	profiles, other := engine.Links(q.Q)
	reading, waiting := a.Engine.Reading()
	a.Store.Read(func(d *store.Data) {
		var people []*store.Person
		now := a.Store.Now()
		words := q.Q
		if len(profiles) > 0 || other > 0 {
			words = ""
		}
		people, out.Counts, out.Filter, err = d.ShowPeople(store.PeopleQuery{Q: words, Filter: q.Filter, Now: now,
			First: q.First})
		out.Judge.List = store.JudgeListOf(out.Filter)
		out.Judge.Total, out.Judge.First = d.JudgeCount(out.Filter, now)
		if len(profiles) > 0 || other > 0 {
			out.Links = &LinksFound{Here: []int64{}, Other: other}
			people = people[:0]
			for _, link := range profiles {
				if p := d.PersonByProfile(link); p != nil {
					out.Links.Here = append(out.Links.Here, p.ID)
					people = append(people, p)
				} else {
					out.Links.New++
				}
			}
			out.Links.Act = actOf(out.Links.New, out.Links.Here, other)
		}
		rs := readsNow(d, reading, waiting)
		out.People = make([]Person, 0, len(people))
		fitOf := d.Fitter(now)
		hidden := d.Hidden()
		for _, p := range people {
			pj := listPerson(p, fitOf(p), d.VerdictOf(p, now), now)
			pj.NotJudged = store.NotJudged(p, now, hidden)
			rs.mark(p, &pj)
			pj.snooze(p, now)
			if words != "" {
				pj.Match = store.MatchOf(p, words)
			} else if out.Filter == "new" && out.Links == nil {
				day := store.Day(p, now)
				pj.Day = &day
			}
			out.People = append(out.People, pj)
		}
	})
	if err != nil {
		return PeopleList{}, refused(err.Error())
	}
	for _, f := range store.Filters {
		out.Counts[f] += 0
	}
	return out, nil
}

// Added is what came of adding links, AddPeople.
type Added struct {
	engine.Added
	// Open is the person for People to open: the one the links lead
	// to who was here already, when they add nobody new, or the one
	// they add, when they lead to nobody else (#115).
	Open int64 `json:"open,omitempty"`
	// Wait says why the profiles wait for the next run, like a missing
	// Exa key.
	Wait string `json:"wait,omitempty"`
	// Drafting says the first message to the one person the links
	// lead to is being drafted, see draft.Drafter.Linked.
	Drafting bool `json:"drafting"`
}

// AddPeople adds the people behind the LinkedIn links in a text, as
// connected, and has a run read their profiles. Without a key or budget
// they are added all the same, and wait says why their profiles wait
// for the next run.
func (a *API) AddPeople(text string) (Added, error) {
	// Where Undo stood, so the draft the links start becomes part of their step.
	mark := a.Store.Mark()
	added, err := a.Engine.Add(text)
	out := Added{Added: added}
	if actOf(len(added.New), added.Here, added.Other) == "open" {
		out.Open = added.Here[0]
	}
	if len(added.New) == 1 && len(added.Here) == 0 && added.Other == 0 {
		out.Open = added.New[0]
	}
	switch {
	case errors.Is(err, engine.ErrNoLinks), errors.Is(err, engine.ErrClosed):
		return Added{}, refused(capital(err.Error()))
	case errors.Is(err, engine.ErrNoKey), errors.Is(err, engine.ErrUnread), errors.Is(err, engine.ErrNoBudget):
		out.Wait = capital(err.Error())
	case err != nil:
		return Added{}, a.failed(err)
	}
	// The one person the links lead to is open, and their first message
	// is what Tim does next, so it starts now, as a pasted page's does,
	// when they have none yet, also when they were here already (Tim, 2
	// December 2026). Its draft reads the profile the run reads, see
	// draft.Drafter.Await. Without the Exa key or budget a profile still
	// to read waits for the next run, so no draft starts, and without a
	// model the person page says why.
	if out.Open != 0 && a.Drafter != nil && (out.Wait == "" || a.hasProfile(out.Open)) {
		_, out.Drafting = a.Drafter.Linked(out.Open, mark)
	}
	return out, nil
}

// hasProfile says the app has the profile text of person id, which a
// draft is written from without asking Exa.
func (a *API) hasProfile(id int64) bool {
	has := false
	a.Store.Read(func(d *store.Data) {
		if p := d.Person(id); p != nil {
			has = p.LinkedIn.Text != ""
		}
	})
	return has
}

// Person is everything the app knows about person id.
func (a *API) Person(id int64) (PersonDetail, error) {
	if out := a.detail(id); out != nil {
		return *out, nil
	}
	return PersonDetail{}, notFound()
}

// detail is everything the app knows about one person, nil for nobody.
func (a *API) detail(id int64) *PersonDetail {
	var out *PersonDetail
	reading, waiting := a.Engine.Reading()
	a.Store.Read(func(d *store.Data) {
		if p := d.Person(id); p != nil {
			v := detailPerson(d, p, a.Store.Now())
			readsNow(d, reading, waiting).mark(p, &v.Person)
			out = &v
		}
	})
	return out
}

// pasteProfile keeps a LinkedIn page Tim copied in his browser as
// person id's profile, see engine.Paste. Undo in the Edit menu takes it
// back.
func (a *API) pasteProfile(id int64, text string) (PastedProfile, error) {
	return a.paste(a.Store.Mark(), id, text, nil, false)
}

// PastePage keeps a LinkedIn page Tim pasted anywhere on People as the
// profile of the person it belongs to, see engine.Whose. links are the
// links in the page's HTML, open the person open, or 0.
func (a *API) PastePage(ctx context.Context, text string, links []string, open int64) (PastedProfile, error) {
	// Where Undo stood, so the draft the page starts becomes part of its step, the
	// paste or adding them.
	mark := a.Store.Mark()
	id, err := a.Engine.Whose(text, links, open)
	added := false
	// Someone new is added from the page, as a link adds them.
	if errors.Is(err, engine.ErrNobodyPasted) {
		id, added, err = a.Engine.AddPage(ctx, text, links)
	}
	switch {
	case errors.Is(err, engine.ErrNothingPasted), errors.Is(err, engine.ErrManyPasted), errors.Is(err, engine.ErrNoBudget),
		errors.Is(err, engine.ErrNoPageLink), errors.Is(err, engine.ErrNoPageName):
		return PastedProfile{}, refused(capital(err.Error()))
	case err != nil:
		return PastedProfile{}, a.failed(err)
	}
	return a.paste(mark, id, text, links, added)
}

// paste keeps text as the profile of person id, and answers with the
// person, whether the name on the page is the one in their link,
// whether the first message is being drafted from it, see
// draft.Drafter.Pasted, and whether the page added them. The paste is a
// step Undo in the Edit menu takes back, unless it added them: Undo on
// the toast takes them out again, as for a link. mark is
// store.Store.Mark from before, so the draft becomes part of the step.
func (a *API) paste(mark, id int64, text string, links []string, added bool) (PastedProfile, error) {
	named, err := a.Engine.Paste(id, text, links, added)
	switch {
	case errors.Is(err, store.ErrNoPerson):
		return PastedProfile{}, notFound()
	case errors.Is(err, engine.ErrNothingPasted):
		return PastedProfile{}, refused(capital(err.Error()))
	case err != nil:
		return PastedProfile{}, a.failed(err)
	}
	drafting := false
	if a.Drafter != nil {
		_, drafting = a.Drafter.Pasted(id, mark)
	}
	a.judgePasted(id)
	out := a.detail(id)
	if out == nil {
		return PastedProfile{}, notFound()
	}
	return PastedProfile{*out, named, drafting, added}, nil
}

// PastedProfile is the answer to a paste: the person now, whether the page
// gave their name, whether the paste started their first message, and
// whether the page added them, someone new.
type PastedProfile struct {
	Person   PersonDetail `json:"person"`
	Named    bool         `json:"named"`
	Drafting bool         `json:"drafting"`
	Added    bool         `json:"added"`
}

// judgePasted has the language model judge whom Tim pasted the page of,
// as a run's people are judged, if they are open and not judged on this
// text, so a row that said Not judged gets its verdict. Without a model,
// or once the app is closing, nothing starts and the paste stands.
func (a *API) judgePasted(id int64) {
	if a.Judger == nil {
		return
	}
	judge := false
	now := a.Store.Now()
	a.Store.Read(func(d *store.Data) {
		p := d.Person(id)
		judge = p != nil && d.Judgeable(p, now, d.Hidden())
	})
	if judge {
		_, _ = a.Judger.Start("paste", []int64{id})
	}
}

// PersonPatch is what changes a person. What is left out stays.
type PersonPatch struct {
	Notes *string `json:"notes,omitempty"`
	// Connected is whether Tim connected with the person on LinkedIn.
	Connected *bool `json:"connected,omitempty"`
	// Draft is the first message as Tim changed it.
	Draft *string `json:"draft,omitempty"`
	// SnoozeMonths snoozes the person for 3, 6 or 12 months, and 0
	// brings them back now, see store.Person.Snooze.
	SnoozeMonths *int `json:"snooze_months,omitempty"`
}

// PatchPerson changes person id, and answers them as they are then.
func (a *API) PatchPerson(id int64, patch PersonPatch) (PersonDetail, error) {
	if err := a.edit(store.PersonThing(id), func(d *store.Data) error {
		p := d.Person(id)
		if p == nil {
			return errNotFound
		}
		now := a.Store.Now()
		if patch.Connected != nil {
			d.Connect(p, *patch.Connected, now)
		}
		if patch.SnoozeMonths != nil {
			if err := p.Snooze(*patch.SnoozeMonths, now); err != nil {
				return errBad{err}
			}
		}
		if patch.Notes != nil {
			p.Notes, p.UpdatedAt = *patch.Notes, now
		}
		if patch.Draft != nil {
			p.Draft, p.UpdatedAt = *patch.Draft, now
			// An emptied message was drafted at no time.
			if p.Draft == "" {
				p.DraftedAt = time.Time{}
			}
		}
		return nil
	}); err != nil {
		return PersonDetail{}, err
	}
	// Connecting with them drafts their first message, and taking it
	// back stops the draft (Tim, 4 December 2026). A draft that already
	// ended stays.
	if patch.Connected != nil && a.Drafter != nil {
		if *patch.Connected {
			_, _, _ = a.Drafter.Due(id)
		} else {
			_ = a.Drafter.Cancel(id)
		}
	}
	return a.Person(id)
}

// PatchProfile says whether person id's LinkedIn profile is their own,
// how being open, confirmed or rejected. A profile search finds people
// by their profile, so it is confirmed unless Tim says otherwise. A draft
// of someone whose profile Tim rejects stops, since they get none, and
// the next person's draft need not wait for it.
func (a *API) PatchProfile(id int64, how Review) error {
	if !slices.Contains(reviews, how) {
		return refused("review must be open, confirmed or rejected")
	}
	if err := a.edit(store.PersonThing(id), func(d *store.Data) error {
		p := d.Person(id)
		if p == nil || p.LinkedIn.URL == "" {
			return errNotFound
		}
		d.Reviewed(p, string(how), a.Store.Now())
		return nil
	}); err != nil {
		return err
	}
	if how == "rejected" && a.Drafter != nil {
		// A draft that already ended has nothing to stop.
		_ = a.Drafter.Cancel(id)
	}
	return nil
}
