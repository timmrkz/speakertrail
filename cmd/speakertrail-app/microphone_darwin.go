//go:build darwin

package main

/*
#cgo LDFLAGS: -framework AudioToolbox -framework CoreAudio

#include <stdint.h>
#include <AudioToolbox/AudioToolbox.h>

// In microphone_darwin.c.
int32_t micMake(uintptr_t mic, double rate, uint32_t frames, int buffers, AudioQueueRef *queue, int *step);
int32_t micStart(AudioQueueRef queue);
void micClose(AudioQueueRef queue);
int32_t spkOpen(uintptr_t spk, double rate, uint32_t frames, int buffers, AudioQueueRef *queue, int *step);
void micDevices(uint32_t *in, uint32_t *out, double *inRate, double *outRate, int *same);
*/
import "C"

import (
	"runtime/cgo"
	"sync"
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
//
// Its sounds, the start and the stop sound of dictation, play through
// queues of their own on the output device, see chimes in chime.go, as
// FrameFairy plays them through miniaudio. running is the listening's,
// which counts the goroutine that lets go of the queue after stop.
type systemMicrophone struct {
	running *sync.WaitGroup
	queue   *audioQueue
	handle  cgo.Handle
	sounds  *chimes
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
	sounds := newChimes(systemSpeakers{})
	handle := cgo.NewHandle(func(samples []float32) {
		heard(samples)
		sounds.took(samples)
	})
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
	m.queue, m.handle, m.sounds = queue, handle, sounds
	return nil
}

// chime plays a sound once the microphone has picked up its first sound
// that is not silence, see chimes.
func (m *systemMicrophone) chime(sound []float32) <-chan bool {
	return m.sounds.chime(sound)
}

// stop answers at once, and lets go of the queue once the sounds asked
// for have played, then of the handle, which no buffer reaches any more,
// so the stop sound goes out on the way the microphone holds open.
func (m *systemMicrophone) stop() {
	m.sounds.halt()
	m.running.Go(func() {
		m.sounds.wait()
		m.queue.close()
		m.handle.Delete()
	})
}

// systemSpeakers are the output device the system chose, played through
// an audio queue of their own in the speech model's format, mono floats
// at speech.SampleRate, which the queue converts to the device's.
type systemSpeakers struct{}

// spkFrames is how much each buffer of the speakers holds, 20 ms, and
// spkBuffers how many there are.
const (
	spkFrames  = speech.SampleRate / 50
	spkBuffers = 3
)

// spkSteps are the calls that open the speakers, by the step of spkOpen
// in microphone_darwin.c that failed, from 1.
var spkSteps = []string{"AudioQueueNewOutput", "AudioQueueAllocateBuffer", "AudioQueueStart"}

func (systemSpeakers) open(fill func([]float32)) (func(), error) {
	handle := cgo.NewHandle(fill)
	var ref C.AudioQueueRef
	var step C.int
	if status := C.spkOpen(C.uintptr_t(handle), speech.SampleRate, spkFrames, spkBuffers, &ref, &step); status != 0 {
		handle.Delete()
		call := "AudioQueue"
		if s := int(step); s >= 1 && s <= len(spkSteps) {
			call = spkSteps[s-1]
		}
		return nil, osStatus(call, int32(status))
	}
	return func() {
		C.micClose(ref)
		handle.Delete()
	}, nil
}

// spkFill is called by the speakers' queue, in microphone_darwin.c, for
// each buffer it is to play, see fillFor.
//
//export spkFill
func spkFill(spk C.uintptr_t, data unsafe.Pointer, frames C.uint32_t) {
	fillFor(cgo.Handle(spk), data, int(frames))
}

// devices describes the microphone and the speakers the system chose,
// see audioDevices.
func devices() audioDevices {
	var in, out C.uint32_t
	var inRate, outRate C.double
	var same C.int
	C.micDevices(&in, &out, &inRate, &outRate, &same)
	return audioDevices{input: uint32(in), output: uint32(out), inRate: float64(inRate), outRate: float64(outRate), same: same != 0}
}

// micHeard is called by the queue's callback, in microphone_darwin.c, for
// each buffer it filled, see handOver.
//
//export micHeard
func micHeard(mic C.uintptr_t, data unsafe.Pointer, bytes, capacity C.uint32_t) {
	handOver(cgo.Handle(mic), data, int(bytes), int(capacity))
}
