package main

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPhoneRouteSelection(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 360, 810)
	defer tt.Close()
	// A link belongs to the tab from which the user followed it.
	for i, tab := range phoneTabs {
		s.toTab(tab.path)
		for _, path := range []string{"/stats", "/library/liked", "/search"} {
			show(s, tt, path)
			if s.phone.tab != i {
				t.Errorf("%s from %s: tab %d, want %d", path, tab.path, s.phone.tab, i)
			}
		}
	}
}

func TestRetainedArtwork(t *testing.T) {
	a := newTestArt(&scriptedArt{})
	n := 0
	visible := ui.NewSignal(2)
	tt := ui.NewTester(func() {
		for i := 0; i < 2; i++ {
			ui.Dynamic(func() {
				if visible.Get() > i {
					a.watch("a", 64)
					n++
				}
			})
		}
	}, 120, 80)
	defer tt.Close()
	tt.Frame()
	a.settle(t)
	tt.Frame()
	if n != 4 {
		t.Fatalf("two tracked views ran %d times through completion, want 4", n)
	}
	before := n
	a.get("b", 64)
	a.settle(t)
	tt.Frame()
	if n != before {
		t.Errorf("unrelated completion rebuilt %d covers", n-before)
	}
	for _, want := range []int{2, 1, 0} {
		visible.Set(want)
		tt.Frame()
		a.trim()
		if (a.entry("a") != nil) != (want > 0) {
			t.Fatalf("cache with %d consumers: %v", want, a.entry("a"))
		}
	}
}

func TestArtworkQuietRetry(t *testing.T) {
	a := newTestArt(&scriptedArt{fails: map[string][]error{"a": {errOffline}}})
	a.jitter = func(time.Duration) time.Duration { return 100 * time.Millisecond }
	tt := ui.NewTester(func() { ui.Dynamic(func() { a.watch("a", 64) }) }, 120, 80)
	defer tt.Close()
	tt.Frame()
	a.settle(t)
	tt.Frame()
	a.at = a.at.Add(time.Second)
	select {
	case wake := <-a.updates:
		wake()
	case <-time.After(time.Second):
		t.Fatal("no retry while idle")
	}
	a.settle(t)
	tt.Frame()
	if a.entry("a").bmp == nil {
		t.Fatal("missing bitmap")
	}
}

func TestArtworkCancelPostedRetry(t *testing.T) {
	src := &scriptedArt{fails: map[string][]error{"a": {errOffline}}}
	a := newTestArt(src)
	a.jitter = func(time.Duration) time.Duration { return time.Millisecond }
	tt := ui.NewTester(func() { ui.Dynamic(func() { a.watch("a", 64) }) }, 100, 80)
	tt.Frame()
	a.settle(t)
	tt.Frame()
	select {
	case wake := <-a.updates:
		tt.Close()
		a.at = a.at.Add(time.Hour)
		wake()
		if e := a.entry("a"); e.refs != 0 || e.retry != nil || e.loading || src.count("a") != 1 {
			t.Fatalf("unmounted consumer retried: %+v", e)
		}
	case <-time.After(2 * time.Second):
		tt.Close()
		t.Fatal("missing timer callback")
	}
}

func TestArtworkSharedBuckets(t *testing.T) {
	a := newTestArt(&scriptedArt{})
	var small, large *ui.Bitmap
	tt := ui.NewTester(func() {
		ui.Dynamic(func() { small = a.watch("a", 64) })
		ui.Dynamic(func() { large = a.watch("a", 512) })
	}, 100, 80)
	tt.Frame()
	a.settle(t)
	a.settle(t)
	tt.Frame()
	a.trim()
	if small == nil || small != large || len(a.m) != 1 {
		t.Fatal("concurrent consumers did not converge on the original")
	}
	tt.Close()
	a.trim()
	if len(a.m) != 0 || a.bytes != 0 {
		t.Fatal("shared pixels retained after close")
	}
}

