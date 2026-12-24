package judge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/store"
)

var t0 = time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func TestParse(t *testing.T) {
	answer := func(own, real, lives, tells string, excluded bool, why string) string {
		return fmt.Sprintf(`{"own_business":%q,"real_thing":%q,"lives_from_it":%q,"tells_story":%q,"shows_it":"no","excluded":%t,"why":%q,"age_why":"","age":0}`, own, real, lives, tells, excluded, why)
	}
	c, why, err := Parse(" " + answer("yes", "yes", "unclear", "no", false, "Runs a ceramics studio\nand  posts about it.") + "\n")
	want := store.Checks{OwnBusiness: store.Yes, RealThing: store.Yes, LivesFromIt: store.Unclear, TellsStory: store.No, ShowsIt: store.No}
	if c.Age == nil || *c.Age != 0 {
		t.Errorf("Parse lost the age of 0: %v", c.Age)
	}
	c.Age = nil
	if err != nil || c != want || why != "Runs a ceramics studio and posts about it." {
		t.Errorf("Parse = %+v, %q, %v", c, why, err)
	}
	// Control and bidi characters never reach the window.
	if _, why, err := Parse(`{"own_business":"no","real_thing":"no","lives_from_it":"no","tells_story":"no","shows_it":"yes","excluded":true,"why":"Coach\u0007ing,\u202e no\u200b product.","age_why":"","age":0}`); err != nil || why != "Coaching, no product." {
		t.Errorf("Parse kept what cannot be written: %q, %v", why, err)
	}
	for _, bad := range []string{
		answer("maybe", "yes", "yes", "yes", false, "Runs a ceramics studio."),
		answer("yes", "yes", "yes", "", false, "Runs a ceramics studio."),
		`{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","shows_it":"yes","why":"Runs a studio."}`,
		`{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","excluded":false,"why":"Runs a studio.","age_why":"","age":0}`,
		`{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","excluded":false,"why":"Runs a studio.","age_why":"","age":0}`,
		`{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","shows_it":"yes","excluded":false}`,
		`{"verdict":"ask","why":"Runs a ceramics studio."}`,
		strings.TrimSuffix(answer("no", "no", "no", "no", true, "Coach."), "}") + `,"score":3}`,
		answer("no", "no", "no", "no", true, "Coach.") + " more",
		answer("no", "no", "no", "no", true, "Co"),
		answer("no", "no", "no", "no", true, strings.Repeat("a", whyMost)),
		`not json`,
	} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("Parse took %s", bad)
		}
	}
}

// The schema asks for the answers in the order of the questions, then
// excluded, then why, so the model writes why once it has answered.
func TestTheSchemaAsksTheQuestionsInOrder(t *testing.T) {
	var schema struct {
		Required []string `json:"required"`
	}
	if err := json.Unmarshal([]byte(Schema), &schema); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, q := range store.Questions {
		want = append(want, q.Key)
	}
	want = append(want, "excluded", "why", "age_why", "age")
	if !slices.Equal(schema.Required, want) {
		t.Errorf("the schema asks for %v, want %v", schema.Required, want)
	}
	for i, q := range store.Questions {
		if !strings.Contains(Format, fmt.Sprintf("%d. %s: %s", i+1, q.Key, q.Ask)) {
			t.Errorf("Format does not ask %s", q.Key)
		}
	}
	// An exclusion rejects at once, so it is only for whom the brief
	// rules out. Tim's report of 4 December 2026, 19:11: the model
	// excluded software and people without posts, and 40 of 69 people
	// left All at once.
	if !strings.Contains(Format, "excluded is true only when the person is one of those the brief lists as not for the podcast") {
		t.Error("Format lets the model exclude for anything")
	}
}

// person adds an invented person with a profile text.
func person(d *store.Data, s *store.Search, n int, headline string) *store.Person {
	p, _ := d.AddFound(store.Found{
		URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", n), Name: fmt.Sprintf("Probe Person%d", n),
		Headline: headline, Roles: headline, City: "Köln",
		Text: fmt.Sprintf("# Probe Person%d\n\n%s\n\n## About\n\nKöln.", n, headline),
	}, s, 1, t0)
	return p
}

