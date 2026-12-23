package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/standin"
)

// An app bundle as small as can be: a program that says which build it is,
// and a link, the way a bundle's frameworks are links.
//
// On the real disk: a bundle holds a link and a program with its mode.
func bundle(t *testing.T, at, says string) {
	t.Helper()
	macos := filepath.Join(at, "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := standin.Write(filepath.Join(macos, "speakertrail-app"), []byte(says), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("MacOS/speakertrail-app", filepath.Join(at, "Contents", "Current")); err != nil {
		t.Fatal(err)
	}
}

// On the real disk: the program read is in a bundle on the disk.
func says(t *testing.T, app string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(app, "Contents", "MacOS", "speakertrail-app"))
	if err != nil {
		return "nothing: " + err.Error()
	}
	return string(data)
}

// The app, and a new build as the updater leaves it, unpacked in a folder
// of its own.
//
// On the real disk: an update moves a bundle with its links and modes.
func twoBuilds(t *testing.T) (target, from string) {
	t.Helper()
	dir := t.TempDir()
	target = filepath.Join(dir, "Applications", "Speaker Trail.app")
	from = filepath.Join(dir, "wails-update-1", "Speaker Trail.app")
	bundle(t, target, "old")
	bundle(t, from, "new")
	return target, from
}

func quitAt(int, time.Duration) bool     { return true }
func neverQuits(int, time.Duration) bool { return false }

// testStep is the step on quit for target and from, with the app's folder
// beside them, whose new build loads.
func testStep(t *testing.T, target, from string, wait func(int, time.Duration) bool) installStep {
	t.Helper()
	folder := filepath.Join(filepath.Dir(filepath.Dir(target)), "Application Support", "Speaker Trail")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	return installStep{
		target: target, from: from, version: "0.3.0-main.5", pid: 42, folder: folder,
		program: "speakertrail-app", gone: wait,
		goneAtLast: func(pid int) bool { return wait(pid, math.MaxInt64) },
		loads:      func(string) error { return nil },
		launch:     func(string) error { t.Error("the step on quit opened an app"); return nil },
		started:    func(string, time.Duration) bool { t.Error("the step on quit waited for a start"); return false },
		stop:       func(int) { t.Error("the step on quit ended a program") },
	}
}

// Once the app is gone, the new build is where the app was, whole, and
// nothing is left beside it or where it was unpacked.
//
// On the real disk: an update moves a bundle with its links and modes.
func TestAReadyBuildGoesInPlaceOfTheApp(t *testing.T) {
	target, from := twoBuilds(t)
	step := testStep(t, target, from, quitAt)
	if err := step.run(); err != nil {
		t.Fatal(err)
	}
	if got := says(t, target); got != "new" {
		t.Errorf("the app says %q", got)
	}
	program := filepath.Join(target, "Contents", "MacOS", "speakertrail-app")
	if info, err := os.Stat(program); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the program is %v, %v", info, err)
	}
	if link, err := os.Readlink(filepath.Join(target, "Contents", "Current")); err != nil || link != "MacOS/speakertrail-app" {
		t.Errorf("the link is %q, %v", link, err)
	}
	if _, err := os.Stat(filepath.Dir(from)); !os.IsNotExist(err) {
		t.Errorf("%s is still there", filepath.Dir(from))
	}
	// The build before is kept until the new one says it started.
	if got := says(t, filepath.Join(step.folder, beforeDir, "Speaker Trail.app")); got != "old" {
		t.Errorf("the build before kept says %q", got)
	}
}

// An app that did not quit after all is never replaced under itself.
func TestAnAppThatDidNotQuitIsLeftAlone(t *testing.T) {
	target, from := twoBuilds(t)
	if err := testStep(t, target, from, neverQuits).run(); err == nil {
		t.Error("replaced an app that was still running")
	}
	if says(t, target) != "old" || says(t, from) != "new" {
		t.Errorf("the app says %q and the build %q", says(t, target), says(t, from))
	}
}

// The step only ever replaces an app, only with a build the updater
// unpacked, whatever its environment names.
//
// On the real disk: an update would move a bundle with its links and modes.
func TestTheStepReplacesNothingElse(t *testing.T) {
	target, from := twoBuilds(t)
	elsewhere := filepath.Join(t.TempDir(), "Speaker Trail.app")
	bundle(t, elsewhere, "someone else's")
	for _, c := range []struct{ target, from string }{
		{filepath.Dir(target), from},
		{"Speaker Trail.app", from},
		{target, elsewhere},
		{target, filepath.Dir(from)},
	} {
		if err := testStep(t, target, c.from, quitAt).withTarget(c.target).run(); err == nil {
			t.Errorf("replaced %s with %s", c.target, c.from)
		}
	}
	if says(t, target) != "old" {
		t.Errorf("the app says %q", says(t, target))
	}
}

