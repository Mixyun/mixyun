package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"testing"
	"time"
)

func TestFileAnalysisFormats(t *testing.T) {
	for _, path := range []string{flacStereo, flacMono24, flacSurround, oggOpus, oggVorbis, mp3Tone, aacProgressive, aacMono48, surroundAC3, surroundEAC3, cuesFront, monoStream} {
		t.Run(path, func(t *testing.T) {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			f, err := Inspect(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			a, err := AnalyseFile(t.Context(), bytes.NewReader(b), 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if f.Duration > 0 && math.Abs((a.Format.Duration-f.Duration).Seconds()) > 0.01 {
				t.Errorf("duration %v, want %v", a.Format.Duration, f.Duration)
			}
			f.Duration = a.Format.Duration
			if a.Format != f || len(a.Columns) == 0 || math.IsInf(a.PeakDB, 0) {
				t.Errorf("%+v, want %+v, peak %v", a.Format, f, a.PeakDB)
			}
		})
	}
}

func TestFileAnalysisNativeStereo(t *testing.T) {
	const rate = 96000
	pcm := make([]float32, rate*2)
	for i := range rate {
		x := float32(0.5 * math.Sin(2*math.Pi*30000*float64(i)/rate))
		pcm[2*i], pcm[2*i+1] = x, -x
	}
	a, err := AnalyseFile(t.Context(), bytes.NewReader(wavOf(rate, 2, pcm)), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if a.Format.SampleRate != rate || a.Frames != rate || !a.HasCorrelation || a.Correlation > -0.9999 || math.Abs(a.PeakDB+6.02) > 0.01 || math.Abs(a.RMSDB+9.03) > 0.01 || a.CutoffHz != 0 {
		t.Fatalf("rate %d frames %d correlation %v peak %v rms %v cutoff %v", a.Format.SampleRate, a.Frames, a.Correlation, a.PeakDB, a.RMSDB, a.CutoffHz)
	}
	c := a.Columns[5]
	if c.Spectrum[320] < 238 || c.Spectrum[100] > 40 || c.Wave[0].Min > -0.49 || c.Wave[1].Max < 0.49 {
		t.Fatal("lost anti-phase 30 kHz signal")
	}
}

func TestFileAnalysisLoudnessAndRange(t *testing.T) {
	for _, rate := range []int{44100, 48000, 96000} {
		pcm := make([]float32, rate*3)
		for i := range rate {
			pcm[rate+i] = float32(0.1 * math.Sin(2*math.Pi*1000*float64(i)/float64(rate)))
		}
		data := wavOf(rate, 1, pcm)
		a, err := AnalyseFile(t.Context(), bytes.NewReader(data), time.Second, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if !a.HasLoudness || math.Abs(a.IntegratedLUFS+23.0) > 0.1 || a.Frames != int64(rate) || a.HasCorrelation {
			t.Errorf("mono %d: %.2f LUFS, %d frames", rate, a.IntegratedLUFS, a.Frames)
		}
		a, err = AnalyseFile(t.Context(), bytes.NewReader(data), 0, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if a.HasLoudness || a.CutoffHz != 0 || !math.IsInf(a.RMSDB, -1) || a.LowByteZero {
			t.Error("silence reported as signal")
		}
	}
}

func TestFileAnalysisCutoff(t *testing.T) {
	const rate = 48000
	var power [analysisHop]float64
	for i := range power {
		if i*rate/analysisFFT < 16000 {
			power[i] = 1
		}
	}
	if v := highCutoff(power, rate); math.Abs(float64(v-16000)) > 200 {
		t.Errorf("16 kHz cutoff: %d", v)
	}
	for i := range power {
		power[i] = 1
	}
	if v := highCutoff(power, rate); v != 0 {
		t.Errorf("full band: %d", v)
	}
}

func TestFileAnalysisBounded(t *testing.T) {
	a := newFileMeter(Format{Channels: 1, SampleRate: 48000})
	samples := make([]float32, analysisHop)
	for i := range 2*analysisWidth + 1 {
		samples[0] = float32(i%11) / 10
		a.write(samples, 1)
	}
	r := a.finish()
	if len(r.Columns) != analysisWidth/2+1 || r.FramesPerColumn != 4*analysisHop || r.Columns[0].Wave[0].Max != 0.3 || r.Columns[2].Wave[0].Max != 1 {
		t.Fatalf("compaction: %d columns, %d frames per column", len(r.Columns), r.FramesPerColumn)
	}
}

func TestFileAnalysisLowByte(t *testing.T) {
	const rate = 44100
	data := append(wavOf(rate, 1, nil), make([]byte, 3*rate)...)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	binary.LittleEndian.PutUint32(data[28:], rate*3)
	binary.LittleEndian.PutUint16(data[32:], 3)
	binary.LittleEndian.PutUint16(data[34:], 24)
	binary.LittleEndian.PutUint32(data[40:], rate*3)
	data[46] = 64
	for _, b := range []byte{0, 1} {
		data[len(data)-3] = b
		a, err := AnalyseFile(t.Context(), bytes.NewReader(data), 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if a.LowByteZero != (b == 0) {
			t.Errorf("last byte %d: %v", b, a.LowByteZero)
		}
	}
}

func TestFileAnalysisCancelAndEmpty(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := AnalyseFile(ctx, nil, 0, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := AnalyseFile(t.Context(), bytes.NewReader(wavOf(44100, 1, nil)), 0, 0); err == nil {
		t.Fatal("empty file succeeded")
	}
}

// Send an actual band-limited signal through the WAV decoder, window and
// transform: a regularly spaced set of equal-power bins ending at 16 kHz.
func TestFileAnalysisFilteredPCM(t *testing.T) {
	const rate = 48000
	var block [analysisFFT]float32
	for bin := 1; bin*rate < 16000*analysisFFT; bin++ {
		phase := math.Pi * float64(bin*bin) / 683
		for i := range block {
			block[i] += float32(0.01 * math.Cos(2*math.Pi*float64(bin*i)/analysisFFT+phase))
		}
	}
	pcm := make([]float32, rate*2)
	for i := range pcm {
		pcm[i] = block[i%analysisFFT]
	}
	a, err := AnalyseFile(t.Context(), bytes.NewReader(wavOf(rate, 1, pcm)), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(a.CutoffHz-16000)) > 200 {
		t.Errorf("band-limited WAV: %d", a.CutoffHz)
	}
}

func TestFileAnalysisMP3Range(t *testing.T) {
	b, err := os.ReadFile(mp3Tone)
	if err != nil {
		t.Fatal(err)
	}
	a, err := AnalyseFile(t.Context(), bytes.NewReader(b), 100*time.Millisecond, 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if a.Frames != 4410 || a.Format.Channels != 1 || a.Format.SampleRate != 22050 || a.HasCorrelation || math.IsInf(a.PeakDB, 0) {
		t.Fatalf("%+v, %d frames, peak %.2f", a.Format, a.Frames, a.PeakDB)
	}
}

// Check the packed stereo FFT against individual DFT bins, including
// the first and last bins and both sides of every quarter turn.
func TestFileAnalysisFFT(t *testing.T) {
	var f spectrumFFT
	f.init()
	var l, r [analysisFFT]float32
	for i := range l {
		l[i] = float32((i*17)%29) / 29
		r[i] = float32((i*13)%53) / 53
	}
	var got [analysisHop]float64
	f.add(&got, &l, &r)
	for _, k := range []int{0, 1, 39, 255, 256, 257, 511, 512, 513, 767, 768, 769, 1023} {
		var want float64
		for _, samples := range []*[analysisFFT]float32{&l, &r} {
			var re, im float64
			for i, v := range samples {
				s, c := math.Sincos(2 * math.Pi * float64(i*k) / analysisFFT)
				re += float64(v) * f.window[i] * c
				im -= float64(v) * f.window[i] * s
			}
			want = max(want, re*re+im*im)
		}
		if k == 0 {
			want /= 4
		}
		if math.Abs(got[k]-want) > 1e-12 {
			t.Fatalf("bin %d: got %g want %g", k, got[k], want)
		}
	}
}
