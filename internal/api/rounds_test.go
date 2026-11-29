package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/timmrkz/speakertrail/internal/store"
)

func TestARoundFromPasteToTakeBack(t *testing.T) {
	a, st, _ := newAPI(t)
	if err := st.Update(func(d *store.Data) error { return d.Start(t0) }); err != nil {
		t.Fatal(err)
	}
	text, _ := json.Marshal(map[string]string{"text": "Speaker Trail round 1\nadd search: Jungunternehmerin Köln\npause: Fitnessstudio Inhaber"})

	var refused map[string]string
	if code := call(t, a, "POST", "/api/rounds", `{"text":"Speaker Trail round 1\nexclude: Köln"}`, &refused); code != http.StatusBadRequest || refused["error"] != "Line 2: the app does not know this line" {
		t.Errorf("an unknown line: %d %v", code, refused)
	}

	var got roundsJSON
	if code := call(t, a, "POST", "/api/rounds", string(text), &got); code != http.StatusCreated {
		t.Fatalf("apply: %d", code)
	}
	if len(got.Rounds) != 1 || got.Rounds[0].N != 1 || !got.Rounds[0].Newest || got.Rounds[0].Adds[0] != "Jungunternehmerin Köln" || got.Rounds[0].Paused == 0 {
		t.Fatalf("rounds %+v", got)
	}
	var searches struct{ Sources []searchJSON }
	call(t, a, "GET", "/api/sources?kind=profile_search", "", &searches)
	added := false
	for _, s := range searches.Sources {
		added = added || (s.Query == "Jungunternehmerin Köln" && s.Round == 1)
	}
	if !added {
		t.Error("Searches does not show the round's search with its round")
	}

	if code := call(t, a, "POST", "/api/rounds", string(text), &refused); code != http.StatusBadRequest {
		t.Errorf("the same round again: %d", code)
	}

	var back struct {
		store.TakenBack
		roundsJSON
	}
	if code := call(t, a, "POST", "/api/rounds/1/take-back", "{}", &back); code != http.StatusOK {
		t.Fatalf("take back: %d", code)
	}
	if back.Removed != 1 || back.Resumed != got.Rounds[0].Paused || back.Rounds[0].TakenBack == nil || back.Rounds[0].Newest {
		t.Errorf("took back %+v", back)
	}
	if code := call(t, a, "POST", "/api/rounds/1/take-back", "{}", &refused); code != http.StatusNotFound {
		t.Errorf("taking it back twice: %d", code)
	}
}
