package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// volumeNear is whether the player plays unmuted at the volume v.
func volumeNear(v float64) func(player.State) bool {
	return func(st player.State) bool { return !st.Muted && math.Abs(st.Volume-v) < 1e-9 }
}

// Hold the pointer inside the track so no hover or press change can
// repaint the knob on behalf of a volume change.
func TestFloatingVolumeDragRepaints(t *testing.T) {
	s := &shell{}
	s.lk.floating = true
	s.lk.accent = style.RGB(60, 120, 240)
	level := ui.NewSignal(0.0)
	tt := ui.NewTester(func() {
		s.volumeSlider(level).Style(style.Width(108))
	}, 108, 20)
	tt.Frame()
	p := ui.Point{X: 14, Y: 10}
	tt.Press(p, 0)
	prev := tt.Image()
	for _, x := range []float32{34, 54, 74, 94} {
		p.X = x
		tt.MoveTo(p)
		if got, want := level.Peek(), float64((x-4)/100); got != want {
			t.Fatalf("drag to %v set volume to %v, want %v", x, got, want)
		}
		next := tt.Image()
		if differ(prev, next) == 0 {
			t.Errorf("volume reached %.0f%% but the knob stayed put", level.Peek()*100)
		}
		prev = next
	}
	tt.Release(p)
}

func TestVolumeDragWhileMuted(t *testing.T) {
	s := playingAt(t)
	s.set.Layout = settings.LayoutBlend
	wear(s, "material", nil)
	s.p.ToggleMute()
	s.settle(t, func(st player.State) bool { return st.Muted })
	tt := tester(t, s)
	flush := func() {
		t.Helper()
		if err := s.p.WaitPending(t.Context()); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	r, ok := tt.Find("Volume")
	if !ok {
		t.Fatal("no volume slider")
	}
	p := r.Center()
	tt.Press(p, 0)
	flush()
	if !volumeNear(0.5)(s.p.State()) {
		t.Fatal("pressing the middle of the slider did not unmute at half volume")
	}
	// A delayed player update must not move the knob under the pointer.
	s.p.SetVolume(0.25)
	flush()
	if slider, ok := tt.AccessNamed("Volume"); !ok || slider.Now != 0.5 {
		t.Errorf("volume during drag = %v, want 0.5", slider.Now)
	}
	p.X = r.X + r.W
	tt.MoveTo(p)
	flush()
	if !volumeNear(1)(s.p.State()) {
		t.Fatal("the slider lost the drag after unmuting")
	}
	tt.Release(p)
	s.p.SetVolume(0.75)
	flush()
	if slider, ok := tt.AccessNamed("Volume"); !ok || slider.Now != 0.75 {
		t.Errorf("volume after release = %v, want 0.75", slider.Now)
	}
}

// TestVolumeWheel turns the volume with the wheel over the player bar's
// volume: a notch at a time, and a touchpad once it scrolled far enough.
// Turning it down leaves a muted player muted; turning it up unmutes it, a
// step above where it was.
func TestVolumeWheel(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.p.SetVolume(0.5)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.5 })
	tt := tester(t, s)
	r, ok := tt.Find("Volume")
	if !ok {
		t.Fatalf("no volume slider in the player bar: %q", tt.Texts())
	}
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.Wheel(p, 0, -100, false, 0)
	s.settle(t, volumeNear(0.55))
	tt.Wheel(p, 0, 100, false, 0)
	tt.Wheel(p, 0, 100, false, 0)
	s.settle(t, volumeNear(0.45))
	tt.Scroll(p, 0, volumeScroll*0.6)
	tt.Scroll(p, 0, volumeScroll*0.6)
	s.settle(t, volumeNear(0.4))

	s.p.ToggleMute()
	s.settle(t, func(st player.State) bool { return st.Muted })
	tt.Frame()
	tt.Wheel(p, 0, 100, false, 0)
	tt.Wheel(p, 0, -100, false, 0)
	s.settle(t, volumeNear(0.45))
}
