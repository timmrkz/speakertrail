package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/rubric"
)

// Judge on People judges only the open people Tim sees, with a profile
// text and no verdict on the brief there is now: never whom he snoozed,
// whom an exclusion hides, whom he connected with or rejected.
func TestToJudgeTakesOnlyTheOpenPeopleShown(t *testing.T) {
	d := &Data{}
	d.fill()
	s, err := d.AddSearch("Keramik Köln", 0, t0)
	if err != nil {
		t.Fatal(err)
	}
	add := func(n int, headline, text string) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", n), Name: fmt.Sprintf("Probe Person%d", n),
			Headline: headline, Text: text}, s, 1, t0)
		return p
	}
	open := add(1, "Inhaberin, Probe Keramik", "Töpfert in Köln.")
	snoozed := add(2, "Inhaber, Probe Café", "Röstet in Köln.")
	if err := snoozed.Snooze(3, t0); err != nil {
		t.Fatal(err)
	}
	hidden := add(3, "Online Marketing für Probe", "Marketing in Köln.")
	connected := add(4, "Inhaber, Probe Laden", "Verkauft in Köln.")
	d.Connect(connected, true, t0)
	rejected := add(5, "Inhaber, Probe Werkstatt", "Baut in Köln.")
	rejected.LinkedIn.Review = "rejected"
	bare := add(6, "Inhaber, Probe Bäckerei", "")
	judged := add(7, "Inhaber, Probe Brauerei", "Braut in Köln.")
	judged.Judgement = &Judgement{Verdict: Ask, Why: "Braut Bier.", Of: JudgedOf(d.Brief(), judged.LinkedIn.Text)}
	stale := add(8, "Inhaber, Probe Rösterei", "Röstet Kaffee in Köln.")
	stale.Judgement = &Judgement{Verdict: No, Why: "Ein anderer Brief.", Of: JudgedOf("an older brief", stale.LinkedIn.Text)}

	if d.Hidden()[hidden.ID] == "" {
		t.Fatal("the exclusion does not hide the marketer, so the test proves nothing")
	}
	got := d.ToJudge(t0)
	if want := []int64{open.ID, stale.ID}; !slices.Equal(got, want) {
		t.Errorf("ToJudge = %v, want the open %d and the one judged on an older brief %d, not snoozed %d, hidden %d, connected %d, rejected %d, without text %d, judged %d",
			got, want[0], want[1], snoozed.ID, hidden.ID, connected.ID, rejected.ID, bare.ID, judged.ID)
	}
	// Once the snooze ends they are judged like anyone new.
	if got := d.ToJudge(t0.AddDate(0, 4, 0)); !slices.Contains(got, snoozed.ID) {
		t.Errorf("after the snooze %v lacks %d", got, snoozed.ID)
	}
}

