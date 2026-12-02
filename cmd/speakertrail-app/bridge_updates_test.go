package main

// Updates in the bridge: the app's own updating, as main makes it, over
// a channel list and builds on a server of the test's, newChannelServer
// in updates_test.go, rather than GitHub. The app runs the build of pull
// request #9, which is the newest, as the mock had it, so the page is at
// rest until a walk picks another channel. Only what main hands an
// updating from the window is a stand-in: nothing is put in place of the
// app, and quitting into a build quits nothing.

import (
	"sync"
	"testing"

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

// updates sets up the app's updating as a build of pull request #9 and
// starts it looking, the way main does once the window is made.
func (b *bridge) updates(t *testing.T) {
	// The app is that build, as the build workflow says with -ldflags.
	// TestBridge runs alone in its program, so these are its to set.
	buildVersion, buildChannel, buildCommit = inventedBuilds[1][1], inventedBuilds[1][0], "e808a87ee3a7"
	cs := newChannelServer(t)
	cs.conflict = map[string]bool{"pr-12": true}
	cs.publish(t, inventedBuilds...)
	var mu sync.Mutex
	picked := ""
	c := &updating{
		own:  buildChannel,
		idle: func() (func(), bool) { return func() {}, true },
		emit: func(s UpdateState) { b.bus.emit("updates", s) },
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
	src := &updates.Source{URL: cs.srv.URL + "/channels.json", Client: cs.srv.Client()}
	c.setUp(updater.New(quietHost{}), cs.publicKey(), src, inApp, "darwin")
	if c.state.Off != "" {
		t.Fatalf("updates are off: %s", c.state.Off)
	}
	t.Cleanup(c.shutDown)
	b.wired.ups.Store(c)
	c.start()
}
