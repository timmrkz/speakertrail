//go:build darwin

package main

import (
	"runtime/cgo"
	"slices"
	"sync"
	"testing"
)

// A failure names the call and Core Audio's status, as four letters
// where it is four letters, so a report says what the Mac refused.
func TestAFailedCallNamesItsStatus(t *testing.T) {
	for _, c := range []struct {
		status int32
		want   string
	}{
		{0x666d743f, "AudioQueueNewInput failed with status 'fmt?'"},
		{-66681, "AudioQueueNewInput failed with status -66681"},
		{-50, "AudioQueueNewInput failed with status -50"},
	} {
		if got := osStatus("AudioQueueNewInput", c.status).Error(); got != c.want {
			t.Errorf("status %d: %q, want %q", c.status, got, c.want)
		}
	}
}

// The queue fills a buffer again as soon as its callback returns, so the
// recording is handed a copy, and keeps what it was handed. Several
// queues hand over from threads of their own at once.
func TestTheRecordingKeepsACopyOfEachBuffer(t *testing.T) {
	var wg sync.WaitGroup
	for q := range 4 {
		wg.Go(func() {
			var got [][]float32
			handle := cgo.NewHandle(func(samples []float32) { got = append(got, samples) })
			defer handle.Delete()
			buffer := make([]float32, micFrames)
			for i := range 3 {
				for j := range buffer {
					buffer[j] = float32(q*10 + i)
				}
				handOver(handle, buffer)
			}
			handOver(handle, nil)
			if len(got) != 3 {
				t.Errorf("queue %d: %d buffers handed over, want 3", q, len(got))
				return
			}
			for i, samples := range got {
				want := slices.Repeat([]float32{float32(q*10 + i)}, micFrames)
				if !slices.Equal(samples, want) {
					t.Errorf("queue %d, buffer %d: changed after it was handed over", q, i)
				}
			}
		})
	}
	wg.Wait()
}