// A build that is gone by the time the app quits leaves the app as it was.
//
// On the real disk: an update moves a bundle with its links and modes.
func TestAMissingBuildLeavesTheApp(t *testing.T) {
	target, from := twoBuilds(t)
	_ = os.RemoveAll(from)
	if err := testStep(t, target, from, quitAt).run(); err == nil {
		t.Error("no error")
	}
	if says(t, target) != "old" {
		t.Errorf("the app says %q", says(t, target))
	}
}

// Across volumes a folder cannot be renamed, so it is copied, and a copy
// keeps the links and the modes an app needs.
//
// On the real disk: what is tested is a link and a mode on the disk.
func TestACopiedBuildKeepsItsLinksAndModes(t *testing.T) {
	_, from := twoBuilds(t)
	to := filepath.Join(t.TempDir(), "Speaker Trail.app")
	if err := copyTree(from, to); err != nil {
		t.Fatal(err)
	}
	if says(t, to) != "new" {
		t.Errorf("the copy says %q", says(t, to))
	}
	if info, _ := os.Lstat(filepath.Join(to, "Contents", "Current")); info == nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link became a file")
	}
	if info, _ := os.Stat(filepath.Join(to, "Contents", "MacOS", "speakertrail-app")); info == nil || info.Mode().Perm()&0o100 == 0 {
		t.Error("the program lost its mode")
	}
}

func TestBundleOf(t *testing.T) {
	for exe, want := range map[string]string{
		"/Applications/Speaker Trail.app/Contents/MacOS/speakertrail-app": "/Applications/Speaker Trail.app",
		"/Users/tim/framefairy/bin/speakertrail-app":                      "",
	} {
		if got := bundleOf(exe); got != want {
			t.Errorf("%s: got %q", exe, got)
		}
	}
}

// Quitting with a build ready starts the step, once, for the app it runs
// from. With nothing ready, after Relaunch, or on the way out for Restore,
// which opens the app again by itself, it starts nothing.
func TestQuittingWithABuildReadyInstallsIt(t *testing.T) {
	t.Parallel()
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"})
	c, _ := newTestUpdating(t, cs, false)
	c.app = inApplications
	cleanStaged(t, c)
	var started [][2]string
	c.install = func(target, from, version string, open bool) error {
		if version != "0.3.0-main.5" || open {
			t.Errorf("the step on quit was told %q, open %v", version, open)
		}
		started = append(started, [2]string{target, from})
		return nil
	}

	c.installOnQuit()
	if len(started) != 0 {
		t.Fatalf("started with nothing ready: %v", started)
	}
	_ = c.Follow("main")
	waitFor(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" })
	c.installOnQuit()
	if len(started) != 1 || started[0][0] != "/Applications/Speaker Trail.app" || started[0][1] != c.staged() {
		t.Fatalf("started %v", started)
	}

	started = nil
	c.mu.Lock()
	c.leaving = false
	c.mu.Unlock()
	c.keepForRestore(true)
	c.installOnQuit()
	if len(started) != 0 {
		t.Errorf("started on the way out for Restore: %v", started)
	}
	// A Restore that failed lets the build go in on the next quit.
	c.mu.Lock()
	c.leaving = false
	c.mu.Unlock()
	c.keepForRestore(false)
	c.installOnQuit()
	if len(started) != 1 {
		t.Errorf("after a Restore that failed, started %v, want the build", started)
	}

	started = nil
	c.mu.Lock()
	c.leaving = false
	c.relaunching = true
	c.mu.Unlock()
	c.installOnQuit()
	if len(started) != 0 {
		t.Errorf("started after Relaunch: %v", started)
	}
}

// When the app starts, it removes what updating left in the temporary
// folder once it is old, and only what is Speaker Trail's.
//
// On the real disk: what is tested is the age the system gives a file.
func TestOldLeftoversAreRemoved(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	put := func(name, content string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, now.Add(-age), now.Add(-age))
		return p
	}
	unpacked := func(name, app string, age time.Duration) string {
		p := filepath.Join(dir, name)
		bundle(t, filepath.Join(p, app), "x")
		_ = os.Chtimes(p, now.Add(-age), now.Add(-age))
		return p
	}
	day := 24 * time.Hour
	gone := []string{
		put("speakertrail-install-1.log", "went wrong", 8*day),
		put("wails-update-2.log", "helper start: target=/Applications/Speaker Trail.app", 2*day),
		unpacked("wails-update-3", "Speaker Trail.app", 2*day),
	}
	kept := []string{
		put("speakertrail-install-4.log", "went wrong yesterday", day),
		put("wails-update-5.log", "helper start: target=/Applications/Speaker Trail.app", time.Hour),
		unpacked("wails-update-6", "Speaker Trail.app", time.Hour),
		// Another app made with Wails.
		put("wails-update-7.log", "helper start: target=/Applications/Other.app", 9*day),
		unpacked("wails-update-8", "Other.app", 9*day),
		put("something-else.log", "", 30*day),
	}
	tidyTemp(dir, now)
	for _, p := range gone {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there", filepath.Base(p))
		}
	}
	for _, p := range kept {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed", filepath.Base(p))
		}
	}
}

func (s installStep) withTarget(target string) installStep {
	s.target = target
	return s
}
