package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// The window's own colour, its ground, is what shows wherever the page has
// not painted yet. While an edge of the window is dragged that is a strip
// along the edge, for a frame, because WebKit paints the page at its new
// size a frame after macOS drew the window at it, see Resizing the window
// in docs/INTERFACE.md. Without a colour of its own the window is clear
// there, and what is behind it showed through, brown in Tim's recording
// of 6 December 2026. With the page's own ground the strip is the colour
// WebKit paints there a frame later, and blends in. It does not stop the
// shake that frame gives, nor did the window jump for want of it, see
// macWindow.
//
// The web view fills the window and paints its own layer there too, in
// the Mac's controlBackgroundColor unless it is given one, a dark grey in
// dark. With the window coloured Tim still saw dark grey edges as he
// resized fast, the same evening. So both get the ground, the window
// through Wails and the web view through groundWebView, since Wails
// colours only the window. Until the page first says its theme, the web
// view keeps the Mac's colour.
//
// Ported from FrameFairy's main.go, where the window has had a
// BackgroundColour from the start. FrameFairy has one theme and so one
// colour. Speaker Trail has light and dark, and the Mac's or one picked
// in Settings, which only the page knows. So the window starts in the
// Mac's own, see systemDark, and the page tells it the one it shows, at
// once and whenever it changes, see groundAPI.
//
// Both are --bg in web/src/app.css, the page's ground, and the walk
// "The window's own colour is the page's ground" in titlebar.mjs keeps
// them so. FrameFairy gives its window the title bar's colour instead, so
// the sliver macOS 26 leaves between the window's round top corners and
// the page is the bar's. Here it is --bg, which Tim asked for so the
// strips along the edges blend in, and the bar is --side, so a top corner
// may show a hair of --bg. The theme lives only in the page, so the page
// tells the window, which is a copy of client state, issue #191.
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
