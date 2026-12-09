// An experiment, removed before the pull request merges: the speech
// model hears every recording named, each in one go, and prints what it
// heard, so the recordings of experiments/mic can be compared.
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

func main() {
	dir := os.Args[1]
	config := sherpa.OfflineRecognizerConfig{}
	config.FeatConfig.SampleRate = 16000
	config.FeatConfig.FeatureDim = 80
	config.ModelConfig.Transducer.Encoder = filepath.Join(dir, "encoder.int8.onnx")
	config.ModelConfig.Transducer.Decoder = filepath.Join(dir, "decoder.int8.onnx")
	config.ModelConfig.Transducer.Joiner = filepath.Join(dir, "joiner.int8.onnx")
	config.ModelConfig.Tokens = filepath.Join(dir, "tokens.txt")
	config.ModelConfig.ModelType = "nemo_transducer"
	config.ModelConfig.NumThreads = 4
	config.ModelConfig.Provider = "cpu"
	config.DecodingMethod = "greedy_search"
	r := sherpa.NewOfflineRecognizer(&config)
	for _, f := range os.Args[2:] {
		x, rate := read(f)
		if rate != 16000 {
			x = resample(x, rate, 16000)
		}
		s := sherpa.NewOfflineStream(r)
		s.AcceptWaveform(16000, x)
		r.Decode(s)
		fmt.Printf("%s\t%s\n", filepath.Base(f), s.GetResult().Text)
		sherpa.DeleteOfflineStream(s)
	}
}

func read(f string) ([]float32, int) {
	b, err := os.ReadFile(f)
	if err != nil {
		panic(err)
	}
	// Walk the chunks for fmt and data.
	rate, ch, bits := 0, 1, 16
	var data []byte
	for i := 12; i+8 <= len(b); {
		id := string(b[i : i+4])
		n := int(binary.LittleEndian.Uint32(b[i+4:]))
		body := b[i+8 : min(i+8+n, len(b))]
		switch id {
		case "fmt ":
			ch = int(binary.LittleEndian.Uint16(body[2:]))
			rate = int(binary.LittleEndian.Uint32(body[4:]))
			bits = int(binary.LittleEndian.Uint16(body[14:]))
		case "data":
			data = body
		}
		i += 8 + n + n%2
	}
	if bits != 16 {
		panic(fmt.Sprintf("%s: %d bits", f, bits))
	}
	frames := len(data) / 2 / ch
	x := make([]float32, frames)
	for i := range frames {
		sum := 0.0
		for c := range ch {
			sum += float64(int16(binary.LittleEndian.Uint16(data[(i*ch+c)*2:]))) / 32768
		}
		x[i] = float32(sum / float64(ch))
	}
	return x, rate
}

// resample is a windowed-sinc resampler, cut at 0.45 of the lower rate.
func resample(x []float32, from, to int) []float32 {
	ratio := float64(to) / float64(from)
	cut := 0.45 * math.Min(1, ratio)
	const half = 64
	n := int(float64(len(x)) * ratio)
	y := make([]float32, n)
	for i := range n {
		t := float64(i) / ratio
		c := int(t)
		sum := 0.0
		for k := c - int(half/math.Min(1, ratio)); k <= c+int(half/math.Min(1, ratio)); k++ {
			if k < 0 || k >= len(x) {
				continue
			}
			d := t - float64(k)
			w := d * cut * 2
			s := 2 * cut
			if d != 0 {
				s = math.Sin(math.Pi*w) / (math.Pi * d)
			}
			win := 0.5 + 0.5*math.Cos(math.Pi*d*math.Min(1, ratio)/half)
			if math.Abs(d*math.Min(1, ratio)) > half {
				win = 0
			}
			sum += float64(x[k]) * s * win
		}
		y[i] = float32(sum)
	}
	return y
}
