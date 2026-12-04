package main

import "github.com/wailsapp/wails/v3/pkg/application"

// The window's own colour, its ground, is what shows wherever the page has
// not painted yet. While an edge of the window is dragged that is a strip
// along the edge, for a frame or more, because WebKit paints the page at
// its new size after macOS has already drawn the window at it. Without a
// colour of its own the window is clear there, and the window behind it
// showed through and was gone again on the next frame, so dragging the
// top edge made the page look as if it shook (Tim, 4 December 2026). With
// the page's own ground it is the same colour as what WebKit paints a
// moment later, and nothing behind it shows.
//
// Ported from FrameFairy's main.go, where the window has had a
// BackgroundColour from the start. FrameFairy has one theme and so one
// colour. Speaker Trail has light and dark, so the window takes the
// ground of the theme it starts in, from the Mac's own light or dark,
// see systemDark.
//
// Both are --bg in web/src/app.css, the page's ground, and
// TestGroundIsThePagesGround keeps them so.
var (
	groundLight = application.NewRGB(0xe9, 0xee, 0xf2)
	groundDark  = application.NewRGB(0x12, 0x14, 0x1f)
)

// ground is the window's colour in light or dark.
func ground(dark bool) application.RGBA {
	if dark {
		return groundDark
	}
	return groundLight
}
