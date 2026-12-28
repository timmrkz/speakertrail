// Package engine runs profile searches: it asks Exa for LinkedIn profiles
// of a kind of person in a place, like "Personal Trainer Düsseldorf",
// keeps the people who live in NRW, were active on LinkedIn lately and run
// their own business, and scores them by the fit rubric. The engine never
// opens LinkedIn: what a profile says comes from Exa's own index.
//
// One run goes at a time, started by hand. It takes the searches that are
// due, a few side by side, and can be stopped at any moment. What it did
// not get to waits for the next run.
//
// A run also reads the profiles of people Tim added from their LinkedIn
// links, see Add. Adding links starts a run that reads only those, or
// joins the run going. Profiles are read before searches are asked,
// since Tim waits for them.
package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/timmrkz/speakertrail/internal/linkedin"
	"github.com/timmrkz/speakertrail/internal/place"
	"github.com/timmrkz/speakertrail/internal/rubric"
	"github.com/timmrkz/speakertrail/internal/search"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Provider is the budget name of the one search provider runs use.
const Provider = "exa"

// SideBySide is how many searches a run asks, or profiles it reads, at
// the same time.
const SideBySide = 4

// Finder finds LinkedIn profiles that match a query, and reads one
// profile by its link. search.Exa is one, tests have their own.
type Finder interface {
	People(ctx context.Context, query string, results int) ([]search.Profile, error)
	Reader
}

// Reader reads one profile from Exa's index by its link, or by the name
// in its link when the index holds it under another.
type Reader interface {
	Profile(ctx context.Context, link string) (search.Profile, error)
	ProfileByName(ctx context.Context, link string) (search.Profile, error)
}

// ReadProfile reads a profile by its link, and when Exa's index has no
// copy under the link, asks Exa once more by the name in it, since the
// index often holds a profile under another, like de.linkedin.com. That
// is one more search, and reserve takes it from the month's budget, or
// says none is left, which is ErrNoBudget.
func ReadProfile(ctx context.Context, r Reader, link string, reserve func() (bool, error)) (search.Profile, error) {
	prof, err := r.Profile(ctx, link)
	if !errors.Is(err, search.ErrNotIndexed) || ctx.Err() != nil || search.NameIn(link) == "" {
		return prof, err
	}
	ok, err := reserve()
	switch {
	case err != nil:
		return search.Profile{}, err
	case !ok:
		return search.Profile{}, ErrNoBudget
	}
	return r.ProfileByName(ctx, link)
}

// Errors a run can start with.
var (
	ErrNoKey    = errors.New("add the Exa key in Settings first, runs ask Exa for the profiles")
	ErrNoBudget = errors.New("this month's Exa searches are used up. Raise exa_monthly_searches in Settings, or wait for next month")
	ErrNothing  = errors.New("every search ran lately, and no kind of person that led to a connection has a city left to ask in. Add a search in Searches, or resume a paused one")
	ErrNoLinks  = errors.New("there is no link to a LinkedIn profile in it, like linkedin.com/in/name")
	ErrClosed   = errors.New("the app is relaunching into a new build. Start the run again once it is back")
	// ErrUnread is a key that is saved and could not be read, like one
	// macOS kept back because its password box was closed. The error a
	// run starts with says why in its own words.
	ErrUnread = errors.New("the Exa key could not be read")
)

// unread is a Finder's failure other than ErrNoKey, said in its own
// words and matched as ErrUnread.
type unread struct{ err error }

func (u unread) Error() string        { return u.err.Error() }
func (u unread) Unwrap() error        { return u.err }
func (u unread) Is(target error) bool { return target == ErrUnread }

// Engine runs profile searches against a store.
type Engine struct {
	Store *store.Store
	// Finder is the search provider. It fails with ErrNoKey while no key
	// is saved, and with why when the key could not be read, like a
	// password box closed on the Mac. Each ask tries again.
	Finder func() (Finder, error)
	Log    *slog.Logger
	// Act is what the person did last, the id the app's log ties lines
	// to, or nil. A run keeps the act that started it on every line it
	// writes, however long it goes, the way a job keeps it in
	// FrameFairy. See docs/LOGGING.md.
	Act func() string
	// Ended hears that a run ended, by its id, once its end is saved,
	// so the language model judges whom it found, see judge.Judger.Run.
	// Nil hears nothing. It is set before the first run starts.
	Ended func(runID int64)
	// Moved hears each time the going run moves on: it starts, a search
	// is asked or a profile read, or ends being, links join it or leave
	// it, and it ends, once its end is saved. It runs with nothing held,
	// on whichever goroutine moved the run, from several at once, so the
	// app tells the window where the run stands rather than being asked
	// every few seconds (#109). Nil hears nothing. It is set before the
	// first run starts.
	Moved func()

	mu    sync.Mutex
	going *going
	// closed counts those who closed the engine and have not reopened it:
	// Relaunch, while it puts a new build in place, so no run starts, and
	// Close, for good. A count, not a flag, so one reopen never lifts
	// another's close.
	closed int
	// readEnded hears each person whose read by a run ended, see OnRead.
	readEnded func(personID int64)
}

// OnRead has fn hear each person whose profile a run read, or tried to,
// once that read ended, so a draft that failed for want of that profile
// says nothing any more, see draft.Drafter.ProfileCame. fn runs on the
// run's goroutine, with nothing held.
func (e *Engine) OnRead(fn func(personID int64)) {
	e.mu.Lock()
	e.readEnded = fn
	e.mu.Unlock()
}

// job is one search to ask, or one person whose profile to read.
type job struct{ search, person int64 }

// going is the run that goes now. What it has still to do and who works
// on it change under Engine.mu.
type going struct {
	id     int64
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	// queue is what the run has still to do, in order. Links Tim adds
	// while it goes join it.
	queue []job
	// workers work through the queue, at most SideBySide. The last to
	// find it empty closes idle and sets ending, and from then on
	// nothing joins the run.
	workers int
	ending  bool
	idle    chan struct{}
	// running are the searches being asked now, by id, with when they
	// started, and reading the people whose profiles are read now.
	running map[int64]time.Time
	reading map[int64]time.Time
	// awaited are closed once the run reads no more of a person's
	// profile, for a draft that waits on it, see AwaitRead.
	awaited map[int64]chan struct{}
	// log is the engine's log with the act that started the run.
	log *slog.Logger
}

