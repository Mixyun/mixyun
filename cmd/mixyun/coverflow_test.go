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

const flowTestStep = time.Second / 30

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
		now = now.Add(flowTestStep)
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
	m.step(now.Add(flowTestStep), true, false, 0)
	slow := m.phase
	m.step(now.Add(2*flowTestStep), true, false, 1)
	if slow <= 0 || m.phase-slow <= slow || m.pulse != 1 || m.swell <= 0 || m.swell >= 1 {
		t.Fatalf("no acceleration: %+v", m)
	}
	last := m.phase
	for i := 3; i < 40; i++ {
		speed := m.speed
		m.step(now.Add(time.Duration(i)*flowTestStep), false, false, 0)
		if m.speed > speed || m.phase < last || i == 3 && (m.phase == last || m.speed >= 1 || m.speed == 0) {
			t.Fatalf("pause at step %d: %+v", i, m)
		}
		last = m.phase
	}
	if m.step(now.Add(2*time.Second), false, false, 0) || m.phase != last || m.pulse != 0 || m.swell != 0 {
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
	a := extractFlowPalette(flowCover())
	b := extractFlowPalette(solidWhiteCover(24))
	var state backdropState
	state.setCover("a", a, now, false)
	state.setCover("b", b, now, false)
	state.blend(now.Add(coverFade/2), false)
	mid := state.shown
	if mid == *a || mid == *b {
		t.Fatal("missing intermediate colours")
	}
	state.setCover("c", a, now.Add(coverFade/2), false)
	state.blend(now.Add(coverFade/2), false)
	if state.shown != mid {
		t.Fatal("second skip jumped back to a previous cover")
	}
	state.blend(now.Add(coverFade), true)
	if state.shown != *a || !state.fadeAt.IsZero() {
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

// Two sleeves with the same colours and quadrant means but different
// placement of small lights should produce different moving backgrounds.
func TestCoverFlowLocalHighlights(t *testing.T) {
	render := func(offset int) *image.RGBA {
		src := image.NewRGBA(image.Rect(0, 0, 96, 96))
		for y := range 96 {
			for x := range 96 {
				c := color.RGBA{10, 21, 65, 255}
				if (x%48-offset)*(x%48-offset)+(y%48-24)*(y%48-24) < 100 {
					c = color.RGBA{255, 94, 26, 255}
				}
				src.SetRGBA(x, y, c)
			}
		}
		pal := extractFlowPalette(blurBackdrop(src).(*image.RGBA))
		img := image.NewRGBA(image.Rect(0, 0, flowSize, flowSize))
		drawFlow(img, pal, 0.4, 0)
		return img
	}
	a, b := render(12), render(36)
	var warm, cool, changed int
	for i := 0; i < len(a.Pix); i += 4 {
		r, blue := int(a.Pix[i]), int(a.Pix[i+2])
		if r-blue > 40 {
			warm++
		}
		if blue-r > 40 {
			cool++
		}
		if r-int(b.Pix[i]) > 40 {
			changed++
		}
	}
	if warm == 0 || cool == 0 || changed == 0 {
		t.Fatalf("lost local light: %d warm, %d cool, %d changed", warm, cool, changed)
	}
}

func TestCoverFlowNeutralSleeve(t *testing.T) {
	pal := extractFlowPalette(solidWhiteCover(1))
	frame := image.NewRGBA(image.Rect(0, 0, flowSize, flowSize))
	drawFlow(frame, pal, 0, 0)
	first := bytes.Clone(frame.Pix)
	drawFlow(frame, pal, 1, 0)
	if bytes.Equal(first, frame.Pix) {
		t.Fatal("flat sleeve showed no movement")
	}
	for i := 0; i < len(frame.Pix); i += 4 {
		if frame.Pix[i] != frame.Pix[i+1] || frame.Pix[i] != frame.Pix[i+2] || frame.Pix[i+3] != 255 {
			t.Fatal("introduced a tint or transparency")
		}
	}
}

func TestCoverFlowStageContrast(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	for _, c := range []color.RGBA{{255, 255, 255, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {200, 100, 40, 255}, {255, 0, 255, 255}, {8, 19, 49, 255}} {
		img.SetRGBA(0, 0, c)
		p := extractFlowPalette(img)
		for _, st := range lyricStyles {
			veil := p.stageVeil(st.scrim)
			for _, v := range p.colors {
				base := color.NRGBA{R: uint8(v.r + 0.5), G: uint8(v.g + 0.5), B: uint8(v.b + 0.5), A: 255}
				ground := over(color.NRGBA{A: uint8(255 * veil)}, base)
				if got := contrast(over(nrgba(stageDim), ground), ground); got < 4.5 {
					t.Fatalf("%s: dim text on %v under %.2f veil: %.2f:1", st.id, c, veil, got)
				}
			}
		}
	}
}

func BenchmarkCoverFlow(b *testing.B) {
	pal := extractFlowPalette(flowCover())
	img := image.NewRGBA(image.Rect(0, 0, flowSize, flowSize))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		drawFlow(img, pal, float64(i)/180, 0.25)
	}
}

func TestBackdropRateSetting(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/settings/appearance")
	const label = "Background frame rate (FPS)"
	if !tt.HasText(label) {
		t.Fatal("missing background frame rate in Appearance")
	}
	for _, tc := range []struct {
		value string
		want  int
	}{{"280", 280}, {"1001", 280}, {"37", 37}, {"", 0}} {
		for i := 0; i < 300 && !tt.Focused(label); i++ {
			tt.Key(0, ui.KeyTab)
		}
		if !tt.Focused(label) {
			t.Fatal("background frame rate field unreachable")
		}
		tt.Key(0, ui.KeyEnd)
		for range 5 {
			tt.Key(0, ui.KeyBackspace)
		}
		if tc.value != "" {
			tt.Type(tc.value)
		}
		if tc.value == "37" {
			tt.Key(0, ui.KeyTab)
		} else {
			tt.Key(0, ui.KeyEnter)
		}
		s.drain()
		tt.Frame()

		if got := s.svc.Preferences.Get().CoverBackdropFPS; got != tc.want {
			t.Fatalf("input %q saved %d, want %d", tc.value, got, tc.want)
		}
	}
}

func TestCoverFlowDisplayPacing(t *testing.T) {
	s := newTestShell(t)
	img := flowCover()
	art := []media.Image{{URL: "test", Width: 96}}
	s.art.m[artKey{url: "test", px: backdropPixels, backdrop: true}] = &artEntry{bmp: ui.NewBitmap(img), palette: extractFlowPalette(img)}
	tt := ui.NewTester(func() { s.usePlayback(ui.Current()); s.flowBackdrop(art, pageBackdrop, 0) }, 160, 100)
	defer tt.Close()
	tt.Frame()
	s.playback.Playing.Set(true)
	tt.Frame()
	// At the default, every display frame should produce a fresh bitmap.
	b := &s.backdrop
	for range 6 {
		prev := b.painted
		tt.Frame()
		if !b.painted.After(prev) || !b.due.IsZero() {
			t.Fatal("default skipped a display refresh")
		}
	}
	// 100 test frames at 16 ms correspond to 40 updates at 25 fps.
	s.set.CoverBackdropFPS = 25
	tt.Frame()
	updates := 0
	for range 100 {
		prev := b.painted
		tt.Frame()
		if b.painted.After(prev) {
			updates++
		}
	}
	if updates != 40 {
		t.Fatalf("25 fps in 1.6s: got %d updates", updates)
	}
	s.set.CoverBackdropFPS = 0
	tt.Advance(60 * time.Millisecond)
	prev := b.painted
	tt.Frame()
	if !b.painted.After(prev) || !b.due.IsZero() {
		t.Fatal("could not return to display pacing")
	}
}
