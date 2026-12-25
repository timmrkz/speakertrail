package judge

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Job is the judging under way, as the window shows it. One runs at a
// time: people asked for while it runs join it, and once it found nothing
// left to judge they start one of their own.
type Job struct {
	// State is loading (the model), judging, done, failed or cancelled.
	State string `json:"state"`
	// From says what started it: open, Judge on People, once down New,
	// see store.Data.JudgeOnPeople, rejected, Judge on People under
	// Rejected, see store.Data.JudgeUnderRejected, run, the people a run found, paste, a
	// person whose page Tim pasted, or decided, the people Tim decided
	// on, to see how often the model agrees.
	From string `json:"from"`
	// PersonID is whom it judges now, 0 between two.
	PersonID int64 `json:"person_id,omitempty"`
	// Done of Total people are judged, Failed of them without a verdict.
	Done   int `json:"done"`
	Total  int `json:"total"`
	Failed int `json:"failed"`
	// Model is the title of the model that judges.
	Model     string    `json:"model,omitempty"`
	StartedAt time.Time `json:"started_at"`
	// Fraction is how far it is from 0 to 1, and SecondsLeft about how
	// long is left, from how long earlier judgements took. -1 and nil
	// while there is nothing to measure against.
	Fraction    float64  `json:"fraction"`
	SecondsLeft *float64 `json:"seconds_left"`
	Error       string   `json:"error,omitempty"`
	// Seq is higher for every change than for the one before it, so the
	// window keeps the newer of an answer and an event.
	Seq int64 `json:"seq"`
}

// Ended says whether the job is over.
func (j Job) Ended() bool {
	return j.State == "done" || j.State == "failed" || j.State == "cancelled"
}

// ErrNoModel is judging asked for before a language model is downloaded.
var ErrNoModel = errors.New("download a language model in Settings first. It judges people on this Mac")

// ErrClosed is the answer to judging asked for once the app is closing.
var ErrClosed = errors.New("the app is closing")

// tries is how often the model is asked for a verdict that fits.
const tries = 2

// Judger judges people, one after another.
type Judger struct {
	Store *store.Store
	// Host keeps the model loaded, the one that drafts too.
	Host *language.Host
	// Model is the model that judges and where its file is, an error
	// when none is downloaded.
	Model func() (language.Model, string, error)
	// Check says whether the model's file may be loaded, language.Check
	// in the app. Nil checks nothing.
	Check func(m language.Model) error
	// Ask asks the model for JSON that fits schema, language.AskFor when
	// nil. A test puts its own.
	Ask func(ctx context.Context, s *language.Server, messages []language.Message, schema json.RawMessage, heard func(string)) (language.Answer, error)
	// Told hears the job whenever it changes, and about once a second
	// while it runs. The app sends it to the window as the event judge.
	Told func(Job)
	// Tick is the wait between two tells, a second when nil.
	Tick func() <-chan time.Time
	Log  *slog.Logger

	mu     sync.Mutex
	job    *Job
	queue  []int64
	cancel context.CancelFunc
	seq    int64
	// began is when the person judged now was begun, for how far it is.
	began time.Time
	// idle is closed when the queue runs dry. Tests wait on it.
	idle chan struct{}
	// closed says the app is closing, see Close: nothing more starts.
	closed bool
	// tell sends the changes in order, one goroutine at a time.
	untold  []Job
	telling bool
	told    *sync.Cond
}

func (j *Judger) now() time.Time { return j.Store.Now() }

func (j *Judger) log() *slog.Logger {
	if j.Log != nil {
		return j.Log
	}
	return slog.New(slog.DiscardHandler)
}

func (j *Judger) tick() <-chan time.Time {
	if j.Tick != nil {
		return j.Tick()
	}
	return time.After(time.Second)
}

// Now is the job under way or the last one, nil before the first.
func (j *Judger) Now() *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.job == nil {
		return nil
	}
	out := *j.job
	return &out
}

// Open is Judge on People, down the list Tim is on, filter, see
// store.Data.JudgeList: under any list but Rejected one pass down New as
// People shows it, each person with a profile text once, judged already
// or not, so Judge works whenever someone is new, and each judgement adds
// to the ones before (Tim, 5 December 2026). Under Rejected whom the
// model or the app rejected and the model has not judged on the brief and
// text there are now, and the job is from rejected.
func (j *Judger) Open(filter store.Filter) (Job, error) {
	var ids []int64
	j.Store.Read(func(d *store.Data) {
		ids = d.JudgeList(filter, j.now())
	})
	if store.JudgeListOf(filter) == store.FilterRejected {
		return j.Start("rejected", ids)
	}
	return j.Start("open", ids)
}

