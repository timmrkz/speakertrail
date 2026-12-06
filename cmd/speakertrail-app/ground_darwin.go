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

// setUnderPage gives the window's web view the colour it shows where the
// page is not painted yet. Without it that is the Mac's own under-page
// grey. Only on the main thread.
static void setUnderPage(void *window, int r, int g, int b) {
	WKWebView *view = webViewIn([(NSWindow *)window contentView]);
	if (view == nil) return;
	if (@available(macOS 12.0, *)) {
		view.underPageBackgroundColor = [NSColor colorWithSRGBRed:r / 255.0 green:g / 255.0 blue:b / 255.0 alpha:1];
	}
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// systemDark says whether the Mac is set to dark, which is the theme the
// page starts in unless Tim picked light or dark in Settings.
func systemDark() bool { return bool(C.systemIsDark()) }

// groundWebView gives the window's web view the window's colour too, as
// its under-page colour, see ground.go. Wails sets only the window's.
func groundWebView(window *application.WebviewWindow, colour application.RGBA) {
	application.InvokeSync(func() {
		if p := window.NativeWindow(); p != nil {
			C.setUnderPage(p, C.int(colour.Red), C.int(colour.Green), C.int(colour.Blue))
		}
	})
}
