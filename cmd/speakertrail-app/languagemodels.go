package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"

	"github.com/rs/zerolog"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/fetch"
	"github.com/timmrkz/speakertrail/internal/language"
)

// The language models in Settings: which can be fetched, which are here,
// fetching one with Download and stopping it with Cancel, and removing
// one again. The same as the speech models beside it, see speechmodels.go,
// and sent as the event language whenever it changes. Ported from
// FrameFairy's Settings, Clip model.

// LanguageModelView is one model as Settings sees it.
type LanguageModelView struct {
	language.Model
	Installed bool `json:"installed"`
	// InUse marks the one that drafts: the one picked in Settings, here
	// or not, and with none picked the largest here, see language.InUse.
	InUse bool `json:"inUse"`
	// Recommended marks the one offered to this Mac, the largest it holds
	// comfortably, see language.Recommended.
	Recommended bool `json:"recommended"`
	// Fit is what this Mac can do with it: fits, tight, too big or
	// unknown.
	Fit language.Fit `json:"fit"`
	// Shared marks a model taken from FrameFairy's folder, one file on
	// disk for both apps, see language.Model.Shared.
	Shared bool `json:"shared"`
	// Loaded marks a model in memory now, ready to draft at once, Loading
	// one being loaded ahead, and NotLoaded says why the last load ahead
	// failed, see warm.
	Loaded    bool   `json:"loaded"`
	Loading   bool   `json:"loading"`
	NotLoaded string `json:"notLoaded,omitempty"`
}

// LanguageState is what Settings shows: every model, largest first, the
// folder they live in with the home folder as ~, whether llama-server is
// in the app to run them, and the latest download, in the shape of a
// speech model's.
type LanguageState struct {
	Models []LanguageModelView `json:"models"`
	Folder string              `json:"folder"`
	Server bool                `json:"server"`
	Job    *ModelJob           `json:"job,omitempty"`
	// Standing is whether a draft can be written now, and what stands in
	// the way when it cannot, said here once for the line in Settings, the
	// dot on Settings in the sidebar and where Draft sends.
	Standing LanguageStanding `json:"standing"`
	// Seq is higher for every state than for the one made before it, so
	// the window keeps the newer of an answer and an event. The answer to
	// a pick can arrive after the event that says the model loads ahead,
	// and without it took Loading into memory away again.
	Seq int64 `json:"seq"`
}

// standingMark is how a language model stands: ok, warn or err.
type standingMark string

const (
	markOK   standingMark = "ok"
	markWarn standingMark = "warn"
	markErr  standingMark = "err"
)

// LanguageStanding is whether drafts can be written: ok, warn when a
// download would do, err when this Mac or this build cannot. Why says
// what stands in the way, empty when nothing does.
type LanguageStanding struct {
	Mark standingMark `json:"mark"`
	Why  string       `json:"why"`
}

type languageModels struct {
	dir    string
	models func() []language.Model
	memory int64
	in     language.Installer
	told   func(LanguageState)
	host   *language.Host
	// get is the latest download and how to stop it, see
	// modeldownloads.go.
	get *downloads
	// chosen and choose read and keep the model picked in Settings, in
	// the app's file. Empty is none picked.
	chosen func() string
	choose func(name string) error
	// server says whether this build carries llama-server, see
	// language.FindServer.
	server func() bool
	// warmMu lets one load ahead run at a time, see warm. mu guards
	// warming, the model loading ahead now, and failed and why, the model
	// whose load ahead failed last and why it did, and seq, the number of
	// the last state made, see LanguageState.Seq.
	warmMu  sync.Mutex
	mu      sync.Mutex
	warming string
	failed  string
	why     string
	seq     int64
}

func newLanguageModels(dir string, host *language.Host, told func(LanguageState)) *languageModels {
	s := &languageModels{dir: dir, models: language.Models, memory: language.MachineMemory(), host: host, told: told}
	s.get = &downloads{kind: "language", tell: s.tell}
	s.server = func() bool {
		_, err := language.FindServer()
		return err == nil
	}
	return s
}

