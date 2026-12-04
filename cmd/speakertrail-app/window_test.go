package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Dragging the top edge resizes the window and nothing else. With an
// InvisibleTitleBarHeight, Wails starts a move of the window on the same
// click, and the window jumped up and down under the pointer, see
// macWindow.
func TestTheTopEdgeOnlyResizes(t *testing.T) {
	mac := macWindow()
	if mac.InvisibleTitleBarHeight != 0 {
		t.Errorf("the windows ask for an InvisibleTitleBarHeight of %d, so a drag of the top edge also moves the window", mac.InvisibleTitleBarHeight)
	}
	if mac.TitleBar != application.MacTitleBarHidden {
		t.Errorf("the windows' title bar is %+v, want the hidden one the page reaches up under", mac.TitleBar)
	}
}
