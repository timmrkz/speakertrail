//go:build !darwin

package main

import (
	"errors"
	"sync"
)

// systemMicrophone records nothing away from macOS. Speaker Trail is a Mac
// app, and Dictate records through Apple's AudioToolbox, see
// microphone_darwin.go. Builds elsewhere, on Linux for the tests, never
// record: the tests put in a microphone of their own.
type systemMicrophone struct {
	running *sync.WaitGroup
}

func (systemMicrophone) start(func([]float32)) error {
	return errors.New("only the Mac's microphone records")
}

func (systemMicrophone) stop() {}

func (systemMicrophone) chime([]float32) <-chan bool {
	played := make(chan bool, 1)
	played <- false
	return played
}

// systemSpeakers play nothing away from macOS, see systemMicrophone.
type systemSpeakers struct{}

func (systemSpeakers) open(func([]float32)) (func(), error) {
	return nil, errors.New("only the Mac's speakers play")
}

// input knows of no device away from macOS.
func (systemMicrophone) input() inputDevice { return inputDevice{} }
