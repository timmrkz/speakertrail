//go:build !darwin

package main

// systemDark is light away from macOS, where the window is only ever
// built and tested.
func systemDark() bool { return false }
