package main

import apipkg "github.com/timmrkz/speakertrail/internal/api"

// Copy puts text on the Mac's clipboard for the window. The window's own
// navigator.clipboard.writeText is refused in the app's web view with a
// NotAllowedError, so Copy failed with the web view's words, Tim saw it
// testing #60 on 22 November 2026. WebKit does not say which of its rules
// for a page writing the clipboard it applied. The app writes the
// clipboard itself, through Wails, as FrameFairy's Copy does.
func (s *SpeakerTrail) Copy(text string) error {
	if !s.sh.clipboard(text) {
		return &apipkg.Failure{Why: "The Mac did not take it on the clipboard. Select the text and press Cmd+C."}
	}
	return nil
}