// Two copies of one person joined keep the later judgement, since it read
// the newer brief or text.
func TestJoiningKeepsTheLaterJudgement(t *testing.T) {
	older := &Judgement{Verdict: No, Why: "Coaching, no product.", At: t0}
	later := &Judgement{Verdict: Ask, Why: "Makes ceramics by hand.", At: t0.Add(time.Hour)}
	for _, c := range []struct{ kept, joined *Judgement }{{older, later}, {later, older}, {nil, later}, {later, nil}} {
		d := &Data{}
		d.fill()
		p := &Person{ID: 1, Judgement: c.kept, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/ida-muster"}}
		o := &Person{ID: 2, Judgement: c.joined, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/Ida-Muster"}}
		d.People = []*Person{p, o}
		if n := d.joinCopies(); n != 1 {
			t.Fatalf("joined %d", n)
		}
		if p.Judgement == nil || p.Judgement.Why != later.Why {
			t.Errorf("kept %+v and joined %+v gave %+v, want the later", c.kept, c.joined, p.Judgement)
		}
	}
}

// A no rejects only someone still open when it comes: whom Tim
// connected with, rejected or snoozed while it judged keeps that. Take
// back on Settings opens everyone it rejected, and only them.
func TestANoRejectsOnlyWhomIsOpen(t *testing.T) {
	d := &Data{}
	d.fill()
	add := func(id int64) *Person {
		p := &Person{ID: id, LinkedIn: LinkedIn{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", id), Review: "confirmed", Text: "Coach in Köln."}}
		d.People = append(d.People, p)
		return p
	}
	no := Judgement{Verdict: No, Why: "Coaching, no product.", At: t0}
	open, connected, snoozed, byTim, maybe := add(1), add(2), add(3), add(4), add(5)
	connected.Connected = true
	if err := snoozed.Snooze(3, t0); err != nil {
		t.Fatal(err)
	}
	byTim.LinkedIn.Review = "rejected"
	for _, p := range []*Person{open, connected, snoozed, byTim} {
		if got := d.Judge(p, no, t0); got != (p == open) {
			t.Errorf("person %d: rejected %v", p.ID, got)
		}
	}
	if d.Judge(maybe, Judgement{Verdict: Maybe, Why: "Too little to tell.", At: t0}, t0) || maybe.Rejected() {
		t.Error("a maybe rejected them")
	}
	if !JudgingRejected(open) || JudgingRejected(byTim) || !d.Decided(byTim) || d.Decided(open) {
		t.Errorf("model rejected: %v and %v, decided by Tim: %v and %v", JudgingRejected(open), JudgingRejected(byTim), d.Decided(open), d.Decided(byTim))
	}
	// The model's no lives on the judgement alone, never in the review.
	if open.LinkedIn.Review != "confirmed" || !open.Rejected() {
		t.Errorf("review %q, rejected %v", open.LinkedIn.Review, open.Rejected())
	}
	if n := d.TakeBackJudged(t0); n != 1 || open.Rejected() || !open.Judgement.TakenBack || !byTim.Rejected() {
		t.Errorf("took back %d: the open one rejected %v, Tim's rejected %v", n, open.Rejected(), byTim.Rejected())
	}
	// Taken back, a no never rejects them again, and when Tim rejects
	// them himself after, it is his own decision.
	if d.Judge(open, no, t0) || open.Rejected() {
		t.Error("rejected again after Tim took it back")
	}
	d.Reviewed(open, "rejected", t0)
	if JudgingRejected(open) || !d.Decided(open) {
		t.Error("Tim's own rejection counts as the model's")
	}
	// Opened by hand on the person, a rejection of the model's is taken
	// back too.
	other := add(6)
	d.Judge(other, no, t0)
	d.Reviewed(other, "confirmed", t0)
	if other.Rejected() || !other.Judgement.TakenBack || d.Judge(other, no, t0) {
		t.Errorf("opened on the person, rejected %v, %+v", other.Rejected(), other.Judgement)
	}
	// A build that drops the judgement and the app's cut when it saves
	// leaves the person open, never rejected by Tim.
	dropped := add(7)
	d.Judge(dropped, no, t0)
	dropped.Judgement, dropped.AutoRejected = nil, nil
	if dropped.Rejected() || d.Decided(dropped) {
		t.Errorf("without its judgement: rejected %v, Tim's decision %v", dropped.Rejected(), d.Decided(dropped))
	}
}

// Take back in Settings is one step of Undo, which rejects them all
// again.
func TestTakeBackIsOneStepOfUndo(t *testing.T) {
	st, err := Open(t.TempDir(), func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	if err := st.Update(func(d *Data) error {
		s, _ := d.AddSearch("Coach Köln", 0, t0)
		for i := range 3 {
			p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", i), Name: fmt.Sprintf("Probe Person%d", i), Headline: "Coach", Text: "Coach."}, s, 1, t0)
			d.Judge(p, Judgement{Verdict: No, Why: "Coaching, no product.", At: t0}, t0)
			ids = append(ids, p.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	n := 0
	err = st.Bring(func(d *Data) []Thing { return d.JudgingRejectedPeople() }, func(d *Data) ([]int64, error) {
		n = d.TakeBackJudged(t0)
		return nil, nil
	})
	if err != nil || n != 3 {
		t.Fatalf("took back %d, %v", n, err)
	}
	if _, err := st.Undo(); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *Data) {
		for _, id := range ids {
			if p := d.Person(id); !JudgingRejected(p) {
				t.Errorf("person %d after Undo: %+v", id, p.Judgement)
			}
		}
	})
}

// A report says whom the model rejected, so a later look at it can tell
// the model's no from Tim's.
func TestAReportSaysWhomTheJudgingRejected(t *testing.T) {
	st, err := Open(t.TempDir(), func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(d *Data) error {
		s, _ := d.AddSearch("Coach Köln", 0, t0)
		for i, verdict := range []string{No, Maybe} {
			p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", i), Name: fmt.Sprintf("Probe Person%d", i), Headline: "Coach", Text: "Coach."}, s, 1, t0)
			d.Judge(p, Judgement{Verdict: verdict, Why: "Coaching, no product.", At: t0}, t0)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	shared := st.Share()
	if len(shared) != 2 || !shared[0].JudgingRejected || shared[1].JudgingRejected {
		t.Errorf("shared %+v", shared)
	}
}

// A file with a rejection in the review and the model's no beside it
// opens with the review's rejection, Tim's or a round's, and the model's
// no taken off, so judging never opens them. Until 8 December 2026 it
// opened the review instead, for builds of pull request 151 before 2
// December 2026, and so opened Tim's own rejections. Tim, 8 December
// 2026: "the people that I rejected don't have to be suggested again".
func TestAFileWithTheModelsRejectionBesideTimsKeepsHis(t *testing.T) {
	model := &Person{ID: 1, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/probe-1", Review: "rejected"},
		Judgement: &Judgement{Verdict: No, Why: "Coaching.", Rejected: true}}
	byTim := &Person{ID: 2, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/probe-2", Review: "rejected"},
		Judgement: &Judgement{Verdict: No, Why: "Coaching.", Rejected: true, TakenBack: true}}
	round := &Person{ID: 3, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/probe-3", Review: "rejected"},
		Judgement: &Judgement{Verdict: No, Why: "Coaching.", Rejected: true}}
	d := &Data{People: []*Person{model, byTim, round}, Rounds: []*Round{{N: 1, At: t0, Rejected: []int64{3}}}}
	d.fill()
	if model.LinkedIn.Review != "rejected" || JudgingRejected(model) || model.Judgement.Rejected || !model.Rejected() || !d.Decided(model) {
		t.Errorf("both: review %q, the model's %v, Tim's %v", model.LinkedIn.Review, JudgingRejected(model), d.Decided(model))
	}
	if byTim.LinkedIn.Review != "rejected" || !d.Decided(byTim) || round.LinkedIn.Review != "rejected" || !d.RoundRejected(3) {
		t.Errorf("Tim's review %q, the round's %q", byTim.LinkedIn.Review, round.LinkedIn.Review)
	}
}

// The verdict and the share of Who they are come from the five answers,
// so a profile that tells little gets fewer points than one that tells
// all, and Worth asking needs a yes to all five. Checks from before the
// fifth question count over the four they have.
func TestTheAnswersMakeTheVerdict(t *testing.T) {
	for _, tc := range []struct {
		c       Checks
		verdict string
		share   float64
	}{
		{Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}, Ask, 1},
		{Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Unclear, ShowsIt: Yes}, Maybe, 0.9},
		{Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: No, ShowsIt: Yes}, Maybe, 0.8},
		{Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: No}, No, 0.8},
		{Checks{OwnBusiness: Yes, RealThing: No, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}, Maybe, 0.8},
		{Checks{OwnBusiness: Unclear, RealThing: Unclear, LivesFromIt: Unclear, TellsStory: Unclear, ShowsIt: Unclear}, Maybe, 0.5},
		{Checks{OwnBusiness: No, RealThing: Yes, LivesFromIt: No, TellsStory: Yes, ShowsIt: Yes}, No, 0.6},
		{Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes, Excluded: true}, No, 1},
		// From before the fifth question.
		{Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Unclear}, Maybe, 0.875},
	} {
		if v, s := tc.c.Verdict(), tc.c.Share(); v != tc.verdict || s != tc.share {
			t.Errorf("%+v: %s, %v, want %s, %v", tc.c, v, s, tc.verdict, tc.share)
		}
	}
}

// A new way of asking judges everyone again, since what a judgement keeps
// of the brief and the text holds the version.
func TestANewWayOfAskingJudgesAgain(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-ton", Name: "Probe Ton", Text: "# Probe Ton\n\nKeramik."}, s, 0, t0)
	sum := sha256.Sum256([]byte(d.Brief() + "\x00" + p.LinkedIn.Text))
	p.Judgement = &Judgement{Verdict: Ask, Why: "Töpfert in Köln.", Of: hex.EncodeToString(sum[:6])}
	if d.Judged(p) {
		t.Error("a judgement from before the questions still counts")
	}
	p.Judgement.Of = JudgedOf(d.Brief(), p.LinkedIn.Text)
	if !d.Judged(p) {
		t.Error("a judgement of this brief and text does not count")
	}
}

// A brief Tim saved on 2 December 2026 asked for a verdict at its end,
// which would clash with how the model answers now. That part goes when
// the file is read, and what he wrote about whom he looks for stays.
func TestABriefSavedForVerdictsLosesItsOldAnswer(t *testing.T) {
	saved := "You help Tim.\n\nTim looks for:\n- Bakers.\n\nAnswer with JSON:\n- verdict: \"ask\" when Tim should invite them.\n- why: one short sentence."
	d := &Data{Settings: map[string]SettingValue{JudgeBrief: {Value: json.RawMessage(mustJSON(saved)), UpdatedAt: t0}}}
	d.fill()
	if got := d.Brief(); got != "You help Tim.\n\nTim looks for:\n- Bakers." {
		t.Errorf("the brief is %q", got)
	}
	// One of his own that never asked for a verdict stays as it is.
	own := "Bakers and brewers only. Answer with JSON: as you like."
	d = &Data{Settings: map[string]SettingValue{JudgeBrief: {Value: json.RawMessage(mustJSON(own)), UpdatedAt: t0}}}
	d.fill()
	if got := d.Brief(); got != own {
		t.Errorf("his own brief became %q", got)
	}
}

// The answers set Who they are on the person's fit, not the verdict
// alone: a maybe with no posts whose profile is not clear gives 14, and
// an empty profile is not for the podcast, with nothing.
func TestTheAnswersReachTheFit(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-ton", Name: "Probe Ton", City: "Köln", Text: "# Probe Ton\n\nKeramik."}, s, 0, t0)
	for _, tc := range []struct {
		shows, verdict string
		points         int
	}{{No, No, 0}, {Unclear, Maybe, 14}} {
		c := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: No, ShowsIt: tc.shows}
		p.Judgement = &Judgement{Verdict: c.Verdict(), Why: "Töpfert in Köln.", Of: JudgedOf(d.Brief(), p.LinkedIn.Text), Checks: &c}
		if _, parts := d.Fit(p, t0); parts[0].Key != "who" || parts[0].Points != tc.points || d.VerdictOf(p, t0) != tc.verdict {
			t.Errorf("shows it %s: Who they are %+v", tc.shows, parts[0])
		}
	}
}

// The answers reach the fit with the posts the person has: five yes and
// a last post 19 months old make a maybe of 16, since Talks about what
// they built counts as no, and a post 10 days old Worth asking with 40.
// The model's own answer and verdict stay as it gave them. Tim, 4
// December 2026: "a little bit of a contradiction".
func TestTalksAboutItNeedsAPostThatCounts(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	post := func(at time.Time) string {
		return "# Probe Ton\n\nKeramik.\n\n## Activity\n\n- [" + at.Format("2006-01-02") + " · Beitrag: Neue Tassen](https://www.linkedin.com/posts/probe-ton)"
	}
	p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-ton", Name: "Probe Ton", City: "Köln", Text: post(t0.AddDate(0, -19, 0))}, s, 0, t0)
	p.Judgement = &Judgement{Verdict: Ask, Why: "Töpfert in Köln.", Checks: &Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}}
	if _, parts := d.Fit(p, t0); parts[0].Points != 16 || parts[1].Points != 0 || d.VerdictOf(p, t0) != Maybe {
		t.Errorf("a post 19 months old: %+v, %s", parts[:2], d.VerdictOf(p, t0))
	}
	if p.Judgement.Checks.TellsStory != Yes || p.Judgement.Verdict != Ask {
		t.Error("the model's own answer was changed")
	}
	d.SetProfileText(p, post(t0.AddDate(0, 0, -10)), t0)
	if _, parts := d.Fit(p, t0); parts[0].Points != 40 || parts[1].Points == 0 || d.VerdictOf(p, t0) != Ask {
		t.Errorf("a post 10 days old: %+v, %s", parts[:2], d.VerdictOf(p, t0))
	}
	p.Judgement = nil
	if v := d.VerdictOf(p, t0); v != "" {
		t.Errorf("not judged: %q", v)
	}
}

// Not judged is said of exactly the open people the model cannot judge,
// for want of a profile text, and of nobody it could judge or nobody who
// is not open. Tim, 4 December 2026: "Why is then there no label".
func TestNotJudgedIsWhomTheModelCannotJudge(t *testing.T) {
	d := &Data{}
	d.fill()
	for _, tc := range []struct {
		name string
		make func(p *Person) map[int64]string
		want bool
	}{
		{"open without a text", func(*Person) map[int64]string { return nil }, true},
		{"open with a text", func(p *Person) map[int64]string { p.LinkedIn.Text = "# Probe"; return nil }, false},
		{"connected", func(p *Person) map[int64]string { p.Connected = true; return nil }, false},
		{"rejected", func(p *Person) map[int64]string { p.LinkedIn.Review = "rejected"; return nil }, false},
		{"snoozed", func(p *Person) map[int64]string { p.SnoozedUntil = t0.AddDate(0, 3, 0); return nil }, false},
		{"hidden by an exclusion", func(p *Person) map[int64]string { return map[int64]string{p.ID: "Coach"} }, false},
	} {
		p := &Person{ID: 7, LinkedIn: LinkedIn{URL: "https://www.linkedin.com/in/probe", Review: "confirmed"}}
		hidden := tc.make(p)
		if got := NotJudged(p, t0, hidden); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
		if tc.want && d.Judgeable(p, t0, hidden) {
			t.Errorf("%s: Not judged, yet the model may judge them", tc.name)
		}
	}
}

// A build that knows no judgements saves the one file without them. The
// copy in JudgementsName brings them back when the app opens again,
// take-backs and the times of the last judgements too, and a judgement
// the one file still holds wins over the copy. Judged from several
// goroutines at once. Tim, 4 December 2026, after trying other builds
// lost 34 rejections and 10 verdicts.
func TestJudgementsSurviveABuildWithoutThem(t *testing.T) {
	dir := t.TempDir()
	st := open(t, dir)
	var ids []int64
	if err := st.Update(func(d *Data) error {
		s, err := d.AddSearch("Keramik Köln", 0, t0)
		if err != nil {
			return err
		}
		for i := range 6 {
			p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-urteil-%d", i), Name: fmt.Sprintf("Probe Urteil%d", i), City: "Köln"}, s, 0, t0)
			ids = append(ids, p.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			verdict := Ask
			if i%2 == 1 {
				verdict = No
			}
			if err := st.Update(func(d *Data) error {
				d.Judge(d.Person(id), Judgement{Verdict: verdict, Why: "Töpfert in Köln.", At: t0}, t0)
				d.JudgeTimes = append(d.JudgeTimes, int64(5000+i))
				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	// Tim takes one of the model's rejections back.
	if err := st.Update(func(d *Data) error { d.TakeBackJudged(t0); return nil }); err != nil {
		t.Fatal(err)
	}
	var want map[int64]Judgement
	st.Read(func(d *Data) {
		want = map[int64]Judgement{}
		for _, id := range ids {
			want[id] = *d.Person(id).Judgement
		}
	})
	if j := want[ids[1]]; j.Verdict != No || !j.TakenBack {
		t.Fatalf("the taken back rejection: %+v", j)
	}
	// What a build without judgements saves: the one file without them.
	path := filepath.Join(dir, FileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	delete(file, "judge_times")
	for i, p := range file["people"].([]any) {
		// The first keeps a judgement of its own, newer than the copy's.
		if i == 0 {
			p.(map[string]any)["judgement"].(map[string]any)["why"] = "Neuer: Töpfert in Bonn."
			continue
		}
		delete(p.(map[string]any), "judgement")
	}
	stripped, _ := json.Marshal(file)
	if err := os.WriteFile(path, stripped, 0o600); err != nil {
		t.Fatal(err)
	}
	again := open(t, dir)
	if r := again.Restored(); len(r.People) != 5 || !r.Times || again.Kept() != 6 {
		t.Errorf("restored %+v of %d", r, again.Kept())
	}
	again.Read(func(d *Data) {
		if len(d.JudgeTimes) != 6 {
			t.Errorf("judge times %v", d.JudgeTimes)
		}
		for i, id := range ids {
			got := d.Person(id).Judgement
			switch {
			case got == nil:
				t.Errorf("person %d lost the judgement", id)
			case i == 0 && got.Why != "Neuer: Töpfert in Bonn.":
				t.Errorf("the copy won over the one file: %q", got.Why)
			case i > 0 && (got.Verdict != want[id].Verdict || got.TakenBack != want[id].TakenBack || got.Rejected != want[id].Rejected):
				t.Errorf("person %d: %+v, want %+v", id, *got, want[id])
			}
		}
	})
	// It was saved at once, so the one file holds them again.
	third := open(t, dir)
	if r := third.Restored(); len(r.People) != 0 || r.Times {
		t.Errorf("restored again %+v", r)
	}
}

// A copy of the judgements that cannot be read is set aside, and the app
// opens without it rather than keep Tim from his file. One read from a
// file whose texts move over from the one file, which saves before the
// copy is read, still brings back what was dropped.
func TestTheCopyOfTheJudgementsNeverKeepsTheFileShut(t *testing.T) {
	dir := t.TempDir()
	st := open(t, dir)
	var id int64
	if err := st.Update(func(d *Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-kopie", Name: "Probe Kopie", City: "Köln", Text: "# Probe Kopie\n\nKeramik."}, s, 0, t0)
		id = p.ID
		d.Judge(p, Judgement{Verdict: Ask, Why: "Töpfert in Köln.", At: t0}, t0)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// A build of pull request 38 kept the texts in the one file, and one
	// without judgements dropped the judgement.
	path := filepath.Join(dir, FileName)
	raw, _ := os.ReadFile(path)
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	p := file["people"].([]any)[0].(map[string]any)
	delete(p, "judgement")
	p["linkedin"].(map[string]any)["text"] = "# Probe Kopie\n\nKeramik."
	stripped, _ := json.Marshal(file)
	if err := os.WriteFile(path, stripped, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, TextsName)); err != nil {
		t.Fatal(err)
	}
	again := open(t, dir)
	again.Read(func(d *Data) {
		if j := d.Person(id).Judgement; j == nil || d.Person(id).LinkedIn.Text == "" {
			t.Errorf("after the texts moved over: %+v", j)
		}
	})
	// Now the copy is broken.
	if err := os.WriteFile(filepath.Join(dir, JudgementsName), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	third, err := Open(dir, func() time.Time { return t0 })
	if err != nil {
		t.Fatalf("a broken copy keeps the file shut: %v", err)
	}
	if r := third.Restored(); r.Unreadable != filepath.Join(dir, JudgementsName)+".unreadable" {
		t.Errorf("restored %+v", r)
	}
	third.Read(func(d *Data) {
		if d.Person(id).Judgement == nil {
			t.Error("the one file's judgement went with the broken copy")
		}
	})
	if b, err := os.ReadFile(filepath.Join(dir, JudgementsName) + ".unreadable"); err != nil || string(b) != "{broken" {
		t.Errorf("set aside: %q, %v", b, err)
	}
}

// Judged a few times, each question counts the answer most judgements
// gave, a tie by the mean of them, and excluded only for more than half.
// So one stray answer of the model no longer decides a verdict.
func TestJudgementsAddUp(t *testing.T) {
	c := func(a [5]string, excluded bool) Checks {
		return Checks{OwnBusiness: a[0], RealThing: a[1], LivesFromIt: a[2], TellsStory: a[3], ShowsIt: a[4], Excluded: excluded}
	}
	y, u, n := Yes, Unclear, No
	for _, tc := range []struct {
		name string
		each []Checks
		want Checks
	}{
		{"one alone", []Checks{c([5]string{y, u, n, y, y}, true)}, c([5]string{y, u, n, y, y}, true)},
		{"two of three", []Checks{c([5]string{y, y, y, y, n}, false), c([5]string{y, y, y, y, y}, false), c([5]string{y, y, y, y, y}, true)}, c([5]string{y, y, y, y, y}, false)},
		{"a tie of yes and unclear is yes", []Checks{c([5]string{y, y, y, y, y}, false), c([5]string{u, u, u, u, u}, false)}, c([5]string{y, y, y, y, y}, false)},
		{"a tie of yes and no is unclear", []Checks{c([5]string{y, y, y, y, y}, false), c([5]string{n, n, n, n, n}, true)}, c([5]string{u, u, u, u, u}, false)},
		{"a tie of unclear and no is no", []Checks{c([5]string{u, u, u, u, u}, true), c([5]string{n, n, n, n, n}, true)}, c([5]string{n, n, n, n, n}, true)},
		{"all three once is unclear", []Checks{c([5]string{y, y, y, y, y}, false), c([5]string{u, u, u, u, u}, false), c([5]string{n, n, n, n, n}, false)}, c([5]string{u, u, u, u, u}, false)},
		{"a question asked since counts what it has", []Checks{c([5]string{y, y, y, y, ""}, false), c([5]string{y, y, y, y, n}, false)}, c([5]string{y, y, y, y, n}, false)},
	} {
		if got := Together(tc.each); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// Judged again on the same brief and text, the answers add to those
// before, up to KeptJudgements, and the verdict is what they come to.
// A new brief or text starts afresh.
func TestJudgedAgainAddsUp(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-ton", Name: "Probe Ton", City: "Köln", BornAbout: 1998, AgeReason: "Bachelor from 2017", LastActive: t0.Add(-48 * time.Hour), Text: "# Probe Ton\n\nKeramik."}, s, 0, t0)
	p.LinkedIn.LastWrote, p.LinkedIn.Wrote = t0.Add(-48*time.Hour), true
	of := JudgedOf(d.Brief(), p.LinkedIn.Text)
	all := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}
	shy := all
	shy.ShowsIt = No
	judge := func(c Checks, why, of string) {
		cc := c
		d.Judge(p, Judgement{Verdict: c.Verdict(), Why: why, Of: of, Checks: &cc}, t0)
	}
	judge(all, "Töpfert in Köln.", of)
	if j := p.Judgement; j.Verdict != Ask || j.Each != nil || j.Rejected {
		t.Fatalf("judged once: %+v", j)
	}
	// One stray no on the profile does not turn the verdict, and the why
	// that agrees with it stays.
	judge(all, "Töpfert in Köln, zum zweiten.", of)
	judge(shy, "Das Profil zeigt nichts.", of)
	if j := p.Judgement; j.Verdict != Ask || len(j.Each) != 3 || j.Why != "Töpfert in Köln, zum zweiten." || j.Rejected {
		t.Errorf("judged three times: %s, %d, %q, rejected %v", j.Verdict, len(j.Each), j.Why, j.Rejected)
	}
	// Most of five say no.
	judge(shy, "Das Profil zeigt nichts.", of)
	judge(shy, "Das Profil zeigt nichts.", of)
	if j := p.Judgement; j.Verdict != No || len(j.Each) != KeptJudgements || !j.Rejected || AutoRejectedBecause(p) != "" || j.Why != "Das Profil zeigt nichts." {
		t.Errorf("judged five times: %s, %d, rejected %v", j.Verdict, len(j.Each), j.Rejected)
	}
	// Only the last five count.
	judge(all, "Töpfert in Köln.", of)
	if j := p.Judgement; len(j.Each) != KeptJudgements || j.Each[0] != all || j.Verdict != No {
		t.Errorf("judged six times: %s, %+v", j.Verdict, j.Each)
	}
	// A new text starts afresh.
	p.Judgement.Rejected = false
	judge(all, "Töpfert in Köln.", "other")
	if j := p.Judgement; j.Verdict != Ask || j.Each != nil {
		t.Errorf("on a new text: %+v", j)
	}
}

// Judging rejects someone likely over 40 and someone whose fit stays
// at 15 or less, whatever the verdict, and says why. Taken back, it never
// rejects them again. Tim, 5 December 2026.
func TestJudgingRejectsTheLongTail(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	now := t0
	add := func(n int, born int, posted bool) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", n), Name: fmt.Sprintf("Probe Person%d", n), City: "Köln", BornAbout: born, AgeReason: "Bachelor", LastActive: now.Add(-48 * time.Hour), Text: fmt.Sprintf("# Probe Person%d\n\nKeramik.", n)}, s, 0, t0)
		if posted {
			p.LinkedIn.LastWrote, p.LinkedIn.Wrote = now.Add(-48*time.Hour), true
		}
		return p
	}
	all := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}
	thin := Checks{OwnBusiness: Unclear, RealThing: Unclear, LivesFromIt: Unclear, TellsStory: No, ShowsIt: Unclear}
	for _, tc := range []struct {
		name    string
		born    int
		posted  bool
		c       Checks
		because string
	}{
		{"worth asking at 40", now.Year() - 40, true, all, ""},
		{"worth asking at 41", now.Year() - 41, true, all, "Likely 41, over 40"},
		{"age not known", 0, true, all, ""},
		{"a thin maybe", 0, false, thin, "A fit of 8, 15 or less"},
	} {
		p := add(len(d.People)+1, tc.born, tc.posted)
		c := tc.c
		rejected := d.Judge(p, Judgement{Verdict: c.Verdict(), Why: "Töpfert.", Of: "of", Checks: &c}, now)
		if rejected != (tc.because != "") || AutoRejectedBecause(p) != tc.because || JudgingRejected(p) != rejected {
			t.Errorf("%s: rejected %v, because %q, want %q", tc.name, rejected, AutoRejectedBecause(p), tc.because)
		}
		// A report says why, so a round can read it.
		if shared, _ := d.share(now); shared[len(shared)-1].RejectedBecause != tc.because || shared[len(shared)-1].Judged != 1 {
			t.Errorf("%s: the report says %+v", tc.name, shared[len(shared)-1])
		}
		if rejected {
			// Not this person, pressed, opens them again for good.
			d.Reviewed(p, "confirmed", now)
			if d.Judge(p, Judgement{Verdict: c.Verdict(), Why: "Töpfert.", Of: "of", Checks: &c}, now) || p.Rejected() {
				t.Errorf("%s: rejected again after Tim took it back", tc.name)
			}
		}
	}
}

// Judge on People goes once down New, whom it judged already among the
// rest, and leaves whom judging rejected under Rejected until a new brief
// or text. Whom the age cuts it judges for the age, see
// TestTheModelsAgeDecides.
func TestJudgeOnPeopleGoesOnceDownNew(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	all := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes, Age: new(int)}
	stray := all
	stray.Excluded = true
	add := func(n, born int) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-ton-%d", n), Name: fmt.Sprintf("Probe Ton%d", n), Headline: fmt.Sprintf("Inhaberin, Probe Keramik %d", n),
			City: "Köln", BornAbout: born, AgeReason: "Bachelor", LastActive: t0.Add(-48 * time.Hour), Text: fmt.Sprintf("# Probe Ton%d\n\nKeramik.", n)}, s, 0, t0)
		return p
	}
	judge := func(p *Person, c Checks) bool {
		return d.Judge(p, Judgement{Verdict: c.Verdict(), Why: "Töpfert.", Of: JudgedOf(d.Brief(), p.LinkedIn.Text), Checks: &c}, t0)
	}
	judged, fresh, rejected, older := add(1, 1996), add(2, 1997), add(3, 1998), add(4, 1980)
	judge(judged, all)
	if !judge(rejected, stray) {
		t.Fatal("a no did not reject")
	}
	// Whom the dated steps make older than 40 the model judges too,
	// for the age it reads, until it gave one.
	if first, again, under := d.JudgeCounts(t0); first != 2 || again != 1 || under != 0 {
		t.Errorf("counts: %d, %d, %d", first, again, under)
	}
	got := d.JudgeOnPeople(t0)
	want, _, _ := d.ListPeople(PeopleQuery{Filter: "new", Now: t0})
	var order []int64
	for _, p := range want {
		if p.ID == judged.ID || p.ID == fresh.ID || p.ID == older.ID {
			order = append(order, p.ID)
		}
	}
	if !slices.Equal(got, order) {
		t.Errorf("judges %v, want %v, the order of New", got, order)
	}
	if slices.Contains(got, rejected.ID) {
		t.Errorf("judges %v, with whom the model rejected", got)
	}
	if got := d.JudgeUnderRejected(t0); len(got) != 0 {
		t.Errorf("under Rejected on the same brief: %v", got)
	}
	// A new brief judges whom the model rejected again, from Rejected
	// alone, so a looser one opens them and New counts only New. Tim, 8
	// December 2026, of 191 with 92 under New: "where does the one
	// hundred ninety one come from?"
	if err := d.SetSetting(JudgeBrief, json.RawMessage(`"Makers only."`), t0); err != nil {
		t.Fatal(err)
	}
	if got := d.JudgeOnPeople(t0); len(got) != 3 || slices.Contains(got, rejected.ID) {
		t.Errorf("under New on a new brief: %v, without %d", got, rejected.ID)
	}
	if got := d.JudgeUnderRejected(t0); !slices.Equal(got, []int64{rejected.ID}) {
		t.Errorf("under Rejected on a new brief: %v, want %d", got, rejected.ID)
	}
	if first, again, under := d.JudgeCounts(t0); first != 3 || again != 0 || under != 1 {
		t.Errorf("counts on a new brief: %d, %d, %d", first, again, under)
	}
	// Whom Tim rejected himself it never judges under Rejected.
	d.Reviewed(judged, "rejected", t0)
	if got := d.JudgeUnderRejected(t0); !slices.Equal(got, []int64{rejected.ID}) {
		t.Errorf("under Rejected with one Tim rejected: %v, want %d", got, rejected.ID)
	}
	// New has no cutoff in days, so a week on Judge still goes to them,
	// the rejected too.
	later := t0.Add(8 * 24 * time.Hour)
	if got := d.JudgeOnPeople(later); len(got) != 2 || !slices.Contains(got, fresh.ID) || !slices.Contains(got, older.ID) {
		t.Errorf("a week later under New on a new brief: %v", got)
	}
	if got := d.JudgeUnderRejected(later); !slices.Equal(got, []int64{rejected.ID}) {
		t.Errorf("a week later under Rejected on a new brief: %v, want %d", got, rejected.ID)
	}
}

// The long tail is cut for everyone open: whom the age puts there, judged
// or not, whom the model judged by their fit, a verdict from before the
// rule as it is, and whom it cannot judge, with no text, by the fit the
// rubric gives. Whom the model is still to judge waits for it. Tim, 5 December 2026: "if all of this is
// considered in the algorithm, and the number checks out to be a fit
// score 15 or below, then it's automatically rejected."
func TestCutLongTail(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	add := func(n, born int, text string) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-%d", n), Name: fmt.Sprintf("Probe Person%d", n), Headline: fmt.Sprintf("Inhaberin, Probe Keramik %d", n), Roles: fmt.Sprintf("Inhaberin, Probe Keramik %d", n), City: "Köln", BornAbout: born, AgeReason: "Bachelor", Text: text}, s, 0, t0)
		return p
	}
	bare := add(1, 0, "")
	waiting := add(2, 0, "# Probe\n\nKeramik.")
	older := add(5, 1980, "# Probe\n\nKeramik.")
	old := add(3, 1970, "# Probe\n\nKeramik.")
	all := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}
	old.Judgement = &Judgement{Verdict: Ask, Why: "Töpfert.", Of: "an earlier brief", Checks: &all}
	low := add(6, 0, "# Probe\n\nKeramik.")
	maybe := Checks{OwnBusiness: Yes, RealThing: Unclear, LivesFromIt: Unclear, TellsStory: No, ShowsIt: Unclear}
	low.Judgement = &Judgement{Verdict: Maybe, Why: "Unklar.", Of: JudgedOf(d.Brief(), low.LinkedIn.Text), Checks: &maybe}
	if n := d.CutLongTail(t0); n != 4 {
		t.Errorf("cut %d, want 4", n)
	}
	// Whom the model cannot judge, with no text, the fit the rubric gives
	// them cuts.
	if fit, _ := d.Fit(bare, t0); !bare.Rejected() || AutoRejectedBecause(bare) != fmt.Sprintf("A fit of %d, 15 or less", fit) {
		t.Errorf("no text, fit %d: %q", fit, AutoRejectedBecause(bare))
	}
	if waiting.Rejected() || waiting.AutoRejected != nil {
		t.Errorf("one the model is still to judge was cut: %+v", waiting.AutoRejected)
	}
	// The age needs no judgement, and whom it cuts the model judges
	// once, for the age it reads.
	if !older.Rejected() || AutoRejectedBecause(older) != "Likely 46, over 40" {
		t.Errorf("over 40, not judged yet: %q", AutoRejectedBecause(older))
	}
	if !slices.Contains(d.ToJudge(t0), older.ID) || !slices.Contains(d.ToJudge(t0), waiting.ID) {
		t.Errorf("to judge %v, want %d and %d", d.ToJudge(t0), waiting.ID, older.ID)
	}
	if !old.Rejected() || AutoRejectedBecause(old) != "Likely 56, over 40" {
		t.Errorf("judged before the rule: %q", AutoRejectedBecause(old))
	}
	old.Judgement.Of = JudgedOf(d.Brief(), old.LinkedIn.Text)
	if slices.Contains(d.ToJudgeAgain(t0), old.ID) || slices.Contains(d.ToJudgeAgain(t0), low.ID) {
		t.Errorf("to judge again %v, with whom the app cut", d.ToJudgeAgain(t0))
	}
	if fit, _ := d.Fit(low, t0); !low.Rejected() || AutoRejectedBecause(low) != fmt.Sprintf("A fit of %d, 15 or less", fit) {
		t.Errorf("judged, fit %d: %q", fit, AutoRejectedBecause(low))
	}
	// Cut again, nothing new is cut, and once the fit rises above 15 the
	// person is open again.
	if n := d.CutLongTail(t0); n != 0 {
		t.Errorf("cut again %d", n)
	}
	low.LinkedIn.BornAbout, low.LinkedIn.AgeReason = 2000, "Bachelor from 2019"
	low.LinkedIn.LastActive, low.LinkedIn.LastWrote, low.LinkedIn.Wrote = t0.Add(-48*time.Hour), t0.Add(-48*time.Hour), true
	d.CutLongTail(t0)
	if fit, _ := d.Fit(low, t0); fit <= FitCut || low.Rejected() || low.AutoRejected != nil || !low.BackFromRejected(t0) {
		t.Errorf("fit %d: still rejected %+v, or not marked back: %v", fit, low.AutoRejected, low.BackAt)
	}
	// A page Tim pastes on whom the fit cut, with no text, has them judged,
	// and a verdict that lifts the fit opens them again.
	if !bare.Rejected() {
		t.Fatal("the one with no text is not cut")
	}
	d.SetProfileText(bare, "# Probe Person1\n\nTöpfert in der eigenen Werkstatt.", t0)
	if !slices.Contains(d.ToJudge(t0), bare.ID) {
		t.Fatalf("a pasted page is not judged: %v", d.ToJudge(t0))
	}
	if d.Judge(bare, Judgement{Verdict: Ask, Why: "Töpfert.", Of: JudgedOf(d.Brief(), bare.LinkedIn.Text), Checks: &all}, t0) || bare.Rejected() {
		fit, _ := d.Fit(bare, t0)
		t.Errorf("worth asking after the paste, fit %d: still %q", fit, AutoRejectedBecause(bare))
	}
	// Opened by Tim, the app never cuts them again, nor does the model's
	// no once they are judged.
	d.Reviewed(old, "confirmed", t0)
	d.CutLongTail(t0)
	if old.Rejected() {
		t.Error("cut again after Tim opened them")
	}
	no := Checks{OwnBusiness: No, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}
	if d.Judge(old, Judgement{Verdict: No, Why: "Kein eigenes Geschäft.", Of: "of", Checks: &no}, t0) || old.Rejected() {
		t.Error("the model rejected whom Tim opened")
	}
	// Tim's own decisions stay: connected or rejected by him, never cut.
	mine := add(4, 1960, "")
	d.Connect(mine, true, t0)
	if d.CutLongTail(t0); mine.AutoRejected != nil {
		t.Error("someone Tim connected with was cut")
	}
}

// Builds of this change before 5 December 2026, 19:00, rejected a
// judgement whose verdict was ask or maybe for an age or a fit. Opening
// the file takes that back, so the app's own cut says why, and a person
// no longer over 40 is open again.
func TestAnEarlierCutOnTheJudgementIsTakenOff(t *testing.T) {
	all := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}
	no := Checks{OwnBusiness: No, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}
	d := &Data{People: []*Person{
		{ID: 1, LinkedIn: LinkedIn{BornAbout: 1975}, Judgement: &Judgement{Verdict: Ask, Checks: &all, Rejected: true}},
		{ID: 2, LinkedIn: LinkedIn{BornAbout: 1998}, Judgement: &Judgement{Verdict: Maybe, Checks: &all, Rejected: true}},
		{ID: 3, Judgement: &Judgement{Verdict: No, Checks: &no, Rejected: true}},
		{ID: 4, Judgement: &Judgement{Verdict: Ask, Checks: &all, Rejected: true, TakenBack: true}},
	}}
	d.fill()
	d.CutLongTail(t0)
	if p := d.People[0]; p.Judgement.Rejected || AutoRejectedBecause(p) != "Likely 51, over 40" {
		t.Errorf("over 40: rejected by the model %v, cut %q", p.Judgement.Rejected, AutoRejectedBecause(p))
	}
	if p := d.People[1]; p.Judgement.Rejected || p.AutoRejected != nil && p.AutoRejected.Because != "" && AutoRejectedBecause(p) == "" {
		t.Errorf("28: %+v %+v", p.Judgement, p.AutoRejected)
	}
	if !d.People[2].Judgement.Rejected || !d.People[3].Judgement.Rejected {
		t.Error("the model's no or one Tim took back changed")
	}
}

// Whom Tim rejected himself stays rejected whatever judging does: Judge
// never takes them, Compare's verdict leaves them alone, and neither
// opening the file again nor joining a copy the model rejected opens
// them. Whom the model rejected is judged again on a new brief. Tim, 8
// December 2026: "the people that I rejected don't have to be suggested
// again because I made the decision. But if profiles got rejected by the
// judgment process itself, then those can be revisited eventually."
func TestTimsRejectionOutlastsJudging(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	add := func(n int) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-wahl-%d", n), Name: fmt.Sprintf("Probe Wahl%d", n), Headline: fmt.Sprintf("Inhaberin, Probe Atelier %d", n),
			City: "Köln", BornAbout: 1996, AgeReason: "Bachelor", LastActive: t0.Add(-48 * time.Hour), Text: fmt.Sprintf("# Probe Wahl%d\n\nAtelier.", n)}, s, 0, t0)
		return p
	}
	all := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes}
	stray := all
	stray.Excluded = true
	judge := func(p *Person, c Checks, at time.Time) {
		d.Judge(p, Judgement{Verdict: c.Verdict(), Why: "Probe.", Of: JudgedOf(d.Brief(), p.LinkedIn.Text), Checks: &c, At: at}, at)
	}
	tims := func(p *Person) bool { return p.LinkedIn.Review == "rejected" && !JudgingRejected(p) && p.Rejected() }

	// Tim rejects one, and Compare's verdict, worth asking, leaves him
	// rejected.
	mine, models, other := add(1), add(2), add(3)
	d.Reviewed(mine, "rejected", t0)
	judge(mine, all, t0)
	// The model rejects one, and then Tim rejects them himself too.
	judge(models, stray, t0)
	d.Reviewed(models, "rejected", t0)
	// A copy of Tim's the model rejected later, joined into his.
	judge(other, stray, t0.Add(time.Hour))
	copyOf := add(4)
	d.Reviewed(copyOf, "rejected", t0)
	copyOf.join(other)
	for _, p := range []*Person{mine, models, copyOf} {
		if !tims(p) {
			t.Errorf("%s: review %q, judging rejected %v, want Tim's own", p.Name, p.LinkedIn.Review, JudgingRejected(p))
		}
	}
	// A new brief and the file opened again.
	if err := d.SetSetting(JudgeBrief, json.RawMessage(`"Makers only."`), t0); err != nil {
		t.Fatal(err)
	}
	d.fill()
	for _, p := range []*Person{mine, models, copyOf} {
		if !tims(p) {
			t.Errorf("%s after the file opened again: review %q, judging rejected %v, want Tim's own", p.Name, p.LinkedIn.Review, JudgingRejected(p))
		}
		if slices.Contains(d.JudgeList("new", t0), p.ID) || slices.Contains(d.JudgeList("rejected", t0), p.ID) {
			t.Errorf("%s is judged again", p.Name)
		}
	}
	// Whom the model rejected alone is judged again on the new brief.
	if !slices.Equal(d.JudgeList("rejected", t0), []int64{other.ID}) {
		t.Errorf("under Rejected: %v, want the model's own %d", d.JudgeList("rejected", t0), other.ID)
	}
}

