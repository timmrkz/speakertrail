package store

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/timmrkz/speakertrail/internal/find"
	"github.com/timmrkz/speakertrail/internal/place"
	"github.com/timmrkz/speakertrail/internal/rubric"
)

// Found is a LinkedIn profile a profile search kept.
type Found struct {
	URL, Handle, Name, Headline, City string
	BornAbout                         int
	AgeReason, Roles                  string
	LastActive                        time.Time
	// Text is the whole profile as Exa's index has it, see LinkedIn.Text.
	Text string
}

// AddFound finds the person behind a profile, or adds them, with what the
// profile says now. The person is found by the link, or else by the
// name and work of someone here under another link, see samePerson. It
// reports whether they are new.
func (d *Data) AddFound(f Found, search *Search, runID int64, at time.Time) (*Person, bool) {
	p := d.PersonByProfile(f.URL)
	if p == nil {
		// Someone here under another link of theirs, see samePerson.
		if p = d.personLike(f.facts()); p != nil {
			d.KnownAs(p, f.URL)
		}
	}
	isNew := p == nil
	if isNew {
		p = &Person{
			ID: d.NewID(), Name: f.Name, FirstSeen: at, FirstRunID: runID,
			Evidence: "Found by the profile search " + search.Query,
			LinkedIn: LinkedIn{URL: f.URL, Handle: f.Handle, Review: "confirmed"},
		}
		d.People = append(d.People, p)
	}
	p.take(d, f, at)
	seen := false
	for i := range p.FoundBy {
		if p.FoundBy[i].SearchID == search.ID {
			p.FoundBy[i].At, seen = at, true
		}
	}
	if !seen {
		p.FoundBy = append(p.FoundBy, Sighting{SearchID: search.ID, At: at})
	}
	return p, isNew
}

// AddedByHand is how someone Tim added from a link was found.
const AddedByHand = "Added by hand"

// AddLink finds the person behind a LinkedIn profile link Tim added, or
// adds them, named by the handle in the link until a run reads their
// profile. Either way they are marked connected: Tim adds people he
// connected with. It reports whether they are new.
func (d *Data) AddLink(url, handle string, runID int64, at time.Time) (p *Person, isNew, connected bool) {
	p = d.PersonByProfile(url)
	isNew = p == nil
	if isNew {
		p = &Person{
			ID: d.NewID(), Name: handle, FirstSeen: at, FirstRunID: runID, Evidence: AddedByHand,
			LinkedIn: LinkedIn{URL: url, Handle: handle, Review: "confirmed"}, ToRead: true,
		}
		d.People = append(d.People, p)
	}
	// Someone added again whose profile Exa did not have, or could not
	// give, is asked for once more.
	if p.ReadError != "" {
		p.ToRead = true
	}
	connected = !p.Connected
	// No place: Tim connected on LinkedIn, not from the order of People.
	p.Connect(true, at)
	p.UpdatedAt = at
	return p, isNew, connected && !isNew
}

// readCutAgain marks once, for the next run, everyone whose profile text
// Exa cut. Builds before 27 November 2026 asked Exa for 8000 characters,
// and Exa writes the activity last, so a long career took all of it along
// and the person showed No activity on LinkedIn known (Tim's report of
// that day), or took its end, where Exa lists the likes, and the person
// showed an older Active lately. A read now keeps it, see
// search.AskedChars. It is marked once, so a profile that is long at
// Exa is not asked for at every start. A build before this one drops
// CutRead from the file, so after a switch to one and back they are
// read once more.
func (d *Data) readCutAgain() {
	if d.CutRead {
		return
	}
	d.CutRead = true
	for _, p := range d.People {
		if p.LinkedIn.URL != "" && cutByExa(p.LinkedIn.Text) {
			p.ToRead = true
		}
	}
}

// cutLength is how long a profile text from Exa is that was cut at the
// 8000 characters Exa was asked for: a little less, since the email
// addresses and phone numbers in it are taken out.
const cutLength = 7000

// cutByExa says a profile text is one Exa wrote, see fromExa, at least
// cutLength long.
func cutByExa(text string) bool {
	return fromExa(text) && utf8.RuneCountInString(text) >= cutLength
}