// Tim's own decisions are the examples: whom he connected with, with
// the reason of his first message, and whom he rejected himself, with
// his note. A round's rejections were guesses, and the person judged is
// never their own example.
func TestDecisionsAreTimsOwn(t *testing.T) {
	st, err := store.Open(t.TempDir(), func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	var judged int64
	err = st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		maker := person(d, s, 1, "Inhaberin, Probe Keramik")
		maker.Notes = "Hallo Probe, schön mit dir zu connecten. Du bist mir aufgefallen, weil du in Köln Tassen töpferst. Ich würde dich gern einladen."
		d.Connect(maker, true, t0)
		trainer := person(d, s, 2, "Personal Trainer")
		trainer.LinkedIn.Review, trainer.Notes = "rejected", "Just another personal trainer."
		guessed := person(d, s, 3, "Social Media Beraterin")
		guessed.LinkedIn.Review = "rejected"
		d.Rounds = append(d.Rounds, &store.Round{N: 1, At: t0, Rejected: []int64{guessed.ID}})
		roaster := person(d, s, 5, "Inhaber, Probe Rösterei")
		roaster.Draft = "Hallo Probe, freut mich. Du bist mir aufgefallen, weil du in Bonn Kaffee röstest."
		d.Connect(roaster, true, t0)
		self := person(d, s, 4, "Gründer, Probe Brauerei")
		d.Connect(self, true, t0)
		judged = self.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		got := Decisions(d, judged)
		for _, want := range []string{
			"- ask: Inhaberin, Probe Keramik. Tim: du in Köln Tassen töpferst\n",
			"- ask: Inhaber, Probe Rösterei. Tim: du in Bonn Kaffee röstest\n",
			"- no: Personal Trainer. Tim: Just another personal trainer.\n",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("the decisions lack %q:\n%s", want, got)
			}
		}
		for _, never := range []string{"Social Media Beraterin", "Probe Brauerei", "Probe Person"} {
			if strings.Contains(got, never) {
				t.Errorf("the decisions hold %q:\n%s", never, got)
			}
		}
	})
	empty, _ := store.Open(t.TempDir(), func() time.Time { return t0 })
	empty.Read(func(d *store.Data) {
		if got := Decisions(d, 0); got != "" {
			t.Errorf("nobody decided on, yet %q", got)
		}
	})
}

