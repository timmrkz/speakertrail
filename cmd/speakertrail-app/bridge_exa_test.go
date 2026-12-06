package main

// Exa in the bridge: an invented one, asked by the app's own Exa client,
// search.Exa, over HTTP on a port of the test's. The bridge never reaches
// the real Exa, whatever key the machine has, since tests never call it.
// What it answers is invented:
//
//   - a profile search finds two people in the search's city,
//   - a link is read as the person its handle names, so
//     /in/greta-probe-71 is Greta Probe, and the link of one of the
//     invented people the bridge starts with as that person,
//   - a handle with "neu" or "unbekannt" in it is not in the index yet,
//     by its link nor by its name.
//
// POST /bridge/exa/lacks with {"handle": "…"} takes one more out of the
// index.
//
// A walk that has to see a read or a check on its way holds Exa with
// POST /bridge/exa/hold, and lets every request held go with POST
// /bridge/exa/release, so it never waits on the clock.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/search"
)

// inventedExa answers like Exa's search and contents APIs.
type inventedExa struct {
	server *httptest.Server
	now    func() time.Time
	mu     sync.Mutex
	// gate is nil while Exa answers at once, and open while a walk holds
	// it: every request waits until it is closed.
	gate chan struct{}
	// held is told of each request as it starts to wait, for a test.
	held func()
	// lacking are the handles the index lacks besides those with "neu"
	// or "unbekannt" in them, see lack.
	lacking map[string]bool
}

// newInventedExa serves Exa, with the people last active a week before
// now.
func newInventedExa(t *testing.T, now func() time.Time) *inventedExa {
	x := &inventedExa{now: now}
	x.server = httptest.NewServer(http.HandlerFunc(x.serve))
	t.Cleanup(func() {
		x.release()
		x.server.Close()
	})
	return x
}

// finder is the app's Exa client, pointed at the invented one.
func (x *inventedExa) finder() (engine.Finder, error) {
	return &search.Exa{Key: "invented", URL: x.server.URL + "/search"}, nil
}

// hold makes every request wait until release.
func (x *inventedExa) hold() {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.gate == nil {
		x.gate = make(chan struct{})
	}
}

// lack takes the profile of handle out of the index, by its link and
// by the name in it, so a walk sees what the app does without a copy.
func (x *inventedExa) lack(handle string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.lacking == nil {
		x.lacking = map[string]bool{}
	}
	x.lacking[handle] = true
}

// release lets every request held go, and those after it answer at once.
func (x *inventedExa) release() {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.gate != nil {
		close(x.gate)
		x.gate = nil
	}
}

func (x *inventedExa) serve(w http.ResponseWriter, r *http.Request) {
	x.mu.Lock()
	gate, held := x.gate, x.held
	x.mu.Unlock()
	if gate != nil {
		if held != nil {
			held()
		}
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
	}
	var body struct {
		Query      string   `json:"query"`
		NumResults int      `json:"numResults"`
		URLs       []string `json:"urls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"not JSON"}`, http.StatusBadRequest)
		return
	}
	var results []map[string]any
	switch r.URL.Path {
	case "/search":
		results = x.search(body.Query)
	case "/contents":
		for _, link := range body.URLs {
			if p, ok := x.profile(link); ok {
				results = append(results, p)
			}
		}
	default:
		http.NotFound(w, r)
		return
	}
	answer(w, http.StatusOK, map[string]any{"results": results})
}

// cities are the places a search may end in, as Exa writes them. Those
// within store.SpreadKm of Köln, Where you are in the walks, are all
// there, so the searches a run spreads to find people.
var cities = map[string]string{
	"Köln": "Cologne", "Düsseldorf": "Düsseldorf", "Bonn": "Bonn", "Essen": "Essen",
	"Dortmund": "Dortmund", "Leverkusen": "Leverkusen", "Bochum": "Bochum", "Münster": "Münster",
	"Solingen": "Solingen", "Remscheid": "Remscheid", "Wuppertal": "Wuppertal", "Neuss": "Neuss",
	"Mönchengladbach": "Mönchengladbach",
}

