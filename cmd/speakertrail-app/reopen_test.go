package main

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// After Restore the app opens again once it has quit, and the step opens
// nothing but the app it is.
func TestTheReopenStepOpensOnlyThisAppOnceItQuit(t *testing.T) {
	app := filepath.Join(t.TempDir(), "Speaker Trail.app")
	self := filepath.Join(app, "Contents", "MacOS", "speakertrail-app")
	for name, c := range map[string]struct {
		step          reopenStep
		gone          bool
		launched, ran []string
		fails         bool
	}{
		"the app":                  {step: reopenStep{target: app, self: self, pid: 7}, gone: true, launched: []string{app}},
		"a program from no bundle": {step: reopenStep{target: "/bin/speakertrail-app", self: "/bin/speakertrail-app", pid: 7}, gone: true, ran: []string{"/bin/speakertrail-app"}},
		"another app":              {step: reopenStep{target: "/Applications/Other.app", self: self, pid: 7}, gone: true, fails: true},
		"another program":          {step: reopenStep{target: "/bin/sh", self: "/bin/speakertrail-app", pid: 7}, gone: true, fails: true},
		"an app that did not quit": {step: reopenStep{target: app, self: self, pid: 7}, gone: false, fails: true},
		"no app to wait for":       {step: reopenStep{target: app, self: self}, gone: true, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			var launched, ran []string
			s := c.step
			s.gone = func(pid int, _ time.Duration) bool { return c.gone && pid == 7 }
			s.launch = func(a string) error { launched = append(launched, a); return nil }
			s.run = func(p string) error { ran = append(ran, p); return nil }
			err := s.do()
			if (err != nil) != c.fails {
				t.Fatalf("got %v, want failing %v", err, c.fails)
			}
			if !slices.Equal(launched, c.launched) || !slices.Equal(ran, c.ran) {
				t.Errorf("opened %q and ran %q, want %q and %q", launched, ran, c.launched, c.ran)
			}
		})
	}
}
