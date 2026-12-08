package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The window listens for exactly the events the app sends, by the names
// in events.go and web/src/lib/events.ts, held to each other both ways.
// Every send in the app's Go goes by a name from the list, never one
// written out where it is sent, so a name changed on one side alone fails
// here rather than in a window that waits for nothing (#109). That every
// Events.On in the window goes by a name from events.ts is the window's
// own test, events.test.ts.
//
// On the real disk: the app's own source and the window's.
func TestTheWindowHearsWhatTheAppSends(t *testing.T) {
	ts, err := os.ReadFile("../../web/src/lib/events.ts")
	if err != nil {
		t.Fatal(err)
	}
	var window []string
	for _, m := range regexp.MustCompile(`(?m)^\s+\w+: '([a-z-]+)',$`).FindAllStringSubmatch(string(ts), -1) {
		window = append(window, m[1])
	}
	app := slices.Clone(sent)
	slices.Sort(app)
	slices.Sort(window)
	if !slices.Equal(app, window) {
		t.Errorf("the app sends %v, the window names %v", app, window)
	}

	// Every send in Go goes by a name from events.go.
	written := regexp.MustCompile(`(?:Emit|EmitEvent|emit)\("`)
	goFiles, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range goFiles {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if written.MatchString(line) {
				t.Errorf("%s:%d sends an event by a name written out: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
}
