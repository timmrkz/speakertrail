//go:build darwin

// Package main is an experiment, not part of the app: it plays tones
// into a loopback device and records them the way Speaker Trail's
// Dictate does, through an audio queue that converts to 16 kHz, the way
// FrameFairy's does, through malgo at 16 kHz, and through an audio queue
// at the device's own rate. It prints how much of each tone arrives, how
// much of a tone above 8 kHz folds back into what the speech model hears,
// and whether samples went missing. Removed before the pull request
// merges.
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gen2brain/malgo"
)

const (
	playRate = 48000
	segment  = 1.5
	lead     = 0.5
	amp      = 0.25
)

var tones = []float64{1000, 3000, 6000, 7500, 11000, 14000, 20000}

func main() {
	rate, transport, channels, err := device()
	fmt.Printf("default input: transport %q, %.0f Hz, %d channels (err %v)\n", transport, rate, channels, err)
	wav := filepath.Join(os.TempDir(), "tones.wav")
	if err := writeWav(wav); err != nil {
		panic(err)
	}
	paths := []path{
		{"audioqueue at 16 kHz (Speaker Trail now)", 16000, func(h heardFn) (func(), error) {
			q, err := startQueue(16000, 800, 3, h)
			if err != nil {
				return nil, err
			}
			return q.stop, nil
		}},
		{"malgo at 16 kHz (FrameFairy)", 16000, startMalgo},
		{fmt.Sprintf("audioqueue at the device's %.0f Hz", rate), rate, func(h heardFn) (func(), error) {
			q, err := startQueue(rate, int(rate/20), 3, h)
			if err != nil {
				return nil, err
			}
			return q.stop, nil
		}},
	}
	if dir := os.Getenv("SPEECH"); dir != "" {
		speech(dir, os.Getenv("OUT"), paths)
		return
	}
	for round := 0; round < 2; round++ {
		for _, p := range paths {
			var mu sync.Mutex
			var got []float32
			var stamps []float64
			var sizes []int
			stop, err := p.start(func(s []float32, at float64) {
				mu.Lock()
				got = append(got, s...)
				stamps = append(stamps, at)
				sizes = append(sizes, len(s))
				mu.Unlock()
			})
			if err != nil {
				fmt.Printf("\n== %s: could not start: %v\n", p.name, err)
				continue
			}
			time.Sleep(700 * time.Millisecond)
			began := time.Now()
			out, err := exec.Command("afplay", wav).CombinedOutput()
			played := time.Since(began)
			time.Sleep(700 * time.Millisecond)
			stop()
			mu.Lock()
			fmt.Printf("\n== round %d, %s: %d samples, played %.2f s %s %v\n", round+1, p.name, len(got), played.Seconds(), out, err)
			gaps(stamps, sizes)
			analyse(got, p.rate)
			mu.Unlock()
		}
	}
}

// speech plays every recording of speech in dir through each path, and
// keeps what each path heard in out, as 16-bit WAV at the path's rate,
// for the speech model to hear in the cloud.
func speech(dir, out string, paths []path) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
	for _, f := range files {
		for i, p := range paths {
			var mu sync.Mutex
			var got []float32
			stop, err := p.start(func(s []float32, _ float64) {
				mu.Lock()
				got = append(got, s...)
				mu.Unlock()
			})
			if err != nil {
				fmt.Printf("%s: %s could not start: %v\n", f, p.name, err)
				continue
			}
			time.Sleep(700 * time.Millisecond)
			if out, err := exec.Command("afplay", f).CombinedOutput(); err != nil {
				fmt.Printf("afplay %s: %v %s\n", f, err, out)
			}
			time.Sleep(700 * time.Millisecond)
			stop()
			mu.Lock()
			name := filepath.Join(out, fmt.Sprintf("%s-%d.wav", strings.TrimSuffix(filepath.Base(f), ".wav"), i+1))
			if err := writeMono(name, got, int(p.rate)); err != nil {
				panic(err)
			}
			fmt.Printf("%s: %s, %d samples\n", name, p.name, len(got))
			mu.Unlock()
		}
	}
}

