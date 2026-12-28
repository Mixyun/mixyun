package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func TestPlaybackEdgesFade(t *testing.T) {
	vis := ui.NewSignal(false)
	edges := playbackEdges{active: true, vis: vis}
	keepOpen := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Children(func() {
			bar := ui.Box().Style(style.Width(40), style.Height(40), style.Background(style.RGB(255, 255, 255))).Label("bar")
			edges.slide(bar, 0, 0, keepOpen)
		})
	}, 100, 100)
	defer tt.Close()
	tt.Frame()
	level := func() uint8 { return tt.Image().RGBAAt(20, 20).R }
	if got := level(); got != 0 {
		t.Fatalf("initially hidden controls draw at %d, want 0", got)
	}

	vis.Set(true)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	opening := level()
	if opening == 0 || opening == 255 {
		t.Fatalf("fading in shows at %d, want a value between 0 and 255", opening)
	}
	tt.Advance(50 * time.Millisecond)
	if later := level(); later <= opening {
		t.Errorf("fading in did not advance: %d after 100 ms, %d after 50 ms", later, opening)
	}
	tt.Advance(250 * time.Millisecond)
	if got := level(); got != 255 {
		t.Fatalf("fully shown controls draw at %d, want 255", got)
	}

	vis.Set(false)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	closing := level()
	if closing == 0 || closing == 255 {
		t.Fatalf("fading out shows at %d, want a value between 0 and 255", closing)
	}
	tt.Advance(50 * time.Millisecond)
	if later := level(); later >= closing {
		t.Errorf("fading out did not advance: %d after 100 ms, %d after 50 ms", later, closing)
	}
	tt.Advance(250 * time.Millisecond)
	if got := level(); got != 0 {
		t.Fatalf("hidden controls still draw at %d, want 0", got)
	}
}

func TestPlaybackEdgesFadeWithReducedMotion(t *testing.T) {
	vis := ui.NewSignal(false)
	edges := playbackEdges{active: true, vis: vis}
	keepOpen := ui.NewSignal(false)
	var bar ui.Element
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Children(func() {
			bar = ui.Box().Style(style.Width(40), style.Height(40), style.Background(style.RGB(255, 255, 255)))
			edges.slide(bar, 20, 0, keepOpen)
		})
	}, 100, 100)
	defer tt.Close()
	tt.SetReduceMotion(true)
	tt.Frame()

	vis.Set(true)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	if x := bar.Bounds().X; x != 0 {
		t.Errorf("with reduced motion the controls moved to x=%v", x)
	}
	if got := tt.Image().RGBAAt(20, 20).R; got == 0 || got == 255 {
		t.Errorf("with reduced motion the controls faded to %d, want a value between 0 and 255", got)
	}
}

func TestPlaybackEdges(t *testing.T) {
	s := markedShell(t)
	tt := testerOf(t, s, 1000, 800)
	show(s, tt, "/now-playing")
	// Moving the pointer reveals the rail with its search field. Focus
	// keeps the field visible while the pointer is idle.
	check := func(x, y float32) {
		t.Helper()
		tt.MoveTo(ui.Point{X: x, Y: y})
		tt.Advance(time.Second)
		home, ok := tt.Find(s.lk.words(locales.RailHome()))
		box, found := tt.Find(locales.TopbarSearch())
		if !ok || home.X < 0 || home.W <= 0 || !found || box.X < 0 || box.X >= s.railWidth() || box.W <= 0 || box.Y+box.H > home.Y {
			t.Fatalf("at (%v,%v): expected search %v above home %v in the rail", x, y, box, home)
		}
	}
	check(500, 400)
	check(2, 300)
	check(40, 300)
	check(500, 2)
	check(500, 32)
	check(500, 400)
	tt.Advance(playbackIdle + time.Second)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Advance(playbackIdle + time.Second)
	check(500, 400)
	if box, _ := tt.Find(locales.TopbarSearch()); box.W <= s.railWidth() {
		t.Errorf("focused search stayed folded during playback: %v", box)
	}
	show(s, tt, "/library")
	check(500, 400)
}
