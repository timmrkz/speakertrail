package store

import (
	"fmt"
	"slices"
	"testing"
	"time"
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
	if !ModelRejected(open) || ModelRejected(byTim) || !d.Decided(byTim) || d.Decided(open) {
		t.Errorf("model rejected: %v and %v, decided by Tim: %v and %v", ModelRejected(open), ModelRejected(byTim), d.Decided(open), d.Decided(byTim))
	}
	if n := d.TakeBackJudged(nil, t0); n != 1 || open.Rejected() || !open.Judgement.TakenBack || !byTim.Rejected() {
		t.Errorf("took back %d: the open one rejected %v, Tim's rejected %v", n, open.Rejected(), byTim.Rejected())
	}
	// Taken back, a no never rejects them again, and when Tim rejects
	// them himself after, it is his own decision.
	if d.Judge(open, no, t0) || open.Rejected() {
		t.Error("rejected again after Tim took it back")
	}
	d.Reviewed(open, "rejected", t0)
	if ModelRejected(open) || !d.Decided(open) {
		t.Error("Tim's own rejection counts as the model's")
	}
}
