package main

// Ported from FrameFairy, cmd/framefairy-app/chrome.go at 57bca0c, as it
// is. The interface asks over /api/chrome rather than through a Wails
// binding, and hears the event called chrome, the way it hears updates.
// The report window asks /api/chrome?window=report and hears
// chrome-report. Unlike FrameFairy, a measurement that ends after a newer
// one is never used or told, issue #20.

import (
	"math"
	"net/http"
	"sync"

	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Chrome is where macOS put its own furniture, the title bar and its
// buttons, in whole CSS pixels, measured rather than guessed.
//
// The app draws its own bar across its top and macOS draws the close,
// minimise and zoom buttons on top of it. Nothing public moves those
// buttons: Wails' InvisibleTitleBarHeight only says how far down a click
// moves the app, and the app asks for none, see macWindow. The one thing
// that does
// decide where they sit, the title bar AppKit lays out, is AppKit's to
// lay out. So the bar stops trying to be a height of its own and becomes
// exactly the title bar, which centres the buttons in it by construction,
// on every version of macOS and at every control size.
//
// There is no middle of the buttons to tell. AppKit's frame for the
// close button is on the bar's middle while macOS draws the circles a
// point lower, under the window's edge, so the stylesheet centres the
// name there itself, see .titlebar in PrivateApp.svelte. The frame is
// still logged.
//
// All zeros mean the system draws its own title bar, which is every other
// system, and then the stylesheet keeps its own numbers.
type Chrome struct {
	// The title bar's height, which is the height of the bar the app draws.
	Bar int `json:"bar"`
	// The left edge of the first of those buttons and the right edge of the
	// last, so the name of what is on screen starts after them.
	Left  int `json:"left"`
	Right int `json:"right"`
}

// chromeRaw is what the system answers, in points and unrounded. Where
// the close button's frame starts and ends, from the top, is only ever
// logged, so a report says where AppKit thinks the buttons are.
type chromeRaw struct {
	bar, left, right      float64
	closeTop, closeBottom float64
	fullscreen            bool
}

// chromeWatch keeps the furniture up to date. It measures when macOS says
// something happened that could have moved it, and tells the interface
// only when the answer changed.
type chromeWatch struct {
	// tell tells the window, on the event called chrome, see main.go.
	tell   func(Chrome)
	window *application.WebviewWindow
	// ask asks the system where the furniture is, askSystem when it is
	// empty. A test hands in its own, so nothing in this file needs the
	// app on screen or a main thread to be tested.
	ask func(window *application.WebviewWindow) chromeRaw

	mu sync.Mutex
	// The bar's height while there is a title bar to measure. In native
	// fullscreen there is none, and the bar keeps this height so the
	// workspace under it does not jump on the way in and out.
	outside int
	// Whether the app is on its way into fullscreen, into it, or on its
	// way out. All three are fullscreen as far as the bar is concerned.
	full bool
	// What the interface was last told, so nothing is said twice.
	said Chrome
	told bool
	// Every measurement takes a number as it starts, from asked. Wails
	// runs each window event on a goroutine of its own, so a measurement
	// can end after a later one, issue #20. One whose number is below
	// fresh is older than what is known already and is never used:
	// otherwise a resize measured while the app was still fullscreen
	// would put it back into fullscreen after it left. latest is the
	// newest measurement used, what a page that asks is given meanwhile.
	asked, fresh uint64
	latest       Chrome
	// telling keeps using a measurement and telling the page about it
	// together, so what is told last is the newest measurement.
	telling sync.Mutex
}

// askSystem asks the system where the furniture of window is.
func askSystem(window *application.WebviewWindow) chromeRaw {
	if window == nil {
		return chromeRaw{}
	}
	// AppKit answers about its own layout only on the main thread, and a
	// window event callback runs on a goroutine of its own.
	return application.InvokeSyncWithResult(func() chromeRaw {
		return chromeMeasure(window.NativeWindow())
	})
}

// measure asks where the furniture is and puts the answer on whole pixels.
// A measurement that ends after a newer one gives the newer one.
func (c *chromeWatch) measure() Chrome {
	now, _ := c.use(c.take())
	return now
}

// take asks the system where the furniture is, with the number the
// measurement took as it started.
func (c *chromeWatch) take() (uint64, chromeRaw) {
	ask := c.ask
	if ask == nil {
		ask = askSystem
	}
	c.mu.Lock()
	n := c.asked
	c.asked++
	c.mu.Unlock()
	return n, ask(c.window)
}

// use settles the measurement numbered n and keeps it as the newest, and
// says so. One older than what is known already changes nothing and
// gives the newest in its place.
func (c *chromeWatch) use(n uint64, raw chromeRaw) (Chrome, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n < c.fresh {
		return c.latest, false
	}
	c.fresh = n + 1
	c.latest = c.settle(raw)
	return c.latest, true
}

// settle turns one answer into what the interface is told. It is the whole
// of the thinking, and it touches nothing outside the struct, so a test can
// drive it with answers of its own.
func (c *chromeWatch) settle(raw chromeRaw) Chrome {
	if raw.fullscreen {
		c.full = true
	}
	if c.full {
		// No title bar and no buttons while the app is fullscreen. The
		// bar stays the height it had and says there is nothing to line up
		// with, so the name simply moves to the left edge.
		return Chrome{Bar: c.outside}
	}
	out := Chrome{Bar: px(raw.bar), Left: px(raw.left), Right: px(raw.right)}
	if out.Bar > 0 {
		c.outside = out.Bar
	}
	return out
}

// px puts a measurement on a whole pixel. It is the only place anything is
// rounded: what crosses to the interface is never a fraction, because an
// element on a fraction is painted in one place normally and another the
// moment anything puts it on a surface of its own.
func px(v float64) int {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return int(math.Round(v))
}

// publish measures and tells the interface, but only when the answer is
// not what it was told last time. Dragging the app by its corner raises
// one of these a frame, and almost none of them change anything.
//
// The measuring runs outside telling, since it waits for the main
// thread, and only one that is still the newest is used and told, under
// telling. So the last thing the page is told is always the newest
// measurement, issue #20.
func (c *chromeWatch) publish() {
	n, raw := c.take()
	c.telling.Lock()
	defer c.telling.Unlock()
	now, newest := c.use(n, raw)
	if !newest {
		return
	}
	c.mu.Lock()
	same := c.told && c.said == now
	c.said = now
	c.told = true
	c.mu.Unlock()
	if same {
		return
	}
	// What macOS answered, in points, and what the interface is told. It
	// is written only when the answer changes, and if the bar looks wrong
	// on the Mac it is the only number from the real window.
	theLog.line(zerolog.DebugLevel, "window").Str("event", "chrome").
		Float64("bar", raw.bar).Float64("left", raw.left).Float64("right", raw.right).
		Float64("close_top", raw.closeTop).Float64("close_bottom", raw.closeBottom).
		Bool("fullscreen", raw.fullscreen).Interface("told", now).
		Msg("the title bar was measured")
	if c.tell != nil {
		c.tell(now)
	}
}

// watchChrome follows the furniture of a window for as long as it is open.
//
// Every event here is one after which AppKit may have laid the title bar
// out again. Nothing is moved by any of this, so there is nothing that can
// snap back: the app reads where the buttons went and lays itself out
// around them.
func watchChrome(tell func(Chrome), window *application.WebviewWindow) *chromeWatch {
	c := &chromeWatch{tell: tell, window: window}
	if window == nil {
		return c
	}
	at := func(kind events.WindowEventType, before func()) {
		window.OnWindowEvent(kind, func(*application.WindowEvent) {
			if before != nil {
				before()
			}
			c.publish()
		})
	}
	// The toolbar is put on after the app's window is made, and it is what
	// makes the title bar taller, so the first measurement worth having is
	// this one. The page asks for itself as well, once it is up.
	at(events.Mac.WindowDidChangeToolbar, nil)
	at(events.Common.WindowRuntimeReady, nil)
	// A resize, a zoom, and the end of either fullscreen animation.
	at(events.Mac.WindowDidResize, nil)
	// Fullscreen, marked before the animation starts so no frame of it
	// leaks a bar that is shrinking away.
	at(events.Mac.WindowWillEnterFullScreen, func() { c.set(true) })
	at(events.Mac.WindowDidEnterFullScreen, nil)
	at(events.Mac.WindowWillExitFullScreen, nil)
	at(events.Mac.WindowDidExitFullScreen, func() { c.set(false) })
	// Another display, another scale, another arrangement of them.
	at(events.Mac.WindowDidChangeScreen, nil)
	at(events.Mac.WindowDidChangeBackingProperties, nil)
	at(events.Mac.WindowDidChangeScreenParameters, nil)
	// Light and dark, after which AppKit lays the title bar out again.
	at(events.Mac.WindowDidChangeEffectiveAppearance, nil)
	// Back from the Dock.
	at(events.Mac.WindowDidDeminiaturize, nil)
	return c
}

// set says whether the app is fullscreen, which the events know before
// a measurement can.
// Every measurement still being taken started before the change and is
// not used, since it may say the opposite.
func (c *chromeWatch) set(full bool) {
	c.mu.Lock()
	c.full = full
	c.fresh = c.asked
	c.mu.Unlock()
}

// chromeAPI answers GET /api/chrome with where macOS put its furniture,
// or all zeros before the window is made and where the system draws its
// own title bar. The interface asks once and is told again on the event
// called chrome whenever the answer changes, see lib/chrome.svelte.ts.
type chromeAPI struct {
	// get is the watch once the window is made, nil before, and report
	// the report window's, nil while it is not open.
	get    func() *chromeWatch
	report func() *chromeWatch
}

func (a chromeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		answer(w, http.StatusMethodNotAllowed, map[string]string{"error": "Only GET"})
		return
	}
	get := a.get
	if r.URL.Query().Get("window") == "report" {
		get = a.report
	}
	var c *chromeWatch
	if get != nil {
		c = get()
	}
	if c == nil {
		answer(w, http.StatusOK, Chrome{})
		return
	}
	answer(w, http.StatusOK, c.measure())
}
