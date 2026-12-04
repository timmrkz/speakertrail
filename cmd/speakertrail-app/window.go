package main

import "github.com/wailsapp/wails/v3/pkg/application"

// macWindow is how both windows of the app look on a Mac, the app's
// window and the report window.
//
// The page reaches up under the title bar, the way Mail and FrameFairy
// look: the title bar is the page's own, exactly as tall as the one macOS
// lays out, see chrome.go, with the close, minimise and zoom buttons on
// it and the screen's name beside them. Hidden, not HiddenInset: a
// toolbar makes macOS push the buttons further in than Terminal's, which
// FrameFairy measured and found reads as wrong.
//
// The window is dragged by the page's own title bar and the bar of every
// pane, whose --wails-draggable is drag, see app.css, and by nothing
// else. Unlike FrameFairy, it asks for no InvisibleTitleBarHeight. With
// one, Wails starts a drag of the window itself on any click in that
// many points from the top, before macOS has decided whether the click
// is on the edge, and only leaves the left and right 5 points alone. On
// macOS 26 the top edge is caught a point or two inside the window, so a
// drag of the top edge was a resize and a move of the window at once,
// and the window jumped up and down under the pointer (Tim, 4 December
// 2026). Wails' own note on the corners, its issue #4960, says the same.
// The page's bar never sees a click macOS takes for the edge, so it
// cannot start a drag there.
func macWindow() application.MacWindow {
	return application.MacWindow{
		Backdrop: application.MacBackdropNormal,
		TitleBar: application.MacTitleBarHidden,
	}
}
