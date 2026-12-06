package main

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"slices"
	"unsafe"

	"github.com/timmrkz/speakertrail/internal/speech"
)

// What the Mac's microphone, microphone_darwin.go, does in Go alone, here
// for every system so that the tests and the linter read it on Linux too.
// Only the calls into AudioToolbox are the Mac's.

// micBuffers is how many buffers the queue fills in turn, and micFrames
// how much each holds, 50 ms. Three keep the queue recording while Go
// takes the samples of one. The loudness the window shows is measured
// every 100 ms, so it sees every buffer.
const (
	micBuffers = 3
	micFrames  = speech.SampleRate / 20
)

// handOver hands what the queue wrote into a buffer, bytes long at data,
// to the recording the handle names, as samples of 32-bit floats. It
// copies them, since the queue fills the buffer again once its callback
// returns. A buffer may hold less than it can, above all the last one
// when the queue stops, and bytes that make no whole sample are left
// out. A handle that holds anything but a recording's heard is ignored.
func handOver(mic cgo.Handle, data unsafe.Pointer, bytes int) {
	count := bytes / 4
	if data == nil || count <= 0 {
		return
	}
	heard, ok := mic.Value().(func([]float32))
	if !ok || heard == nil {
		return
	}
	heard(slices.Clone(unsafe.Slice((*float32)(data), count)))
}

// micSteps are the calls that open the queue, by the step of
// microphone_darwin.c that failed, from 1.
var micSteps = []string{"AudioQueueNewInput", "AudioQueueAllocateBuffer", "AudioQueueStart"}

// micStep names the call of a step, or AudioQueue for a step it does not
// know, so a failure always says something.
func micStep(step int) string {
	if step < 1 || step > len(micSteps) {
		return "AudioQueue"
	}
	return micSteps[step-1]
}

// osStatus says which call failed with which status. Core Audio's statuses
// are mostly four printable letters, like 'fmt?' for a format it cannot
// record, and the rest numbers, like -66681 for a queue that could not
// start.
func osStatus(call string, status int32) error {
	code := uint32(status)
	letters := []byte{byte(code >> 24), byte(code >> 16), byte(code >> 8), byte(code)}
	for _, b := range letters {
		if b < ' ' || b > '~' {
			return fmt.Errorf("%s failed with status %d", call, status)
		}
	}
	return errors.New(call + " failed with status '" + string(letters) + "'")
}
