package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/judge"
	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Judge on People judges the open people, each shows the verdict and why
// on the row and as Who they are on the person, and Settings says how
// often the model agrees with whom Tim connected with and rejected.
func TestJudgePeople(t *testing.T) {
	a, st, _ := newAPI(t)
	var maker, trainer, connected, rejected, guessed int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		add := func(handle, headline string) *store.Person {
			p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/" + handle, Name: "Probe " + handle,
				Headline: headline, Text: "# Probe\n\n" + headline}, s, 1, t0)
			return p
		}
		m := add("keramik", "Inhaberin, Probe Keramik")
		// A post of her own five days ago, so Talks about what they
		// built counts as the model says.
		d.SetProfileText(m, m.LinkedIn.Text+"\n\n## Activity\n\n- ["+t0.Add(-5*24*time.Hour).Format("2006-01-02")+" · Beitrag: Neue Tassen](https://www.linkedin.com/posts/probe-keramik)", t0)
		maker, trainer = m.ID, add("trainer", "Personal Trainer").ID
		c := add("cafe", "Inhaber, Probe Café")
		d.Connect(c, true, t0)
		r := add("berater", "Berater")
		r.LinkedIn.Review = "rejected"
		g := add("social", "Social Media")
		g.LinkedIn.Review = "rejected"
		d.Rounds = append(d.Rounds, &store.Round{N: 1, At: t0, Rejected: []int64{g.ID}})
		connected, rejected, guessed = c.ID, r.ID, g.ID
		return nil
	})
	if _, err := a.Judge(store.FilterNew); !Refused(err) {
		t.Errorf("without judging: %v", err)
	}
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	a.Judger = &judge.Judger{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return language.Model{}, "", judge.ErrNoModel },
		Ask: func(_ context.Context, _ *language.Server, msgs []language.Message, _ json.RawMessage, _ func(string)) (language.Answer, error) {
			// Only the profile, not Tim's decisions before it.
			_, profile, _ := strings.Cut(msgs[1].Content, "Their LinkedIn profile:")
			if strings.Contains(profile, "Keramik") || strings.Contains(profile, "Café") {
				return language.Answer{Text: `{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","shows_it":"yes","excluded":false,"why":"Makes ceramics in Köln.","age_why":"Werkstatt seit 2016","age":34}`}, nil
			}
			return language.Answer{Text: `{"own_business":"yes","real_thing":"no","lives_from_it":"unclear","tells_story":"no","shows_it":"yes","excluded":true,"why":"Coaching, no product.","age_why":"","age":0}`}, nil
		},
	}
	var refused struct{ Error string }
	if err := into(&refused)(a.Judge(store.FilterNew)); !Refused(err) ||
		!strings.HasPrefix(refused.Error, "Download a language model in Settings first") {
		t.Errorf("without a model: %v %v", err, refused)
	}
	a.Judger.Model = func() (language.Model, string, error) { return m, "/models/" + m.Name, nil }
	if _, err := a.Judge("everyone"); !Refused(err) {
		t.Errorf("down everyone: %v", err)
	}
	var job judge.Job
	if err := into(&job)(a.Judge(store.FilterNew)); err != nil || job.Total != 2 {
		t.Fatalf("Judge: %v %+v", err, job)
	}
	a.Judger.Wait()
	var row PersonDetail
	into(&row)(a.Person(maker))
	if j := row.Judgement; j == nil || j.Verdict != "ask" || j.Label != "Worth asking" || j.Why != "Makes ceramics in Köln." {
		t.Errorf("the maker's judgement %+v", row.Judgement)
	}
	// The age People shows is the model's once it judged.
	if l := row.LinkedIn; l == nil || l.Age == nil || *l.Age != 34 || l.AgeReason != store.ModelSays+"Werkstatt seit 2016" || !l.AgeFromModel {
		t.Errorf("the maker's age %+v", row.LinkedIn)
	}
	// Under the verdict, the answers it comes from, one line each.
	lines := func(who FitPart) (out []string) {
		for _, l := range who.Lines {
			out = append(out, l.Mark+" "+l.Text)
			if l.Passage != "" {
				t.Errorf("a line of the model shows as a quote: %+v", l)
			}
		}
		return out
	}
	wantLines := []string{"for Worth asking: Makes ceramics in Köln.", "for Runs a business of their own", "for Makes something real or brings people together", "for Lives from it", "for Talks about what they built", "for Their profile shows what they built"}
	if who := row.FitParts[0]; who.Key != "who" || who.Points != 40 || !slices.Equal(lines(who), wantLines) {
		t.Errorf("Who they are %+v", who)
	}
	into(&row)(a.Person(trainer))
	wantLines = []string{"against Not for the podcast: Coaching, no product.", "against Among those the brief rules out", "for Runs a business of their own", "against Makes something real or brings people together", "neither Lives from it, not clear", "against Talks about what they built", "for Their profile shows what they built"}
	if row.Judgement == nil || row.Judgement.Label != "Not for the podcast" || !row.Judgement.Rejected || !slices.Equal(lines(row.FitParts[0]), wantLines) {
		t.Errorf("the trainer %+v %v", row.Judgement, lines(row.FitParts[0]))
	}
	// The window shows the model's rejection as a rejected profile, so
	// Not this person, pressed, takes it back.
	if len(row.Profiles) != 1 || row.Profiles[0].Review != "rejected" {
		t.Errorf("the trainer's profiles %+v", row.Profiles)
	}
	var got Judging
	into(&got)(a.Judging(), nil)
	if got.Job == nil || got.Job.State != "done" || got.Agreement.Unjudged != 2 || got.Agreement.Connected.Ask != 0 || got.Rejected != 1 {
		t.Errorf("before the check: %+v", got)
	}
	// Take back in Settings opens everyone the model rejected.
	var took map[string]int
	if err := into(&took)(a.TakeBackJudged()); err != nil || took["taken_back"] != 1 {
		t.Errorf("Take back: %v %v", err, took)
	}
	into(&row)(a.Person(trainer))
	if row.Judgement == nil || row.Judgement.Rejected || row.Judgement.Verdict != "no" || row.Profiles[0].Review != "confirmed" {
		t.Errorf("the trainer after Take back %+v %+v", row.Judgement, row.Profiles)
	}
	// Undo in the Edit menu rejects them again.
	if _, err := a.Undo(); err != nil {
		t.Errorf("Undo: %v", err)
	}
	into(&row)(a.Person(trainer))
	if row.Judgement == nil || !row.Judgement.Rejected {
		t.Errorf("the trainer after Undo %+v", row.Judgement)
	}
	into(&took)(a.TakeBackJudged())
	// Check it against his decisions: whom he connected with and whom he
	// rejected himself, never whom a round rejected.
	if err := into(&job)(a.JudgeDecided()); err != nil || job.Total != 2 {
		t.Fatalf("decided: %v %+v", err, job)
	}
	a.Judger.Wait()
	into(&got)(a.Judging(), nil)
	// The model would ask the one he connected with, but no post of
	// their own is known, so it counts as Maybe, as People shows it.
	want := Agreement{Connected: Verdicts{Maybe: 1}, Rejected: Verdicts{No: 1}}
	if got.Agreement != want {
		t.Errorf("agreement %+v, want %+v", got.Agreement, want)
	}
	st.Read(func(d *store.Data) {
		if d.Person(guessed).Judgement != nil || d.Person(connected).Judgement == nil || d.Person(rejected).Judgement == nil {
			t.Error("judged whom a round rejected, or not whom Tim decided on")
		}
	})
	// A new brief makes every verdict on the old one unjudged, so
	// Compare asks again rather than count the old.
	if _, err := a.PatchSetting(store.JudgeBrief, "\"Judge for My First Memory, anew.\""); err != nil {
		t.Fatalf("a new brief: %v", err)
	}
	into(&got)(a.Judging(), nil)
	if want := (Agreement{Unjudged: 2}); got.Agreement != want {
		t.Errorf("after a new brief %+v, want %+v", got.Agreement, want)
	}
	if err := into(&job)(a.JudgeDecided()); err != nil || job.Total != 2 {
		t.Fatalf("decided again: %v %+v", err, job)
	}
	a.Judger.Wait()
	into(&got)(a.Judging(), nil)
	if got.Agreement != want {
		t.Errorf("judged on the new brief %+v, want %+v", got.Agreement, want)
	}
	if err := a.StopJudging(); !Refused(err) {
		t.Errorf("Stop with nothing under way: %v", err)
	}
	// Whom the app had no profile text of says Not judged, and the page
	// Tim pastes on them is judged at once, as a run's people are.
	var bare int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Bonn", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/probe-bare", Name: "Probe Bare", Headline: "Inhaberin"}, s, 1, t0)
		bare = p.ID
		return nil
	})
	into(&row)(a.Person(bare))
	if !row.NotJudged || row.Judgement != nil {
		t.Errorf("without a text: not judged %v, %+v", row.NotJudged, row.Judgement)
	}
	if _, err := a.pasteProfile(bare, "Probe Bare\nInhaberin, Probe Keramik\nBonn\n\nAbout\nIch töpfere Tassen in meiner Werkstatt."); err != nil {
		t.Fatalf("paste: %v", err)
	}
	a.Judger.Wait()
	into(&row)(a.Person(bare))
	// Worth asking for the model, but a pasted page has no post of
	// their own, so Maybe.
	if row.NotJudged || row.Judgement == nil || row.Judgement.Verdict != "maybe" || row.Judgement.Label != "Maybe" {
		t.Errorf("after the paste: not judged %v, %+v", row.NotJudged, row.Judgement)
	}
	// Their row on People says so too, never the model's own ask.
	var list struct{ People []Person }
	into(&list)(a.People(PeopleQuery{Filter: "new"}))
	i := slices.IndexFunc(list.People, func(r Person) bool { return r.ID == bare })
	if i < 0 || list.People[i].Judgement == nil || list.People[i].Judgement.Verdict != "maybe" || list.People[i].Judgement.Label != "Maybe" {
		t.Errorf("their row: %d of %d", i, len(list.People))
	}
}