// Run judges whom a run found new or read the profile of, who is open
// and not judged yet, once the run ended. Without a model, nobody is
// judged and nothing is said: Judge on People says why when pressed.
func (j *Judger) Run(runID int64) {
	var ids []int64
	j.Store.Read(func(d *store.Data) {
		r := d.Run(runID)
		if r == nil {
			return
		}
		read := map[int64]bool{}
		for _, x := range r.Reads {
			read[x.PersonID] = x.Error == ""
		}
		now := j.now()
		hidden := d.Hidden()
		for _, p := range d.People {
			if (p.FirstRunID == runID || read[p.ID]) && d.Judgeable(p, now, hidden) {
				ids = append(ids, p.ID)
			}
		}
		ids = d.InListOrder(ids, now)
	})
	if len(ids) > 0 {
		_, _ = j.Start("run", ids)
	}
}

// Decided judges everyone Tim decided on himself who is not judged yet,
// so Settings can say how often the model agrees with him.
func (j *Judger) Decided() (Job, error) {
	var ids []int64
	j.Store.Read(func(d *store.Data) {
		for _, p := range d.People {
			if d.Decided(p) && p.LinkedIn.Text != "" && !d.Judged(p) {
				ids = append(ids, p.ID)
			}
		}
	})
	return j.Start("decided", ids)
}

// Start judges the people of ids, after those already asked for, and
// gives the job at once, so the click shows. Without a model it is
// refused. Nobody to judge gives a job that is done.
func (j *Judger) Start(from string, ids []int64) (Job, error) {
	if _, _, err := j.Model(); err != nil {
		return Job{}, err
	}
	j.mu.Lock()
	if j.closed {
		j.mu.Unlock()
		return Job{}, ErrClosed
	}
	going := j.job != nil && !j.job.Ended()
	if !going {
		j.job = &Job{State: "judging", From: from, StartedAt: j.now(), Fraction: -1}
		j.queue = nil
	}
	for _, id := range ids {
		if !slices.Contains(j.queue, id) && (j.job.PersonID != id) {
			j.queue = append(j.queue, id)
			j.job.Total++
		}
	}
	if !going {
		if len(j.queue) == 0 {
			j.job.State, j.job.Fraction = "done", 1
		} else {
			j.idle = make(chan struct{})
			ctx, cancel := context.WithCancel(context.Background())
			j.cancel = cancel
			go j.work(ctx, j.job, j.idle)
		}
	}
	out := j.changed()
	j.mu.Unlock()
	j.tell()
	return out, nil
}

// Close stops the judging under way and returns once it has ended and
// saved what it judged, and nothing starts after it, so judging never
// writes the app's file once the app has closed. A run's end, which
// starts judging, may come after it. The bridge removed the app's folder
// while a judging that a walk's run started still wrote to it (CI on 4
// December 2026). Closing twice, or from several goroutines, is the same.
func (j *Judger) Close() {
	j.mu.Lock()
	j.closed = true
	if j.cancel != nil {
		j.cancel()
	}
	j.mu.Unlock()
	j.Wait()
}

// Cancel stops the judging. Whom it judged keeps the verdict.
func (j *Judger) Cancel() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.job == nil || j.job.Ended() || j.cancel == nil {
		return errors.New("no judging is under way")
	}
	j.cancel()
	return nil
}

// Wait returns once nothing is judged and every change is told, also
// what a job asked for as the one before it ended. Close waits with it,
// and tests do.
func (j *Judger) Wait() {
	for {
		j.mu.Lock()
		idle := j.idle
		j.mu.Unlock()
		if idle == nil {
			break
		}
		<-idle
		j.mu.Lock()
		same := j.idle == idle
		j.mu.Unlock()
		if same {
			break
		}
	}
	j.mu.Lock()
	for j.telling {
		j.cond().Wait()
	}
	j.mu.Unlock()
}

func (j *Judger) cond() *sync.Cond {
	if j.told == nil {
		j.told = sync.NewCond(&j.mu)
	}
	return j.told
}

// changed numbers a change of the job and keeps it to be told. j.mu is
// held.
func (j *Judger) changed() Job {
	j.seq++
	j.job.Seq = j.seq
	j.untold = append(j.untold, *j.job)
	return *j.job
}

