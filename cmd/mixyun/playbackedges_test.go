package main

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/locales"
)

func TestPlaybackEdges(t *testing.T) {
	s := markedShell(t)
	tt := testerOf(t, s, 1000, 800)
	show(s, tt, "/now-playing")
	check := func(x, y float32, rail, search bool) {
		t.Helper()
		tt.Move(x, y)
		tt.Advance(time.Second)
		r, ok := tt.Find(s.lk.words(locales.RailHome()))
		if (ok && r.X >= 0 && r.W > 0) != rail || topBarHas(tt, locales.TopbarSearch()) != search {
			box, _ := tt.Find(locales.TopbarSearch())
			t.Fatalf("at (%v,%v): home %v, search %v; want visible %v, %v", x, y, r, box, rail, search)
		}
	}
	check(500, 400, false, false)
	check(2, 300, true, false)
	check(40, 300, true, false)
	check(500, 2, false, true)
	check(500, 32, false, true)
	check(500, 400, false, false)
	s.focusSearch()
	tt.Frame()
	check(500, 400, false, true)
	show(s, tt, "/library")
	check(500, 400, true, true)
}
