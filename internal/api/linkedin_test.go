package api

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/timmrkz/speakertrail/internal/browser"
	"github.com/timmrkz/speakertrail/internal/store"
)

// macs is a Mac with Google Chrome and two invented profiles. It keeps
// what it was asked to open.
type macs struct {
	mu     sync.Mutex
	opened []string
}

func (m *macs) Profiles(app string) ([]browser.Profile, error) {
	if app != "Google Chrome" {
		return nil, browser.ErrNoBrowser
	}
	return []browser.Profile{{Folder: "Default", Name: "Privat"}, {Folder: "Profile 1", Name: "Arbeit"}}, nil
}

func (m *macs) Open(ctx context.Context, app, folder, link string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.opened = append(m.opened, app+"|"+folder+"|"+link)
	return nil
}

// lea adds an invented person with a LinkedIn profile and gives their id.
func lea(t *testing.T, st *store.Store, review string) int64 {
	t.Helper()
	return withProfile(t, st, "Lea Beispiel", "https://www.linkedin.com/in/lea-beispiel", review)
}

// withProfile adds an invented person with the LinkedIn profile at link and
// gives their id.
func withProfile(t *testing.T, st *store.Store, name, link, review string) int64 {
	t.Helper()
	var id int64
	err := st.Update(func(d *store.Data) error {
		id = d.NewID()
		d.People = append(d.People, &store.Person{ID: id, Name: name,
			LinkedIn: store.LinkedIn{URL: link, Review: review}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLinkedInOpensInTheChosenProfile(t *testing.T) {
	a, st, _ := newAPI(t)
	m := &macs{}
	a.Browsers = m
	id := lea(t, st, "confirmed")

	var problem struct {
		Error  string
		Choose bool
	}
	if err := into(&problem)(nil, a.OpenLinkedin(context.Background(), id)); !Refused(err) || !problem.Choose {
		t.Errorf("open before a profile is chosen: %v %+v", err, problem)
	}
	if err := a.OpenLinkedin(context.Background(), 999); !Missing(err) {
		t.Errorf("nobody: %v", err)
	}
	if _, err := a.SetLinkedin("Google Chrome", "Profile 9"); !Refused(err) {
		t.Errorf("a profile that is not there: %v", err)
	}
	if _, err := a.SetLinkedin("Netscape", "Default"); !Refused(err) {
		t.Errorf("a browser that is not known: %v", err)
	}
	var where struct {
		App, Folder string
		Known       bool
		Browsers    []Browser
	}
	if err := into(&where)(a.SetLinkedin("Google Chrome", "Profile 1")); err != nil || !where.Known || where.Folder != "Profile 1" {
		t.Errorf("choose: %v %+v", err, where)
	}
	if err := a.OpenLinkedin(context.Background(), id); err != nil {
		t.Errorf("open: %v", err)
	}
	if len(m.opened) != 1 || m.opened[0] != "Google Chrome|Profile 1|https://www.linkedin.com/in/lea-beispiel" {
		t.Errorf("opened %v", m.opened)
	}
	// A profile Tim rejected still opens, so he can look at it again.
	rejected := withProfile(t, st, "Mia Muster", "https://www.linkedin.com/in/mia-muster", "rejected")
	if err := a.OpenLinkedin(context.Background(), rejected); err != nil {
		t.Errorf("a rejected profile: %v", err)
	}
	if len(m.opened) != 2 || m.opened[1] != "Google Chrome|Profile 1|https://www.linkedin.com/in/mia-muster" {
		t.Errorf("opened %v", m.opened)
	}
	var list struct{ Settings []struct{ Key string } }
	into(&list.Settings)(a.Settings(), nil)
	for _, s := range list.Settings {
		if strings.HasPrefix(s.Key, "linkedin") {
			t.Errorf("%s shows among the settings", s.Key)
		}
	}
}

// solo is a Mac with one browser and one profile in it.
type solo struct{ macs }

func (m *solo) Profiles(app string) ([]browser.Profile, error) {
	if app != "Google Chrome" {
		return nil, browser.ErrNoBrowser
	}
	return []browser.Profile{{Folder: "Default", Name: "Privat"}}, nil
}

// One browser with one profile counts as chosen, the same for where
// Settings says LinkedIn opens and for where it opens.
func TestLinkedInWithOneProfileOpensThere(t *testing.T) {
	a, st, _ := newAPI(t)
	m := &solo{}
	a.Browsers = m
	var where struct{ App, Folder string }
	into(&where)(a.Linkedin(), nil)
	if where.App != "Google Chrome" || where.Folder != "Default" {
		t.Errorf("where = %+v", where)
	}
	if err := a.OpenLinkedin(context.Background(), lea(t, st, "confirmed")); err != nil {
		t.Errorf("open: %v", err)
	}
	if len(m.opened) != 1 || m.opened[0] != "Google Chrome|Default|https://www.linkedin.com/in/lea-beispiel" {
		t.Errorf("opened %v", m.opened)
	}
}

// guarded is a Mac on macOS 27, which keeps the app from reading Chrome's
// profiles, with one profile in Edge that it may read.
type guarded struct {
	macs
	looked []string
}

func (m *guarded) Profiles(app string) ([]browser.Profile, error) {
	m.looked = append(m.looked, app)
	switch app {
	case "Google Chrome":
		return nil, browser.ErrBlocked
	case "Microsoft Edge":
		return []browser.Profile{{Folder: "Default", Name: "Privat"}}, nil
	}
	return nil, browser.ErrNoBrowser
}

// Tim, 24 December 2026: on macOS 27 LinkedIn opened no more, and Settings
// said the profile chosen was gone. It opens where he chose, and Settings
// hears which browser macOS keeps the app from.
func TestLinkedInOpensWhereMacOSHidesTheProfiles(t *testing.T) {
	a, st, _ := newAPI(t)
	a.Browsers = &macs{}
	if _, err := a.SetLinkedin("Google Chrome", "Profile 1"); err != nil {
		t.Fatal(err)
	}
	m := &guarded{}
	a.Browsers = m
	if err := a.OpenLinkedin(context.Background(), lea(t, st, "confirmed")); err != nil {
		t.Errorf("open: %v", err)
	}
	if len(m.opened) != 1 || m.opened[0] != "Google Chrome|Profile 1|https://www.linkedin.com/in/lea-beispiel" {
		t.Errorf("opened %v", m.opened)
	}
	// Every look macOS refuses may show Tim a notice, so none is taken
	// for a profile already chosen.
	if len(m.looked) != 0 {
		t.Errorf("a click looked into %v", m.looked)
	}
	where := a.Linkedin()
	if where.App != "Google Chrome" || where.Folder != "Profile 1" || where.Known || !slices.Equal(where.Blocked, []string{"Google Chrome"}) {
		t.Errorf("where = %+v", where)
	}
}

// With nothing chosen, the one profile the app can read is no answer
// while macOS hides another browser's.
func TestLinkedInNeverGuessesPastAHiddenBrowser(t *testing.T) {
	a, st, _ := newAPI(t)
	m := &guarded{}
	a.Browsers = m
	if err := a.OpenLinkedin(context.Background(), lea(t, st, "confirmed")); !Refused(err) {
		t.Errorf("open: %v, want to be asked to choose", err)
	}
	if len(m.opened) != 0 {
		t.Errorf("opened %v", m.opened)
	}
	if where := a.Linkedin(); where.Folder != "" {
		t.Errorf("where = %+v, want nothing chosen", where)
	}
}

func TestLinkedInFromSeveralAtOnce(t *testing.T) {
	a, st, _ := newAPI(t)
	m := &macs{}
	a.Browsers = m
	id := lea(t, st, "confirmed")
	a.SetLinkedin("Google Chrome", "Default")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			folder := []string{"Default", "Profile 1"}[i%2]
			a.SetLinkedin("Google Chrome", folder)
			if err := a.OpenLinkedin(context.Background(), id); err != nil {
				t.Errorf("open: %v", err)
			}
			a.Linkedin()
		})
	}
	wg.Wait()
	if len(m.opened) != 8 {
		t.Errorf("opened %d times", len(m.opened))
	}
}
