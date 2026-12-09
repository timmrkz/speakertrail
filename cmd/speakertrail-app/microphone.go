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

// audioDevices is what the log says of the microphone and the speakers
// the system chose for a recording, never their names, which often carry
// the name of the person they belong to, see docs/LOGGING.md: how each
// is connected, by Core Audio's four letters, the rate each runs at, and
// whether they are one device. Headphones that record and play are one
// device, and while they record they run at a low rate, 16 or 24 kHz.
// FrameFairy logs the same for the same reason, its issue #1086.
type audioDevices struct {
	input, output   uint32
	inRate, outRate float64
	same            bool
}

// connected says how a device is connected, from Core Audio's
// kAudioDeviceTransportType in AudioHardwareBase.h, in a word, or its four
// letters for one it does not know. 0 is Core Audio's unknown, and what
// is left when there is no device or it did not say.
func connected(transport uint32) string {
	known := map[string]string{
		"bltn": "built in", "blue": "Bluetooth", "blea": "Bluetooth LE", "usb ": "USB",
		"virt": "virtual", "grup": "aggregate", "ccwd": "Continuity, wired", "ccwl": "Continuity, wireless",
		"airp": "AirPlay", "hdmi": "HDMI", "dprt": "DisplayPort", "thun": "Thunderbolt", "pci ": "PCI", "1394": "FireWire",
	}
	if transport == 0 {
		return "unknown"
	}
	code := string([]byte{byte(transport >> 24), byte(transport >> 16), byte(transport >> 8), byte(transport)})
	if word, ok := known[code]; ok {
		return word
	}
	return code
}