// tell tells the changes not told yet, in order.
func (j *Judger) tell() {
	j.mu.Lock()
	if j.telling {
		j.mu.Unlock()
		return
	}
	j.telling = true
	for len(j.untold) > 0 {
		jobs := j.untold
		j.untold = nil
		j.mu.Unlock()
		if j.Told != nil {
			for _, x := range jobs {
				j.Told(x)
			}
		}
		j.mu.Lock()
	}
	j.telling = false
	j.cond().Broadcast()
	j.mu.Unlock()
}

// update changes the job and tells it.
func (j *Judger) update(change func(*Job)) {
	j.mu.Lock()
	change(j.job)
	j.changed()
	j.mu.Unlock()
	j.tell()
}

// measure works out how far the job is, from how long earlier
// judgements took: the middle of them for each person left, less what
// the one under way has taken. j.mu is held.
func (j *Judger) measure(times []int64) {
	job := j.job
	if len(times) == 0 || job.Total == 0 {
		job.Fraction, job.SecondsLeft = -1, nil
		return
	}
	each := float64(middle(times)) / 1000
	spent := 0.0
	if !j.began.IsZero() && job.PersonID != 0 {
		spent = min(j.now().Sub(j.began).Seconds(), each*0.95)
	}
	left := max(float64(job.Total-job.Done)*each-spent, 0)
	job.SecondsLeft = &left
	// It never says it is done before it is.
	job.Fraction = min((float64(job.Done)*each+spent)/(float64(job.Total)*each), 0.99)
}

func middle(ns []int64) int64 {
	s := slices.Clone(ns)
	slices.Sort(s)
	return s[len(s)/2]
}

// work judges what is queued for job, one after the other, until nothing
// is or it is stopped, then closes idle. The job ends under j.mu, in the
// same hold that finds the queue empty, so people asked for after it
// start a job of their own rather than join one that is over.
func (j *Judger) work(ctx context.Context, job *Job, idle chan struct{}) {
	stop := make(chan struct{})
	ticked := make(chan struct{})
	go func() {
		defer close(ticked)
		for {
			select {
			case <-stop:
				return
			case <-j.tick():
				var times []int64
				j.Store.Read(func(d *store.Data) { times = slices.Clone(d.JudgeTimes) })
				j.mu.Lock()
				// Once this job is over, the next one is told by its own.
				if j.job == job && !job.Ended() {
					j.measure(times)
					j.changed()
				}
				j.mu.Unlock()
				j.tell()
			}
		}
	}()
	err := j.judgeAll(ctx)
	close(stop)
	<-ticked
	if err != nil {
		j.mu.Lock()
		if ctx.Err() != nil {
			j.end("cancelled", "")
		} else {
			j.end("failed", Sentence(err.Error()))
		}
		j.mu.Unlock()
		j.tell()
		if ctx.Err() == nil {
			j.log().Warn("judging stopped", "error", err)
		}
	}
	close(idle)
}

// end ends the job in state, with what went wrong. j.mu is held.
func (j *Judger) end(state, problem string) {
	job := j.job
	job.State, job.PersonID, job.SecondsLeft, job.Error = state, 0, nil, problem
	job.Fraction = -1
	if state == "done" {
		job.Fraction = 1
	}
	if j.cancel != nil {
		j.cancel()
		j.cancel = nil
	}
	j.changed()
}

// unanswered is an ask the model gave no answer to, for one person.
type unanswered struct{ error }

func (e unanswered) Unwrap() error { return e.error }

// giveUpAfter is how many people in a row the model may give no answer
// for before the job ends. One such person is passed over, since the next
// Judge goes down the same list and would stop at them again, so nobody
// below was ever judged (the audit of 24 December 2026). As many in a row
// is a model that answers nobody.
const giveUpAfter = 3

