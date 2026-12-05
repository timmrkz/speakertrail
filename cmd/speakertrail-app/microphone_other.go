//go:build !darwin

package main

import "errors"

// systemMicrophone records nothing away from macOS. Speaker Trail is a Mac
// app, and Dictate records through Apple's AudioToolbox, see
// microphone_darwin.go. Builds elsewhere, on Linux for the tests, never
// record: the tests put in a microphone of their own.
type systemMicrophone struct{}

func (systemMicrophone) start(func([]float32)) error {
	return errors.New("only the Mac's microphone records")
}

func (systemMicrophone) stop() {}