func writeMono(path string, x []float32, rate int) error {
	data := make([]byte, 0, len(x)*2)
	for _, v := range x {
		data = binary.LittleEndian.AppendUint16(data, uint16(int16(math.Round(math.Max(-1, math.Min(1, float64(v)))*32767))))
	}
	h := make([]byte, 0, 44)
	h = append(h, "RIFF"...)
	h = binary.LittleEndian.AppendUint32(h, uint32(36+len(data)))
	h = append(h, "WAVEfmt "...)
	h = binary.LittleEndian.AppendUint32(h, 16)
	h = binary.LittleEndian.AppendUint16(h, 1)
	h = binary.LittleEndian.AppendUint16(h, 1)
	h = binary.LittleEndian.AppendUint32(h, uint32(rate))
	h = binary.LittleEndian.AppendUint32(h, uint32(rate*2))
	h = binary.LittleEndian.AppendUint16(h, 2)
	h = binary.LittleEndian.AppendUint16(h, 16)
	h = append(h, "data"...)
	h = binary.LittleEndian.AppendUint32(h, uint32(len(data)))
	return os.WriteFile(path, append(h, data...), 0o644)
}

type path struct {
	name  string
	rate  float64
	start func(heard heardFn) (func(), error)
}

func gaps(stamps []float64, sizes []int) {
	jumps := 0
	for i := 1; i < len(stamps); i++ {
		if stamps[i] >= 0 && stamps[i-1] >= 0 && math.Abs(stamps[i]-stamps[i-1]-float64(sizes[i-1])) > 1 {
			if jumps < 5 {
				fmt.Printf("  time stamp jump at buffer %d: %.0f -> %.0f, size %d\n", i, stamps[i-1], stamps[i], sizes[i-1])
			}
			jumps++
		}
	}
	fmt.Printf("  %d buffers, %d time stamp jumps\n", len(stamps), jumps)
}

func analyse(x []float32, fs float64) {
	onset := -1
	for i, v := range x {
		if math.Abs(float64(v)) > 0.02 {
			onset = i
			break
		}
	}
	if onset < 0 {
		peak := 0.0
		for _, v := range x {
			peak = math.Max(peak, math.Abs(float64(v)))
		}
		fmt.Printf("  no signal arrived, peak %.5f\n", peak)
		return
	}
	ref := amp * amp / 2
	for i, f := range tones {
		from := onset + int((float64(i)*segment+0.4)*fs)
		to := from + int(0.7*fs)
		if to > len(x) {
			fmt.Printf("  %5.0f Hz: recording too short\n", f)
			continue
		}
		w := x[from:to]
		total := 0.0
		for _, v := range w {
			total += float64(v) * float64(v)
		}
		total /= float64(len(w))
		heardAt := f
		for heardAt > fs/2 {
			heardAt = math.Abs(fs - heardAt)
		}
		a := tone(w, heardAt, fs)
		rest := math.Max(total-a*a/2, 1e-20)
		what := "the tone"
		if f > fs/2 {
			what = fmt.Sprintf("folded to %.0f Hz", heardAt)
		}
		fmt.Printf("  %5.0f Hz: %s %6.1f dB, all %6.1f dB, the rest %6.1f dB under the tone's level\n",
			f, what, db(a*a/2/ref), db(total/ref), -db(rest/ref))
	}
	// Continuity: the 1 kHz tone, sample by sample against a fitted sine,
	// shows a dropped or repeated stretch as a jump in phase.
	from := onset + int(0.1*fs)
	n := int(1.2 * fs)
	if from+n <= len(x) {
		w := x[from : from+n]
		worst := 0.0
		block := int(fs / 100)
		phase0 := phase(w[:block], 1000, fs, 0)
		for b := block; b+block <= len(w); b += block {
			ph := phase(w[b:b+block], 1000, fs, b)
			d := math.Remainder(ph-phase0, 2*math.Pi)
			worst = math.Max(worst, math.Abs(d))
		}
		fmt.Printf("  1 kHz tone: largest phase drift %.2f rad over 1.2 s (a lost or repeated sample moves it by %.2f)\n", worst, 2*math.Pi*1000/fs)
	}
}