// AddPage adds someone from a LinkedIn page Tim pasted, under the link
// of their profile, named as the page names them, and connected when
// the page says so. Like someone added from a link, Undo takes them out
// again, see Store.Bring. The page is their profile, see Paste, so no
// run reads it. Someone here under that link already is given back.
func (d *Data) AddPage(url, name string, connected bool, at time.Time) (p *Person, isNew bool) {
	if p = d.PersonByProfile(url); p != nil {
		return p, false
	}
	p = &Person{
		ID: d.NewID(), Name: name, FirstSeen: at, Evidence: AddedByHand, UpdatedAt: at,
		LinkedIn: LinkedIn{URL: url, Handle: url[strings.LastIndex(url, "/")+1:], Review: "confirmed"},
	}
	p.Connect(connected, at)
	d.People = append(d.People, p)
	return p, true
}

// ErrNoPerson is an id nobody has.
var ErrNoPerson = errors.New("no such person")

// takeOut takes a person out of the app, for Undo of the step that
// brought them in, and leaves them out of the runs that had not read
// their profile yet. A run that read it keeps the read, which was paid
// for.
func (d *Data) takeOut(id int64) {
	i := slices.IndexFunc(d.People, func(p *Person) bool { return p.ID == id })
	if i < 0 {
		return
	}
	if d.People[i].LinkedIn.Text != "" {
		d.textsChanged = true
	}
	d.People = slices.Delete(d.People, i, i+1)
	for _, r := range d.Runs {
		if !slices.ContainsFunc(r.Reads, func(x Read) bool { return x.PersonID == id }) {
			r.Links = slices.DeleteFunc(r.Links, func(x int64) bool { return x == id })
		}
	}
}

// Pasted is a profile Tim pasted from his browser, or what a person was
// before, which Undo puts back.
type Pasted struct {
	Text     string `json:"text"`
	Name     string `json:"name"`
	Headline string `json:"headline"`
	City     string `json:"city"`
	// LastActive is the newest entry of Activity on the page, zero when
	// it lists none.
	LastActive time.Time `json:"last_active,omitzero"`
}

// Paste keeps a profile page Tim copied in his browser as a person's
// profile, for when Exa's index has none, so a first message can be
// written from it. Their name, headline and city become the page's, a
// name only when it gives one. Nobody reads their profile from Exa then.
// An empty text takes the profile away again, and someone Tim added from
// a link waits for the next run to read it from Exa. When they were last
// active is the page's, unless Exa knew of something newer.
func (d *Data) Paste(p *Person, f Pasted, at time.Time) {
	d.SetProfileText(p, f.Text, at)
	if f.Name != "" {
		p.Name = f.Name
	}
	if f.LastActive.After(p.LinkedIn.LastActive) {
		p.LinkedIn.LastActive = f.LastActive
	}
	p.Headline, p.LinkedIn.Headline, p.City = f.Headline, f.Headline, f.City
	p.UpdatedAt = at
	p.ToRead, p.ReadError = f.Text == "" && p.Evidence == AddedByHand, ""
}

// ReadLink fills in someone Tim added from a link with what their profile
// says, the name too.
func (d *Data) ReadLink(p *Person, f Found, at time.Time) {
	if f.Name != "" {
		p.Name = f.Name
	}
	p.take(d, f, at)
	p.ToRead, p.ReadError = false, ""
}

// take keeps what a profile says now. A profile page Tim pasted keeps
// its text and headline: he pasted it from LinkedIn itself, and Exa's
// copy is older.
func (p *Person) take(d *Data, f Found, at time.Time) {
	p.UpdatedAt = at
	if p.City == "" {
		p.City = f.City
	}
	pasted := p.LinkedIn.Text != "" && !fromExa(p.LinkedIn.Text)
	if f.Headline != "" && !pasted {
		p.Headline, p.LinkedIn.Headline = f.Headline, f.Headline
	}
	l := &p.LinkedIn
	if pasted {
		// The page he pasted says more of their age than Exa's copy.
		f.BornAbout, f.AgeReason = rubric.Likely(nil, f.BornAbout, f.AgeReason, l.Headline, l.Text, l.TextAt.Year())
	}
	l.BornAbout, l.AgeReason = rubric.Newer(l.BornAbout, l.AgeReason, f.BornAbout, f.AgeReason)
	if f.Roles != "" {
		l.Roles = f.Roles
	}
	if f.LastActive.After(l.LastActive) {
		l.LastActive = f.LastActive
	}
	if f.Text != "" && !pasted {
		d.SetProfileText(p, f.Text, at)
	}
}

// fromExa says a profile text is one Exa wrote, which starts with the
// name as a heading, "# Erika Beispiel", as a page Tim pasted never does.
func fromExa(text string) bool {
	return strings.HasPrefix(text, "# ")
}

