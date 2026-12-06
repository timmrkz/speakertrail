//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework AppKit -framework WebKit

#import <Foundation/Foundation.h>
#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>

// systemIsDark says whether the Mac is set to dark, read the way Wails
// reads it for IsDarkMode, which answers only once the app runs, after
// its windows are made.
static bool systemIsDark(void) {
	NSString *style = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
	return style != nil && [style isEqualToString:@"Dark"];
}

// webViewIn finds the WKWebView Wails put into the window.
static WKWebView *webViewIn(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) return (WKWebView *)view;
	for (NSView *sub in [view subviews]) {
		WKWebView *found = webViewIn(sub);
		if (found != nil) return found;
	}
	return nil;
}

// setViewGround gives the window's web view the colour it paints its own
// layer with, which is what shows in the strip along an edge while the
// window grows faster than the page is painted. WebKit takes it from
// _setBackgroundColor: when one was given, else from the Mac's
// controlBackgroundColor, a dark grey in dark, whatever the page shows,
// see WebViewImpl::backgroundColor in WebKit. It has no public setter.
// Wails calls the same one under its private_mac_apis tag, so where
// WebKit lacks it, it is left out. Only on the main thread.
static void setViewGround(void *window, int r, int g, int b) {
	WKWebView *view = webViewIn([(NSWindow *)window contentView]);
	if (view == nil) return;
	SEL set = NSSelectorFromString(@"_setBackgroundColor:");
	if (![view respondsToSelector:set]) return;
	NSColor *colour = [NSColor colorWithSRGBRed:r / 255.0 green:g / 255.0 blue:b / 255.0 alpha:1];
	[view performSelector:set withObject:colour];
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// systemDark says whether the Mac is set to dark, which is the theme the
// page starts in unless Tim picked light or dark in Settings.
func systemDark() bool { return bool(C.systemIsDark()) }

// groundWebView gives the window's web view the window's colour too, as
// the colour it paints its own layer with, see ground.go. Wails sets
// only the window's.
func groundWebView(window *application.WebviewWindow, colour application.RGBA) {
	application.InvokeSync(func() {
		if p := window.NativeWindow(); p != nil {
			C.setViewGround(p, C.int(colour.Red), C.int(colour.Green), C.int(colour.Blue))
		}
	})
}