func tone(w []float32, f, fs float64) float64 {
	re, im, sw := 0.0, 0.0, 0.0
	n := len(w)
	for i, v := range w {
		h := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n-1))
		re += float64(v) * h * math.Cos(2*math.Pi*f*float64(i)/fs)
		im += float64(v) * h * math.Sin(2*math.Pi*f*float64(i)/fs)
		sw += h
	}
	return 2 * math.Hypot(re, im) / sw
}

func phase(w []float32, f, fs float64, offset int) float64 {
	re, im := 0.0, 0.0
	for i, v := range w {
		t := float64(i + offset)
		re += float64(v) * math.Cos(2*math.Pi*f*t/fs)
		im += float64(v) * math.Sin(2*math.Pi*f*t/fs)
	}
	return math.Atan2(im, re)
}

func db(p float64) float64 { return 10 * math.Log10(p+1e-20) }

func writeWav(path string) error {
	n := int((lead*2 + segment*float64(len(tones))) * playRate)
	data := make([]byte, 0, n*4)
	for i := range n {
		t := float64(i)/playRate - lead
		v := 0.0
		if t >= 0 {
			if k := int(t / segment); k < len(tones) {
				in := t - float64(k)*segment
				// 5 ms ramps, so a switch is no click.
				g := math.Min(1, math.Min(in, segment-in)/0.005)
				v = amp * g * math.Sin(2*math.Pi*tones[k]*t)
			}
		}
		s := int16(math.Round(v * 32767))
		data = binary.LittleEndian.AppendUint16(data, uint16(s))
		data = binary.LittleEndian.AppendUint16(data, uint16(s))
	}
	h := make([]byte, 0, 44)
	h = append(h, "RIFF"...)
	h = binary.LittleEndian.AppendUint32(h, uint32(36+len(data)))
	h = append(h, "WAVEfmt "...)
	h = binary.LittleEndian.AppendUint32(h, 16)
	h = binary.LittleEndian.AppendUint16(h, 1)
	h = binary.LittleEndian.AppendUint16(h, 2)
	h = binary.LittleEndian.AppendUint32(h, playRate)
	h = binary.LittleEndian.AppendUint32(h, playRate*4)
	h = binary.LittleEndian.AppendUint16(h, 4)
	h = binary.LittleEndian.AppendUint16(h, 16)
	h = append(h, "data"...)
	h = binary.LittleEndian.AppendUint32(h, uint32(len(data)))
	return os.WriteFile(path, append(h, data...), 0o644)
}

// startMalgo records the way FrameFairy's systemMicrophone does.
func startMalgo(heard heardFn) (func(), error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, err
	}
	config := malgo.DefaultDeviceConfig(malgo.Capture)
	config.Capture.Format = malgo.FormatF32
	config.Capture.Channels = 1
	config.SampleRate = 16000
	dev, err := malgo.InitDevice(ctx.Context, config, malgo.DeviceCallbacks{
		Data: func(_, in []byte, frames uint32) {
			samples := make([]float32, min(int(frames), len(in)/4))
			for i := range samples {
				samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(in[i*4:]))
			}
			heard(samples, -1)
		},
	})
	if err != nil {
		_ = ctx.Uninit()
		ctx.Free()
		return nil, err
	}
	if err := dev.Start(); err != nil {
		dev.Uninit()
		_ = ctx.Uninit()
		ctx.Free()
		return nil, err
	}
	return func() {
		dev.Uninit()
		_ = ctx.Uninit()
		ctx.Free()
	}, nil
}