// Connect marks a person as connected on LinkedIn, or open again. Tim
// connects with someone on LinkedIn and marks it here. Whoever he does
// not connect with stays open, there is no skipping.
func (p *Person) Connect(connected bool, at time.Time) {
	if p.Connected == connected {
		return
	}
	p.Connected, p.UpdatedAt = connected, at
	p.ConnectedAt, p.ConnectedFit, p.ConnectedPlace = time.Time{}, 0, 0
	if connected {
		// Someone Tim connected with is no longer waiting for later.
		p.ConnectedAt, p.SnoozedUntil, p.SnoozedAt = at, time.Time{}, time.Time{}
	}
}

// SnoozeMonths are how long Tim can snooze someone for: 3 months, 6
// months or a year (Tim, 29 November 2026).
var SnoozeMonths = []int{3, 6, 12}

// ErrSnoozeMonths is a snooze for a time Tim cannot choose.
var ErrSnoozeMonths = errors.New("snooze for 3, 6 or 12 months, or 0 to bring them back")

// Snooze sets aside someone too far out of Tim's reach for now, for the
// months given, after which they come back to New by themselves.
// Zero months brings them back at once, so the same button takes a
// snooze back. Someone not snoozed stays as they are then.
func (p *Person) Snooze(months int, at time.Time) error {
	if months == 0 {
		if p.SnoozedUntil.After(at) {
			p.SnoozedUntil, p.UpdatedAt = at, at
		}
		return nil
	}
	if !slices.Contains(SnoozeMonths, months) {
		return ErrSnoozeMonths
	}
	p.SnoozedUntil, p.SnoozedAt, p.UpdatedAt = at.AddDate(0, months, 0), at, at
	return nil
}

// stampRejected keeps when each person went under Rejected, after every
// change, so whichever way they got there, Tim's hand, a round, the
// language model or the app, Rejected shows the last first. Whoever is
// not rejected has no time, so being rejected again counts from then.
func (d *Data) stampRejected(now time.Time) {
	for _, p := range d.People {
		switch {
		case !p.Rejected():
			p.RejectedAt = time.Time{}
		case p.RejectedAt.IsZero():
			// Rejected again, they are no longer back, so a take-back by
			// hand later finds no old mark, see BackAt.
			p.RejectedAt, p.BackAt = now, time.Time{}
		}
	}
}

// dateOld gives whom a build before 6 December 2026 rejected or snoozed
// the time it did, as near as the file tells, when it is read. A build
// without these times, like the one of another pull request, drops
// them, and they are told again here.
func (d *Data) dateOld(now time.Time) {
	for _, p := range d.People {
		if p.Snoozed(now) && p.SnoozedAt.IsZero() {
			p.SnoozedAt = snoozedAbout(p, now)
		}
		if p.Rejected() && p.RejectedAt.IsZero() {
			p.RejectedAt = rejectedAbout(p)
		}
	}
}

// snoozedAbout is when Tim likely snoozed the person: the latest of the
// times a snooze of 3, 6 or 12 months could have started that is not
// after now, since snoozes began in November 2026. Without one, when the
// person last changed.
func snoozedAbout(p *Person, now time.Time) time.Time {
	var at time.Time
	for _, m := range SnoozeMonths {
		if t := p.SnoozedUntil.AddDate(0, -m, 0); !t.After(now) && t.After(at) {
			at = t
		}
	}
	if at.IsZero() {
		return p.UpdatedAt
	}
	return at
}

// rejectedAbout is when the person was likely rejected: the earliest
// time a rejection that holds was made, by the language model or the app,
// or for a profile Tim rejected by hand, when the person last changed.
func rejectedAbout(p *Person) time.Time {
	var at time.Time
	earlier := func(t time.Time) {
		if !t.IsZero() && (at.IsZero() || t.Before(at)) {
			at = t
		}
	}
	if p.LinkedIn.Review == "rejected" {
		earlier(p.UpdatedAt)
	}
	if j := p.Judgement; j != nil && j.Rejected && !j.TakenBack {
		earlier(j.At)
	}
	if a := p.AutoRejected; a != nil && a.Because != "" && !a.TakenBack {
		earlier(a.At)
	}
	if at.IsZero() {
		return p.FirstSeen
	}
	return at
}

