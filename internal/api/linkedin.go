package api

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/timmrkz/speakertrail/internal/browser"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Browsers is what the API needs from the Mac to open LinkedIn in the
// right browser profile, see internal/browser. Tests hand it a fake.
type Browsers interface {
	Profiles(app string) ([]browser.Profile, error)
	Open(ctx context.Context, app, folder, link string) error
}

// Mac opens links with internal/browser in the browsers on this Mac.
type Mac struct{ Support string }

func (m Mac) Profiles(app string) ([]browser.Profile, error) { return browser.Profiles(m.Support, app) }

func (m Mac) Open(ctx context.Context, app, folder, link string) error {
	return browser.Open(ctx, m.Support, app, folder, link)
}

type Browser struct {
	App      string            `json:"app"`
	Profiles []browser.Profile `json:"profiles"`
}

// browsers lists every Chromium browser on this Mac with its profiles,
// read anew each time, and the browsers macOS keeps the app from reading.
func (a *API) browsers() (found []Browser, blocked []string) {
	found, blocked = []Browser{}, []string{}
	if a.Browsers == nil {
		return found, blocked
	}
	for _, b := range browser.Apps {
		ps, err := a.Browsers.Profiles(b.App)
		if errors.Is(err, browser.ErrBlocked) {
			blocked = append(blocked, b.App)
		}
		if err != nil || len(ps) == 0 {
			continue
		}
		found = append(found, Browser{App: b.App, Profiles: ps})
	}
	return found, blocked
}

// opensIn is where LinkedIn opens: the profile Tim chose, or else the
// only profile of the only browser on this Mac. Empty when it is neither,
// because guessing is the coin toss this avoids. A browser the app may not
// read could have the profile meant, so with one of those it never guesses.
func opensIn(chosen store.Where, found []Browser, blocked []string) store.Where {
	if chosen.Folder == "" && len(blocked) == 0 && len(found) == 1 && len(found[0].Profiles) == 1 {
		return store.Where{App: found[0].App, Folder: found[0].Profiles[0].Folder}
	}
	return chosen
}

func (a *API) chosen() store.Where {
	var w store.Where
	a.Store.Read(func(d *store.Data) { w = d.LinkedInOpens })
	return w
}

// LinkedinWhere is where LinkedIn opens, whether that profile is still
// there, every browser with its profiles to choose from, and the browsers
// whose profiles macOS keeps the app from reading. A profile chosen in one
// of those is not known, and LinkedIn still opens in it.
type LinkedinWhere struct {
	App      string    `json:"app"`
	Folder   string    `json:"folder"`
	Known    bool      `json:"known"`
	Browsers []Browser `json:"browsers"`
	Blocked  []string  `json:"blocked"`
}

// Linkedin answers where LinkedIn opens and the choices there are.
func (a *API) Linkedin() LinkedinWhere {
	found, blocked := a.browsers()
	at := opensIn(a.chosen(), found, blocked)
	// Whether the profile is still there, so Settings can say so rather
	// than Chrome quietly making a new one.
	known := false
	for _, b := range found {
		for _, p := range b.Profiles {
			known = known || (b.App == at.App && p.Folder == at.Folder)
		}
	}
	return LinkedinWhere{App: at.App, Folder: at.Folder, Known: known, Browsers: found, Blocked: blocked}
}

// SetLinkedin chooses the browser profile LinkedIn opens in, the folder
// of a profile of app. Only a profile that is there now can be chosen, so
// the choice never names a folder Chrome would quietly make anew.
func (a *API) SetLinkedin(app, folder string) (LinkedinWhere, error) {
	if a.Browsers == nil {
		return LinkedinWhere{}, refused("This app cannot open a browser")
	}
	ps, err := a.Browsers.Profiles(app)
	if err != nil {
		return LinkedinWhere{}, refused(err.Error())
	}
	if !slices.ContainsFunc(ps, func(p browser.Profile) bool { return p.Folder == folder }) {
		return LinkedinWhere{}, refused("There is no such profile in " + app)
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
	// The browsers are listed only when nothing is chosen, since macOS may
	// show a notice for every look it refuses.
	at := a.chosen()
	if at.Folder == "" {
		found, blocked := a.browsers()
		at = opensIn(at, found, blocked)
	}
	if at.Folder == "" {
		return choose("Choose in Settings where LinkedIn opens")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := a.Browsers.Open(ctx, at.App, at.Folder, link); err != nil {
		if errors.Is(err, browser.ErrNoBrowser) {
			return choose(at.App + " is not on this Mac. Choose another in Settings")
		}
		return refused(err.Error())
	}
	return nil
}

// choose is that LinkedIn cannot open until Tim chooses where in
// Settings. The interface goes by choose, never by the words.
func choose(msg string) error {
	return &Failure{Why: msg, Refused: true, Choose: true}
}
