package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// cssColour is a colour the way app.css writes it, #12141f.
func cssColour(c application.RGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.Red, c.Green, c.Blue)
}

// The page says whether it is dark, and the window it is in, the app's
// or the report window, takes that ground. A window the app does not
// have is the app's.
func TestGroundGivesTheWindowThePagesGround(t *testing.T) {
	var got []string
	s := &SpeakerTrail{sh: shell{ground: func(window string, c application.RGBA) { got = append(got, window+" "+cssColour(c)) }}}
	s.Ground("app", true)
	s.Ground("report", false)
	s.Ground("other", false)
	want := []string{"app #12141f", "report #e9eef2", "app #e9eef2"}
	if !slices.Equal(got, want) {
		t.Errorf("the windows were given %v, want %v", got, want)
	}
}