// Scrolling a shelf must not detach the visible covers. Even a cache hit
// would otherwise show a placeholder until InView runs after layout.
func TestShelfRetainsVisibleCovers(t *testing.T) {
	s := newTestShell(t)
	s.pagePath = "/"
	src := &scriptedArt{}
	s.art.src = src
	mounts, releases, last := 0, 0, 0
	rev := ui.NewSignal(0)
	page := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(page).Children(func() {
			ui.DynamicOn(rev.Get, func(int) {
				s.shelf("albums", "Albums", func() {
					s.nearShelfTiles("albums", 40, func(i int) {
						if i == 39 {
							last++
						}
						if i == 1 {
							mounts++
							ui.OnCleanup(func() { releases++ })
						}
						s.cover(count(i), []media.Image{{URL: "fixture:" + count(i)}}, s.lk.tileWidth(), false)
					})
				})
			})
			ui.Box().Style(style.Height(1200))
		})
	}, 1280, 820)
	defer tt.Close()
	until(t, s, tt, "second cover", func() bool {
		for k, e := range s.art.m {
			if k.url == "fixture:1" && e.bmp != nil && e.refs > 0 {
				return true
			}
		}
		return false
	})
	for range 3 {
		tt.Frame()
	}
	if last != 0 {
		t.Fatal("mounted the far end before scrolling")
	}
	before := mounts
	for i := range 4 {
		page.ScrollTo(0, float32(i+1)*10)
		tt.Frame()
	}
	if page.Y() != 40 || mounts != before {
		t.Errorf("vertical scrolling remounted a visible tile %d times", mounts-before)
	}
	st := s.shelfScroll["/ albums"]
	before = mounts
	for _, x := range []float32{10, 40, 100, s.lk.tileWidth(), 0} {
		st.ScrollTo(x, 0)
		tt.Frame()
		tt.Frame()
	}
	if st.MaxX() <= 0 || mounts != before || src.count("fixture:1") != 1 {
		t.Errorf("horizontal scroll: max %v, remounts %d, loads %d", st.MaxX(), mounts-before, src.count("fixture:1"))
	}
	st.ScrollTo(st.MaxX(), 0)
	tt.Frame()
	tt.Frame()
	if releases != mounts {
		t.Error("distant tile still mounted")
	}
	before = last
	rev.Set(1)
	tt.Frame()
	if last != before+1 || st.X() == 0 || releases != mounts {
		t.Fatal("first frame after rebuild lost the scrolled span")
	}
}

func TestPlaylistCoverDuringSkip(t *testing.T) {
	s := newTestShell(t)
	tracks := append([]media.Track(nil), testTracks[:3]...)
	const url = "fixture:third"
	tracks[2].Artwork = []media.Image{{URL: url}}
	s.art.src = coverMap{url: solidCover(32, 32, color.NRGBA{R: 255, B: 255, A: 255})}
	mix, err := s.svc.Collection.CreatePlaylist("Test skip", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	defer tt.Close()
	show(s, tt, playlistPath(mix.ID))
	// The third row never gets a playing overlay when skipping from one to two.
	visible := func() bool {
		r, ok := tt.Find(locales.TracksPlay(tracks[2].Title))
		if !ok {
			return false
		}
		p := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
		return p.R > 220 && p.G < 40 && p.B > 220
	}
	until(t, s, tt, "third row cover", visible)
	s.p.Next()
	until(t, s, tt, "next track", func() bool {
		if !visible() {
			t.Fatal("third cover flashed during skip")
		}
		return s.playback.Track.Peek().Track.ID == tracks[1].ID && !s.playback.Loading.Peek()
	})
	if _, ok := tt.Find(locales.TracksPause(tracks[1].Title)); !ok {
		t.Fatal("skip did not move the pause action to the new row")
	}
	if err := tt.Click(locales.PlayerPause()); err != nil {
		t.Fatal(err)
	}
	until(t, s, tt, "paused row", func() bool {
		_, ok := tt.Find(locales.TracksPlay(tracks[1].Title))
		return ok && !s.playback.Playing.Peek()
	})
}

func TestOffscreenCoverDoesNotLoad(t *testing.T) {
	s := newTestShell(t)
	s.art.src = &scriptedArt{}
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			s.cover("above", nil, 120, false)
			s.cover("below", []media.Image{{URL: "fixture:below"}}, 64, false)
		})
	}, 160, 80)
	defer tt.Close()
	for range 3 {
		tt.Frame()
	}
	for k := range s.art.m {
		if k.url == "fixture:below" {
			t.Fatal("offscreen cover started a load")
		}
	}
}
