//go:build darwin

package main

/*
#cgo LDFLAGS: -framework AudioToolbox -framework CoreAudio
#include <stdint.h>
#include <AudioToolbox/AudioToolbox.h>
int32_t micMake(uintptr_t mic, double rate, uint32_t frames, int buffers, AudioQueueRef *queue);
int32_t micStart(AudioQueueRef queue);
void micClose(AudioQueueRef queue);
int32_t micDevice(double *rate, uint32_t *transport, uint32_t *channels);
*/
import "C"

import (
	"fmt"
	"runtime/cgo"
	"slices"
	"unsafe"
)

type heardFn func(samples []float32, at float64)

//export micHeard
func micHeard(mic C.uintptr_t, data unsafe.Pointer, bytes C.uint32_t, at C.double) {
	n := int(bytes) / 4
	if n == 0 || data == nil {
		return
	}
	cgo.Handle(mic).Value().(heardFn)(slices.Clone(unsafe.Slice((*float32)(data), n)), float64(at))
}

type queue struct {
	ref    C.AudioQueueRef
	handle cgo.Handle
}

func startQueue(rate float64, frames, buffers int, heard heardFn) (*queue, error) {
	h := cgo.NewHandle(heard)
	var ref C.AudioQueueRef
	if s := C.micMake(C.uintptr_t(h), C.double(rate), C.uint32_t(frames), C.int(buffers), &ref); s != 0 {
		h.Delete()
		return nil, fmt.Errorf("micMake: %d", int32(s))
	}
	if s := C.micStart(ref); s != 0 {
		C.micClose(ref)
		h.Delete()
		return nil, fmt.Errorf("AudioQueueStart: %d", int32(s))
	}
	return &queue{ref, h}, nil
}

func (q *queue) stop() { C.micClose(q.ref); q.handle.Delete() }

func device() (rate float64, transport string, channels int, err error) {
	var r C.double
	var t, c C.uint32_t
	if s := C.micDevice(&r, &t, &c); s != 0 {
		return 0, "", 0, fmt.Errorf("micDevice: %d", int32(s))
	}
	v := uint32(t)
	return float64(r), string([]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}), int(c), nil
}