// Snoozed says whether the person waits under Snoozed now. Someone Tim
// connected with, or whose profile he rejected, is under Connected or
// Rejected instead, whatever the snooze.
func (p *Person) Snoozed(now time.Time) bool {
	return !p.Connected && !p.Rejected() && p.SnoozedUntil.After(now)
}

// Seen is when the person came in as of now: when a search found them or
// Tim added them, when their snooze ended or when the app or the language
// model opened them again, whichever is latest. Someone back from a
// snooze is treated as if just found (Tim, 29 November 2026), and so is
// someone back from Rejected (9 December 2026), see BackAt.
func (p *Person) Seen(now time.Time) time.Time {
	seen := p.FirstSeen
	if !p.SnoozedUntil.IsZero() && !p.SnoozedUntil.After(now) && p.SnoozedUntil.After(seen) {
		seen = p.SnoozedUntil
	}
	if !p.BackAt.After(now) && p.BackAt.After(seen) {
		seen = p.BackAt
	}
	return seen
}

// BackFor is how long People marks someone as back from a snooze, a
// week, as long as New showed someone by default while it had a cutoff
// in days.
const BackFor = 7 * 24 * time.Hour

// BackFromSnooze says whether the person's snooze ended within BackFor
// before now, by its date or by Tim's hand, so People can mark them as
// back. Someone connected or rejected is under Connected or Rejected,
// not back.
func (p *Person) BackFromSnooze(now time.Time) bool {
	return !p.Connected && !p.Rejected() && !p.SnoozedUntil.IsZero() && !p.SnoozedUntil.After(now) && now.Sub(p.SnoozedUntil) < BackFor
}

// BackFromRejected says whether the app or the language model opened the
// person again within BackFor before now, see BackAt, so People can mark
// them as back, as it does someone back from a snooze.
func (p *Person) BackFromRejected(now time.Time) bool {
	return !p.Connected && !p.Rejected() && !p.Snoozed(now) && !p.BackAt.IsZero() && !p.BackAt.After(now) && now.Sub(p.BackAt) < BackFor
}

// TopOf is how many of the last connections the line on Searches reads,
// and how near the top of People they count as top.
const TopOf = 20

// TopByFit says how well the fit orders People, the line on Searches:
// of the last TopOf people Tim connected with from the order of open
// people, last, how many were in its top TopOf then, top. See How we know
// it works in docs/fit-score.md.
func (d *Data) TopByFit() (last, top int) {
	var placed []*Person
	for _, p := range d.People {
		if p.Connected && p.ConnectedPlace > 0 {
			placed = append(placed, p)
		}
	}
	slices.SortFunc(placed, func(a, b *Person) int {
		return cmp.Or(b.ConnectedAt.Compare(a.ConnectedAt), cmp.Compare(b.ID, a.ID))
	})
	placed = placed[:min(len(placed), TopOf)]
	for _, p := range placed {
		if p.ConnectedPlace <= TopOf {
			top++
		}
	}
	return len(placed), top
}

// Connect is Person.Connect that keeps the person's fit and place in
// the order of open people, as People shows them by fit, when Tim marks
// someone open as connected. Someone an exclusion hides or whose profile
// he rejected, or whom he snoozed, was in no such list, and keeps no
// place.
func (d *Data) Connect(p *Person, connected bool, at time.Time) {
	if !connected || p.Connected || p.Rejected() || p.Snoozed(at) {
		p.Connect(connected, at)
		return
	}
	hidden := d.Hidden()
	if _, out := hidden[p.ID]; out {
		p.Connect(connected, at)
		return
	}
	// The place among everyone open by fit alone, whatever New shows
	// first, so the place tells how well the fit orders: the people
	// before them have a better fit, or the same and came later.
	fit := d.Fitter(at)
	mine := fit(p)
	place := 1
	for _, o := range d.People {
		if o == p || o.Connected || o.Rejected() || o.Snoozed(at) {
			continue
		}
		if _, out := hidden[o.ID]; out {
			continue
		}
		f := fit(o)
		if cmp.Or(cmp.Compare(f, mine), o.Seen(at).Compare(p.Seen(at)), cmp.Compare(o.ID, p.ID)) > 0 {
			place++
		}
	}
	p.Connect(true, at)
	p.ConnectedFit, p.ConnectedPlace = mine, place
}

// Rejected says whether Tim said the LinkedIn profile a search found is
// not this person's, a round rejected them, or judging turned them down,
// see JudgingRejected.
func (p *Person) Rejected() bool {
	return p.LinkedIn.Review == "rejected" || JudgingRejected(p)
}

