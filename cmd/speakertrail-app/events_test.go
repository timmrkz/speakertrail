package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/timmrkz/speakertrail/internal/shapes"
)

// shapesFile is the window's types, made from Go.
const shapesFile = "../../web/src/lib/shapes.ts"

// The window's types are made from the Go types the app sends, and the
// events from events.go with what each carries, so a name or a field
// changed in Go alone fails here rather than in a window that reads
// what is not there (#109). Where the file differs from what Go makes,
// the test writes it anew, outside CI, and fails until it is committed.
// That every Events.On in the window goes by a name from AppEvent is the
// window's own test, events.test.ts.
//
// On the real disk: the window's source.
func TestTheWindowsShapesAreMadeFromGo(t *testing.T) {
	made, err := shapes.TypeScript(windowShapes(), sent)
	if err != nil {
		t.Fatal(err)
	}
	have, err := os.ReadFile(shapesFile)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if bytes.Equal(have, made) {
		return
	}
	if os.Getenv("CI") == "" {
		if err := os.WriteFile(shapesFile, made, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Errorf("%s was not what Go makes, and is written anew: commit it", shapesFile)
		return
	}
	t.Errorf("%s is not what Go makes: run make test and commit what it writes", shapesFile)
}

// Every send in the app's Go goes by a name from events.go, never one
// written out where it is sent.
//
// On the real disk: the app's own source.
func TestEveryEventIsSentByItsName(t *testing.T) {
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
