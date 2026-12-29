package main

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
)

func TestBassDetector(t *testing.T) {
	// Exercise the actual mix and spectrum, including its smoothing and
	// silent (-Inf) bins, without an audio device or external recording.
	tap := audio.NewTap()
	var d bassDetector
	now := time.Unix(20, 0)
	sample := func(hz, amplitude float64) float64 {
		var buf [audio.FFTSize * 2]float32
		for i := range audio.FFTSize {
			v := float32(amplitude * math.Cos(2*math.Pi*hz*(float64(i)-128)/48000))
			buf[2*i], buf[2*i+1] = v, v
		}
		tap.Write(buf[:])
		var a audio.Analysis
		tap.Analyse(&a)
		now = now.Add(flowFrame)
		return d.attack(now, &a)
	}
	for range 20 {
		if sample(0, 0) != 0 || sample(6000, 0.8) != 0 {
			t.Fatal("treble or silence triggered a kick")
		}
	}
	if got := sample(80, 0.6); got < 0.5 {
		t.Fatalf("missed bass attack: %f", got)
	}
	for range 45 {
		if got := sample(80, 0.6); got != 0 {
			t.Fatalf("sustained bass kept triggering: %f", got)
		}
	}
	for range 30 {
		sample(0, 0)
	}
	if sample(80, 0.6) == 0 {
		t.Fatal("missed next beat")
	}
}

func TestFlowMotion(t *testing.T) {
	var m flowMotion
	now := time.Unix(20, 0)
	m.step(now, true, false, 0)
	m.step(now.Add(flowFrame), true, false, 0)
	slow := m.phase
	m.step(now.Add(2*flowFrame), true, false, 1)
	if slow <= 0 || m.phase-slow <= slow || m.pulse != 1 {
		t.Fatalf("no acceleration: %+v", m)
	}
	last := m.phase
	for i := 3; i < 40; i++ {
		speed := m.speed
		m.step(now.Add(time.Duration(i)*flowFrame), false, false, 0)
		if m.speed > speed || m.phase < last || i == 3 && (m.phase == last || m.speed >= 1 || m.speed == 0) {
			t.Fatalf("pause at step %d: %+v", i, m)
		}
		last = m.phase
	}
	if m.step(now.Add(2*time.Second), false, false, 0) || m.phase != last || m.pulse != 0 {
		t.Fatal("pause didn't settle")
	}
	if m.step(now.Add(3*time.Second), true, true, 1) || m.phase != last {
		t.Fatal("static mode moved")
	}
}

func flowCover() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 48, 48))
	colors := [4]color.RGBA{{215, 45, 67, 255}, {23, 32, 180, 255}, {155, 46, 220, 255}, {235, 151, 34, 255}}
	for y := range 48 {
		for x := range 48 {
			img.SetRGBA(x, y, colors[2*(y/24)+x/24])
		}
	}
	return img
}

func TestCoverFlowRetarget(t *testing.T) {
	now := time.Unix(1, 0)
	a := *extractFlowPalette(flowCover())
	b := *extractFlowPalette(solidWhiteCover(24))
	var state backdropState
	state.setCover("a", a, now, false)
	state.setCover("b", b, now, false)
	state.blend(now.Add(coverFade/2), false)
	mid := state.shown
	if mid == a || mid == b {
		t.Fatal("missing intermediate colours")
	}
	state.setCover("c", a, now.Add(coverFade/2), false)
	state.blend(now.Add(coverFade/2), false)
	if state.shown != mid {
		t.Fatal("second skip jumped back to a previous cover")
	}
	state.blend(now.Add(coverFade), true)
	if state.shown != a || !state.fadeAt.IsZero() {
		t.Fatal("power saver did not settle an active fade")
	}
}

func TestCoverFlowPlayback(t *testing.T) {
	s := newTestShell(t)
	s.set.ShowSpectrum = false
	img := flowCover()
	art := []media.Image{{URL: "test", Width: 96}}
	s.art.m[artKey{url: "test", px: backdropPixels, backdrop: true}] = &artEntry{bmp: ui.NewBitmap(img), palette: extractFlowPalette(img)}
	tt := ui.NewTester(func() {
		s.usePlayback(ui.Current())
		s.flowBackdrop(art, pageBackdrop, 0)
	}, 160, 100)
	defer tt.Close()
	tt.Frame()
	m := s.playback
	b := &s.backdrop
	m.Playing.Set(true)
	tt.Frame()
	frame := bytes.Clone(tt.Image().Pix)
	tt.Advance(time.Second)
	if b.motion.phase == 0 || bytes.Equal(frame, tt.Image().Pix) {
		t.Fatal("no drift with spectrum hidden")
	}
	for _, tc := range []struct {
		name string
		set  func(bool)
	}{
		{"pause", func(on bool) { m.Playing.Set(!on) }},
		{"buffer", func(on bool) { m.Buffering.Set(on) }},
		{"waiting", func(on bool) { m.Waiting.Set(on) }},
		{"power saver", func(on bool) { b.power.Set(on) }},
		{"reduce motion", func(on bool) { tt.SetReduceMotion(on) }},
		{"hidden", func(on bool) { tt.SetWindowHidden(on) }},
	} {
		tc.set(true)
		tt.Frame()
		if tc.name == "power saver" || tc.name == "reduce motion" {
			at := b.painted
			tt.Advance(150 * time.Millisecond)
			if b.painted != at {
				t.Fatalf("%s continued after system preference changed", tc.name)
			}
		}
		tt.Advance(1200 * time.Millisecond)
		at := b.painted
		tt.Advance(time.Second)
		if b.painted != at {
			t.Fatalf("%s still renders", tc.name)
		}
		tc.set(false)
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
		if b.painted == at {
			t.Fatalf("%s did not resume", tc.name)
		}
	}
}