// A file where Tim rejected someone the model had turned down too keeps
// his rejection however often the app opens it, whether the model's no
// is in the file or comes back from the copy in JudgementsName. Builds
// before 8 December 2026 could write both side by side, and opening
// read them as the model's and opened him.
func TestOpeningKeepsTimsRejectionBesideTheModels(t *testing.T) {
	dir := t.TempDir()
	st := open(t, dir)
	var both, restored int64
	if err := st.Update(func(d *Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		for i, id := range []*int64{&both, &restored} {
			p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-beides-%d", i), Name: fmt.Sprintf("Probe Beides%d", i), City: "Köln"}, s, 0, t0)
			*id = p.ID
			d.Judge(p, Judgement{Verdict: No, Why: "Coaching.", At: t0}, t0)
			// Tim's rejection beside the model's, as such a build wrote it.
			p.LinkedIn.Review = "rejected"
			if !p.Judgement.Rejected {
				t.Fatalf("the model's no did not reject: %+v", p.Judgement)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The second loses its judgement in the one file, as a build without
	// judgements saves it, and the copy brings it back.
	path := filepath.Join(dir, FileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, p := range file["people"].([]any) {
		if int64(p.(map[string]any)["id"].(float64)) == restored {
			delete(p.(map[string]any), "judgement")
		}
	}
	if raw, err = json.Marshal(file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	for n := range 3 {
		st := open(t, dir)
		st.Read(func(d *Data) {
			for _, id := range []int64{both, restored} {
				p := d.Person(id)
				if p.LinkedIn.Review != "rejected" || JudgingRejected(p) || p.Judgement.Rejected || !d.Decided(p) {
					t.Errorf("open %d, person %d: review %q, the model's %v, want Tim's own", n+1, id, p.LinkedIn.Review, JudgingRejected(p))
				}
			}
		})
	}
}

// Whom the app rejected for an age a newer rubric reads younger is open
// again at the next cut, though no language model judged them.
func TestAnAgeNoLongerSureOpensAgain(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-wieder", Name: "Probe Wieder", City: "Köln",
		BornAbout: t0.Year() - 38, AgeReason: "Apprenticeship from 2005", Text: "# Probe Wieder\n\nKeramik."}, s, 0, t0)
	p.AutoRejected = &AutoRejection{Because: "Likely 43, over 40", At: t0}
	d.CutLongTail(t0)
	if p.AutoRejected != nil || JudgingRejected(p) || !p.BackFromRejected(t0) {
		t.Errorf("still rejected: %+v, or not marked back: %v", p.AutoRejected, p.BackAt)
	}
}

// The language model's age wins over the dated steps once it judged the
// person, and the age cut goes by it: someone the steps make 41 whom it
// reads as 36 is open again, and someone the steps make 30 whom it reads
// as 52 is rejected. Whom it gave an age it does not judge again on the
// same brief and text. Tim, 9 December 2026: "We just need to get better
// at getting the age right." All invented.
func TestTheModelsAgeDecides(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	add := func(n, born int) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-jahre-%d", n), Name: fmt.Sprintf("Probe Jahre%d", n), Headline: "Inhaberin, Probe Keramik", Roles: "Inhaberin, Probe Keramik",
			City: "Köln", BornAbout: born, AgeReason: "First job from 2007", LastActive: t0.Add(-48 * time.Hour), Text: fmt.Sprintf("# Probe Jahre%d\n\nKeramik.", n)}, s, 0, t0)
		p.LinkedIn.LastWrote, p.LinkedIn.Wrote = t0.Add(-48*time.Hour), true
		return p
	}
	steps, model := add(1, t0.Year()-41), add(2, t0.Year()-30)
	d.CutLongTail(t0)
	if AutoRejectedBecause(steps) != "Likely 41, over 40" || model.Rejected() {
		t.Fatalf("before judging: %q, %v", AutoRejectedBecause(steps), model.Rejected())
	}
	judge := func(p *Person, age int, why string) bool {
		c := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes, Age: &age, AgeWhy: why}
		return d.Judge(p, Judgement{Verdict: c.Verdict(), Why: "Töpfert.", At: t0, Of: JudgedOf(d.Brief(), p.LinkedIn.Text), Checks: &c}, t0)
	}
	if judge(steps, 36, "Abitur 2008, Studium bis 2014") || steps.Rejected() {
		t.Errorf("read as 36, still rejected: %q", AutoRejectedBecause(steps))
	}
	if born, why := steps.Born(); born != t0.Year()-36 || why != ModelSays+"Abitur 2008, Studium bis 2014" {
		t.Errorf("born %d, %q", born, why)
	}
	if !judge(model, 52, "30 Jahre Berufserfahrung") || AutoRejectedBecause(model) != "Likely 52, over 40" {
		t.Errorf("read as 52: %q", AutoRejectedBecause(model))
	}
	if fit, parts := d.Fit(steps, t0); fit == 0 || !slices.ContainsFunc(parts, func(p rubric.Part) bool { return p.Key == "younger" && strings.HasPrefix(p.Why, ModelSays) }) {
		t.Errorf("the fit does not read the model's age: %d, %+v", fit, parts)
	}
	// Whom the model's own age cut is judged once on the brief and text,
	// not again with each Judge. Tim, 9 December 2026, when Judge under
	// Rejected asked 240 people once more: "why is it starting at the
	// top? Like we've been here already."
	if len(d.JudgeUnderRejected(t0)) != 0 {
		t.Errorf("under Rejected Judge judges %v again", d.JudgeUnderRejected(t0))
	}
	if _, _, rejected := d.JudgeCounts(t0); rejected != 0 {
		t.Errorf("the button counts %d under Rejected", rejected)
	}
	// Unless a build without the age dropped it.
	age, each := model.Judgement.Checks.Age, model.Judgement.Each
	model.Judgement.Checks.Age, model.Judgement.Each = nil, nil
	if !slices.Equal(d.JudgeUnderRejected(t0), []int64{model.ID}) {
		t.Errorf("a lost age under Rejected is not judged again: %v", d.JudgeUnderRejected(t0))
	}
	model.Judgement.Checks.Age, model.Judgement.Each = age, each
	// A report says both ages, the model's and the steps'.
	shared, _ := d.share(t0)
	for _, sh := range shared {
		if sh.ID == model.ID && (sh.BornAbout != t0.Year()-52 || sh.StepsBornAbout != t0.Year()-30 || sh.StepsAgeReason != "First job from 2007") {
			t.Errorf("the report says %d, %d, %q", sh.BornAbout, sh.StepsBornAbout, sh.StepsAgeReason)
		}
	}
	// A build without the age saves the judgement and loses it. Back
	// here, they are judged again rather than cut on the steps for good.
	steps.Judgement.Checks.Age, steps.Judgement.Each = nil, nil
	if !slices.Contains(d.ToJudge(t0), steps.ID) {
		t.Errorf("a judgement that lost its age is not judged again: %v", d.ToJudge(t0))
	}
	// An age of the model's that a dated step rules out does not count,
	// like someone of 52 who began a Diplom at 7, and the steps' age does.
	model.LinkedIn.BornAbout, model.LinkedIn.AgeReason = t0.Year()-65, "Diplom from 1981"
	if born, why := model.Born(); born != t0.Year()-65 || why != "Diplom from 1981" || model.AgeFromModel() {
		t.Errorf("52 at a Diplom begun at 7: born %d, %q", born, why)
	}
	// An age the headline states beats the model's, as a year of birth
	// does.
	model.LinkedIn.BornAbout, model.LinkedIn.AgeReason = 1981, "Profile says born in 1981"
	if born, _ := model.Born(); born != 1981 {
		t.Errorf("the year of birth they give became %d", born)
	}
	model.LinkedIn.BornAbout, model.LinkedIn.AgeReason = t0.Year()-29, "Headline says 29 in 2026"
	if born, _ := model.Born(); born != t0.Year()-29 {
		t.Errorf("the headline's age became %d", born)
	}
}

