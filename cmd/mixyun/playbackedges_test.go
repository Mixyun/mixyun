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
	// Desktop playback controls reveal when the pointer moves anywhere over
	// the page, then remain visible while the pointer is inside the window.
	check := func(x, y float32, rail, search bool) {
		t.Helper()
		tt.MoveTo(ui.Point{X: x, Y: y})
		tt.Advance(time.Second)
		r, ok := tt.Find(s.lk.words(locales.RailHome()))
		if (ok && r.X >= 0 && r.W > 0) != rail || topBarHas(tt, locales.TopbarSearch()) != search {
			box, _ := tt.Find(locales.TopbarSearch())
			t.Fatalf("at (%v,%v): home %v, search %v; want visible %v, %v", x, y, r, box, rail, search)
		}
	}
	check(500, 400, true, true)
	check(2, 300, true, true)
	check(40, 300, true, true)
	check(500, 2, true, true)
	check(500, 32, true, true)
	check(500, 400, true, true)
	s.focusSearch()
	tt.Frame()
	check(500, 400, true, true)
	show(s, tt, "/library")
	check(500, 400, true, true)
}