func (s *languageModels) state() LanguageState {
	models := s.models()
	server := s.server()
	using := s.using(models)
	st := LanguageState{Models: []LanguageModelView{}, Folder: tildePath(s.dir), Server: server, Standing: s.standing(using, server)}
	offered, _ := language.Recommended(models, s.memory)
	// What loads ahead is read with the state's number, so a state that
	// says a load ahead began or ended is numbered after every state
	// that said otherwise.
	s.mu.Lock()
	warming, failed, why := s.warming, s.failed, s.why
	s.seq++
	st.Seq = s.seq
	s.mu.Unlock()
	for _, m := range models {
		loading, notLoaded := m.Name == warming, ""
		if m.Name == failed {
			notLoaded = why
		}
		st.Models = append(st.Models, LanguageModelView{Loading: loading, NotLoaded: notLoaded, Model: m, Installed: m.Installed(s.dir), InUse: m.Name == using.Name,
			Recommended: m.Name == offered.Name, Fit: m.FitsIn(s.memory), Shared: m.Shared(s.dir),
			Loaded: s.host != nil && s.host.Loaded(filepath.Join(s.dir, m.Name))})
	}
	st.Job = s.get.latest()
	return st
}

func (s *languageModels) tell() {
	if s.told != nil {
		s.told(s.state())
	}
}

// using is the model that drafts, here or not: the one picked in
// Settings, and with none picked the largest here. Picking a model picks
// it, as in FrameFairy: the list names it, Download fetches it, and a
// draft is refused until it is here rather than written with the one
// before.
func (s *languageModels) using(models []language.Model) language.Model {
	if s.chosen != nil {
		if m, ok := language.ByName(models, s.chosen()); ok {
			return m
		}
	}
	m, _ := language.InUse(models, s.dir)
	return m
}

// standing says whether the model that drafts, m, can, and what stands
// in the way when it cannot. A model to download is a warning, a build
// or a Mac that cannot run it an error.
func (s *languageModels) standing(m language.Model, server bool) LanguageStanding {
	switch {
	case !server:
		return LanguageStanding{Mark: "err", Why: "This build has no llama-server to draft with"}
	case m.Name == "":
		return LanguageStanding{Mark: "warn", Why: "Drafts need a language model. Download one in Settings"}
	case !m.Installed(s.dir):
		return LanguageStanding{Mark: "warn", Why: fmt.Sprintf("Drafts need %s. Download it in Settings", m.Title)}
	case m.FitsIn(s.memory) == language.TooBig:
		return LanguageStanding{Mark: "err", Why: fmt.Sprintf("%s needs %s of memory, more than this Mac has", m.Title, fetch.InMB(m.Needs))}
	}
	return LanguageStanding{Mark: "ok"}
}

// inUse is the model that drafts and its file, draft.ErrNoModel when it
// is not here.
func (s *languageModels) inUse() (language.Model, string, error) {
	m := s.using(s.models())
	if m.Name == "" || !m.Installed(s.dir) {
		return language.Model{}, "", draft.ErrNoModel
	}
	return m, filepath.Join(s.dir, m.Name), nil
}

// use picks the model that drafts, downloaded or not. A draft under way
// finishes with the model it started with.
func (s *languageModels) use(name string) error {
	m, ok := language.ByName(s.models(), name)
	if !ok {
		return fmt.Errorf("there is no language model called %s", name)
	}
	if s.choose == nil {
		return errors.New("the language model cannot be picked here")
	}
	if err := s.choose(m.Name); err != nil {
		return err
	}
	theLog.line(zerolog.InfoLevel, "language").Str("model", m.Name).Msg("a language model was picked")
	s.tell()
	go s.warm()
	return nil
}

