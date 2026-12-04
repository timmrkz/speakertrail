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
// pane, whose --wails-draggable is drag, see TitleBar.svelte and .bar in
// app.css, so only a press the page itself gets can start a drag. It
// asks for no InvisibleTitleBarHeight. With one, Wails watches every
// press in the app and starts a drag of its own on any in that many
// points from the top, the ones macOS takes to resize the window by its
// top edge too, and leaves out only a press near the left or right edge,
// for the top corners, its issue #4960. The window then jumped between
// the drag and the resize while its top edge was dragged (Tim, 4
// December 2026). FrameFairy found the same and makes the same change in
// its #1092.
//
// What the strip gave beyond the bars: a window behind another, dragged
// by its bar in one motion. Now the first press brings it forward and
// the second drags it, since WebKit gives a page the first press on a
// window that is not in front only over a selection. A scrim, of a sheet
// or of a question that asks first, covers the bar, so the window is
// not dragged while one is open either.
func macWindow() application.MacWindow {
	return application.MacWindow{
		Backdrop: application.MacBackdropNormal,
		TitleBar: application.MacTitleBarHidden,
	}
}
