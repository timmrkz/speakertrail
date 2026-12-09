package main

import (
	"math"
	"runtime/cgo"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/timmrkz/speakertrail/internal/speech"
)

// hearing gives a handle the queue's callback can name, and what the
// recording behind it was handed.
func hearing(t *testing.T) (cgo.Handle, *[][]float32) {
	t.Helper()
	var got [][]float32
	handle := cgo.NewHandle(func(samples []float32) { got = append(got, samples) })
	t.Cleanup(handle.Delete)
	return handle, &got
}

// The queue says in bytes how much it wrote into a buffer and how much
// the buffer holds. A buffer may hold less than it can, above all the
// last when the queue stops, and only whole samples are handed over, and
// never more than the buffer holds. One with none is not handed over at
// all, since the recording would count it as heard.
func TestABufferIsHandedOverAsWholeSamples(t *testing.T) {
	buffer := make([]float32, micFrames)
	for i := range buffer {
		buffer[i] = float32(i)
	}
	data := unsafe.Pointer(&buffer[0])
	for _, c := range []struct {
		bytes int
		want  int
	}{
		{0, 0}, {1, 0}, {3, 0}, {4, 1}, {7, 1}, {8, 2}, {4*micFrames - 1, micFrames - 1}, {4 * micFrames, micFrames}, {-4, 0},
		// More than the buffer holds is read as all it holds, never past it.
		{4*micFrames + 4, micFrames}, {1 << 30, micFrames},
	} {
		handle, got := hearing(t)
		handOver(handle, data, c.bytes, 4*micFrames)
		switch {
		case c.want == 0 && len(*got) != 0:
			t.Errorf("%d bytes: handed over %d samples, want nothing", c.bytes, len((*got)[0]))
		case c.want > 0 && (len(*got) != 1 || !slices.Equal((*got)[0], buffer[:c.want])):
			t.Errorf("%d bytes: handed over %v, want the first %d samples", c.bytes, *got, c.want)
		}
	}
	handle, got := hearing(t)
	handOver(handle, nil, 4*micFrames, 4*micFrames)
	if len(*got) != 0 {
		t.Errorf("a buffer with no data was handed over")
	}
}

// The queue fills a buffer again as soon as its callback returns, so the
// recording is handed a copy, and keeps what it was handed. Several
// queues hand over from threads of their own at once.
func TestTheRecordingKeepsACopyOfEachBuffer(t *testing.T) {
	var wg sync.WaitGroup
	for q := range 4 {
		handle, got := hearing(t)
		wg.Go(func() {
			buffer := make([]float32, micFrames)
			for i := range 3 {
				for j := range buffer {
					buffer[j] = float32(q*10 + i)
				}
				handOver(handle, unsafe.Pointer(&buffer[0]), 4*len(buffer), 4*len(buffer))
			}
			for j := range buffer {
				buffer[j] = -1
			}
		})
		t.Cleanup(func() {
			if len(*got) != 3 {
				t.Errorf("queue %d: %d buffers handed over, want 3", q, len(*got))
				return
			}
			for i, samples := range *got {
				if !slices.Equal(samples, slices.Repeat([]float32{float32(q*10 + i)}, micFrames)) {
					t.Errorf("queue %d, buffer %d: changed after it was handed over", q, i)
				}
			}
		})
	}
	wg.Wait()
}

// Samples are handed over as the queue wrote them, whatever they hold:
// a clipped voice beyond 1, silence as negative zero, and the odd value
// a broken device might give. What to make of them is the recording's.
func TestSamplesArriveAsWritten(t *testing.T) {
	buffer := []float32{1.5, -1.5, float32(math.Copysign(0, -1)), float32(math.Inf(1)), math.MaxFloat32, math.SmallestNonzeroFloat32}
	handle, got := hearing(t)
	handOver(handle, unsafe.Pointer(&buffer[0]), 4*len(buffer), 4*len(buffer))
	if len(*got) != 1 {
		t.Fatalf("handed over %d buffers, want 1", len(*got))
	}
	for i, s := range (*got)[0] {
		if math.Float32bits(s) != math.Float32bits(buffer[i]) {
			t.Errorf("sample %d: %v, want %v bit for bit", i, s, buffer[i])
		}
	}
}

// A handle that holds anything but a recording's heard is left alone
// rather than taken down with a panic on the queue's thread.
func TestAHandleOfAnythingElseIsIgnored(t *testing.T) {
	buffer := make([]float32, micFrames)
	for _, value := range []any{"a string", func(int) {}, (func([]float32))(nil)} {
		handle := cgo.NewHandle(value)
		handOver(handle, unsafe.Pointer(&buffer[0]), 4*len(buffer), 4*len(buffer))
		handle.Delete()
	}
}

