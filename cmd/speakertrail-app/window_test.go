package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A window resized by its top edge stays under the hand. With an
// InvisibleTitleBarHeight, Wails starts a drag of its own on the press
// macOS takes for that resize, and Tim saw the window jump between the
// two. Both windows take their options from macWindow, see main.go and
// openReportWindow. FrameFairy's test is
// TestNoPressOnTheTopEdgeStartsADragOfTheWindow.
func TestNoPressOnTheTopEdgeStartsADragOfTheWindow(t *testing.T) {
	t.Parallel()
	mac := macWindow()
	if mac.InvisibleTitleBarHeight != 0 {
		t.Errorf("the windows ask for an InvisibleTitleBarHeight of %d, so a drag of the top edge also moves the window", mac.InvisibleTitleBarHeight)
	}
	if mac.TitleBar != application.MacTitleBarHidden {
		t.Errorf("the windows' title bar is %+v, want the hidden one the page reaches up under", mac.TitleBar)
	}
}
