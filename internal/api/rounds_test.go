package api

import (
	"fmt"
	"testing"

	"github.com/timmrkz/speakertrail/internal/store"
)

func TestARoundFromPasteToTakeBack(t *testing.T) {
	a, st, _ := newAPI(t)
	if err := st.Update(func(d *store.Data) error { return d.Start(t0) }); err != nil {
		t.Fatal(err)
	}
	text := "Speaker Trail round 1\nadd search: Jungunternehmerin Köln\npause: Fitnessstudio Inhaber"

	var refused struct{ Error string }
	if err := into(&refused)(a.ApplyRound("Speaker Trail round 1\nexclude: Köln")); !Refused(err) || refused.Error != "Line 2: the app does not know this line" {
		t.Errorf("an unknown line: %v %v", err, refused)
	}

	var got roundsJSON
	if err := into(&got)(a.ApplyRound(text)); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(got.Rounds) != 1 || got.Rounds[0].N != 1 || !got.Rounds[0].Newest || got.Rounds[0].Adds[0] != "Jungunternehmerin Köln" || got.Rounds[0].Paused == 0 {
		t.Fatalf("rounds %+v", got)
	}
	var searches struct{ Sources []searchJSON }
	into(&searches)(a.Searches(""), nil)
	added := false
	for _, s := range searches.Sources {
		added = added || (s.Query == "Jungunternehmerin Köln" && s.Round == 1)
	}
	if !added {
		t.Error("Searches does not show the round's search with its round")
	}

	if err := into(&refused)(a.ApplyRound(text)); !Refused(err) {
		t.Errorf("the same round again: %v", err)
	}

	var back struct {
		store.TakenBack
		roundsJSON
	}
	if err := into(&back)(a.TakeBackRound(1)); err != nil {
		t.Fatalf("take back: %v", err)
	}
	if back.Removed != 1 || back.Resumed != got.Rounds[0].Paused || back.Rounds[0].TakenBack == nil || back.Rounds[0].Newest {
		t.Errorf("took back %+v", back)
	}
	if err := into(&refused)(a.TakeBackRound(1)); !Missing(err) {
		t.Errorf("taking it back twice: %v", err)
	}
}

// A round's points show in Points now, and Back to the start puts them
// where they began, a step Undo takes back.
func TestTheRoundsPointsAndBackToTheStart(t *testing.T) {
	a, st, _ := newAPI(t)
	if err := st.Update(func(d *store.Data) error { return d.Start(t0) }); err != nil {
		t.Fatal(err)
	}
	var got roundsJSON
	into(&got)(a.Rounds(), nil)
	if !got.PointsNow.Start || len(got.PointsNow.Parts) != 4 || got.PointsNow.Parts[0] != (pointsJSON{Key: "who", Label: "Who they are", Part: true, Points: 40}) || len(got.PointsNow.Signals) != 0 {
		t.Fatalf("points at the start %+v", got.PointsNow)
	}
	text := "Speaker Trail round 1\npoints: works with people 5\npoints: Who they are 35\npoints: Younger 15"
	if err := into(&got)(a.ApplyRound(text)); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if p := got.PointsNow; p.Start || p.Parts[0].Points != 35 || p.Parts[3].Points != 15 || len(p.Signals) != 1 || p.Signals[0] != (pointsJSON{Key: "works_with_people", Label: "Works with people", Points: 5}) {
		t.Errorf("points now %+v", p)
	}
	if r := got.Rounds[0]; len(r.Points) != 3 || r.Points[0].Label != "Works with people" || r.Points[0].Part || !r.Points[1].Part || *r.Points[0].Before != 13 || *r.Points[1].Before != 40 {
		t.Errorf("the round says %+v", r.Points)
	}
	if err := into(&got)(a.PointsToStart()); err != nil || !got.PointsNow.Start {
		t.Fatalf("back to the start: %v %+v", err, got.PointsNow)
	}
	var undone store.Undone
	if err := into(&undone)(a.Undo()); err != nil || undone.Shows == nil || undone.Shows.Kind != "points" {
		t.Fatalf("undo: %v %+v", err, undone)
	}
	into(&got)(a.Rounds(), nil)
	if got.PointsNow.Start || got.PointsNow.Parts[0].Points != 35 {
		t.Errorf("after the undo %+v", got.PointsNow)
	}
}

// A round that rejects people names them in Rounds, so Tim sees who the
// ids of its text were, and Take back says how many are open again.
func TestARoundNamesWhomItRejected(t *testing.T) {
	a, st, _ := newAPI(t)
	var id int64
	if err := st.Update(func(d *store.Data) error {
		if err := d.Start(t0); err != nil {
			return err
		}
		s, err := d.AddSearch("Gründerin Köln", 0, t0)
		if err != nil {
			return err
		}
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-probe", Name: "Mara Probe", City: "Köln"}, s, 1, t0)
		id = p.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf("Speaker Trail round 1\nreject: %d 99999", id)
	var got roundsJSON
	if err := into(&got)(a.ApplyRound(text)); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if r := got.Rounds[0]; r.Rejected != 1 || len(r.RejectedNames) != 1 || r.RejectedNames[0] != "Mara Probe" {
		t.Errorf("the round says %d rejected, %v", r.Rejected, r.RejectedNames)
	}
	var back struct {
		store.TakenBack
		roundsJSON
	}
	if err := into(&back)(a.TakeBackRound(1)); err != nil || back.Unrejected != 1 {
		t.Errorf("take back: %v %+v", err, back.TakenBack)
	}
}
