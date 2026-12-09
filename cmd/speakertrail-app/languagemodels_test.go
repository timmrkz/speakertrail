package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/language"
)

// Download in Settings fetches the language model, answers at once, and
// the model is then the one that drafts. Remove takes it away again, but
// not while a draft holds it.
//
// On the real disk: the model is a file llama-server reads.
func TestTheLanguageModelInSettings(t *testing.T) {
	data := []byte("GGUF" + strings.Repeat("weights", 100))
	sum := sha256.Sum256(data)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer srv.Close()
	m := language.Model{Name: "probe.gguf", Title: "Probe", URL: srv.URL, Download: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
	host := &language.Host{Launch: func(context.Context, string) (*language.Server, error) { return &language.Server{}, nil }}
	defer host.Close()
	var told []LanguageState
	s := newLanguageModels(t.TempDir(), host, func(st LanguageState) { told = append(told, st) })
	s.models = func() []language.Model { return []language.Model{m} }
	if _, _, err := s.inUse(); err == nil {
		t.Error("a model drafts before it is here")
	}
	j := s.install("probe.gguf")
	if j.State != "running" {
		t.Errorf("the download did not start at once: %+v", j)
	}
	s.get.wait()
	st := s.state()
	// Downloaded, it is nobody else's file.
	if st.Job.State != "done" || !st.Models[0].Installed || !st.Models[0].InUse || st.Models[0].Shared {
		t.Errorf("after the download: %+v", st)
	}
	if got, path, err := s.inUse(); err != nil || got.Name != m.Name || path != filepath.Join(s.dir, m.Name) {
		t.Errorf("in use %v %s %v", got.Name, path, err)
	}
	_, release, _ := host.Hold(t.Context(), filepath.Join(s.dir, m.Name))
	if err := s.remove("probe.gguf"); err == nil {
		t.Error("a model a draft holds was removed")
	}
	release(language.Keep)
	if err := s.remove("probe.gguf"); err != nil || s.state().Models[0].Installed {
		t.Errorf("remove: %v", err)
	}
	if len(told) == 0 {
		t.Error("the window was told nothing")
	}
}

// Picking a model in Settings makes it the one that drafts, downloaded or
// not, the way FrameFairy's list of models does: the list says what is
// chosen, and a draft is refused until it is here rather than written with
// another. Removing it lets the choice go.
func TestPickingTheLanguageModel(t *testing.T) {
	small := language.Model{Name: "small.gguf", Title: "Small"}
	large := language.Model{Name: "large.gguf", Title: "Large"}
	var chosen string
	s := newLanguageModels(t.TempDir(), nil, nil)
	s.models = func() []language.Model { return []language.Model{large, small} }
	s.chosen = func() string { return chosen }
	s.choose = func(name string) error { chosen = name; return nil }
	if err := os.WriteFile(filepath.Join(s.dir, small.Name), []byte("GGUF"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, _, err := s.inUse(); err != nil || m.Name != small.Name {
		t.Fatalf("with nothing picked the model here drafts: %v %v", m.Name, err)
	}
	if err := s.use("large.gguf"); err != nil {
		t.Fatal(err)
	}
	st := s.state()
	if !st.Models[0].InUse || st.Models[1].InUse {
		t.Errorf("the list does not say the one picked: %+v", st.Models)
	}
	if _, _, err := s.inUse(); !errors.Is(err, draft.ErrNoModel) {
		t.Errorf("a draft wrote with another model than the one picked: %v", err)
	}
	if err := s.use("nothing.gguf"); err == nil || chosen != "large.gguf" {
		t.Errorf("a model that is not offered was picked: %v, %s", err, chosen)
	}
	if err := s.use("small.gguf"); err != nil {
		t.Fatal(err)
	}
	if err := s.remove("small.gguf"); err != nil {
		t.Fatal(err)
	}
	if chosen != "" {
		t.Errorf("the choice outlived the model: %q", chosen)
	}
}

// What stands in the way of a draft is said by the app, once, and the
// window draws it: the line in Settings, the dot on Settings in the
// sidebar and where Draft sends. A model too big for the Mac showed red
// in Settings and no dot in the sidebar while each worked it out alone.
func TestWhatStandsInTheWayOfADraft(t *testing.T) {
	small := language.Model{Name: "small.gguf", Title: "Small", Needs: 1 << 30}
	large := language.Model{Name: "large.gguf", Title: "Large", Needs: 64 << 30}
	var chosen string
	server := true
	s := newLanguageModels(t.TempDir(), nil, nil)
	s.memory = 32 << 30
	s.server = func() bool { return server }
	s.models = func() []language.Model { return []language.Model{large, small} }
	s.chosen = func() string { return chosen }
	s.choose = func(name string) error { chosen = name; return nil }
	for _, c := range []struct {
		name   string
		before func()
		mark   StandingMark
		why    string
	}{
		{"nothing here", func() {}, "warn", "Drafts need a language model. Download one in Settings"},
		{"the one picked is not here", func() {
			os.WriteFile(filepath.Join(s.dir, small.Name), []byte("GGUF"), 0o644)
			chosen = large.Name
		}, "warn", "Drafts need Large. Download it in Settings"},
		{"too big for this Mac", func() { os.WriteFile(filepath.Join(s.dir, large.Name), []byte("GGUF"), 0o644) }, "err", "Large needs 68.7 GB of memory, more than this Mac has"},
		{"no llama-server", func() { chosen = small.Name; server = false }, "err", "This build has no llama-server to draft with"},
		{"ready", func() { server = true }, "ok", ""},
	} {
		c.before()
		got := s.state().Standing
		if got.Mark != c.mark || got.Why != c.why {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

// The model that drafts is loaded ahead once it is here and can run, as
// the app starts, after a download and after a pick, and Settings is told
// it is loaded. Tim chose this on 21 November 2026. A model that is not
// the file it was downloaded as is not loaded.
func TestTheLanguageModelIsLoadedAhead(t *testing.T) {
	data := []byte("GGUF" + strings.Repeat("weights", 100))
	sum := sha256.Sum256(data)
	m := language.Model{Name: "probe.gguf", Title: "Probe", Download: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
	var launched []string
	refuse := errors.New("not enough free memory")
	host := &language.Host{Always: true, Launch: func(_ context.Context, path string) (*language.Server, error) {
		launched = append(launched, path)
		if refuse != nil {
			return nil, refuse
		}
		return &language.Server{}, nil
	}}
	defer host.Close()
	var told []LanguageState
	s := newLanguageModels(t.TempDir(), host, func(st LanguageState) { told = append(told, st) })
	s.server = func() bool { return true }
	s.models = func() []language.Model { return []language.Model{m} }
	s.warm()
	if len(launched) != 0 {
		t.Fatal("a model that is not here was loaded")
	}
	if err := os.WriteFile(filepath.Join(s.dir, m.Name), append([]byte("GGUF"), make([]byte, len(data)-4)...), 0o644); err != nil {
		t.Fatal(err)
	}
	s.warm()
	if len(launched) != 0 {
		t.Fatal("a model that is not the file downloaded was loaded")
	}
	if err := os.WriteFile(filepath.Join(s.dir, m.Name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	// A load that fails says why in Settings, and the next one clears it.
	s.warm()
	if got := s.state().Models[0]; got.Loaded || got.NotLoaded != "Not enough free memory" {
		t.Errorf("a failed load: %+v", got)
	}
	refuse = nil
	told = nil
	s.warm()
	s.warm()
	if len(launched) != 2 || !s.state().Models[0].Loaded || s.state().Models[0].NotLoaded != "" || !told[len(told)-1].Models[0].Loaded {
		t.Errorf("%d loads, loaded %v", len(launched), s.state().Models[0].Loaded)
	}
	if len(told) < 2 || !told[0].Models[0].Loading {
		t.Errorf("Settings was not told the model loads: %+v", told)
	}
}

// A pick answers how the models stand while the load ahead it starts
// tells Settings the same, from another goroutine. Whichever arrives
// last, the window keeps the newer, by its number: every state made
// after the load ahead began says so, and is numbered after every state
// made before it. Without it the answer to a pick, arriving after the
// event, took Loading into memory away again.
func TestTheNewerLanguageStateIsTheOneNumberedHigher(t *testing.T) {
	t.Parallel()
	s := newLanguageModels(t.TempDir(), nil, nil)
	s.models = func() []language.Model { return []language.Model{{Name: "probe.gguf", Title: "Probe"}} }
	const each = 50
	var mu sync.Mutex
	var states []LanguageState
	began := make(chan int64, 1)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range each {
				st := s.state()
				mu.Lock()
				states = append(states, st)
				mu.Unlock()
			}
		})
	}
	wg.Go(func() {
		s.setWarming("probe.gguf", "", "")
		// The number of the first state made once it loads.
		began <- s.state().Seq
	})
	wg.Wait()
	first := <-began
	seen := map[int64]bool{}
	for _, st := range states {
		if seen[st.Seq] {
			t.Fatalf("two states are numbered %d", st.Seq)
		}
		seen[st.Seq] = true
		if loading := st.Models[0].Loading; st.Seq > first && !loading {
			t.Errorf("state %d, made after the load began at %d, says it does not load", st.Seq, first)
		}
	}
}
