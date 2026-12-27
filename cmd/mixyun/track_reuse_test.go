package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestScrollKeepsOverlappingTrackRows(t *testing.T) {
	s := newTestShell(t)
	tracks := make([]media.Track, 200)
	for i := range tracks {
		tracks[i] = testTracks[0]
	}
	mounts, releases := make([]int, len(tracks)), make([]int, len(tracks))
	sc := ui.NewScrollState()
	s.here.scroll = sc
	tt := ui.NewTester(func() {
		s.trackPageScroll()
		ui.ScrollView().TrackScroll(sc).Children(func() {
			s.trackList("overlap", tracks, trackListOptions{sourceSlot: func(i int, _ media.Track, _ bool) {
				mounts[i]++
				ui.OnCleanup(func() { releases[i]++ })
			}})
		})
	}, 1280, 820)
	defer tt.Close()
	scroll := func(y float32) {
		sc.ScrollTo(0, y)
		for range 4 {
			tt.Frame()
		}
	}
	scroll(8 * s.lk.row)
	const keep = 13
	before, released := mounts[keep], releases[keep]
	if before-released != 1 || mounts[keep+1]-releases[keep+1] != 1 {
		t.Fatal("duplicate tracks must occupy separate visible rows")
	}
	y := sc.Y()
	scroll(12 * s.lk.row)
	if sc.Y() <= y || mounts[keep] != before || releases[keep] != released {
		t.Fatalf("scroll %v to %v: mounts %d -> %d, releases %d", y, sc.Y(), before, mounts[keep], releases[keep])
	}
	scroll(sc.MaxY())
	if releases[keep] != before || mounts[len(tracks)-1] == 0 {
		t.Fatal("distant row retained or final row missing")
	}
	scroll(8 * s.lk.row)
	if mounts[keep] != before+1 || releases[keep] != before {
		t.Fatal("returning to the row did not mount it once")
	}
}
