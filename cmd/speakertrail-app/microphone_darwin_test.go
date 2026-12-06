//go:build darwin

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/timmrkz/speakertrail/internal/speech"
)

// These make real audio queues of Apple's AudioToolbox, never start one,
// so they record nothing. Starting one, recording and the question
// whether the app may use the microphone are tried by hand, see How to
// test in the pull request.
//
// Making a queue still wants an input device. GitHub's Mac runners have a
// virtual one, which some runs start without, actions/runner-images
// #13668. Without one there is nothing to test, and noInputDevice says
// so rather than failing for a reason outside our code.

// noInputDevice skips the test when macOS refused a queue for want of an
// input device, kAudioQueueErr_InvalidDevice.
func noInputDevice(t *testing.T, err error) {
	t.Helper()
	var refused *audioError
	if errors.As(err, &refused) && refused.status == -66680 {
		t.Skipf("this Mac has no input device: %v", err)
	}
}

// macOS takes the speech model's own format for a queue that records: mono
// 32-bit floats at 16 kHz, in buffers of 50 ms. The queue converts the
// device's sound to it. If macOS ever refused it, Dictate would fail at
// its first press, so this fails first.
func TestMacOSTakesTheSpeechModelsFormat(t *testing.T) {
	handle, got := hearing(t)
	queue, err := makeQueue(handle, speech.SampleRate, micFrames, micBuffers)
	noInputDevice(t, err)
	if err != nil {
		t.Fatalf("macOS refused mono floats at %d Hz: %v", speech.SampleRate, err)
	}
	queue.close()
	if len(*got) != 0 {
		t.Errorf("a queue that never ran handed over %d buffers", len(*got))
	}
}

// A format macOS refuses fails with the call that refused it and its
// status, and leaves no queue behind.
func TestAFormatMacOSRefusesFailsCleanly(t *testing.T) {
	handle, _ := hearing(t)
	queue, err := makeQueue(handle, -speech.SampleRate, micFrames, micBuffers)
	noInputDevice(t, err)
	if err == nil {
		queue.close()
		t.Fatalf("macOS took a rate of %d Hz", -speech.SampleRate)
	}
	if queue != nil || !strings.HasPrefix(err.Error(), "AudioQueueNewInput failed with status ") {
		t.Errorf("gave %v and %q, want no queue and AudioQueueNewInput with its status", queue, err)
	}
}
