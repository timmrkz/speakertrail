package main

// Updates in the bridge: the app's own updating, as main makes it, over
// a channel list and builds on a server of the test's, newChannelServer
// in updates_test.go, rather than GitHub. The app runs the build of pull
// request #9, which is the newest, so the page is at rest until a walk
// picks another channel. Only what main hands an
// updating from the window is a stand-in: nothing is put in place of the
// app, and quitting into a build quits nothing.

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// inventedBuilds are the channels the list holds, by channel, version and
// what the build says: main, a pull request, and one that conflicts.
var inventedBuilds = [][3]string{
	{"main", "0.1.0-main.4b1c0de", "main"},
	{"pr-9", "0.1.0-pr9.e808a87", "pr-9"},
	{"pr-12", "0.1.0-pr12.77aa310", "pr-12"},
}

// c9 is the commit of pull request #9 the app runs, as git names it.
const c9 = "e808a87ee3a7281706f5e4d3c2b1a09876543210"

// updates sets up the app's updating as a build of pull request #9 and
// starts it looking, the way main does once the window is made.
func (b *bridge) updates(t *testing.T) {
	// The app is that build, as the build workflow says with -ldflags.
	// TestBridge runs alone in its program, so these are its to set.
	buildVersion, buildChannel, buildCommit = inventedBuilds[1][1], inventedBuilds[1][0], "e808a87ee3a7"
	cs := newChannelServer(t)
	b.channels = cs
	b.listAsFirst()
	var mu sync.Mutex
	picked := ""
	c := &updating{
		own:  buildChannel,
		idle: func() (func(), bool) { return func() {}, true },
		// How long a build here took before, so the page has a time left
		// to say.
		loadMode: func() (UpdateMode, int64) { return modeGitHub, (90 * time.Second).Milliseconds() },
		emit:     func(s UpdateState) { updatesEvent.to(b.bus, s) },
		load: func() string {
			mu.Lock()
			defer mu.Unlock()
			return picked
		},
		save: func(ch string) error {
			mu.Lock()
			defer mu.Unlock()
			picked = ch
			return nil
		},
	}
	src := &updates.Source{Copies: []string{cs.srv.URL + "/channels.json"}, Client: cs.srv.Client()}
	b.builder = &fakeBuilder{newest: c9, pulls: []string{"pr-9", "pr-12"}, ours: []string{"pr-9", "pr-12"}}
	c.setUp(updater.New(quietHost{}), cs.publicKey(), src, inApp, "darwin")
	if c.state.Off != "" {
		t.Fatalf("updates are off: %s", c.state.Off)
	}
	c.canBuild(b.builder)
	t.Cleanup(c.shutDown)
	b.wired.ups.Store(c)
	b.ups = c
	c.start()
}

// listAsFirst is the channel list as the bridge starts with it: three
// builds, one of them in conflict, and nothing merged, closed or broken.
func (b *bridge) listAsFirst() {
	cs := b.channels
	cs.mu.Lock()
	cs.conflict = map[string]bool{"pr-12": true}
	cs.unbuilt, cs.merged, cs.closed, cs.status = nil, nil, nil, 0
	cs.newest, cs.built, cs.waiting = nil, nil, nil
	cs.mu.Unlock()
	cs.publish(b.t, inventedBuilds...)
}

// changeChannels makes the channel list say how, and has the app read it
// at once, as Check does:
//
//   - failed: GitHub is busy and answers with an error,
//   - unbuilt: the newest commit of pull request #9 did not build,
//   - signing: the newest commit of pull request #9 is built and waits
//     for a Mac to be signed,
//   - merged, closed: the app follows PR #46, which was merged or closed,
//   - waiting: pull request #14 is open and has no build yet,
//   - pushed: git names a newer commit of pull request #9, and a build of
//     it on this Mac takes until as-first,
//   - as-first: the list as the bridge starts with it, PR #9 followed.
func (b *bridge) changeChannels(how string) error {
	cs, c := b.channels, b.ups
	b.listAsFirst()
	follow := buildChannel
	switch how {
	case "as-first":
		b.builder.set(func() { b.builder.newest, b.builder.hold = c9, nil })
		if c.State().Mode != modeGitHub {
			// Ends the build in hand, and looks at once by itself.
			if err := c.SetMode(modeGitHub); err != nil {
				return err
			}
		}
	case "failed":
		cs.mu.Lock()
		cs.status = http.StatusServiceUnavailable
		cs.mu.Unlock()
	case "unbuilt":
		cs.unbuilt = map[string]string{buildChannel: "8cb63457a5f4"}
		cs.publish(b.t, inventedBuilds...)
	case "signing":
		cs.newest = map[string]string{buildChannel: "98cd3b0a1b2c"}
		// When 98cd3b0 was built on 2 December 2026, which the page
		// counts from on its own clock.
		cs.built = map[string]time.Time{buildChannel: time.Date(2026, 12, 2, 15, 21, 0, 0, time.UTC)}
		cs.publish(b.t, inventedBuilds...)
	case "waiting":
		cs.waiting = []updates.Waiting{{Channel: "pr-14", Name: "#14", Newest: "98cd3b0a1b2c"}}
		cs.publish(b.t, inventedBuilds...)
	case "pushed":
		b.builder.set(func() { b.builder.newest, b.builder.hold = pushed, make(chan struct{}) })
	case "merged", "closed":
		if how == "merged" {
			cs.merged = []string{"pr-46"}
		} else {
			cs.closed = []string{"pr-46"}
		}
		cs.publish(b.t, inventedBuilds...)
		follow = "pr-46"
	default:
		return fmt.Errorf("%q is not a way the list can be", how)
	}
	if c.picked() != follow {
		// Follow looks at once by itself.
		return c.Follow(follow)
	}
	c.checkNow()
	return nil
}