// moved tells Moved the going run moved on. Nothing is held.
func (e *Engine) moved() {
	if e.Moved != nil {
		e.Moved()
	}
}

func (e *Engine) log() *slog.Logger {
	if e.Log == nil {
		return slog.Default()
	}
	return e.Log
}

// Recover ends the runs the app closed under, once, when it starts,
// scores again everyone a rubric older than this one scored, so a change
// to it reaches the people found before, takes the email addresses and
// phone numbers out of what older builds saved, and cuts the long tail,
// see store.Data.CutLongTail.
func (e *Engine) Recover() error {
	if err := e.rescore(); err != nil {
		return err
	}
	cut, cleaned := 0, 0
	defer func() {
		if cleaned > 0 {
			e.log().Info("email addresses and phone numbers were taken out", "people", cleaned)
		}
		if cut > 0 {
			e.log().Info("the long tail was cut", "people", cut)
		}
	}()
	return e.Store.Update(func(d *store.Data) error {
		now := e.Store.Now()
		for _, p := range d.People {
			found := withoutContact(p)
			// The text keeps the day it was read. It is another text now,
			// so the language model judges them again.
			if l := &p.LinkedIn; search.HasEmail(l.Text) {
				d.SetProfileText(p, search.WithoutContact(l.Text), l.TextAt)
				found = true
			}
			if found {
				score(p, now)
				cleaned++
			}
		}
		// Whom the age, the fit or a newer rubric puts in the long tail
		// since the app last ran, see store.Data.CutLongTail.
		cut = d.CutLongTail(now)
		for _, r := range d.Runs {
			if r.FinishedAt.IsZero() {
				r.Ended, r.FinishedAt = "interrupted", r.StartedAt
				for _, c := range r.Checks {
					if c.At.After(r.FinishedAt) {
						r.FinishedAt = c.At
					}
				}
			}
		}
		return nil
	})
}

// withoutContact takes the email addresses and phone numbers out of the
// name, the headline and the roles of someone saved by a build that
// cleaned only their profile text (#260), and says whether there were any.
// It looks at every start, since such a build may have run in between. A
// name that is the handle of their link stays, since its digits are the
// link's, and so does one that would be left empty.
func withoutContact(p *store.Person) bool {
	found := false
	l := &p.LinkedIn
	for _, line := range []*string{&p.Name, &p.Headline, &l.Headline, &l.Roles, &l.AgeReason} {
		clean := search.LineWithoutContact(*line)
		if clean == *line || line == &p.Name && (clean == "" || p.Name == l.Handle) {
			continue
		}
		*line, found = clean, true
	}
	return found
}

// CloseIfIdle says whether no run goes, and when none does, starts none
// until reopen is called. Relaunch asks it, so a run is never stopped half
// way by the quit into a new build, and none starts between the look and
// the quit.
func (e *Engine) CloseIfIdle() (reopen func(), ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.going != nil {
		return func() {}, false
	}
	e.closed++
	var once sync.Once
	return func() {
		once.Do(func() {
			e.mu.Lock()
			e.closed--
			e.mu.Unlock()
		})
	}, true
}