// judgeAll holds the model while it judges one person after another. A
// server that stopped answering is let go of at once, and the next
// person has a new one.
func (j *Judger) judgeAll(ctx context.Context) error {
	m, path, err := j.Model()
	if err != nil {
		return err
	}
	if j.Check != nil {
		if err := j.Check(m); err != nil {
			return err
		}
	}
	var s *language.Server
	release := func(time.Duration) {}
	defer func() { release(language.Keep) }()
	// passed is how many people the model gave no answer for since it
	// last gave one, the last of them for refused.
	passed, answered := 0, false
	var refused error
	for {
		j.mu.Lock()
		if len(j.queue) == 0 {
			if passed > 0 && !answered {
				j.end("failed", Sentence(refused.Error()))
			} else {
				j.end("done", "")
			}
			j.mu.Unlock()
			j.tell()
			return nil
		}
		j.mu.Unlock()
		if s == nil {
			if !j.Host.Loaded(path) {
				j.update(func(job *Job) { job.State, job.Model = "loading", m.Title })
			}
			held, letGo, err := j.Host.Hold(ctx, path)
			if err != nil {
				return err
			}
			s, release = held, letGo
			j.update(func(job *Job) { job.State, job.Model = "judging", m.Title })
		}
		j.mu.Lock()
		id := j.queue[0]
		j.queue = j.queue[1:]
		j.job.PersonID, j.began = id, j.now()
		j.changed()
		j.mu.Unlock()
		j.tell()
		ok, err := j.judge(ctx, s, m, id)
		var none unanswered
		switch {
		case err == nil:
			passed, answered = 0, true
		case ctx.Err() != nil || !errors.As(err, &none):
			return err
		default:
			passed, refused = passed+1, err
			if errors.Is(err, language.ErrStalled) {
				release(0)
				s = nil
			}
			if passed == giveUpAfter {
				return err
			}
			j.log().Warn("the language model gave no answer for a person, who is passed over", "person", id, "model", m.Name, "error", err)
		}
		took := j.now().Sub(j.began).Milliseconds()
		var times []int64
		_ = j.Store.Update(func(d *store.Data) error {
			if ok {
				d.JudgedIn(took)
			}
			times = slices.Clone(d.JudgeTimes)
			return nil
		})
		j.mu.Lock()
		j.job.Done++
		if !ok {
			j.job.Failed++
		}
		j.job.PersonID = 0
		j.measure(times)
		j.changed()
		j.mu.Unlock()
		j.tell()
	}
}

// judge judges one person and keeps the verdict on them. ok is false
// when they are gone, have no profile text, or the model's answer did
// not fit twice. An error stops the job, but for unanswered, which
// passes the person over.
func (j *Judger) judge(ctx context.Context, s *language.Server, m language.Model, id int64) (ok bool, err error) {
	var brief, decisions, notes, steps, text string
	found := false
	j.Store.Read(func(d *store.Data) {
		p := d.Person(id)
		if found = p != nil; found {
			brief, text = d.Brief(), p.LinkedIn.Text
			decisions = Decisions(d, id)
			steps = Steps(p.LinkedIn.AgeReason, p.LinkedIn.Text)
			// Tim's note on someone he decided on is mostly the first
			// message he sent or why he turned them down, so the model
			// would read his decision rather than judge. Compare would
			// then only count it back. Whom the model rejected itself is
			// no decision of his, so his note is read.
			if !d.Decided(p) {
				notes = p.Notes
			}
		}
	})
	if !found || text == "" {
		return false, nil
	}
	ask := j.Ask
	if ask == nil {
		ask = func(ctx context.Context, s *language.Server, messages []language.Message, schema json.RawMessage, heard func(string)) (language.Answer, error) {
			return language.AskFor(ctx, j.Host.Client, s, messages, schema, heard)
		}
	}
	var checks store.Checks
	var why string
	read, wrote := 0, 0
	for try := 1; try <= tries; try++ {
		a, err := ask(ctx, s, Messages(brief, decisions, notes, steps, text, j.now()), json.RawMessage(Schema), func(string) {})
		if err != nil {
			return false, unanswered{err}
		}
		read, wrote = read+a.PromptTokens, wrote+a.Written
		if checks, why, err = Parse(a.Text); err == nil {
			break
		}
		// Never the answer itself: it is untrusted and may name them.
		j.log().Warn("the language model's judgement did not fit the schema", "person", id, "model", m.Name, "try", try, "error", err)
	}
	if why == "" {
		return false, nil
	}
	verdict := checks.Verdict()
	of := store.JudgedOf(brief, text)
	rejected := false
	err = j.Store.Update(func(d *store.Data) error {
		if p := d.Person(id); p != nil {
			rejected = d.Judge(p, store.Judgement{Verdict: verdict, Why: why, Model: m.Name, At: j.now(), Of: of, Checks: &checks}, j.now())
			// What the answers of every judgement come to together.
			verdict = p.Judgement.Verdict
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	// By id and counts, never by whom or what, which is personal data.
	j.log().Info("a person was judged", "person", id, "model", m.Name, "verdict", verdict, "rejected", rejected, "read", read, "wrote", wrote)
	return true, nil
}