// warm loads the model that drafts, when it is here and can run, so the
// first draft writes at once rather than waiting for the load. Tim chose
// to have it loaded from the app's start until it quits, 21 November
// 2026, see language.Host.Always. It runs as the app starts, after a
// download and after a pick, one at a time, so the latest pick is the
// one loaded. Settings is told while it loads and why it did not.
func (s *languageModels) warm() {
	if s.host == nil {
		return
	}
	s.warmMu.Lock()
	defer s.warmMu.Unlock()
	m := s.using(s.models())
	if s.standing(m, s.server()).Mark != "ok" {
		return
	}
	path := filepath.Join(s.dir, m.Name)
	if s.host.Loaded(path) {
		return
	}
	s.setWarming(m.Name, "", "")
	s.tell()
	// Checked the way a draft checks it before a load, see draft.Drafter.
	err := language.Check(m, s.dir)
	if err == nil {
		err = s.host.Warm(context.Background(), path)
	}
	switch {
	case err == nil:
		s.setWarming("", "", "")
	case errors.Is(err, language.ErrClosed):
		s.setWarming("", "", "")
		return
	default:
		theLog.line(zerolog.WarnLevel, "language").Str("model", m.Name).AnErr("error", err).Msg("the language model was not loaded ahead, the next draft loads it")
		s.setWarming("", m.Name, sentence(err.Error()))
	}
	s.tell()
}

// setWarming says which model loads now, and which failed last and why,
// for Settings.
func (s *languageModels) setWarming(name, failed, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.warming, s.failed, s.why = name, failed, why
}

// install starts fetching a model and gives the job at once, see
// downloads.start.
func (s *languageModels) install(name string) ModelJob {
	m, ok := language.ByName(s.models(), name)
	if !ok {
		return s.get.start(name, "", 0, nil)
	}
	in, dir := s.in, s.dir
	return s.get.start(m.Name, m.Title, m.Download, func(ctx context.Context, report func(*fetch.Progress)) error {
		in.Report = report
		if err := in.Install(ctx, m, dir); err != nil {
			return err
		}
		if m.Shared(dir) {
			theLog.line(zerolog.InfoLevel, "language").Str("model", m.Name).Msg("the language model is FrameFairy's copy, checked and shared on disk")
		}
		go s.warm()
		return nil
	})
}

func (s *languageModels) stop(id string) error {
	return s.get.stop(id)
}

// remove takes a model off the Mac. Not while a draft writes with it, and
// not while it is being fetched.
func (s *languageModels) remove(name string) error {
	m, ok := language.ByName(s.models(), name)
	if !ok {
		return fmt.Errorf("there is no language model called %s", name)
	}
	err := s.get.whileIdle(func() error {
		if s.host != nil && !s.host.Drop(filepath.Join(s.dir, m.Name)) {
			return errors.New("a draft is being written with it now. Wait for it to finish")
		}
		if err := language.Remove(m, s.dir); err != nil {
			return err
		}
		// The model picked is gone, so the choice goes with it, and the
		// largest left drafts, as before anything was picked.
		if s.chosen != nil && s.chosen() == m.Name {
			return s.choose("")
		}
		return nil
	})
	theLog.line(zerolog.InfoLevel, "language").Str("model", m.Name).AnErr("error", err).Msg("the language model was removed")
	s.tell()
	return err
}

// languageAPI answers Settings about the language models, the way
// speechAPI does about the speech models.
//
//	GET    /api/language                 every model, whether it is here, the folder, the latest download
//	POST   /api/language/install         {"name": "…"} fetches that model, answers the download at once
//	POST   /api/language/cancel          {"id": "language-1"} stops that download, what arrived stays
//	POST   /api/language/use             {"name": "…"} picks the model that drafts, here or not
//	DELETE /api/language/models/{name}   takes that model off the Mac, after Settings asked
type languageAPI struct {
	s *languageModels
}

func (a languageAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	modelsAPI{
		base:    "/api/language",
		state:   func() any { return a.s.state() },
		install: func(name string) any { return a.s.install(name) },
		stop:    a.s.stop,
		remove:  a.s.remove,
		use:     a.s.use,
	}.ServeHTTP(w, r)
}