// Filters are the lists People shows, New first. Each has its own order,
// see ShowPeople. There is no list of everyone open and no order to
// pick: Tim, 6 December 2026, dropped All and the order, and New holds
// whom All did, with no cutoff in days.
var Filters = []Filter{FilterNew, FilterConnected, FilterRejected, FilterSnoozed}

// Filter is one of the lists People shows, see Filters.
type Filter string

// The lists People shows.
const (
	FilterNew       Filter = "new"
	FilterConnected Filter = "connected"
	FilterRejected  Filter = "rejected"
	FilterSnoozed   Filter = "snoozed"
)

// Day is how many whole days of 24 hours ago the person came in, as New
// divides its list: 0 for the last 24 hours, 1 for the 24 before, and so
// on. Someone back from a snooze came in when it ended, see Seen.
func Day(p *Person, now time.Time) int {
	return max(0, int(now.Sub(p.Seen(now))/(24*time.Hour)))
}

// Fit is a person's fit from 0 to 100 as of now, with its parts, see
// rubric.Fit. It is worked out whenever it is asked for and never kept,
// because it changes with the date and with Where you are.
func (d *Data) Fit(p *Person, now time.Time) (int, []rubric.Part) {
	home := d.Text(HomeCity)
	in := fitOf(p, home, now, nil)
	in.Km, in.Near = place.Km(home, p.City)
	in.Points = d.Points
	return rubric.Fit(in)
}

// VerdictOf is the language model's verdict on the person as it counts
// now, see rubric.VerdictOf, empty while it has not judged them. The
// window shows this one, never the verdict as the model gave it.
func (d *Data) VerdictOf(p *Person, now time.Time) string {
	if p.Judgement == nil {
		return ""
	}
	in := fitOf(p, "", now, nil)
	in.Points = d.Points
	return rubric.VerdictOf(in)
}

// Fitter gives the fit alone of one person after another as of now,
// without its parts, reading the settings it needs once, for a list. It
// keeps what it worked out, so it serves one goroutine.
func (d *Data) Fitter(now time.Time) func(p *Person) int {
	home := d.Text(HomeCity)
	// Few cities, many people: each distance is worked out once, and the
	// signals of one person after another share one slice.
	type away struct {
		km   float64
		near bool
	}
	cities := map[string]away{}
	var sigs []rubric.Signal
	return func(p *Person) int {
		in := fitOf(p, "", now, sigs[:0])
		sigs = in.Signals
		a, ok := cities[p.City]
		if !ok {
			a.km, a.near = place.Km(home, p.City)
			cities[p.City] = a
		}
		in.Home, in.Km, in.Near, in.Points = home, a.km, a.near, d.Points
		return rubric.FitPoints(in)
	}
}

// fitOf is what the fit reads of a person, but for the distance, with
// their signals appended to sigs.
func fitOf(p *Person, home string, now time.Time, sigs []rubric.Signal) rubric.FitPerson {
	born, why := p.Born()
	in := rubric.FitPerson{
		BornAbout: born, AgeReason: why,
		LastActive: p.LinkedIn.LastActive, LastWrote: p.LinkedIn.LastWrote, Wrote: p.LinkedIn.Wrote, Posts: p.LinkedIn.Posts, ActiveSince: p.LinkedIn.ActiveSince, ActiveUntil: p.LinkedIn.ActiveUntil,
		City: p.City, Home: home, Now: now,
	}
	if j := p.Judgement; j != nil {
		in.Verdict, in.VerdictWhy = j.Verdict, j.Why
		if j.Checks != nil {
			in.Answers = j.Checks.Answers()
		}
	}
	for _, s := range p.Signals {
		sigs = append(sigs, rubric.Signal{Key: s.Key, For: s.For})
	}
	in.Signals = sigs
	return in
}

// PeopleQuery is what People asks for.
type PeopleQuery struct {
	Q      string
	Filter Filter
	Now    time.Time
	// First asks, when there are words and Filter has nobody with them,
	// for the first filter of Filters that has someone, see ShowPeople.
	First bool
}

// ListPeople is ShowPeople without the filter it shows.
func (d *Data) ListPeople(q PeopleQuery) ([]*Person, map[Filter]int, error) {
	people, counts, _, err := d.ShowPeople(q)
	return people, counts, err
}