// A failure names the call that failed, from the step microphone_darwin.c
// reached, and never indexes past the list.
func TestAStepNamesItsCall(t *testing.T) {
	for step, want := range map[int]string{
		-1: "AudioQueue", 0: "AudioQueue", 1: "AudioQueueNewInput", 2: "AudioQueueAllocateBuffer", 3: "AudioQueue",
	} {
		if got := micStep(step); got != want {
			t.Errorf("step %d: %q, want %q", step, got, want)
		}
	}
}

// A failure says Core Audio's status as four letters where it is four
// printable letters, so a report says what the Mac refused, and as a
// number otherwise.
func TestAFailedCallNamesItsStatus(t *testing.T) {
	for _, c := range []struct {
		status int32
		want   string
	}{
		{0x666d743f, "'fmt?'"},
		{0x21646174, "'!dat'"},
		{0x20202020, "'    '"},
		{0x7e7e7e7e, "'~~~~'"},
		{0x7f616263, "status 2137088611"},
		{0x6162631f, "status 1633837855"},
		{-66681, "status -66681"},
		{-50, "status -50"},
		{math.MinInt32, "status -2147483648"},
	} {
		got := osStatus("AudioQueueNewInput", c.status).Error()
		if !strings.HasPrefix(got, "AudioQueueNewInput failed with ") || !strings.HasSuffix(got, c.want) {
			t.Errorf("status %d: %q, want it to name the call and end in %q", c.status, got, c.want)
		}
	}
}

// What the queue is asked for rests on what the rest of Dictate assumes:
// buffers of exactly 50 ms, shorter than the 100 ms the loudness is
// measured in, so it moves with every word, and more than one, so the
// queue records into one while Go takes another. A change to either
// fails here first, with what it breaks.
func TestTheBuffersFitWhatDictateAssumes(t *testing.T) {
	if micFrames*20 != speech.SampleRate {
		t.Errorf("a buffer holds %d samples, not exactly 50 ms at %d Hz", micFrames, speech.SampleRate)
	}
	if micFrames > speech.SampleRate/10 {
		t.Errorf("a buffer of %d samples is longer than the 100 ms loudness is measured in", micFrames)
	}
	if micBuffers < 2 {
		t.Errorf("%d buffers leave the queue nothing to record into while Go takes one", micBuffers)
	}
}

// The speakers' queue asks for each buffer in frames, and the sound's
// samples are written into it, as many as it holds. A handle of anything
// but speakers' fill gives silence, never what the buffer held before,
// and a buffer of nothing is left alone, from several queues at once.
func TestTheSpeakersFillEachBuffer(t *testing.T) {
	sound := []float32{0.1, -0.2, 0.3, -0.4, 0.5}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			at := 0
			fill := cgo.NewHandle(func(block []float32) {
				n := copy(block, sound[min(at, len(sound)):])
				clear(block[n:])
				at += len(block)
			})
			defer fill.Delete()
			other := cgo.NewHandle("not speakers")
			defer other.Delete()
			buffer := []float32{9, 9, 9}
			fillFor(fill, unsafe.Pointer(&buffer[0]), 3)
			if !slices.Equal(buffer, sound[:3]) {
				t.Errorf("the first buffer holds %v, want %v", buffer, sound[:3])
			}
			fillFor(fill, unsafe.Pointer(&buffer[0]), 3)
			if !slices.Equal(buffer, []float32{-0.4, 0.5, 0}) {
				t.Errorf("the last buffer holds %v, want the rest of the sound and silence", buffer)
			}
			buffer = []float32{9, 9, 9}
			fillFor(other, unsafe.Pointer(&buffer[0]), 3)
			if !slices.Equal(buffer, []float32{0, 0, 0}) {
				t.Errorf("a handle of something else left %v, want silence", buffer)
			}
			fillFor(fill, nil, 3)
			fillFor(fill, unsafe.Pointer(&buffer[0]), 0)
		})
	}
	wg.Wait()
}

// The log says how the microphone and the speakers are connected in a
// word, for the kinds a Mac has, and by Core Audio's four letters for any
// other, so headphones are told from the Mac's own microphone.
func TestADeviceSaysHowItIsConnected(t *testing.T) {
	four := func(s string) uint32 {
		return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
	}
	for code, want := range map[uint32]string{
		four("bltn"): "built in", four("blue"): "Bluetooth", four("usb "): "USB",
		four("virt"): "virtual", four("ccwl"): "Continuity, wireless", four("abcd"): "abcd", 0: "unknown",
	} {
		if got := connected(code); got != want {
			t.Errorf("%08x is said as %q, want %q", code, got, want)
		}
	}
}