type rig struct {
	st    *store.Store
	clock *clock
	j     *Judger
	asks  atomic.Int32
	// block makes the model wait until the ask is stopped, and blocked
	// hears that it waits.
	block   atomic.Bool
	blocked chan struct{}
	// garbled makes the model answer what fits no schema.
	garbled atomic.Bool
	// refuse is what the model answers instead of a verdict for a profile
	// that holds its key, "" for every profile, and loads counts how often
	// it was loaded.
	refuse map[string]error
	loads  atomic.Int32
	host   *language.Host
	mu     sync.Mutex
	told   []Job
	// prompts is every user turn the model was asked.
	prompts []string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{clock: &clock{now: t0}, blocked: make(chan struct{}, 1)}
	st, err := store.Open(t.TempDir(), r.clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	r.st = st
	host := &language.Host{
		Launch: func(context.Context, string) (*language.Server, error) {
			r.loads.Add(1)
			return &language.Server{URL: "http://127.0.0.1:1"}, nil
		},
		Idle: func(time.Duration, func()) func() bool { return func() bool { return true } },
	}
	t.Cleanup(host.Close)
	r.host = host
	m := language.Models()[0]
	r.j = &Judger{
		Store: st, Host: host,
		Model: func() (language.Model, string, error) { return m, "/models/" + m.Name, nil },
		Ask: func(ctx context.Context, _ *language.Server, msgs []language.Message, schema json.RawMessage, _ func(string)) (language.Answer, error) {
			r.asks.Add(1)
			if len(msgs) == 2 {
				r.mu.Lock()
				r.prompts = append(r.prompts, msgs[1].Content)
				r.mu.Unlock()
			}
			if r.block.Load() {
				select {
				case r.blocked <- struct{}{}:
				default:
				}
				<-ctx.Done()
				return language.Answer{}, ctx.Err()
			}
			if string(schema) != Schema {
				return language.Answer{}, errors.New("the model was not held to the schema")
			}
			if len(msgs) != 2 || !strings.Contains(msgs[0].Content, "My First Memory") {
				return language.Answer{}, errors.New("the brief is not the system turn")
			}
			if !strings.Contains(msgs[1].Content, "Today is 2 December 2026.\n") {
				return language.Answer{}, errors.New("the model is not told today's date, which dates the posts")
			}
			if !strings.HasSuffix(msgs[0].Content, Format) || !strings.Contains(Format, store.Questions[3].Ask) {
				return language.Answer{}, errors.New("the model is not told the questions and how to answer")
			}
			if strings.Contains(msgs[0].Content, "Tim's own decisions") {
				return language.Answer{}, errors.New("other people's headlines are in the system turn")
			}
			r.clock.Add(4 * time.Second)
			if r.garbled.Load() {
				return language.Answer{Text: `{"own_business":"perhaps"}`}, nil
			}
			_, profile, _ := strings.Cut(msgs[1].Content, "Their LinkedIn profile:")
			for words, err := range r.refuse {
				if strings.Contains(profile, words) {
					return language.Answer{}, err
				}
			}
			switch {
			case strings.Contains(profile, "Keramik"):
				return language.Answer{Text: `{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","shows_it":"yes","excluded":false,"why":"Makes ceramics by hand in Köln.","age_why":"","age":0}`}, nil
			case strings.Contains(profile, "Personal Trainer") && strings.Contains(msgs[0].Content, "Trainers welcome"):
				return language.Answer{Text: `{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","shows_it":"yes","excluded":false,"why":"Trains people in a studio of their own.","age_why":"","age":0}`}, nil
			case strings.Contains(profile, "Personal Trainer"):
				return language.Answer{Text: `{"own_business":"yes","real_thing":"no","lives_from_it":"unclear","tells_story":"no","shows_it":"yes","excluded":true,"why":"A personal trainer, no product.","age_why":"","age":0}`}, nil
			}
			return language.Answer{Text: `{"own_business":"unclear","real_thing":"unclear","lives_from_it":"unclear","tells_story":"no","shows_it":"unclear","excluded":false,"why":"The profile shows too little.","age_why":"","age":0}`}, nil
		},
		Told: func(j Job) {
			r.mu.Lock()
			r.told = append(r.told, j)
			r.mu.Unlock()
		},
		Tick: func() <-chan time.Time { return nil },
	}
	return r
}

// people adds three open people with a profile text, one without, and
// one Tim connected with.
func (r *rig) people(t *testing.T) (ids []int64) {
	t.Helper()
	err := r.st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Gründer Köln", 0, t0)
		for i, h := range []string{"Inhaberin, Probe Keramik", "Personal Trainer", "Gründer, Probe Labs"} {
			ids = append(ids, person(d, s, i+1, h).ID)
		}
		bare, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/probe-bare", Name: "Probe Bare", Headline: "Inhaber"}, s, 1, t0)
		_ = bare
		d.Connect(person(d, s, 9, "Inhaber, Probe Café"), true, t0)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func (r *rig) judgement(id int64) *store.Judgement {
	var out *store.Judgement
	r.st.Read(func(d *store.Data) {
		if p := d.Person(id); p != nil && p.Judgement != nil {
			j := *p.Judgement
			out = &j
		}
	})
	return out
}

// Judge on People judges every open person with a profile text, keeps
// the verdict on each, and the fit reads it: whom it turns down sinks,
// and its profile is rejected at once, as is a maybe whose fit stays
// at 15 or less. Pressed again, it judges whoever is still open once more,
// and the answers add up.
func TestJudgeOpenPeople(t *testing.T) {
	r := newRig(t)
	ids := r.people(t)
	job, err := r.j.Open("new")
	if err != nil || job.Total != 3 || job.From != "open" || job.Ended() {
		t.Fatalf("Open = %+v, %v", job, err)
	}
	r.j.Wait()
	if now := r.j.Now(); now == nil || now.State != "done" || now.Done != 3 || now.Failed != 0 || now.Fraction != 1 {
		t.Fatalf("after judging: %+v", now)
	}
	want := []string{store.Ask, store.No, store.Maybe}
	for i, id := range ids {
		j := r.judgement(id)
		if j == nil || j.Verdict != want[i] || j.Model == "" || !j.At.After(t0) {
			t.Errorf("person %d: %+v, want %s", i, j, want[i])
		}
	}
	r.st.Read(func(d *store.Data) {
		if len(d.JudgeTimes) != 3 || d.JudgeTimes[0] != 4000 {
			t.Errorf("judge times %v", d.JudgeTimes)
		}
		maker, trainer := d.Person(ids[0]), d.Person(ids[1])
		fm, parts := d.Fit(maker, r.clock.Now())
		ft, _ := d.Fit(trainer, r.clock.Now())
		if parts[0].Why != "Makes ceramics by hand in Köln." || parts[0].Points <= 0 || ft >= fm || ft > 20 {
			t.Errorf("fit of the maker %d %+v, of the trainer %d", fm, parts[0], ft)
		}
		maybe := d.Person(ids[2])
		if !store.JudgingRejected(trainer) || maker.Rejected() || !store.JudgingRejected(maybe) || store.AutoRejectedBecause(trainer) != "" {
			t.Errorf("rejected: the maker %v, the trainer %v, the maybe %v", maker.Rejected(), trainer.Rejected(), maybe.Rejected())
		}
		if fit, _ := d.Fit(maybe, r.clock.Now()); fit > store.FitCut || store.AutoRejectedBecause(maybe) != fmt.Sprintf("A fit of %d, 15 or less", fit) {
			t.Errorf("the maybe: fit %d, because %q", fit, store.AutoRejectedBecause(maybe))
		}
	})
	// Judged on this brief and text, everyone under New is judged once
	// more, and the answers add up. Whom judging rejected waits under
	// Rejected.
	if job, _ := r.j.Open("new"); job.Total != 1 {
		t.Errorf("judged again: %+v", job)
	}
	r.j.Wait()
	if j := r.judgement(ids[0]); j == nil || len(j.Each) != 2 || j.Verdict != store.Ask || j.Rejected {
		t.Errorf("the maker judged again: %+v", j)
	}
	if j := r.judgement(ids[1]); j == nil || len(j.Each) != 0 || j.Verdict != store.No || !j.Rejected {
		t.Errorf("the trainer was judged again: %+v", j)
	}
	// A new brief asks for everyone under New again, and only them, so
	// the count is of the list Tim is on. Tim, 8 December 2026, of 191
	// with 92 under New: "where does the one hundred ninety one come
	// from?"
	err = r.st.Update(func(d *store.Data) error {
		return d.SetSetting(store.JudgeBrief, json.RawMessage(`"You help Tim find guests for My First Memory. Makers only."`), t0)
	})
	if err != nil {
		t.Fatal(err)
	}
	if job, _ := r.j.Open("new"); job.Total != 1 {
		t.Errorf("under New after a new brief: %+v", job)
	}
	r.j.Wait()
	// Under Rejected it judges whom judging rejected, so a looser brief
	// can open them.
	job, err = r.j.Open("rejected")
	if err != nil || job.Total != 2 || job.From != "rejected" {
		t.Errorf("under Rejected after a new brief: %+v, %v", job, err)
	}
	r.j.Wait()
	r.st.Read(func(d *store.Data) {
		if trainer := d.Person(ids[1]); !d.Judged(trainer) {
			t.Errorf("the trainer was not judged on the new brief under Rejected: %+v", trainer.Judgement)
		}
	})
	if job, _ := r.j.Open("rejected"); job.Total != 0 {
		t.Errorf("under Rejected once judged on the brief: %+v", job)
	}
	r.j.Wait()
	// Every change was told, and the last is what Now says.
	r.mu.Lock()
	last := r.told[len(r.told)-1]
	r.mu.Unlock()
	if now := r.j.Now(); last.Seq != now.Seq || last.State != "done" {
		t.Errorf("told last %+v, now %+v", last, now)
	}
}

// An answer that does not fit twice leaves the person without a verdict
// and counts as failed. The job goes on.
func TestAnAnswerThatDoesNotFit(t *testing.T) {
	r := newRig(t)
	ids := r.people(t)
	r.garbled.Store(true)
	if _, err := r.j.Start("open", ids[:2]); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	now := r.j.Now()
	if now.State != "done" || now.Done != 2 || now.Failed != 2 || r.asks.Load() != 4 {
		t.Errorf("after garbled answers: %+v, %d asks", now, r.asks.Load())
	}
	if r.judgement(ids[0]) != nil {
		t.Error("a garbled answer was kept")
	}
}

// Someone the model gives no answer for is passed over, whoever they are
// on the list, and everyone else is judged. Before, the job ended at
// them, and since the next Judge went down the same list, nobody below
// was ever judged (the audit of 24 December 2026).
func TestOneWithoutAnAnswerIsPassedOver(t *testing.T) {
	tooLong := errors.New("the language model reported an error: request exceeds the available context size")
	for _, tc := range []struct {
		name  string
		err   error
		loads int32
	}{
		{"a prompt it refuses", tooLong, 1},
		// A server that hangs or is gone is let go of, and whoever comes
		// next has a new one.
		{"a server that stopped answering", language.ErrStalled, 2},
	} {
		for at, words := range []string{"Probe Keramik", "Personal Trainer", "Probe Labs"} {
			t.Run(fmt.Sprintf("%s for person %d", tc.name, at+1), func(t *testing.T) {
				r := newRig(t)
				ids := r.people(t)
				r.refuse = map[string]error{words: tc.err}
				if _, err := r.j.Start("open", ids); err != nil {
					t.Fatal(err)
				}
				r.j.Wait()
				if now := r.j.Now(); now.State != "done" || now.Error != "" || now.Done != 3 || now.Failed != 1 {
					t.Errorf("ended as %+v", now)
				}
				for i, id := range ids {
					if got := r.judgement(id) != nil; got != (i != at) {
						t.Errorf("person %d judged: %v", i+1, got)
					}
				}
				// Nobody comes after the last, so no model is loaded for them.
				want := tc.loads
				if at == len(ids)-1 {
					want = 1
				}
				if got := r.loads.Load(); got != want {
					t.Errorf("the model was loaded %d times, want %d", got, want)
				}
			})
		}
	}
}

// A model that answers nobody ends the job and says why, after a few
// people rather than all of them, or at the end of a shorter list.
func TestAModelThatAnswersNobodyEndsTheJob(t *testing.T) {
	for _, tc := range []struct{ people, asked int }{{1, 1}, {2, 2}, {giveUpAfter, giveUpAfter}, {giveUpAfter + 5, giveUpAfter}} {
		r := newRig(t)
		var ids []int64
		if err := r.st.Update(func(d *store.Data) error {
			s, _ := d.AddSearch("Gründer Köln", 0, t0)
			for i := range tc.people {
				name := "Probe " + strings.Repeat("a", i+1)
				p, _ := d.AddFound(store.Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", i), Name: name, Headline: name, Text: "# " + name}, s, 1, t0)
				ids = append(ids, p.ID)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		r.refuse = map[string]error{"": errors.New("the language model reported an error: out of memory")}
		if _, err := r.j.Start("open", ids); err != nil {
			t.Fatal(err)
		}
		r.j.Wait()
		if now := r.j.Now(); now.State != "failed" || now.Error != "The language model reported an error: out of memory." || now.Total != tc.people || int(r.asks.Load()) != tc.asked {
			t.Errorf("%d people: ended as %+v after %d asks, want %d", tc.people, now, r.asks.Load(), tc.asked)
		}
	}
}

// Only people in a row end the job, so some here and there on a long list,
// more of them than giveUpAfter, never do.
func TestPeopleWithoutAnAnswerApartDoNotEndTheJob(t *testing.T) {
	r := newRig(t)
	var ids []int64
	if err := r.st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Gründer Köln", 0, t0)
		for i := range 4 * giveUpAfter {
			name := "Probe " + strings.Repeat("a", i+1)
			text := "# " + name
			if i%giveUpAfter == 0 {
				text += "\n\nZu lang"
			}
			p, _ := d.AddFound(store.Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", i), Name: name, Headline: name, Text: text}, s, 1, t0)
			ids = append(ids, p.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r.refuse = map[string]error{"Zu lang": errors.New("the language model reported an error: too long")}
	if _, err := r.j.Start("open", ids); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	if now := r.j.Now(); now.State != "done" || now.Done != 12 || now.Failed != 4 {
		t.Errorf("ended as %+v, want 12 done and 4 of them failed", now)
	}
}

// A very long note is cut, so it never pushes the profile out of what the
// model can read.
func TestALongNoteIsCut(t *testing.T) {
	got := Messages("brief", "", strings.Repeat("ä", 50_000), "", "PROFILE", t0)[1].Content
	if n := utf8.RuneCountInString(got); n > noteMost+200 || !strings.Contains(got, "ä…\n") || !strings.HasSuffix(got, "PROFILE") {
		t.Errorf("%d letters, ending %q", n, got[len(got)-40:])
	}
}

// Stop ends the job, and whom it judged keeps the verdict.
func TestCancel(t *testing.T) {
	r := newRig(t)
	ids := r.people(t)
	r.block.Store(true)
	if _, err := r.j.Start("open", ids); err != nil {
		t.Fatal(err)
	}
	<-r.blocked
	if err := r.j.Cancel(); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	if now := r.j.Now(); now.State != "cancelled" || now.Done != 0 {
		t.Errorf("after Stop: %+v", now)
	}
	if err := r.j.Cancel(); err == nil {
		t.Error("Stop with nothing under way")
	}
}

// Close, as the app closes, stops the judging under way and returns once
// it ended, and nothing judges after it, whoever asks: the bridge removed
// the app's folder while a judging a walk's run started still wrote to it
// (CI on 4 December 2026). The app closes from several goroutines at once
// when Cmd+Q and the shutdown hook meet.
func TestCloseStopsJudgingForGood(t *testing.T) {
	r := newRig(t)
	ids := r.people(t)
	r.block.Store(true)
	if _, err := r.j.Start("open", ids); err != nil {
		t.Fatal(err)
	}
	<-r.blocked
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(r.j.Close)
	}
	wg.Wait()
	if now := r.j.Now(); now.State != "cancelled" || now.Done != 0 {
		t.Errorf("after Close: %+v", now)
	}
	asks := r.asks.Load()
	r.block.Store(false)
	if _, err := r.j.Start("open", ids); !errors.Is(err, ErrClosed) {
		t.Errorf("Start after Close: %v", err)
	}
	if _, err := r.j.Open("new"); !errors.Is(err, ErrClosed) {
		t.Errorf("Judge after Close: %v", err)
	}
	r.j.Wait()
	if n := r.asks.Load(); n != asks {
		t.Errorf("the model was asked %d times after Close", n-asks)
	}
	if j := r.judgement(ids[0]); j != nil {
		t.Errorf("judged after Close: %+v", j)
	}
}

// Without a model nothing starts.
func TestNoModel(t *testing.T) {
	r := newRig(t)
	r.j.Model = func() (language.Model, string, error) { return language.Model{}, "", ErrNoModel }
	if _, err := r.j.Open("new"); !errors.Is(err, ErrNoModel) {
		t.Errorf("Open without a model: %v", err)
	}
}

// Judge on People, a run's new people and Compare in Settings can all ask
// at once. They join one job, nobody is judged twice in it, and every
// change is told in order.
func TestJudgingFromSeveralGoroutines(t *testing.T) {
	r := newRig(t)
	ids := r.people(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			switch i % 4 {
			case 0:
				_, _ = r.j.Open("new")
			case 1:
				_, _ = r.j.Start("run", ids)
			case 2:
				_, _ = r.j.Decided()
			default:
				_ = r.j.Now()
			}
		})
	}
	wg.Wait()
	r.j.Wait()
	for _, id := range ids {
		if r.judgement(id) == nil {
			t.Errorf("person %d not judged", id)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := 1; i < len(r.told); i++ {
		if r.told[i].Seq <= r.told[i-1].Seq {
			t.Fatalf("told out of order: %d after %d", r.told[i].Seq, r.told[i-1].Seq)
		}
	}
}

// After a run, whom it found new or read the profile of is judged, if
// open, and nobody else.
func TestARunsPeopleAreJudged(t *testing.T) {
	r := newRig(t)
	var found, read, before int64
	err := r.st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		run := d.NewID()
		d.Runs = append(d.Runs, &store.Run{ID: run, Kind: "manual", StartedAt: t0})
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/probe-neu", Name: "Probe Neu", Headline: "Inhaberin, Probe Keramik",
			Text: "# Probe Neu\n\nInhaberin, Probe Keramik"}, s, run, t0)
		found = p.ID
		q := person(d, s, 2, "Gründer, Probe Labs")
		q.FirstRunID = 0
		d.Run(run).Reads = append(d.Run(run).Reads, store.Read{PersonID: q.ID, At: t0})
		read = q.ID
		o := person(d, s, 3, "Personal Trainer")
		o.FirstRunID = 0
		before = o.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var run int64
	r.st.Read(func(d *store.Data) { run = d.Runs[0].ID })
	r.j.Run(run)
	r.j.Wait()
	if r.judgement(found) == nil || r.judgement(read) == nil || r.judgement(before) != nil {
		t.Errorf("judged %v %v %v", r.judgement(found), r.judgement(read), r.judgement(before))
	}
	if now := r.j.Now(); now.From != "run" || now.Total != 2 {
		t.Errorf("job %+v", now)
	}
}

// Tim's note on someone he connected with is mostly the first message he
// sent, and on someone he rejected why he did, so the model never reads
// it when it judges them, or Compare would count his own decision back.
// His note on someone open it reads.
func TestTimsNoteOnWhomHeDecidedOnStaysOut(t *testing.T) {
	r := newRig(t)
	var open int64
	err := r.st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Gründer Köln", 0, t0)
		c := person(d, s, 1, "Inhaberin, Probe Keramik")
		c.Notes = "Hallo Probe, freut mich mit dir zu connecten, weil du Tassen töpferst."
		d.Connect(c, true, t0)
		x := person(d, s, 2, "Personal Trainer")
		x.LinkedIn.Review, x.Notes = "rejected", "Just another trainer, no thanks."
		o := person(d, s, 3, "Gründer, Probe Labs")
		o.Notes = "Met at the Probe market."
		open = o.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if job, err := r.j.Decided(); err != nil || job.Total != 2 {
		t.Fatalf("Decided = %+v, %v", job, err)
	}
	r.j.Wait()
	if _, err := r.j.Open("new"); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	r.mu.Lock()
	prompts := slices.Clone(r.prompts)
	r.mu.Unlock()
	if len(prompts) != 3 {
		t.Fatalf("%d asks, want 3", len(prompts))
	}
	for _, p := range prompts[:2] {
		note, _, _ := strings.Cut(p, "Their LinkedIn profile:")
		note = note[strings.Index(note, "Tim's note on them:"):]
		if strings.TrimSpace(note) != "Tim's note on them: none" {
			t.Errorf("judging whom he decided on, the model read %q", note)
		}
	}
	if !strings.Contains(prompts[2], "Tim's note on them: Met at the Probe market.") {
		t.Errorf("judging %d, the model did not read his note:\n%s", open, prompts[2])
	}
}

// Someone asked for just as a judging ends, here as the model is let
// go, starts a judging of their own rather than join the one that is
// over and never be judged.
func TestAPersonAskedForAsAJudgingEnds(t *testing.T) {
	r := newRig(t)
	ids := r.people(t)
	var once sync.Once
	r.host.Idle = func(time.Duration, func()) func() bool {
		once.Do(func() {
			if _, err := r.j.Start("run", ids[2:]); err != nil {
				t.Error(err)
			}
		})
		return func() bool { return true }
	}
	if _, err := r.j.Start("open", ids[:2]); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	for _, id := range ids {
		if r.judgement(id) == nil {
			t.Errorf("person %d was never judged", id)
		}
	}
	if now := r.j.Now(); now == nil || now.State != "done" || now.From != "run" || now.Done != 1 || now.Total != 1 {
		t.Errorf("the last judging %+v", now)
	}
}

// Whom the model turns down is rejected at once, Tim's choice of 2
// December 2026, and a click opens them again for good: a new brief and
// another no never reject them again. A rejection of the model's is no
// decision of Tim's, so it is no example and Compare does not count it.
func TestWhomTheModelTurnsDownIsRejectedUntilTakenBack(t *testing.T) {
	r := newRig(t)
	ids := r.people(t)
	trainer := ids[1]
	if _, err := r.j.Open("new"); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	r.st.Read(func(d *store.Data) {
		p := d.Person(trainer)
		if !store.JudgingRejected(p) || d.Decided(p) {
			t.Errorf("model rejected %v, decided by Tim %v", store.JudgingRejected(p), d.Decided(p))
		}
		if strings.Contains(Decisions(d, 0), "Personal Trainer") {
			t.Error("the model's own rejection is one of Tim's examples")
		}
	})
	if job, _ := r.j.Decided(); job.Total != 1 {
		t.Errorf("Compare judges %d, want only whom Tim connected with", job.Total)
	}
	r.j.Wait()
	// Tim opens them again with a click on the person.
	if err := r.st.Update(func(d *store.Data) error {
		d.Reviewed(d.Person(trainer), "confirmed", r.clock.Now())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if j := r.judgement(trainer); j == nil || !j.TakenBack || j.Verdict != store.No {
		t.Fatalf("after Tim took it back: %+v", j)
	}
	// A new brief judges them again, no again, and leaves them open.
	if err := r.st.Update(func(d *store.Data) error {
		return d.SetSetting(store.JudgeBrief, json.RawMessage(`"You help Tim find guests for My First Memory. Makers only."`), t0)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.j.Open("new"); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	r.st.Read(func(d *store.Data) {
		p := d.Person(trainer)
		if p.Rejected() || p.Judgement.Verdict != store.No || !p.Judgement.TakenBack || !p.Judgement.At.After(t0.Add(12*time.Second)) {
			t.Errorf("judged again after Tim took it back: rejected %v, %+v", p.Rejected(), p.Judgement)
		}
	})
}

// A looser brief judges again whom the model rejected, and opens whoever
// it no longer turns down.
func TestALooserBriefOpensWhomItNoLongerTurnsDown(t *testing.T) {
	r := newRig(t)
	ids := r.people(t)
	trainer := ids[1]
	if _, err := r.j.Open("new"); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	if j := r.judgement(trainer); j == nil || !j.Rejected {
		t.Fatalf("not rejected: %+v", j)
	}
	// The model's rejection is no decision of Tim's, so judged again it
	// reads his note.
	if err := r.st.Update(func(d *store.Data) error {
		d.Person(trainer).Notes = "Met at the Probe market."
		return d.SetSetting(store.JudgeBrief, json.RawMessage(`"You help Tim find guests for My First Memory. Trainers welcome."`), t0)
	}); err != nil {
		t.Fatal(err)
	}
	// Judge under Rejected judges them on the new brief.
	if _, err := r.j.Open("rejected"); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	r.st.Read(func(d *store.Data) {
		if p := d.Person(trainer); p.Rejected() || p.Judgement.Verdict != store.Ask {
			t.Errorf("on the looser brief: rejected %v, %+v", p.Rejected(), p.Judgement)
		}
	})
	r.mu.Lock()
	read := slices.ContainsFunc(r.prompts, func(p string) bool { return strings.Contains(p, "Tim's note on them: Met at the Probe market.") })
	r.mu.Unlock()
	if !read {
		t.Error("judged again, the model did not read Tim's note")
	}
}

// Judge on People works down New from the top, in the order People
// shows it, so Tim sees where it is. Tim, 2 December 2026: "why does it
// not take top to bottom".
func TestJudgeWorksDownTheListFromTheTop(t *testing.T) {
	r := newRig(t)
	err := r.st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Gründer Köln", 0, t0)
		// Added in the order the list never shows them.
		for i, h := range []string{"Personal Trainer", "Gründer, Probe Labs", "Inhaberin, Probe Keramik"} {
			person(d, s, 3-i, h)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, brief := range []string{"first", "again"} {
		var want []string
		r.st.Read(func(d *store.Data) {
			list, _, _ := d.ListPeople(store.PeopleQuery{Filter: "new", Now: r.clock.Now()})
			for _, p := range list {
				want = append(want, p.LinkedIn.Headline)
			}
		})
		r.mu.Lock()
		r.prompts = nil
		r.mu.Unlock()
		// A new brief each time, so everyone is judged again.
		if err := r.st.Update(func(d *store.Data) error {
			return d.SetSetting(store.JudgeBrief, json.RawMessage(`"You help Tim find guests for My First Memory, `+brief+`."`), t0)
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := r.j.Open("new"); err != nil {
			t.Fatal(err)
		}
		r.j.Wait()
		r.mu.Lock()
		var got []string
		for _, p := range r.prompts {
			_, profile, _ := strings.Cut(p, "Their LinkedIn profile:")
			for _, h := range want {
				if strings.Contains(profile, h) {
					got = append(got, h)
				}
			}
		}
		r.mu.Unlock()
		if !slices.Equal(got[:min(len(got), len(want))], want) {
			t.Errorf("%s judged %q, People shows %q", brief, got, want)
		}
	}
}

// The model gives an age with what shows it, or 0 when nothing hints at
// one, and an age no guest has is a slip it is asked again for.
func TestParseReadsTheAge(t *testing.T) {
	answer := func(age int, why string) string {
		return fmt.Sprintf(`{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","shows_it":"yes","excluded":false,"why":"Töpfert.","age_why":%q,"age":%d}`, why, age)
	}
	c, _, err := Parse(answer(36, "Abitur 2008,\n Studium bis 2014"))
	if err != nil || c.AgeOf() != 36 || c.AgeWhy != "Abitur 2008, Studium bis 2014" {
		t.Errorf("Parse = %+v, %v", c, err)
	}
	if c, _, err := Parse(answer(0, "")); err != nil || c.Age == nil || *c.Age != 0 || c.AgeWhy != "" {
		t.Errorf("no age: %+v, %v", c, err)
	}
	for _, bad := range []string{
		answer(7, "Kind."),
		answer(120, "Alt."),
		answer(40, strings.Repeat("a", whyMost)),
		answer(36, " "),
		`{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","shows_it":"yes","excluded":false,"why":"Töpfert.","age":36}`,
	} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("Parse took %s", bad)
		}
	}
}

// The model reads how the age is asked, and the dated step the app's
// guess comes from when the profile text lost it, never the age it makes,
// so the model is not drawn to the app's age.
func TestTheModelIsAskedTheAge(t *testing.T) {
	today := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	if !strings.Contains(Format, AgeAsk) {
		t.Error("Format does not ask the age")
	}
	if strings.Contains(AgeAsk, "too young") {
		t.Error("the age is asked as if the app's guess were too young")
	}
	shown := "# Probe\n\nKeramik.\n\n## Education\n\n### Master of Arts at Hochschule Beispiel\n\n2003 - 2005\n\n"
	steps := Steps("Master from 2005", "# Probe\n\nKeramik.")
	if steps != "Master from 2005" || Steps("", "# Probe") != "" || Steps("Master from 2003", shown) != "" {
		t.Errorf("steps %q, %q", steps, Steps("Master from 2003", shown))
	}
	m := Messages("Brief.", "", "", steps, "# Probe\n\nKeramik.", today)
	if !strings.Contains(m[1].Content, "A dated step the search found, which the profile may no longer show: Master from 2005\n\nTheir LinkedIn profile:") {
		t.Errorf("the user's turn: %q", m[1].Content)
	}
	if m := Messages("Brief.", "", "", "", "# Probe", today); strings.Contains(m[1].Content, "dated step") {
		t.Errorf("a step where there is none: %q", m[1].Content)
	}
}

// Judging tells the model the dated step the search answered, so it
// reads it beside a profile text that lost it.
func TestJudgingTellsTheModelTheStepsAge(t *testing.T) {
	r := newRig(t)
	_ = r.st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p := person(d, s, 1, "Inhaberin, Probe Keramik")
		p.LinkedIn.BornAbout, p.LinkedIn.AgeReason = 1990, "Diplom from 2010"
		return nil
	})
	if _, err := r.j.Open("new"); err != nil {
		t.Fatal(err)
	}
	r.j.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.prompts) != 1 || !strings.Contains(r.prompts[0], "may no longer show: Diplom from 2010\n") {
		t.Errorf("the model was asked %q", r.prompts)
	}
}
