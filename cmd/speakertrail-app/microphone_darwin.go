//go:build darwin

package main

/*
#cgo LDFLAGS: -framework AudioToolbox

#include <stdint.h>
#include <AudioToolbox/AudioToolbox.h>

// In microphone_darwin.c.
int32_t micOpen(uintptr_t mic, double rate, uint32_t frames, int buffers, AudioQueueRef *queue, int *step);
void micClose(AudioQueueRef queue);
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"slices"
	"strings"
	"unsafe"

	"github.com/timmrkz/speakertrail/internal/speech"
)

// systemMicrophone is the Mac's own microphone, the input device chosen in
// System Settings, Sound, read through an audio queue of Apple's
// AudioToolbox. It asks for the speech model's own format, mono 32-bit
// floats at speech.SampleRate, and the queue converts from the device's.
//
// It replaced malgo, a Go wrapper of miniaudio, 96,000 lines of C for
// every system and every sound feature, of which Dictate used this one
// job, issue #177. What is here is small enough to read in full.
//
// Unlike malgo, the queue stays on the device that was the default when
// the recording started, if another becomes the default while it records.
// The next recording takes the new one.
type systemMicrophone struct {
	queue  C.AudioQueueRef
	handle cgo.Handle
}

// micBuffers is how many buffers the queue fills in turn, and micFrames
// how much each holds, 50 ms. Three keep the queue recording while Go
// takes the samples of one. The loudness the window shows is measured
// every 100 ms, so it sees every buffer.
const (
	micBuffers = 3
	micFrames  = speech.SampleRate / 20
)

// start opens the queue and starts it. macOS asks the person whether the
// app may use the microphone the first time, with the words of
// NSMicrophoneUsageDescription. Until they allow it, the queue records
// nothing but zeros, see heardNothing in listen.go.
func (m *systemMicrophone) start(heard func([]float32)) error {
	handle := cgo.NewHandle(heard)
	var queue C.AudioQueueRef
	var step C.int
	if status := C.micOpen(C.uintptr_t(handle), C.double(speech.SampleRate), C.uint32_t(micFrames), C.int(micBuffers), &queue, &step); status != 0 {
		handle.Delete()
		return osStatus(micSteps[int(step)-1], int32(status))
	}
	m.queue, m.handle = queue, handle
	return nil
}

// micSteps are the calls micOpen makes, by its step.
var micSteps = []string{"AudioQueueNewInput", "AudioQueueAllocateBuffer", "AudioQueueStart"}

// stop stops the queue and lets it go. micClose waits until the queue's
// thread is done, so no buffer reaches micHeard after it, and the handle
// can go.
func (m *systemMicrophone) stop() {
	C.micClose(m.queue)
	m.handle.Delete()
}

// micHeard is called by the queue's callback, in microphone_darwin.c, for
// each buffer it filled, see handOver.
//
//export micHeard
func micHeard(mic C.uintptr_t, samples *C.float, count C.int) {
	if count <= 0 {
		return
	}
	handOver(cgo.Handle(mic), unsafe.Slice((*float32)(unsafe.Pointer(samples)), int(count)))
}

// handOver hands the samples of a buffer to the recording the handle
// names, as a copy, since the queue fills the buffer again once
// micHeard returns.
func handOver(mic cgo.Handle, samples []float32) {
	if heard, ok := mic.Value().(func([]float32)); ok && len(samples) > 0 {
		heard(slices.Clone(samples))
	}
}

// osStatus says which call failed with which status. Core Audio's statuses
// are mostly four letters, like 'fmt?' for a format it cannot record, and
// the rest numbers, like -66681 for a queue that could not start.
func osStatus(call string, status int32) error {
	code := uint32(status)
	letters := []byte{byte(code >> 24), byte(code >> 16), byte(code >> 8), byte(code)}
	for _, b := range letters {
		if b < ' ' || b > '~' {
			return fmt.Errorf("%s failed with status %d", call, status)
		}
	}
	return errors.New(call + " failed with status '" + strings.ToValidUTF8(string(letters), "?") + "'")
}
