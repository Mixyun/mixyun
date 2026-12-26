package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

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
