package store

import (
	"fmt"
	"testing"
	"time"
)

// connectData is a file with people of three fits, made up: two who work
// with people, two who show nothing more, one employed elsewhere.
func connectData(t *testing.T) (*Data, []*Person) {
	t.Helper()
	d := roundData(t)
	var ps []*Person
	for i, sig := range []string{"works_with_people", "", "works_with_people", "employed", ""} {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-connect-%d", i), Name: fmt.Sprintf("Probe Connect %c", 'A'+rune(i)), City: "Köln"}, d.Searches[0], 0, t0.Add(time.Duration(i)*time.Minute))
		if sig != "" {
			p.Signals = []Signal{{Key: sig, For: sig != "employed"}}
		}
		ps = append(ps, p)
	}
	return d, ps
}

// Tim connects with someone open, and the app keeps the fit and the place
// among everyone open, by fit alone.
func TestConnectKeepsTheFitAndPlace(t *testing.T) {
	d, ps := connectData(t)
	at := t0.Add(time.Hour)
	// By fit: 2 and 0 work with people, 2 came later. The rest have a fit
	// of 0, since the fit is never below 0, in the order they came, the
	// latest first: 4, 3, 1.
	// The place is among everyone open by fit, here all found today, so
	// as New shows them.
	list, _, err := d.ListPeople(PeopleQuery{Now: at})
	if err != nil || len(list) != 5 || list[1] != ps[0] {
		t.Fatalf("People lists %d, %v", len(list), err)
	}
	d.Connect(ps[0], true, at)
	fit, _ := d.Fit(ps[0], at)
	if !ps[0].Connected || ps[0].ConnectedPlace != 2 || ps[0].ConnectedFit != fit {
		t.Errorf("connected at place %d with %d, want 2 with %d", ps[0].ConnectedPlace, ps[0].ConnectedFit, fit)
	}
	// Whom he connected with is out of the list, so 1 is now fourth.
	d.Connect(ps[1], true, at)
	if ps[1].ConnectedPlace != 4 {
		t.Errorf("place %d, want 4", ps[1].ConnectedPlace)
	}
	// Open again forgets it, and so does connecting someone connected.
	d.Connect(ps[1], false, at)
	if ps[1].Connected || ps[1].ConnectedPlace != 0 || ps[1].ConnectedFit != 0 {
		t.Errorf("open again kept %+v", ps[1])
	}
	d.Connect(ps[0], true, at.Add(time.Hour))
	if ps[0].ConnectedPlace != 2 || !ps[0].ConnectedAt.Equal(at) {
		t.Errorf("connecting again changed %d %v", ps[0].ConnectedPlace, ps[0].ConnectedAt)
	}
	// Someone rejected or hidden was in no list.
	ps[3].LinkedIn.Review = "rejected"
	d.Connect(ps[3], true, at)
	if ps[3].ConnectedPlace != 0 {
		t.Errorf("a rejected profile has place %d", ps[3].ConnectedPlace)
	}
	ps[4].Headline = "Online Marketing für Studios"
	if _, err := d.AddExclusion("Online Marketing", at); err != nil {
		t.Fatal(err)
	}
	d.Connect(ps[4], true, at)
	if !ps[4].Connected || ps[4].ConnectedPlace != 0 {
		t.Errorf("someone an exclusion hides has place %d", ps[4].ConnectedPlace)
	}
}

// The line on Searches reads the last 20 connections with a place.
func TestTopByFitReadsTheLast20(t *testing.T) {
	d := roundData(t)
	if last, top := d.TopByFit(); last != 0 || top != 0 {
		t.Errorf("no connections gave %d, %d", last, top)
	}
	for i := range 25 {
		p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/probe-top-%d", i), Name: "Probe Top", City: "Köln"}, d.Searches[0], 0, t0)
		p.Connect(true, t0.Add(time.Duration(i)*time.Hour))
		// The first five are the oldest and were all in the top 20, of the
		// rest every other one.
		p.ConnectedPlace = 30
		if i < 5 || i%2 == 0 {
			p.ConnectedPlace = 1 + i%20
		}
	}
	// One added from a link has no place and is not counted.
	p, _, _ := d.AddLink("https://www.linkedin.com/in/probe-link", "probe-link", 0, t0.Add(48*time.Hour))
	if p.ConnectedPlace != 0 {
		t.Errorf("someone added from a link has place %d", p.ConnectedPlace)
	}
	if last, top := d.TopByFit(); last != 20 || top != 10 {
		t.Errorf("of the last %d, %d in the top 20, want 10 of 20", last, top)
	}
}
