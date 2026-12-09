package main

import (
	"strings"
	"sync"
	"testing"
)

// Copy hands the text to the app, which puts it on the Mac's clipboard.
// The window's own clipboard was refused in the app's web view, Tim saw
// it testing #60 on 22 November 2026.
func TestCopyPutsTheTextOnTheClipboard(t *testing.T) {
	var mu sync.Mutex
	var got []string
	s := &SpeakerTrail{sh: shell{clipboard: func(text string) bool {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, text)
		return true
	}}}
	if err := s.Copy("Hallo Mara,\n\nLiebe Grüße, Tim"); err != nil {
		t.Fatalf("copy failed: %v", err)
	}
	if len(got) != 1 || got[0] != "Hallo Mara,\n\nLiebe Grüße, Tim" {
		t.Fatalf("the clipboard got %q", got)
	}

	// Several copies at once, as two clicks in a row can make.
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := s.Copy("PS"); err != nil {
				t.Errorf("copy failed: %v", err)
			}
		})
	}
	wg.Wait()
	if len(got) != 9 {
		t.Fatalf("the clipboard was set %d times, not 9", len(got))
	}
}

// A clipboard the Mac does not take says so in words a person reads.
func TestACopyTheMacRefusesSaysWhatToDo(t *testing.T) {
	s := &SpeakerTrail{sh: shell{clipboard: func(string) bool { return false }}}
	err := s.Copy("Hallo")
	if err == nil || !strings.Contains(err.Error(), "Cmd+C") {
		t.Fatalf("a refused copy says %v", err)
	}
}
