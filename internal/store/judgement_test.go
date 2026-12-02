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
