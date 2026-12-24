package api

import (
	"context"
	"time"

	"github.com/timmrkz/speakertrail/internal/browser"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Browsers is what the API needs from the Mac to open LinkedIn in the
// right browser profile, see internal/browser. Tests hand it a fake.
type Browsers interface {
	Open(ctx context.Context, app, folder, link string) error
}

// Mac opens links with internal/browser in the browsers on this Mac.
type Mac struct{}

func (Mac) Open(ctx context.Context, app, folder, link string) error {
	return browser.Open(ctx, app, folder, link)
}

// LinkedinWhere is where LinkedIn opens: the browser, the folder of its
// profile, and its Profile Path from the home folder on, as Settings shows
// it. All are empty until Tim chooses one.
type LinkedinWhere struct {
	App    string `json:"app"`
	Folder string `json:"folder"`
	Path   string `json:"path"`
}

// Linkedin answers where LinkedIn opens.
func (a *API) Linkedin() LinkedinWhere {
	var w store.Where
	a.Store.Read(func(d *store.Data) { w = d.LinkedInOpens })
	return LinkedinWhere{App: w.App, Folder: w.Folder, Path: browser.Path(w.App, w.Folder)}
}

// SetLinkedin chooses the browser profile LinkedIn opens in, by its
// Profile Path as Tim pasted it from chrome://version. An empty one takes
// the choice back.
func (a *API) SetLinkedin(path string) (LinkedinWhere, error) {
	app, folder, err := browser.Profile(path)
	if err != nil {
		return LinkedinWhere{}, refused(capital(err.Error()))
	}
	if err := a.edit(store.SettingThing(store.LinkedInOpensKey), func(d *store.Data) error {
		d.LinkedInOpens = store.Where{App: app, Folder: folder}
		return nil
	}); err != nil {
		return LinkedinWhere{}, err
	}
	return a.Linkedin(), nil
}

// OpenLinkedin opens a person's LinkedIn profile where LinkedIn opens.
// The interface names the person, and the link comes from the file, so
// nothing but the profile a search found is ever opened. A rejected one
// opens too, so Tim can look at it again (Tim, 4 December 2026).
func (a *API) OpenLinkedin(ctx context.Context, id int64) error {
	var link string
	found := false
	a.Store.Read(func(d *store.Data) {
		if p := d.Person(id); p != nil {
			found = true
			link = p.LinkedIn.URL
		}
	})
	switch {
	case !found:
		return notFound()
	case link == "":
		return &Failure{Why: "This person has no LinkedIn profile", missing: true}
	}
	if err := browser.CheckLink(link); err != nil {
		return refused(err.Error())
	}
	if a.Browsers == nil {
		return refused("This app cannot open a browser")
	}
	at := a.Linkedin()
	if at.Folder == "" {
		return choose("Choose in Settings where LinkedIn opens")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := a.Browsers.Open(ctx, at.App, at.Folder, link); err != nil {
		return refused(err.Error())
	}
	return nil
}

// choose is that LinkedIn cannot open until Tim chooses where in
// Settings. The interface goes by choose, never by the words.
func choose(msg string) error {
	return &Failure{Why: msg, Refused: true, Choose: true}
}
