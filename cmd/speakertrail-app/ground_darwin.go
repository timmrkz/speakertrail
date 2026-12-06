//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation

#import <Foundation/Foundation.h>

// systemIsDark says whether the Mac is set to dark, read the way Wails
// reads it for IsDarkMode, which answers only once the app runs, after
// its windows are made.
static bool systemIsDark(void) {
	NSString *style = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
	return style != nil && [style isEqualToString:@"Dark"];
}
*/
import "C"

// systemDark says whether the Mac is set to dark, which is the theme the
// page starts in unless Tim picked light or dark in Settings.
func systemDark() bool { return bool(C.systemIsDark()) }