// The app rejects nobody because a new year began. The language model
// says how old someone is on the day it judges, so they turn a year older
// a year later, and a year of birth alone counts from July. On 1 January
// 2027 everyone of 40 was to be rejected as 41 (the audit of 24 December
// 2026). All invented.
func TestNobodyIsRejectedOnNewYearsDay(t *testing.T) {
	judged := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, judged)
	add := func(name string, born int, why string) *Person {
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/probe-" + strings.ToLower(name), Name: "Probe " + name, Headline: "Inhaberin, Keramik " + name,
			City: "Köln", BornAbout: born, AgeReason: why, Text: "# Probe " + name + "\n\nKeramik."}, s, 0, judged)
		return p
	}
	model, year := add("Silvester", 0, ""), add("Neujahr", 1986, "Profile says born in 1986")
	if len(d.People) != 2 {
		t.Fatalf("%d people, want 2", len(d.People))
	}
	for _, p := range []*Person{model, year} {
		age := 40
		c := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes, Age: &age, AgeWhy: "Studium bis 2010"}
		d.Judge(p, Judgement{Why: "Töpfert.", At: judged, Of: JudgedOf(d.Brief(), p.LinkedIn.Text), Checks: &c}, judged)
	}
	for _, tc := range []struct {
		on          time.Time
		model, year string
	}{
		{judged, "", ""},
		{time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC), "", ""},
		{time.Date(2027, 6, 30, 9, 0, 0, 0, time.UTC), "", ""},
		{time.Date(2027, 7, 1, 9, 0, 0, 0, time.UTC), "", "Likely 41, over 40"},
		{judged.AddDate(1, 0, -1), "", "Likely 41, over 40"},
		{judged.AddDate(1, 0, 0), "Likely 41, over 40", "Likely 41, over 40"},
	} {
		for _, p := range d.People {
			// Active on the day, so only the age can reject them.
			p.LinkedIn.LastActive, p.LinkedIn.LastWrote, p.LinkedIn.Wrote = tc.on, tc.on, true
		}
		d.CutLongTail(tc.on)
		if got := AutoRejectedBecause(model); got != tc.model {
			t.Errorf("%s: judged to be 40 a while ago: %q, want %q", tc.on.Format(time.DateOnly), got, tc.model)
		}
		if got := AutoRejectedBecause(year); got != tc.year {
			t.Errorf("%s: born in 1986: %q, want %q", tc.on.Format(time.DateOnly), got, tc.year)
		}
	}
}

