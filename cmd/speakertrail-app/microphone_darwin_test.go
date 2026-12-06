//go:build darwin

package main

import (
	"strings"
	"sync"
	"testing"

	"github.com/timmrkz/speakertrail/internal/speech"
)

// These make real audio queues of Apple's AudioToolbox. Making and closing
// one records nothing and asks the person nothing, so they need no
// microphone and run on CI's Mac. Starting one, recording and the
// question whether the app may use the microphone are tried by hand, see
// How to test in the pull request.

// macOS takes the speech model's own format for a queue that records: mono
// 32-bit floats at 16 kHz, in buffers of 50 ms. The queue converts the
// device's sound to it. If macOS ever refused it, Dictate would fail at
// its first press, so this fails first.
func TestMacOSTakesTheSpeechModelsFormat(t *testing.T) {
	handle, got := hearing(t)
	queue, err := makeQueue(handle, speech.SampleRate, micFrames, micBuffers)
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
	for _, rate := range []float64{-speech.SampleRate, 0} {
		queue, err := makeQueue(handle, rate, micFrames, micBuffers)
		if err == nil {
			queue.close()
			if rate == 0 {
				// macOS may read a rate of 0 as the device's own. Then the
				// queue was made, and closed again, which is all this asks.
				continue
			}
			t.Fatalf("macOS took a rate of %v Hz", rate)
		}
		if queue != nil || !strings.HasPrefix(err.Error(), "AudioQueue") || !strings.Contains(err.Error(), " failed with status ") {
			t.Errorf("a rate of %v Hz gave %v and %q, want no queue and the call with its status", rate, queue, err)
		}
	}
}

// A queue holds no buffer it was given, so one too few to record into, or
// none at all, is a queue made and closed like any other.
func TestAQueueMadeWithFewOrNoBuffersCloses(t *testing.T) {
	handle, _ := hearing(t)
	for _, buffers := range []int{0, 1} {
		queue, err := makeQueue(handle, speech.SampleRate, micFrames, buffers)
		if err != nil {
			t.Fatalf("%d buffers: %v", buffers, err)
		}
		queue.close()
	}
}

// Every press of Dictate makes a queue and every stop closes one, and
// the report window and the notes may each hold one. Queues made and
// closed from several goroutines at once, many times, neither crash nor
// race, and each closes alone.
func TestQueuesAreMadeAndClosedFromSeveralGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		handle, _ := hearing(t)
		wg.Go(func() {
			for range 25 {
				queue, err := makeQueue(handle, speech.SampleRate, micFrames, micBuffers)
				if err != nil {
					t.Error(err)
					return
				}
				queue.close()
			}
		})
	}
	wg.Wait()
}
