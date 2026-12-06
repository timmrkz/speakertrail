//go:build !darwin

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// systemDark is light away from macOS, where the window is only ever
// built and tested.
func systemDark() bool { return false }

// groundWebView does nothing away from macOS, where WebKitGTK paints the
// page's own ground.
func groundWebView(*application.WebviewWindow, application.RGBA) {}
