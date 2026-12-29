package audio

import (
	"bytes"
	"math"
	"math/rand/v2"
	"path/filepath"
	"testing"
	"time"
)

func TestAutomixGrid(t *testing.T) {
	for _, tempo := range []float64{40, 70, 95, 120, 125, 128, 140, 180, 220} {
		pcm := make([]float32, Rate*48)
		for i := 0; ; i++ {
			at := 2*Rate + int(math.Round(float64(i)*60*Rate/tempo))
			if at >= 45*Rate {
				break
			}
			for j := range 240 {
				pcm[at+j] = 0.7
			}
		}
		pts, err := MeasureMix(t.Context(), bytes.NewReader(wavOf(Rate, 1, pcm)), true)
		if err != nil || pts.First != 2*time.Second || pts.Last > 45*time.Second+10*time.Millisecond || pts.Confidence < 0.55 || math.Abs(pts.BPM-tempo) > 0.1 {
			t.Errorf("%g BPM: %+v, %v", tempo, pts, err)
		}
	}
}

func TestAutomixRejectsNoise(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 21))
	var meter mixMeter
	meter.fft.init()
	pcm := make([]float32, Rate)
	for range 45 {
		for i := range pcm {
			pcm[i] = rng.Float32() - 0.5
		}
		meter.write(pcm)
	}
	if p := meter.points(45*time.Second, 0, 45*time.Second); p.Confidence >= 0.2 {
		t.Fatalf("detected a beat in white noise: %+v", p)
	}
}

func TestAutomixPlans(t *testing.T) {
	a := MixPoints{Length: 180 * time.Second, Last: 178 * time.Second, BPM: 120, Confidence: 1}
	b := MixPoints{Length: 200 * time.Second, First: 2 * time.Second, BPM: 128, Confidence: 1}
	v := Vocals{Known: true}
	plan := func() MixPlan { return PlanMix(a, b, v, v, 1, 6*time.Second, 8, false) }
	if p := plan(); p.Mode != Matched || p.At != 162*time.Second || p.Duration != 16*time.Second || p.Start < 2*time.Second {
		t.Fatal(p)
	}
	a.Last = a.Length
	if at, span := cleanLoop(a, v, true); at+span >= a.Length {
		t.Fatal("no room for the final render block")
	}
	a.Last = 178 * time.Second
	a.BPM, b.BPM = 95, 125
	if p := plan(); p.Mode != LoopMix || p.OutLoop != 4*a.bar() || p.InLoop != 4*b.bar() || p.GlideBars < 12 {
		t.Fatal(p)
	}
	v.Known = false
	if p := plan(); p.Mode != OnBeat {
		t.Fatal(p)
	}
	a.BPM, b.BPM = 70, 140
	if p := plan(); p.Mode != Matched || p.NextBPM != 70 {
		t.Fatal(p)
	}
	a.KeyConfidence, b.KeyConfidence, b.Key = 1, 1, 2
	if p := plan(); p.Bars != 2 || p.Shift != 0 {
		t.Fatal(p)
	}
	if p := PlanMix(a, b, v, v, 1, 6*time.Second, 8, true); p.Shift != 2 {
		t.Fatal(p)
	}
	a.Confidence, b.Confidence = 0, 0
	if p := plan(); p.Mode != Fade || p.Start != 2*time.Second || p.At != 172*time.Second {
		t.Fatal(p)
	}
}

func TestAutomixScheduledHandoff(t *testing.T) {
	e, dev, _ := newTestEngine(t)
	if err := e.Load(cuesFront, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	e.Preload(speech)
	buffered(t, e, 0, ringFrames/2)
	buffered(t, e, 1, ringFrames/2)
	p := MixPlan{At: duration(20*quantum + 1), Speed: 1, Duration: time.Second, Mode: Matched, BPM: 120, NextBPM: 128, Shift: 1}
	fired := make(chan struct{})
	cancel := e.ScheduleMix(cuesFront, speech, p, func() { close(fired) })
	if cancel == nil {
		t.Fatal("could not schedule")
	}
	dev.play(t, 20*quantum)
	if e.Fading() {
		t.Fatal("early start")
	}
	e.Pause()
	dev.play(t, 10*quantum)
	if e.Fading() {
		t.Fatal("started while paused")
	}
	e.Play()
	dev.play(t, 2*quantum)
	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Fatal("missing transition event")
	}
	if !cancel() || !e.Fading() {
		t.Fatal("missing fade")
	}
	e.Seek(0)
	if e.Fading() {
		t.Fatal("seek kept the old deck")
	}
}

func TestAutomixLoopReturnsToOriginalClock(t *testing.T) {
	for _, ch := range []int{2, 6} {
		r := newRing(0, ch)
		const n = 6000
		pcm := make([]float32, (n+200)*ch)
		for i := range pcm {
			pcm[i] = float32(i)
		}
		r.writeFrom(pcm, nil)
		r.loop = newLoop(n, ch, 4)
		dst := make([]float32, (4*n+200)*ch)
		if got := r.readTo(dst); got != 4*n+200 || r.trackFrame(r.virtualRead()) != n+200 || dst[4*n*ch] != pcm[n*ch] || dst[n*ch] != pcm[(n-1)*ch] {
			t.Fatalf("loop returned %d frames, position %d", got, r.virtualRead())
		}
	}
}

func TestAutomixTempoBridge(t *testing.T) {
	for _, speed := range []float64{1, 1.25} {
		e, dev, _ := newTestEngine(t)
		wav := filepath.Join(t.TempDir(), "clock.wav")
		if err := writeWAV(wav, sine(440, 18)); err != nil {
			t.Fatal(err)
		}
		e.Load(wav, Cue{Autoplay: true, Speed: speed})
		e.Preload(wav)
		buffered(t, e, 0, ringFrames/2)
		buffered(t, e, 1, ringFrames/2)
		a := MixPoints{BPM: 95, Confidence: 1, Length: 100 * time.Second, Last: 100 * time.Second}
		b := MixPoints{BPM: 125, Confidence: 1, Length: 100 * time.Second}
		v := Vocals{Known: true}
		p := PlanMix(a, b, v, v, speed, 6*time.Second, 8, false)
		p.At = 100 * time.Millisecond
		if p.Mode != LoopMix || e.ScheduleMix(wav, wav, p, func() {}) == nil {
			t.Fatal(p)
		}
		dev.play(t, int(frames(p.Duration+time.Duration(float64(p.At)/speed)+time.Second)))
		want := p.InLoop + time.Duration(speed*float64(time.Second))
		if delta := (e.Position() - want).Abs(); delta > 25*time.Millisecond {
			t.Fatalf("speed %g: loop exited at %v, want %v", speed, e.Position(), want)
		}
	}
}