// search finds two people for a profile search, or the one person a
// search by name asks for, see search.Exa.ProfileByName.
func (x *inventedExa) search(query string) []map[string]any {
	words := strings.Fields(query)
	if len(words) == 0 {
		return nil
	}
	city := words[len(words)-1]
	if _, ok := cities[city]; !ok {
		// Words with no city are a name, as ProfileByName asks.
		handle := strings.ToLower(strings.Join(words, "-"))
		if p, ok := x.profile("https://www.linkedin.com/in/" + handle); ok {
			return []map[string]any{p}
		}
		return nil
	}
	kind := strings.Join(words[:len(words)-1], " ")
	var out []map[string]any
	for i, first := range []string{"Kim", "Ronja"} {
		handle := fmt.Sprintf("%s-%s-%d", strings.ToLower(first), strings.ToLower(strings.ReplaceAll(city, "ü", "ue")), len(query)*10+i)
		out = append(out, x.person(handle, first+" "+city+"-Probe", "Inhaberin, "+kind+" "+city, city))
	}
	return out
}

// profile is the person a link's handle names, unless the index lacks
// them.
func (x *inventedExa) profile(link string) (map[string]any, bool) {
	handle := strings.Trim(link[strings.LastIndex(strings.TrimSuffix(link, "/"), "/")+1:], "/")
	x.mu.Lock()
	lacks := x.lacking[handle]
	x.mu.Unlock()
	if handle == "" || lacks || strings.Contains(handle, "neu") || strings.Contains(handle, "unbekannt") {
		return nil, false
	}
	// The people the bridge starts with are in the index as the app has
	// them, see bridge_people_test.go.
	for i, p := range inventedPeople {
		if handle == fmt.Sprintf("example-%d", 1000+i) {
			return x.person(handle, p.name, p.headline, p.city), true
		}
	}
	var name []string
	for _, w := range strings.Split(handle, "-") {
		if w != "" && strings.Trim(w, "0123456789") != "" {
			name = append(name, strings.ToUpper(w[:1])+w[1:])
		}
	}
	if len(name) == 0 {
		return nil, false
	}
	return x.person(handle, strings.Join(name, " "), "Inhaberin, eigenes Studio", "Köln"), true
}

// person is a profile as Exa's index writes it: the name, the headline,
// the place, the career and the latest activity, from a week ago.
func (x *inventedExa) person(handle, name, headline, city string) map[string]any {
	place := cities[city] + ", North Rhine-Westphalia, Germany"
	active := x.now().AddDate(0, 0, -7).Format("2006-01-02")
	text := fmt.Sprintf("# %s\n\n%s\n\n%s (DE)\n\n210 connections • 230 followers\n\n## About\n\nIch habe mein Studio 2021 gegründet.\n\n## Activity\n\n- [%s · Beitrag: Fünf Jahre Studio](https://www.linkedin.com/posts/%s)",
		name, headline, place, active, handle)
	return map[string]any{
		"title": name, "url": "https://www.linkedin.com/in/" + handle, "text": text,
		"entities": []map[string]any{{"type": "person", "properties": map[string]any{
			"name": name, "location": place,
			"workHistory": []map[string]any{{"title": "Inhaberin", "dates": map[string]any{"from": "2021-03-01", "to": nil},
				"company": map[string]any{"name": "Studio " + strings.Fields(name)[0]}}},
			"educationHistory": []map[string]any{{"degree": "Bachelor of Arts", "dates": map[string]any{"from": "2015", "to": "2019"},
				"institution": map[string]any{"name": "Beispiel Hochschule"}}},
		}}},
	}
}

// Requests held from several goroutines at once all wait for release, and
// all get their answer then, the way a run reads four profiles side by
// side.
func TestInventedExaHoldsEveryReadUntilReleased(t *testing.T) {
	t.Parallel()
	x := newInventedExa(t, func() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) })
	const reads = 4
	waiting := make(chan struct{}, reads)
	x.held = func() { waiting <- struct{}{} }
	x.hold()
	f, _ := x.finder()
	got := make(chan search.Profile, reads)
	failed := make(chan error, reads)
	for i := range reads {
		go func() {
			p, err := f.Profile(t.Context(), fmt.Sprintf("https://www.linkedin.com/in/greta-probe-%d", 70+i))
			if err != nil {
				failed <- err
				return
			}
			got <- p
		}()
	}
	for range reads {
		<-waiting
	}
	if len(got)+len(failed) > 0 {
		t.Fatal("Exa answered while it was held")
	}
	x.release()
	for range reads {
		select {
		case p := <-got:
			if p.Name != "Greta Probe" || p.LastActive.IsZero() {
				t.Errorf("a read gave %+v", p)
			}
		case err := <-failed:
			t.Fatal(err)
		}
	}
	// A handle the index lacks is not read, by its link nor by its name.
	if _, err := engine.ReadProfile(t.Context(), f, "https://www.linkedin.com/in/neu-probe-73", func() (bool, error) { return true, nil }); err != search.ErrNotIndexed {
		t.Errorf("a profile the index lacks gave %v", err)
	}
}
