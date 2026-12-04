package api

import (
	"context"
	"encoding/json"
	"net/http"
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
	if code := call(t, a, "POST", "/api/judge", `{"from":"open"}`, nil); code != http.StatusConflict {
		t.Errorf("without judging: %d", code)
	}
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	t.Cleanup(host.Close)
	m := language.Models()[0]
	a.Judge = &judge.Judger{Store: st, Host: host,
		Model: func() (language.Model, string, error) { return language.Model{}, "", judge.ErrNoModel },
		Ask: func(_ context.Context, _ *language.Server, msgs []language.Message, _ json.RawMessage, _ func(string)) (language.Answer, error) {
			// Only the profile, not Tim's decisions before it.
			_, profile, _ := strings.Cut(msgs[1].Content, "Their LinkedIn profile:")
			if strings.Contains(profile, "Keramik") || strings.Contains(profile, "Café") {
				return language.Answer{Text: `{"own_business":"yes","real_thing":"yes","lives_from_it":"yes","tells_story":"yes","shows_it":"yes","excluded":false,"why":"Makes ceramics in Köln."}`}, nil
			}
			return language.Answer{Text: `{"own_business":"yes","real_thing":"no","lives_from_it":"unclear","tells_story":"no","shows_it":"yes","excluded":true,"why":"Coaching, no product."}`}, nil
		},
	}
	var refused map[string]string
	if code := call(t, a, "POST", "/api/judge", `{"from":"open"}`, &refused); code != http.StatusConflict ||
		!strings.HasPrefix(refused["error"], "Download a language model in Settings first") {
		t.Errorf("without a model: %d %v", code, refused)
	}
	a.Judge.Model = func() (language.Model, string, error) { return m, "/models/" + m.Name, nil }
	if code := call(t, a, "POST", "/api/judge", `{"from":"everyone"}`, nil); code != http.StatusBadRequest {
		t.Errorf("from everyone: %d", code)
	}
	var job judge.Job
	if code := call(t, a, "POST", "/api/judge", `{"from":"open"}`, &job); code != http.StatusOK || job.Total != 2 {
		t.Fatalf("Judge: %d %+v", code, job)
	}
	a.Judge.Wait()
	var row personDetail
	call(t, a, "GET", "/api/people/"+itoa(maker), "", &row)
	if j := row.Judgement; j == nil || j.Verdict != "ask" || j.Label != "Worth asking" || j.Why != "Makes ceramics in Köln." {
		t.Errorf("the maker's judgement %+v", row.Judgement)
	}
	// Under the verdict, the answers it comes from, one line each.
	lines := func(who fitPartJSON) (out []string) {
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
	call(t, a, "GET", "/api/people/"+itoa(trainer), "", &row)
	wantLines = []string{"against Not for the podcast: Coaching, no product.", "against Among those the brief rules out", "for Runs a business of their own", "against Makes something real or brings people together", "neither Lives from it, not clear", "against Talks about what they built", "for Their profile shows what they built"}
	if row.Judgement == nil || row.Judgement.Label != "Not for the podcast" || !row.Judgement.Rejected || !slices.Equal(lines(row.FitParts[0]), wantLines) {
		t.Errorf("the trainer %+v %v", row.Judgement, lines(row.FitParts[0]))
	}
	// The window shows the model's rejection as a rejected profile, so
	// Not this person, pressed, takes it back.
	if len(row.Profiles) != 1 || row.Profiles[0].Review != "rejected" {
		t.Errorf("the trainer's profiles %+v", row.Profiles)
	}
	var got judgingJSON
	call(t, a, "GET", "/api/judge", "", &got)
	if got.Job == nil || got.Job.State != "done" || got.Agreement.Unjudged != 2 || got.Agreement.Connected.Ask != 0 || got.Rejected != 1 {
		t.Errorf("before the check: %+v", got)
	}
	// Take back in Settings opens everyone the model rejected.
	var took map[string]int
	if code := call(t, a, "POST", "/api/judge/take-back", "{}", &took); code != http.StatusOK || took["taken_back"] != 1 {
		t.Errorf("Take back: %d %v", code, took)
	}
	call(t, a, "GET", "/api/people/"+itoa(trainer), "", &row)
	if row.Judgement == nil || row.Judgement.Rejected || row.Judgement.Verdict != "no" || row.Profiles[0].Review != "confirmed" {
		t.Errorf("the trainer after Take back %+v %+v", row.Judgement, row.Profiles)
	}
	// Undo in the Edit menu rejects them again.
	if code := call(t, a, "POST", "/api/undo", "{}", nil); code != http.StatusOK {
		t.Errorf("Undo: %d", code)
	}
	call(t, a, "GET", "/api/people/"+itoa(trainer), "", &row)
	if row.Judgement == nil || !row.Judgement.Rejected {
		t.Errorf("the trainer after Undo %+v", row.Judgement)
	}
	call(t, a, "POST", "/api/judge/take-back", "{}", &took)
	// Check it against his decisions: whom he connected with and whom he
	// rejected himself, never whom a round rejected.
	if code := call(t, a, "POST", "/api/judge", `{"from":"decided"}`, &job); code != http.StatusOK || job.Total != 2 {
		t.Fatalf("decided: %d %+v", code, job)
	}
	a.Judge.Wait()
	call(t, a, "GET", "/api/judge", "", &got)
	// The model would ask the one he connected with, but no post of
	// their own is known, so it counts as Maybe, as People shows it.
	want := agreementJSON{Connected: verdictsJSON{Maybe: 1}, Rejected: verdictsJSON{No: 1}}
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
	if code := call(t, a, "PATCH", "/api/settings/"+store.JudgeBrief, `{"value":"Judge for My First Memory, anew."}`, nil); code != http.StatusOK {
		t.Fatalf("a new brief: %d", code)
	}
	call(t, a, "GET", "/api/judge", "", &got)
	if want := (agreementJSON{Unjudged: 2}); got.Agreement != want {
		t.Errorf("after a new brief %+v, want %+v", got.Agreement, want)
	}
	if code := call(t, a, "POST", "/api/judge", `{"from":"decided"}`, &job); code != http.StatusOK || job.Total != 2 {
		t.Fatalf("decided again: %d %+v", code, job)
	}
	a.Judge.Wait()
	call(t, a, "GET", "/api/judge", "", &got)
	if got.Agreement != want {
		t.Errorf("judged on the new brief %+v, want %+v", got.Agreement, want)
	}
	if code := call(t, a, "POST", "/api/judge/cancel", "{}", nil); code != http.StatusConflict {
		t.Errorf("Stop with nothing under way: %d", code)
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
	call(t, a, "GET", "/api/people/"+itoa(bare), "", &row)
	if !row.NotJudged || row.Judgement != nil {
		t.Errorf("without a text: not judged %v, %+v", row.NotJudged, row.Judgement)
	}
	if code := call(t, a, "PUT", "/api/people/"+itoa(bare)+"/profile", `{"text":"Probe Bare\nInhaberin, Probe Keramik\nBonn\n\nAbout\nIch töpfere Tassen in meiner Werkstatt."}`, nil); code != http.StatusOK {
		t.Fatalf("paste: %d", code)
	}
	a.Judge.Wait()
	call(t, a, "GET", "/api/people/"+itoa(bare), "", &row)
	// Worth asking for the model, but a pasted page has no post of
	// their own, so Maybe.
	if row.NotJudged || row.Judgement == nil || row.Judgement.Verdict != "maybe" || row.Judgement.Label != "Maybe" {
		t.Errorf("after the paste: not judged %v, %+v", row.NotJudged, row.Judgement)
	}
	// Their row on People says so too, never the model's own ask.
	var list struct{ People []personJSON }
	call(t, a, "GET", "/api/people?filter=all", "", &list)
	i := slices.IndexFunc(list.People, func(r personJSON) bool { return r.ID == bare })
	if i < 0 || list.People[i].Judgement == nil || list.People[i].Judgement.Verdict != "maybe" || list.People[i].Judgement.Label != "Maybe" {
		t.Errorf("their row: %d of %d", i, len(list.People))
	}
}
