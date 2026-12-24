package api

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/timmrkz/speakertrail/internal/store"
)

// macs is a Mac that keeps what it was asked to open.
type macs struct {
	mu     sync.Mutex
	opened []string
}

// inChrome is the Profile Path of a profile of Google Chrome, as
// chrome://version shows it.
const inChrome = "/Users/someone/Library/Application Support/Google/Chrome/"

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
	if _, err := a.SetLinkedin("Profile 1"); !Refused(err) || !strings.HasPrefix(err.Error(), "This is no Profile Path") {
		t.Errorf("a name for a path: %v", err)
	}
	if where := a.Linkedin(); where != (LinkedinWhere{}) {
		t.Errorf("before a profile is chosen: %+v", where)
	}
	where, err := a.SetLinkedin(inChrome + "Profile 1")
	if want := (LinkedinWhere{App: "Google Chrome", Folder: "Profile 1", Path: "~/Library/Application Support/Google/Chrome/Profile 1"}); err != nil || where != want {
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

// An empty path takes the choice back, and LinkedIn asks for one again
// rather than landing in whichever profile was used last.
func TestLinkedInWithTheChoiceTakenBackAsksAgain(t *testing.T) {
	a, st, _ := newAPI(t)
	m := &macs{}
	a.Browsers = m
	if _, err := a.SetLinkedin(inChrome + "Default"); err != nil {
		t.Fatal(err)
	}
	if where, err := a.SetLinkedin(" "); err != nil || where != (LinkedinWhere{}) {
		t.Errorf("taken back: %v %+v", err, where)
	}
	if err := a.OpenLinkedin(context.Background(), lea(t, st, "confirmed")); !Refused(err) || len(m.opened) != 0 {
		t.Errorf("open: %v, opened %v", err, m.opened)
	}
}

func TestLinkedInFromSeveralAtOnce(t *testing.T) {
	a, st, _ := newAPI(t)
	m := &macs{}
	a.Browsers = m
	id := lea(t, st, "confirmed")
	a.SetLinkedin(inChrome + "Default")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			folder := []string{"Default", "Profile 1"}[i%2]
			a.SetLinkedin(inChrome + folder)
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
