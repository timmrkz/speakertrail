package main

import (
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
// when the queue stops, never more than its capacity, and bytes that make
// no whole sample are left out. A handle that holds anything but a
// recording's heard is ignored.
func handOver(mic cgo.Handle, data unsafe.Pointer, bytes, capacity int) {
	count := min(bytes, capacity) / 4
	if data == nil || count <= 0 {
		return
	}
	heard, ok := mic.Value().(func([]float32))
	if !ok || heard == nil {
		return
	}
	heard(slices.Clone(unsafe.Slice((*float32)(data), count)))
}

// micSteps are the calls that make the queue, by the step of micMake in
// microphone_darwin.c that failed, from 1.
var micSteps = []string{"AudioQueueNewInput", "AudioQueueAllocateBuffer"}

// micStep names the call of a step, or AudioQueue for a step it does not
// know, so a failure always says something.
func micStep(step int) string {
	if step < 1 || step > len(micSteps) {
		return "AudioQueue"
	}
	return micSteps[step-1]
}

// audioError is a call to AudioToolbox that failed, with Core Audio's
// status.
type audioError struct {
	call   string
	status int32
}

// osStatus says which call failed with which status.
func osStatus(call string, status int32) error {
	return &audioError{call: call, status: status}
}

// Error says the status as four letters where it is four printable
// letters, like 'fmt?' for a format Core Audio cannot record, and as a
// number otherwise, like -66681 for a queue that could not start, so a
// report says what the Mac refused.
func (e *audioError) Error() string {
	code := uint32(e.status)
	letters := []byte{byte(code >> 24), byte(code >> 16), byte(code >> 8), byte(code)}
	for _, b := range letters {
		if b < ' ' || b > '~' {
			return fmt.Sprintf("%s failed with status %d", e.call, e.status)
		}
	}
	return e.call + " failed with status '" + string(letters) + "'"
}

// fillFor has the speakers the handle names fill a buffer of the queue
// that plays them, frames long at data, with what they play next. A
// handle that holds anything but speakers' fill gives silence.
func fillFor(spk cgo.Handle, data unsafe.Pointer, frames int) {
	if data == nil || frames <= 0 {
		return
	}
	block := unsafe.Slice((*float32)(data), frames)
	fill, ok := spk.Value().(func([]float32))
	if !ok || fill == nil {
		clear(block)
		return
	}
	fill(block)
}

// inputDevice is what the log says of the microphone the system chose
// for a recording, never its name, which often carries the name of the
// person it belongs to, see docs/LOGGING.md: the rate it runs at and its
// channels. The Mac's own microphone runs at 48 kHz, headphones that
// record at 16 or 24 kHz, so the rate tells them apart. FrameFairy logs
// the rates for the same reason, its issue #1086.
type inputDevice struct {
	rate     float64
	channels int
}