// ShowPeople lists the people a query asks for, and how many each filter
// would show for the same words, so a filter that shows nobody never hides
// that others were found. Someone Tim connected with is only under
// Connected, someone whose profile he rejected only under Rejected, and
// someone he snoozed only under Snoozed until the snooze ends.
// Connected comes first, since a person he connected with is real
// whatever the profile. New is everyone open, however long ago they came
// in, so New shrinks as he connects with people, rejects their profiles
// or snoozes them (Tim, 29 November 2026: when I connect with somebody,
// they are not new anymore). It holds no cutoff in days, since every
// profile has to be found there (Tim, 6 December 2026: New is the new
// All, only sorted differently).
// Each list has its own order, the newest first and then the best fit
// (Tim, 6 December 2026): New by the day each came in, see Day, Connected
// by when Tim connected, Rejected by when they were rejected and Snoozed
// by when he snoozed them. The best fit goes first where they tie, so New
// reads, day by day, as the language model judges it, see JudgeOnPeople.
// With words, those closest to them go first, see closeness.
// With First, new words that find nobody under the filter Tim picked show
// the first filter, left to right, that has someone, rather than leaving
// him on an empty one, and filter is the one shown (Tim, 4 December 2026).
// Whom an exclusion leaves out is in no list, unless Tim connected with
// them. They stay in the file, so removing the exclusion brings them
// back.
func (d *Data) ShowPeople(q PeopleQuery) (people []*Person, counts map[Filter]int, filter Filter, err error) {
	if q.Filter == "" {
		q.Filter = FilterNew
	}
	if !slices.Contains(Filters, q.Filter) {
		names := make([]string, len(Filters))
		for i, f := range Filters {
			names[i] = string(f)
		}
		return nil, nil, "", fmt.Errorf("filter must be %s", strings.Join(names, ", "))
	}
	words := find.Words(q.Q)
	// close is how close each person listed is to the words, see
	// closeness.
	var close map[*Person]int
	if len(words) > 0 {
		close = map[*Person]int{}
	}
	counts = map[Filter]int{}
	hidden := d.Hidden()
	// first says the list may turn to another filter, so the people of
	// each are kept until it is known which.
	first := q.First && len(words) > 0
	lists := map[Filter][]*Person{}
	for _, p := range d.People {
		if _, out := hidden[p.ID]; out {
			continue
		}
		if len(words) > 0 {
			c, ok := closeness(p, words)
			if !ok {
				continue
			}
			close[p] = c
		}
		snoozed := p.Snoozed(q.Now)
		open := !p.Connected && !p.Rejected() && !snoozed
		in := map[Filter]bool{
			FilterNew:       open,
			FilterConnected: p.Connected,
			FilterSnoozed:   snoozed,
			FilterRejected:  !p.Connected && p.Rejected(),
		}
		for f, ok := range in {
			if ok {
				counts[f]++
				if first || f == q.Filter {
					lists[f] = append(lists[f], p)
				}
			}
		}
	}
	filter = q.Filter
	if first && counts[filter] == 0 {
		for _, f := range Filters {
			if counts[f] > 0 {
				filter = f
				break
			}
		}
	}
	out := lists[filter]
	// Each fit and time once, then sorted by them, rather than worked out
	// again on every comparison.
	fitOf := d.Fitter(q.Now)
	type sorted struct {
		p    *Person
		fit  int
		seen time.Time
		// first is what orders the list before the fit: the day under
		// New, a time under the rest.
		day   int
		first time.Time
	}
	all := make([]sorted, len(out))
	for i, p := range out {
		x := sorted{p: p, fit: fitOf(p), seen: p.Seen(q.Now)}
		switch filter {
		case "new":
			x.day = Day(p, q.Now)
		case "connected":
			x.first = p.ConnectedAt
		case "rejected":
			x.first = p.RejectedAt
		case "snoozed":
			x.first = p.SnoozedAt
		}
		all[i] = x
	}
	slices.SortStableFunc(all, func(a, b sorted) int {
		return cmp.Or(cmp.Compare(a.day, b.day), b.first.Compare(a.first), cmp.Compare(b.fit, a.fit),
			b.seen.Compare(a.seen), cmp.Compare(b.p.ID, a.p.ID))
	})
	for i := range all {
		out[i] = all[i].p
	}
	return closestFirst(out, close), counts, filter, nil
}

// closestFirst puts those closest to the words first, in the order they
// are in within each closeness, see closeness.
func closestFirst(people []*Person, close map[*Person]int) []*Person {
	if close != nil {
		slices.SortStableFunc(people, func(a, b *Person) int { return cmp.Compare(close[a], close[b]) })
	}
	return people
}