// Start begins a run over the due searches, or over the one search named
// for Check now. It returns the run's id, and false with the going run's
// id when one goes already.
func (e *Engine) Start(kind string, only int64) (id int64, started bool, err error) {
	// Told once the lock is let go, since Moved may ask where the run
	// stands.
	defer func() {
		if started {
			e.moved()
		}
	}()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.going != nil {
		return e.going.id, false, nil
	}
	if e.closed > 0 {
		return 0, false, ErrClosed
	}
	if e.Finder == nil {
		return 0, false, ErrNoKey
	}
	if _, err := e.Finder(); errors.Is(err, ErrNoKey) {
		return 0, false, ErrNoKey
	} else if err != nil {
		return 0, false, unread{err}
	}
	now := e.Store.Now()
	var run *store.Run
	var paused []int64
	err = e.Store.Update(func(d *store.Data) error {
		var ids, links []int64
		if only != 0 {
			if d.Search(only) == nil {
				return fmt.Errorf("no search %d", only)
			}
			ids = []int64{only}
		} else {
			// Searches whose people Tim seldom connects with go first, so
			// the run takes better ones in their place.
			for _, s := range d.PauseWeak(now) {
				paused = append(paused, s.ID)
			}
			per := d.Int("profile_searches_per_run")
			for _, s := range d.Due(now, per) {
				ids = append(ids, s.ID)
			}
			// Room left is filled with new searches, so Run always searches.
			for _, s := range d.Spread(per-len(ids), now) {
				ids = append(ids, s.ID)
			}
			// Profiles a run before did not get to read.
			for _, p := range d.People {
				if p.ToRead {
					links = append(links, p.ID)
				}
			}
		}
		if len(ids) == 0 && len(links) == 0 {
			return ErrNothing
		}
		if d.Used(Provider, now) >= d.Int(Provider+"_monthly_searches") {
			return ErrNoBudget
		}
		// Everyone is scored again by the rubric as of now: an age turns 30,
		// an activity grows old, the rubric itself changes.
		for _, p := range d.People {
			score(p, now)
		}
		run = &store.Run{ID: d.NewID(), Kind: kind, StartedAt: now, Searches: ids, Checks: []store.Check{}, Links: links}
		d.Runs = append(d.Runs, run)
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	if len(paused) > 0 {
		e.log().Info("searches paused themselves", "run", run.ID, "searches", paused)
	}
	e.launch(run)
	return run.ID, true, nil
}

// launch starts the work of a run saved a moment ago. Engine.mu is held.
func (e *Engine) launch(run *store.Run) {
	ctx, cancel := context.WithCancel(context.Background())
	g := &going{id: run.ID, ctx: ctx, cancel: cancel, done: make(chan struct{}), idle: make(chan struct{}),
		running: map[int64]time.Time{}, reading: map[int64]time.Time{}, log: e.log()}
	if e.Act != nil {
		if act := e.Act(); act != "" {
			g.log = g.log.With("act", act)
		}
	}
	for _, id := range run.Links {
		g.queue = append(g.queue, job{person: id})
	}
	for _, id := range run.Searches {
		g.queue = append(g.queue, job{search: id})
	}
	e.going = g
	e.hire(g)
	go e.run(g)
	g.log.Info("a run started", "run", run.ID, "searches", len(run.Searches), "links", len(run.Links))
}

// hire starts workers until there are SideBySide or one for each thing
// queued. Engine.mu is held.
func (e *Engine) hire(g *going) {
	for g.workers < SideBySide && g.workers < len(g.queue) {
		g.workers++
		go e.work(g)
	}
}

// work does what the run has queued until nothing is left or the run
// is stopped.
func (e *Engine) work(g *going) {
	for {
		e.mu.Lock()
		if g.ctx.Err() != nil || len(g.queue) == 0 {
			g.workers--
			if g.workers == 0 {
				g.ending = true
				close(g.idle)
			}
			e.mu.Unlock()
			return
		}
		j := g.queue[0]
		g.queue = g.queue[1:]
		// A profile taken is being read from now on, so links added
		// meanwhile never queue it a second time, see Add.
		if j.person != 0 {
			g.reading[j.person] = e.Store.Now()
		}
		e.mu.Unlock()
		if j.person != 0 {
			e.moved()
			e.read(g.ctx, g, j.person)
		} else {
			e.check(g.ctx, g, j.search)
		}
	}
}

// Added is what came of links Tim added: the people new to the app, those
// here already, how many other links there were, and the run that reads
// the new profiles.
type Added struct {
	Run  int64   `json:"run"`
	New  []int64 `json:"new"`
	Here []int64 `json:"here"`
	// Connected are those here already whom adding marked connected, for
	// the page to say.
	Connected []int64 `json:"connected"`
	Other     int     `json:"other"`
}

// Add adds the people behind the LinkedIn profile links in a text, as
// connected, and has a run read their profiles: the run going, or a new
// one that reads only those. Someone here already is only marked
// connected. Without a key or budget the people are still added, and
// the next run reads them.
func (e *Engine) Add(text string) (Added, error) {
	profiles, other := Links(text)
	out := Added{New: []int64{}, Here: []int64{}, Connected: []int64{}, Other: other}
	if len(profiles) == 0 {
		return out, ErrNoLinks
	}
	// Links that start a run or join one move it, told once the lock is
	// let go.
	defer func() {
		if out.Run != 0 {
			e.moved()
		}
	}()
	for {
		e.mu.Lock()
		g := e.going
		if g == nil || !g.ending {
			break
		}
		// The going run has done all it had and is ending, so nothing
		// joins it. The links start the next.
		e.mu.Unlock()
		<-g.done
	}
	defer e.mu.Unlock()
	if e.closed > 0 {
		return out, ErrClosed
	}
	g := e.going
	var startErr error
	if g == nil {
		if e.Finder == nil {
			startErr = ErrNoKey
		} else if _, err := e.Finder(); errors.Is(err, ErrNoKey) {
			startErr = ErrNoKey
		} else if err != nil {
			startErr = unread{err}
		}
	}
	now := e.Store.Now()
	var run *store.Run
	var read []int64
	// Adding is one step, which Undo takes back: whom it brought in goes
	// again, and whom it marked connected is open again.
	here := func(d *store.Data) []store.Thing {
		var out []store.Thing
		for _, link := range profiles {
			if p := d.PersonByProfile(link); p != nil && !slices.Contains(out, store.PersonThing(p.ID)) {
				out = append(out, store.PersonThing(p.ID))
			}
		}
		return out
	}
	err := e.Store.Bring(here, func(d *store.Data) ([]int64, error) {
		runID := int64(0)
		switch {
		case g != nil:
			runID = g.id
		case startErr == nil && d.Used(Provider, now) >= d.Int(Provider+"_monthly_searches"):
			startErr = ErrNoBudget
		case startErr == nil:
			runID = d.NewID()
		}
		// Whose profile the going run read already waits for the next,
		// so no profile is read twice in one run.
		var readNow []store.Read
		if g != nil {
			if r := d.Run(g.id); r != nil {
				readNow = r.Reads
			}
		}
		for _, link := range profiles {
			p, isNew, connected := d.AddLink(link, handleOf(link), runID, now)
			switch {
			case isNew:
				out.New = append(out.New, p.ID)
			case connected:
				out.Here, out.Connected = append(out.Here, p.ID), append(out.Connected, p.ID)
			default:
				out.Here = append(out.Here, p.ID)
			}
			done := slices.ContainsFunc(readNow, func(r store.Read) bool { return r.PersonID == p.ID })
			if p.ToRead && !done && !slices.Contains(read, p.ID) {
				read = append(read, p.ID)
			}
		}
		if runID == 0 || len(read) == 0 {
			return out.New, nil
		}
		if g != nil {
			if r := d.Run(g.id); r != nil {
				for _, id := range read {
					if !slices.Contains(r.Links, id) {
						r.Links = append(r.Links, id)
					}
				}
			}
		} else {
			run = &store.Run{ID: runID, Kind: "add", StartedAt: now, Searches: []int64{}, Checks: []store.Check{}, Links: read}
			d.Runs = append(d.Runs, run)
		}
		out.Run = runID
		return out.New, nil
	})
	if err != nil {
		return out, err
	}
	switch {
	case run != nil:
		e.launch(run)
	case g != nil && out.Run != 0:
		for _, id := range read {
			if _, now := g.reading[id]; !now && !slices.Contains(g.queue, job{person: id}) {
				g.queue = append(g.queue, job{person: id})
			}
		}
		// Profiles before searches, since Tim waits for them.
		slices.SortStableFunc(g.queue, func(a, b job) int { return cmpBool(a.person == 0, b.person == 0) })
		e.hire(g)
		g.log.Info("links joined a run", "run", g.id, "new", len(out.New), "here", len(out.Here))
	}
	return out, startErr
}

// Undo takes back the last change Tim made, see store.Store.Undo, and
// keeps the going run's queue in step with it: whom it took out, or no
// longer reads, leaves the queue, as their link left the run.
func (e *Engine) Undo() (store.Undone, error) { return e.step(e.Store.Undo) }

// Redo does again what the last undo took back, and queues the profiles
// of whom it put back that wait for their read.
func (e *Engine) Redo() (store.Undone, error) { return e.step(e.Store.Redo) }

func (e *Engine) step(fn func() (store.Undone, error)) (store.Undone, error) {
	moved := false
	defer func() {
		if moved {
			e.moved()
		}
	}()
	e.mu.Lock()
	defer e.mu.Unlock()
	u, err := fn()
	g := e.going
	if err != nil || !u.Done || g == nil {
		return u, err
	}
	// What the run reads may have changed with the step.
	moved = true
	var links []int64
	var read []int64
	e.Store.Read(func(d *store.Data) {
		if r := d.Run(g.id); r != nil {
			links = slices.Clone(r.Links)
			for _, x := range r.Reads {
				read = append(read, x.PersonID)
			}
		}
	})
	g.queue = slices.DeleteFunc(g.queue, func(j job) bool {
		if j.person == 0 || slices.Contains(links, j.person) {
			return false
		}
		// A draft that waits on their read has nothing left to wait for.
		g.readEnded(j.person)
		return true
	})
	for _, id := range links {
		if _, now := g.reading[id]; !now && !slices.Contains(read, id) && !slices.Contains(g.queue, job{person: id}) {
			g.queue = append(g.queue, job{person: id})
		}
	}
	// Profiles before searches, since Tim waits for them.
	slices.SortStableFunc(g.queue, func(a, b job) int { return cmpBool(a.person == 0, b.person == 0) })
	if !g.ending {
		e.hire(g)
	}
	return u, nil
}

// Paste keeps a profile page Tim copied in his browser as the profile of
// the person id, see search.Pasted and store.Data.Paste, and reports
// whether the name on the page is the one in their link. A read of them
// the going run has not begun is dropped. It is a change Tim makes, so
// Undo in the Edit menu takes it back, see store.Edit, unless the page
// just added them, see AddPage. Then it is part of adding them, which
// Undo takes back as for a link, and no step of its own. hrefs are the
// links in the page's HTML, if it came with them: a page's own link
// joins the person's links, see store.Data.KnownAs, so someone added
// from a link with no name in it, like /in/ACoAAB12345, takes the one
// with their name, which Exa knows.
func (e *Engine) Paste(id int64, text string, hrefs []string, added bool) (named bool, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var runID int64
	if g := e.going; g != nil {
		runID = g.id
	}
	steps := []store.Thing{store.PersonThing(id)}
	if added {
		steps = nil
	}
	err = e.Store.Edit(func(d *store.Data) error {
		p := d.Person(id)
		if p == nil {
			return store.ErrNoPerson
		}
		now := e.Store.Now()
		prof, linked := search.Pasted(text, p.LinkedIn.URL, now)
		if prof.Text == "" {
			return ErrNothingPasted
		}
		f := store.Pasted{Text: prof.Text, Name: prof.Name, Headline: cmpOr(prof.Headline, p.Headline), City: p.City, LastActive: prof.LastActive}
		named = linked
		if city := cityOf(prof.Location); city != "" {
			f.City = city
		}
		d.Paste(p, f, now)
		if own := search.OwnLink(hrefs, prof.Name); own != "" && d.PersonByProfile(own) == nil {
			d.KnownAs(p, own)
		}
		// The page may say more of their age than what Exa read.
		l := &p.LinkedIn
		l.BornAbout, l.AgeReason = rubric.Likely(nil, l.BornAbout, l.AgeReason, l.Headline, prof.Text, now.Year())
		score(p, now)
		// The going run no longer waits for them, nor counts them.
		if run := d.Run(runID); run != nil && !p.ToRead && !slices.ContainsFunc(run.Reads, func(r store.Read) bool { return r.PersonID == id }) {
			run.Links = slices.DeleteFunc(run.Links, func(x int64) bool { return x == id })
		}
		return nil
	}, steps...)
	if err != nil {
		return false, err
	}
	if g := e.going; g != nil {
		g.queue = slices.DeleteFunc(g.queue, func(j job) bool { return j.person == id })
		// A read Exa is still asked for no longer counts, the row says
		// it is read.
		delete(g.reading, id)
		g.readEnded(id)
	}
	return named, nil
}

// ErrNothingPasted is a paste that holds no profile, only white space.
var ErrNothingPasted = errors.New("the paste holds no text")

// ErrNobodyPasted is a page whose person is not in the app.
var ErrNobodyPasted = errors.New("nobody in the app has this profile. Paste the link to it in the search to add them")

// ErrManyPasted is a page whose name more than one person here has, and
// whose links lead to none of them.
var ErrManyPasted = errors.New("more than one person here has this name. Open the one the page belongs to and paste it again")

// ErrNoPageLink is a page of someone new that came without the link of
// their profile, whom Exa does not know by the name and headline on it
// either. The link is who they are to the app: LinkedIn opens it, and
// their profile is kept under it.
var ErrNoPageLink = errors.New("the page came without the link to their profile, and Exa knows nobody by its name and headline. Paste the link to their profile, then the page again")

// ErrNoPageName is a page with no name where LinkedIn puts it, above
// how near Tim is to them.
var ErrNoPageName = errors.New("the page shows no name above how you are connected, so it is not a LinkedIn profile as the app knows one")

// AddPage adds the person a LinkedIn page Tim pasted belongs to, when
// nobody here has it, so a page does what a link does and more (Tim,
// 25 November 2026, #89). Their link comes from the page's HTML, see
// search.OwnLink. A page pasted as text alone has none, so Exa is asked
// once for a LinkedIn profile by the name and headline on it, a search
// from the month's budget, and only a profile under that name counts.
// They are connected when the page says "· 1st". The caller keeps the
// page as their profile, see Paste.
func (e *Engine) AddPage(ctx context.Context, text string, hrefs []string) (id int64, isNew bool, err error) {
	page, _ := search.Pasted(text, "", time.Time{})
	if page.Name == "" {
		return 0, false, ErrNoPageName
	}
	link := search.OwnLink(hrefs, page.Name)
	if link == "" {
		link, err = e.linkByName(ctx, page)
		if err != nil {
			return 0, false, err
		}
	}
	// Someone new is a step, which Undo takes out again, with the page
	// the caller keeps as their profile.
	err = e.Store.Bring(nil, func(d *store.Data) ([]int64, error) {
		p, n := d.AddPage(link, page.Name, search.FirstDegree(text), e.Store.Now())
		id, isNew = p.ID, n
		if !n {
			return nil, nil
		}
		return []int64{p.ID}, nil
	})
	return id, isNew, err
}

// linkByName asks Exa for the profile of the name and headline on a
// page, for a page pasted without its link.
func (e *Engine) linkByName(ctx context.Context, page search.Profile) (string, error) {
	if e.Finder == nil {
		return "", ErrNoPageLink
	}
	finder, err := e.Finder()
	if err != nil {
		// Without the key Exa cannot be asked, and the link stays missing.
		return "", ErrNoPageLink
	}
	reserved := false
	if err := e.Store.Update(func(d *store.Data) error {
		reserved = d.Reserve(Provider, e.Store.Now())
		return nil
	}); err != nil {
		return "", err
	}
	if !reserved {
		return "", ErrNoBudget
	}
	found, err := finder.People(ctx, strings.TrimSpace(page.Name+" "+page.Headline), 10)
	if err != nil {
		return "", fmt.Errorf("Exa was asked for the link to their profile, and %w", err)
	}
	for _, f := range found {
		if l := linkedin.Link(f.URL); l != "" && search.SameName(page.Name, f.Name, l) {
			return l, nil
		}
	}
	return "", ErrNoPageLink
}

// Whose finds the person a LinkedIn page Tim pasted belongs to, wherever
// he pasted it, so he never has to find them first (Tim, 24 November
// 2026, #89). hrefs are the links in the page's HTML, see
// search.PageLinks, and open is the person open in the window, or 0.
//
// A person whose link the page holds most often is theirs, since the
// page's own link stands in many of its links and other people's in a
// few. So is a person whose link it holds less often when the name on
// the page is theirs. Else the
// name on the page tells: the person open when it is theirs, or the one
// person here with that name. Else a page without its own link is the
// open person's, as it always was, and Paste says when its name is not
// the one in their link. ErrNobodyPasted is someone new, see AddPage.
func (e *Engine) Whose(text string, hrefs []string, open int64) (int64, error) {
	if strings.TrimSpace(text) == "" {
		return 0, ErrNothingPasted
	}
	links := search.PageLinks(hrefs)
	name := search.PageName(text)
	var id int64
	var err error
	e.Store.Read(func(d *store.Data) {
		best := -1
		var named []int64
		for _, p := range d.People {
			same := search.SameName(name, p.Name, p.LinkedIn.URL)
			// A link the page holds less often than another is someone
			// it shows, like under People also viewed, unless the name
			// is theirs too.
			if at := search.LinkNamed(p.LinkedIn.URL, links); at >= 0 && (at == 0 || same) && (best < 0 || at < best) {
				best, id = at, p.ID
			}
			if same {
				named = append(named, p.ID)
			}
		}
		switch {
		case best >= 0:
		case slices.Contains(named, open):
			id = open
		case len(named) == 1:
			id = named[0]
		case len(named) > 1:
			err = ErrManyPasted
		// A page whose own link is nobody's here is someone new, never
		// the person open.
		case open != 0 && search.OwnLink(hrefs, name) == "" && d.Person(open) != nil:
			id = open
		// Someone added from a link with no name in it, like
		// /in/ACoAAB12345, has no link the page holds, so a page whose
		// own link is nobody's here is theirs when they are open, and
		// its name is theirs once a read or a paste gave them one.
		case nameless(d.Person(open), name) && d.PersonByProfile(search.OwnLink(hrefs, name)) == nil:
			id = open
		default:
			err = ErrNobodyPasted
		}
	})
	return id, err
}

// nameless says p's link has no name in it, like /in/ACoAAB12345, and
// a page of that name can be theirs: they have no name yet but the one
// in their link, or the page's.
func nameless(p *store.Person, page string) bool {
	return p != nil && linkedin.Words(p.LinkedIn.URL) == "" && (p.Name == p.LinkedIn.Handle || search.SameName(page, p.Name, ""))
}

// Close stops the going run, returns once it ended, and starts none after
// it, so no run writes the app's file once the app has closed, even one a
// request already on its way would start (#169). Closing twice, or from
// several goroutines, is the same.
func (e *Engine) Close() {
	e.mu.Lock()
	e.closed++
	g := e.going
	e.mu.Unlock()
	if g != nil {
		g.cancel()
		<-g.done
	}
}

// Stop ends the going run. What it did not get to waits for the next
// run. It returns once the run has ended.
func (e *Engine) Stop(id int64) bool {
	e.mu.Lock()
	g := e.going
	e.mu.Unlock()
	if g == nil || g.id != id {
		return false
	}
	g.cancel()
	<-g.done
	return true
}

// Wait returns once no run goes. Tests and the app's closing use it.
func (e *Engine) Wait() {
	e.mu.Lock()
	g := e.going
	e.mu.Unlock()
	if g != nil {
		<-g.done
	}
}

// Going is the id of the going run, and what it asks now with since
// when, or zero.
func (e *Engine) Going() (int64, map[int64]time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.going == nil {
		return 0, nil
	}
	now := make(map[int64]time.Time, len(e.going.running))
	for id, at := range e.going.running {
		now[id] = at
	}
	return e.going.id, now
}

// Reading is whose profiles the going run reads now, with since when, and
// whose wait their turn.
func (e *Engine) Reading() (reading map[int64]time.Time, waiting []int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	reading = map[int64]time.Time{}
	if e.going == nil {
		return reading, nil
	}
	for id, at := range e.going.reading {
		reading[id] = at
	}
	for _, j := range e.going.queue {
		if j.person != 0 {
			waiting = append(waiting, j.person)
		}
	}
	return reading, waiting
}

// AwaitRead waits while the going run reads the profile of person id,
// or has it still to read, and says whether it did. A draft of someone
// with no profile text asks it first, so the run and the draft never
// both ask Exa for one profile (#115). It returns at once when the run
// has nothing of theirs to read, and early when ctx ends.
func (e *Engine) AwaitRead(ctx context.Context, id int64) (bool, error) {
	e.mu.Lock()
	g := e.going
	if g == nil {
		e.mu.Unlock()
		return false, nil
	}
	_, reading := g.reading[id]
	if !reading && !slices.Contains(g.queue, job{person: id}) {
		e.mu.Unlock()
		return false, nil
	}
	if g.awaited == nil {
		g.awaited = map[int64]chan struct{}{}
	}
	ended, ok := g.awaited[id]
	if !ok {
		ended = make(chan struct{})
		g.awaited[id] = ended
	}
	e.mu.Unlock()
	select {
	case <-ended:
	case <-g.done:
	case <-ctx.Done():
		return true, ctx.Err()
	}
	return true, nil
}

// readEnded lets go of whoever waits on the read of a person's profile,
// once it is read, dropped or taken out. Engine.mu is held.
func (g *going) readEnded(id int64) {
	if ended, ok := g.awaited[id]; ok {
		close(ended)
		delete(g.awaited, id)
	}
}

// run waits until the run's workers are done, and saves its end.
func (e *Engine) run(g *going) {
	defer close(g.done)
	<-g.idle
	ctx := g.ctx

	ended := ""
	if ctx.Err() != nil {
		ended = "stopped"
	}
	// The people it found new are one step, which Undo takes out again.
	// The long tail is cut with it, see store.Data.CutLongTail.
	cut := 0
	if err := e.Store.EndRun(g.id, func(d *store.Data) error {
		if r := d.Run(g.id); r != nil {
			r.FinishedAt, r.Ended = e.Store.Now(), ended
		}
		cut = d.CutLongTail(e.Store.Now())
		return nil
	}); err != nil {
		g.log.Error("the end of a run was not saved", "run", g.id, "error", err)
	}
	if cut > 0 {
		g.log.Info("the long tail was cut", "run", g.id, "people", cut)
	}
	e.mu.Lock()
	e.going = nil
	e.mu.Unlock()
	e.moved()
	g.log.Info("a run ended", "run", g.id, "ended", cmpOr(ended, "finished"))
	if e.Ended != nil {
		e.Ended(g.id)
	}
}

// check asks one search and keeps whom it finds.
func (e *Engine) check(ctx context.Context, g *going, id int64) {
	if ctx.Err() != nil {
		return
	}
	start := e.Store.Now()
	var query string
	var results int
	var active time.Duration
	reserved := false
	err := e.Store.Update(func(d *store.Data) error {
		s := d.Search(id)
		if s == nil {
			return nil
		}
		query, results, active = s.Query, d.Int("profile_search_results"), d.Days("profile_active_days")
		reserved = d.Reserve(Provider, start)
		return nil
	})
	if err != nil || query == "" {
		g.log.Error("a search could not start", "run", g.id, "search", id, "error", err)
		return
	}
	if !reserved {
		g.log.Info("a search waits, no Exa searches left this month", "run", g.id, "search", id)
		return
	}
	e.mu.Lock()
	g.running[id] = start
	e.mu.Unlock()
	e.moved()
	defer func() {
		e.mu.Lock()
		delete(g.running, id)
		e.mu.Unlock()
		e.moved()
	}()

	var profiles []search.Profile
	finder, err := e.Finder()
	if err == nil {
		profiles, err = finder.People(ctx, query, results)
	}
	if ctx.Err() != nil {
		// Stopped. The search is due again in the next run, and the call
		// stays counted, because Exa may bill it.
		g.log.Debug("a search was stopped", "run", g.id, "search", id)
		return
	}
	c := store.Check{SearchID: id, At: e.Store.Now()}
	c.DurationMS = c.At.Sub(start).Milliseconds()
	if err != nil {
		c.Error = err.Error()
		g.log.Warn("a search failed", "run", g.id, "search", id, "ms", c.DurationMS, "error", err)
	}
	err = e.Store.Update(func(d *store.Data) error {
		s := d.Search(id)
		if s == nil {
			return nil
		}
		seen := map[string]bool{}
		exclusions := d.Phrases()
		for _, prof := range profiles {
			profile := linkedin.Link(prof.URL)
			if profile == "" || seen[linkedin.Key(profile)] || !Guest(prof, c.At, c.At.Add(-active), exclusions) {
				continue
			}
			seen[linkedin.Key(profile)] = true
			city, _ := place.PlaceInNRW(prof.Location)
			born, reason, roles := careerOf(prof, c.At)
			p, isNew := d.AddFound(store.Found{
				URL: profile, Handle: handleOf(profile), Name: prof.Name, Headline: prof.Headline, City: city,
				BornAbout: born, AgeReason: reason, Roles: roles, LastActive: prof.LastActive, Text: prof.Text,
			}, s, g.id, c.At)
			score(p, c.At)
			c.PeopleFound++
			if isNew {
				c.PeopleNew++
			}
		}
		d.Ran(s, c)
		if r := d.Run(g.id); r != nil {
			r.Checks = append(r.Checks, c)
		}
		return nil
	})
	if err != nil {
		g.log.Error("what a search found was not saved", "run", g.id, "search", id, "error", err)
		return
	}
	// Every check is a line, by ids and counts and never by whom it
	// found, which is personal data.
	if c.Error == "" {
		longest := 0
		for _, prof := range profiles {
			longest = max(longest, prof.Length)
		}
		g.log.Debug("a search was asked", "run", g.id, "search", id, "ms", c.DurationMS,
			"profiles", len(profiles), "found", c.PeopleFound, "new", c.PeopleNew, "longest", longest)
	}
}

// read reads the profile of someone Tim added from a link. Stopped, it
// waits for the next run. A profile Exa's index does not hold yet is not
// read again by itself.
func (e *Engine) read(ctx context.Context, g *going, id int64) {
	defer func() {
		e.mu.Lock()
		delete(g.reading, id)
		g.readEnded(id)
		heard := e.readEnded
		e.mu.Unlock()
		if heard != nil {
			heard(id)
		}
		e.moved()
	}()
	if ctx.Err() != nil {
		return
	}
	start := e.Store.Now()
	var link string
	reserved := false
	err := e.Store.Update(func(d *store.Data) error {
		p := d.Person(id)
		if p == nil || !p.ToRead {
			return nil
		}
		link = p.LinkedIn.URL
		reserved = d.Reserve(Provider, start)
		return nil
	})
	if err != nil || link == "" {
		if err != nil {
			g.log.Error("a profile could not be read", "run", g.id, "person", id, "error", err)
		}
		return
	}
	if !reserved {
		g.log.Info("a profile waits, no Exa searches left this month", "run", g.id, "person", id)
		return
	}
	e.mu.Lock()
	g.reading[id] = start
	e.mu.Unlock()

	var prof search.Profile
	finder, err := e.Finder()
	if err == nil {
		prof, err = ReadProfile(ctx, finder, link, func() (bool, error) {
			var ok bool
			err := e.Store.Update(func(d *store.Data) error {
				ok = d.Reserve(Provider, e.Store.Now())
				return nil
			})
			return ok, err
		})
	}
	if ctx.Err() != nil {
		g.log.Debug("a read was stopped", "run", g.id, "person", id)
		return
	}
	if errors.Is(err, ErrNoBudget) {
		g.log.Info("a profile waits, no Exa searches left this month to ask for it by name", "run", g.id, "person", id)
		return
	}
	r := store.Read{PersonID: id, At: e.Store.Now()}
	r.DurationMS = r.At.Sub(start).Milliseconds()
	err = e.Store.Update(func(d *store.Data) error {
		p := d.Person(id)
		// Tim pasted their profile while Exa was asked, and his wins.
		if p == nil || !p.ToRead {
			return nil
		}
		switch {
		case errors.Is(err, search.ErrNotIndexed) && p.LinkedIn.Text != "":
			// Asked again for a text Exa once gave, see
			// store.Data.readCutAgain, the profile keeps the one it has.
			r.Error = NotIndexed
			p.ToRead = false
		case errors.Is(err, search.ErrNotIndexed):
			// Said without the link, which is personal data.
			r.Error = NotIndexed
			p.ToRead, p.ReadError = false, NotIndexed
		case err != nil:
			// Exa or the network failed. The next run tries again.
			r.Error = err.Error()
			p.ReadError = err.Error()
		default:
			born, reason, roles := careerOf(prof, r.At)
			d.ReadLink(p, store.Found{
				Name: prof.Name, Headline: prof.Headline, City: cityOf(prof.Location),
				BornAbout: born, AgeReason: reason, Roles: roles, LastActive: prof.LastActive, Text: prof.Text,
			}, r.At)
			score(p, r.At)
		}
		if run := d.Run(g.id); run != nil {
			run.Reads = append(run.Reads, r)
		}
		return nil
	})
	if err != nil {
		g.log.Error("a profile read was not saved", "run", g.id, "person", id, "error", err)
		return
	}
	if r.Error != "" {
		g.log.Warn("a profile could not be read", "run", g.id, "person", id, "ms", r.DurationMS, "error", r.Error)
	} else {
		g.log.Debug("a profile was read", "run", g.id, "person", id, "ms", r.DurationMS, "characters", prof.Length)
	}
}

// NotIndexed is why someone added from a link has no profile yet.
const NotIndexed = "Not in Exa's index yet"

// Guest tells whether a profile shows a possible guest: in NRW, active on
// LinkedIn since a time, with a post of their own among what the
// profile lists, running their own business, and neither ruled out nor
// left out by one of Tim's exclusions.
func Guest(prof search.Profile, now, activeSince time.Time, exclusions []string) bool {
	if _, inNRW := place.PlaceInNRW(prof.Location); !inNRW {
		return false
	}
	if prof.LastActive.Before(activeSince) {
		return false
	}
	// Who only likes and comments never talks about their business. Tim,
	// 3 December 2026: "I need somebody who talks about their business",
	// and he connected with 9 of the 98 such people he decided on in his
	// report of 6 December. Activity whose kind the text does not show
	// keeps them, since nothing is known against them.
	if wrote, known := rubric.Writing(prof.Text); known && wrote.IsZero() {
		return false
	}
	roles := career(prof.Career)
	if _, out := rubric.Excluded(prof.Headline+" "+roles, exclusions); out {
		return false
	}
	ok, _ := rubric.Guest(rubric.Signals(rubric.Person{Name: prof.Name, Headline: prof.Headline, CurrentRoles: roles, Now: now}))
	return ok
}

// maxRoles is how many roles held now are kept of a profile.
const maxRoles = 3

// careerOf is what a profile a search answered says: the likely year of
// birth, by the jobs and the education in the answer and all of the text,
// see rubric.Likely, with what shows it, and the roles held now, see
// career.
func careerOf(prof search.Profile, now time.Time) (born int, reason, roles string) {
	in := make([]rubric.Step, 0, len(prof.Career))
	for _, s := range prof.Career {
		in = append(in, rubric.Step{Education: s.Education, Title: s.Title, Org: s.Org, From: s.From, To: s.To})
	}
	born, reason = rubric.Likely(in, 0, "", prof.Headline, prof.Text, now.Year())
	return born, reason, career(prof.Career)
}

// career is the roles a profile's jobs show as held now. The list itself
// is not kept.
func career(steps []search.Step) string {
	var now []string
	for _, s := range steps {
		if s.Education || s.To != 0 || s.Title == "" || len(now) == maxRoles {
			continue
		}
		role := s.Title
		if s.Org != "" {
			role += ", " + s.Org
		}
		now = append(now, role)
	}
	return strings.Join(now, " · ")
}

// rescore scores again everyone an older rubric scored. The rubric takes
// most of a millisecond a person, so it reads them, scores them outside
// the store's lock, and only then writes the signals back, to everyone
// nothing changed meanwhile.
func (e *Engine) rescore() error {
	start, now := time.Now(), e.Store.Now()
	// Each person as they are, and the age their profile points to, which
	// a newer rubric may read better.
	todo := map[int64]rubric.Person{}
	aged := map[int64]rubric.Person{}
	e.Store.Read(func(d *store.Data) {
		for _, p := range d.People {
			if p.Rubric != rubric.Version {
				in := rubricPerson(p, now)
				todo[p.ID] = in
				if p.Rubric < 11 {
					in.AgeReason = rubric.OnlyShown(in.AgeReason)
				}
				in.BornAbout, in.AgeReason = rubric.Likely(nil, in.BornAbout, in.AgeReason, p.LinkedIn.Headline, p.LinkedIn.Text, readIn(p, now))
				aged[p.ID] = in
			}
		}
	})
	if len(todo) == 0 {
		return nil
	}
	type scored struct {
		sigs  []store.Signal
		score int
	}
	done := make(map[int64]scored, len(todo))
	for id, in := range aged {
		sigs, n := signalsOf(in)
		done[id] = scored{sigs, n}
	}
	err := e.Store.Update(func(d *store.Data) error {
		for _, p := range d.People {
			s, ok := done[p.ID]
			if ok && p.Rubric != rubric.Version && sameFacts(rubricPerson(p, now), todo[p.ID]) {
				p.Signals, p.Score, p.Rubric = s.sigs, s.score, rubric.Version
				p.LinkedIn.BornAbout, p.LinkedIn.AgeReason = aged[p.ID].BornAbout, aged[p.ID].AgeReason
			}
		}
		return nil
	})
	e.log().Info("people scored again by a newer rubric", "people", len(done), "rubric", rubric.Version, "ms", time.Since(start).Milliseconds())
	return err
}

// readIn is the year a person's profile text was read in, which what it
// says of years counts from, or now's when that is not known.
func readIn(p *store.Person, now time.Time) int {
	if at := p.LinkedIn.TextAt; !at.IsZero() {
		return at.Year()
	}
	return now.Year()
}

// rubricPerson is what the rubric reads of a person.
func rubricPerson(p *store.Person, now time.Time) rubric.Person {
	return rubric.Person{
		Name: p.Name, Headline: p.Headline, CurrentRoles: p.LinkedIn.Roles,
		BornAbout: p.LinkedIn.BornAbout, AgeReason: p.LinkedIn.AgeReason, LastActive: p.LinkedIn.LastActive, Now: now,
	}
}

// sameFacts tells whether the rubric reads the same of two people.
func sameFacts(a, b rubric.Person) bool {
	return a.Name == b.Name && a.Headline == b.Headline && a.CurrentRoles == b.CurrentRoles &&
		a.BornAbout == b.BornAbout && a.AgeReason == b.AgeReason && a.LastActive.Equal(b.LastActive)
}

// signalsOf runs the fit rubric over what it reads of a person.
func signalsOf(in rubric.Person) ([]store.Signal, int) {
	sigs := rubric.Signals(in)
	out := make([]store.Signal, 0, len(sigs))
	for _, s := range sigs {
		label := s.Key
		if d := rubric.Lookup(s.Key); d != nil {
			label = d.Label
		}
		out = append(out, store.Signal{Key: s.Key, Label: label, For: s.For, Passage: s.Passage, FoundIn: s.Where})
	}
	return out, rubric.Score(sigs)
}

// score runs the fit rubric over a person as of now. A profile Tim
// rejected is scored like any other: he rejects people who are not a fit
// too, and what they show is what a round learns from (Tim, 29 November
// 2026). Until then a rejected profile lost its signals.
func score(p *store.Person, now time.Time) {
	p.Signals, p.Score = signalsOf(rubricPerson(p, now))
	p.Rubric = rubric.Version
}

// Links finds the LinkedIn profile links in a text, like a list pasted
// from a note, each in one spelling and once, and counts the other links
// in it, like a company page. Words that are no link are passed over. A
// link may come without https:// or www.
func Links(text string) (profiles []string, other int) {
	for _, word := range strings.Fields(text) {
		word = strings.Trim(word, "<>()[]\"',;")
		lower := strings.ToLower(word)
		if !strings.Contains(lower, "://") && !strings.HasPrefix(lower, "www.") && !strings.Contains(lower, "linkedin.com") {
			continue
		}
		if !strings.Contains(lower, "://") {
			word = "https://" + word
		}
		if p := linkedin.Link(word); p != "" {
			if !slices.ContainsFunc(profiles, func(q string) bool { return linkedin.Key(q) == linkedin.Key(p) }) {
				profiles = append(profiles, p)
			}
			continue
		}
		other++
	}
	return profiles, other
}

// cityOf is the city a profile's place gives, in German for one in NRW,
// like "Köln" for "Cologne, North Rhine-Westphalia, Germany", and the
// first part for one elsewhere.
func cityOf(location string) string {
	city, inNRW := place.PlaceInNRW(location)
	if !inNRW {
		city, _, _ = strings.Cut(location, ",")
	}
	return strings.TrimSpace(city)
}

// handleOf is the last part of a profile's link.
func handleOf(profile string) string {
	return profile[strings.LastIndex(profile, "/")+1:]
}

// cmpBool puts false before true.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
