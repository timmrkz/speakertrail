//go:build darwin

package main

/*
#cgo LDFLAGS: -framework AudioToolbox

#include <stdint.h>
#include <AudioToolbox/AudioToolbox.h>

// In microphone_darwin.c.
int32_t micMake(uintptr_t mic, double rate, uint32_t frames, int buffers, AudioQueueRef *queue, int *step);
int32_t micStart(AudioQueueRef queue);
void micClose(AudioQueueRef queue);
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"

	"github.com/timmrkz/speakertrail/internal/speech"
)

// systemMicrophone is the Mac's own microphone, the input device chosen in
// System Settings, Sound, read through an audio queue of Apple's
// AudioToolbox. It asks for the speech model's own format, mono 32-bit
// floats at speech.SampleRate, and the queue converts from the device's.
// What it does in Go alone is in microphone.go.
//
// It replaced malgo, a Go wrapper of miniaudio, 96,000 lines of C for
// every system and every sound feature, of which Dictate used this one
// job, issue #177. What is here is small enough to read in full.
type systemMicrophone struct {
	queue  *audioQueue
	handle cgo.Handle
}

// audioQueue is an audio queue that records into buffers, made but not
// yet started, or running.
type audioQueue struct {
	ref C.AudioQueueRef
}

// makeQueue makes a queue that records mono 32-bit floats at rate into
// buffers of frames each, and hands each filled one to the recording the
// handle names. It records nothing until run. Making one needs no
// microphone and asks the person nothing, so the tests make them.
func makeQueue(mic cgo.Handle, rate float64, frames, buffers int) (*audioQueue, error) {
	var ref C.AudioQueueRef
	var step C.int
	if status := C.micMake(C.uintptr_t(mic), C.double(rate), C.uint32_t(frames), C.int(buffers), &ref, &step); status != 0 {
		return nil, osStatus(micStep(int(step)), int32(status))
	}
	return &audioQueue{ref: ref}, nil
}

// run starts the queue recording.
func (q *audioQueue) run() error {
	if status := C.micStart(q.ref); status != 0 {
		return osStatus("AudioQueueStart", int32(status))
	}
	return nil
}

// close stops the queue at once and lets it go, whether it ran or not.
// It returns once the queue's thread is done, so no buffer reaches
// micHeard after it.
func (q *audioQueue) close() {
	C.micClose(q.ref)
}

// start opens the queue and starts it. macOS asks the person whether the
// app may use the microphone the first time, with the words of
// NSMicrophoneUsageDescription. Until they allow it, the queue records
// nothing but zeros, see heardNothing in listen.go.
func (m *systemMicrophone) start(heard func([]float32)) error {
	handle := cgo.NewHandle(heard)
	queue, err := makeQueue(handle, speech.SampleRate, micFrames, micBuffers)
	if err != nil {
		handle.Delete()
		return err
	}
	if err := queue.run(); err != nil {
		queue.close()
		handle.Delete()
		return err
	}
	m.queue, m.handle = queue, handle
	return nil
}

// stop stops the queue and lets it go, then the handle, which no buffer
// reaches any more.
func (m *systemMicrophone) stop() {
	m.queue.close()
	m.handle.Delete()
}

// micHeard is called by the queue's callback, in microphone_darwin.c, for
// each buffer it filled, see handOver.
//
//export micHeard
func micHeard(mic C.uintptr_t, data unsafe.Pointer, bytes, capacity C.uint32_t) {
	handOver(cgo.Handle(mic), data, int(bytes), int(capacity))
}