// Whom the app or the model opens again comes back to New as if just
// found, at the top, and People marks them as back. Tim, 9 December 2026:
// "they land right at the top. as if they were just discovered today
// [...] Where are those people now?"
func TestBackFromRejectedIsNewAgain(t *testing.T) {
	d := &Data{}
	d.fill()
	s, _ := d.AddSearch("Keramik Köln", 0, t0)
	add := func(n int, found time.Time) *Person {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-zurueck-%d", n), Name: fmt.Sprintf("Probe Zurück%d", n), Headline: "Inhaberin, Probe Keramik", Roles: "Inhaberin, Probe Keramik",
			City: "Köln", BornAbout: t0.Year() - 41, AgeReason: "First job from 2007", LastActive: found, Text: fmt.Sprintf("# Probe Zurück%d\n\nKeramik.", n)}, s, 0, found)
		p.LinkedIn.LastWrote, p.LinkedIn.Wrote = found, true
		return p
	}
	old := add(1, t0.AddDate(0, 0, -5))
	d.CutLongTail(t0)
	if !old.Rejected() {
		t.Fatal("not cut for age")
	}
	fresh := add(2, t0.Add(-time.Hour))
	fresh.LinkedIn.BornAbout, fresh.LinkedIn.AgeReason = t0.Year()-30, "Bachelor from 2015"
	later := t0.Add(2 * time.Hour)
	age := 36
	c := Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes, Age: &age, AgeWhy: "Studium bis 2014"}
	d.Judge(old, Judgement{Verdict: c.Verdict(), Why: "Töpfert.", At: later, Of: JudgedOf(d.Brief(), old.LinkedIn.Text), Checks: &c}, later)
	if old.Rejected() || !old.BackAt.Equal(later) || !old.BackFromRejected(later) || Day(old, later) != 0 {
		t.Errorf("opened again: rejected %v, back %v, marked %v, day %d", old.Rejected(), old.BackAt, old.BackFromRejected(later), Day(old, later))
	}
	if fresh.BackFromRejected(later) || old.BackFromRejected(later.Add(BackFor)) {
		t.Error("marked as back: whom nothing rejected, or after a week")
	}
	list, _, _ := d.ListPeople(PeopleQuery{Filter: FilterNew, Now: later})
	if len(list) != 2 || list[1] != old && list[0] != old {
		t.Errorf("New holds %d", len(list))
	}
	if !old.Seen(later).After(fresh.Seen(later)) {
		t.Errorf("back at %v, after whom a search found at %v", old.Seen(later), fresh.Seen(later))
	}
	// Rejected again, they are no longer back, so a take-back by hand
	// brings them to the day a search found them, unmarked.
	old.LinkedIn.Review = "rejected"
	d.stampRejected(later)
	old.LinkedIn.Review = ""
	d.stampRejected(later)
	if old.BackFromRejected(later) || Day(old, later) == 0 {
		t.Errorf("taken back by hand: marked %v, day %d", old.BackFromRejected(later), Day(old, later))
	}
}

// Judged several times, the age is the middle one of those given, so one
// stray age does not decide.
func TestTogetherTakesTheMiddleAge(t *testing.T) {
	c := func(age int, why string) Checks {
		return Checks{OwnBusiness: Yes, RealThing: Yes, LivesFromIt: Yes, TellsStory: Yes, ShowsIt: Yes, Age: &age, AgeWhy: why}
	}
	for _, tc := range []struct {
		each []Checks
		age  int
		why  string
	}{
		{[]Checks{c(36, "a"), c(52, "b"), c(38, "c")}, 38, "c"},
		{[]Checks{c(36, "a"), c(0, ""), c(40, "c")}, 36, "a"},
		{[]Checks{c(0, ""), c(0, "")}, 0, ""},
		{[]Checks{c(41, "a"), c(41, "b")}, 41, "b"},
	} {
		if got := Together(tc.each); got.Age == nil || *got.Age != tc.age || got.AgeWhy != tc.why {
			t.Errorf("%+v: %d, %q, want %d, %q", tc.each, got.AgeOf(), got.AgeWhy, tc.age, tc.why)
		}
	}
}
