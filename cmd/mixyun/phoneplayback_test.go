package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// Measure actual taps, without show or a manual refresh between actions.
func TestPhoneTransportKeepsPage(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	al := pullAlbum(s, 80)
	al.value.Tracks[0] = testTracks[0]
	al.value.Tracks[1] = testTracks[1]
	s.p.PlayTracks(testTracks[:3], 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 390, 844)
	show(s, tt, albumPath(al.value.ID))
	settle(tt)
	tabs := s.phone.selected
	check := func(label string, playing bool) {
		t.Helper()
		gen := s.collectGen
		before := tt.Stats()
		tapOn(t, s, tt, label)
		s.settle(t, func(st player.State) bool { return st.Playing == playing && !st.Loading })
		settle(tt)
		if gen != s.collectGen || tabs != s.phone.selected {
			t.Fatalf("%s rebuilt page or navigation", label)
		}
		if made := tt.Stats().Made - before.Made; made > 60 {
			t.Fatalf("%s made %d elements", label, made)
		}
		_, next := toggleOf(s.p.State())
		if _, ok := tt.Find(next); !ok {
			t.Fatalf("missing %s", next)
		}
	}
	check(locales.PlayerPause(), false)
	if _, ok := tt.Find(locales.TracksPlay(testTracks[0].Title)); !ok {
		t.Fatal("active row kept its pause action")
	}
	check(locales.PlayerPlay(), true)
	gen := s.collectGen
	tapOn(t, s, tt, locales.PlayerNext())
	s.settle(t, func(st player.State) bool { return st.Index == 1 && !st.Loading })
	settle(tt)
	if _, ok := tt.Find(locales.TracksPause(testTracks[1].Title)); !ok || gen != s.collectGen {
		t.Fatal("skip did not update the playing row in place")
	}
	tapTab(s, tt, 390, 844, 0, 3)
	settle(tt)
	check(locales.PlayerPause(), false)
	check(locales.PlayerPlay(), true)
}

func TestPhoneTabAnimationSurvivesRouteChange(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	settle(tt)
	tabs := s.phone.selected
	p := ui.Point{X: 244, Y: 810}
	tt.FingerDown(p)
	tt.FingerUp(p)
	tt.Frame()
	tt.Advance(65 * time.Millisecond)
	if tabs != s.phone.selected || tabs.Peek() != 2 {
		t.Fatal("tab bar replaced on navigation")
	}
	x := s.phone.indicator.Peek()
	if x <= 0 || x >= 2 {
		t.Fatalf("no intermediate position: %v", x)
	}
	settle(tt)
	if abs32(s.phone.indicator.Peek()-2) > 0.01 {
		t.Fatal("indicator did not settle")
	}
}

func TestPhoneSettingsSearchOnDemand(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	openDrawerSettings(t, s, tt)
	tapOn(t, s, tt, locales.SettingsSearchLabel())
	typeKeys(s, tt, "c")
	gen := s.collectGen
	typeKeys(s, tt, "rossfade")
	if gen != s.collectGen {
		t.Fatalf("search rebuilt %d times while typing", s.collectGen-gen)
	}
	settle(tt)
	if !tt.HasText("Crossfade") || !boxFocused(tt) {
		t.Fatalf("search lost focus or results: %s %v", s.router.Location(), tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.router.Location() != "/settings" || tt.HasText("Crossfade") {
		t.Fatal("could not clear search")
	}
}

func TestPhoneSheetPauseKeepsLyrics(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	s.drain()
	settle(tt)
	list := s.lyricsView.sheet.list
	gen := s.collectGen
	r := sheetControl(t, tt, locales.PlayerPause())
	tap(s, tt, r.X+r.W/2, r.Y+r.H/2)
	s.settle(t, func(st player.State) bool {
		tt.Frame()
		return !st.Playing && !s.playback.Playing.Peek()
	})
	settle(tt)
	if gen != s.collectGen || list != s.lyricsView.sheet.list || !s.phone.sheet {
		t.Fatalf("after pause: page generation %d -> %d, same lyrics: %t, sheet open: %t", gen, s.collectGen, list == s.lyricsView.sheet.list, s.phone.sheet)
	}
}

func TestPhoneLikeSurvivesReopening(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s, tt := sheetShell(t)
	id := testTracks[0].ID
	r := sheetControl(t, tt, locales.PlayerLike())
	tap(s, tt, r.X+r.W/2, r.Y+r.H/2)
	s.settle(t, func(player.State) bool {
		tt.Frame()
		_, ok := tt.Find(locales.PlayerUnlike())
		return s.a.IsLiked(id) && ok
	})
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.Find(locales.PlayerUnlike()); ok {
		t.Fatal("rating crowded the dock")
	}
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	if _, ok := tt.Find(locales.PlayerUnlike()); !ok {
		t.Fatal("reopened player missed the rating change")
	}
}

func TestPhonePagerFollowsFinger(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	pg := &s.phone.pages
	list := s.lyricsView.sheet.list
	start := ui.Point{X: 80, Y: 400}
	tt.FingerDown(start)
	for i := 1; i <= 7; i++ {
		tt.FingerMove(ui.Point{X: start.X + float32(i)*24, Y: start.Y})
		tt.Advance(16 * time.Millisecond)
	}
	x := pg.shown.Peek().X
	if x >= -40 || x <= -pg.width+40 || pg.Page.Peek() != sheetLyrics {
		t.Fatalf("drag at %v, width %v", x, pg.width)
	}
	tt.FingerUp(ui.Point{X: 248, Y: 400})
	settle(tt)
	if abs32(pg.shown.Peek().X) > 0.1 || pg.Page.Peek() != sheetPlaying || list != s.lyricsView.sheet.list {
		t.Fatal("pager did not settle in place")
	}
}

func TestPhoneDetailMotion(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	settle(tt)
	for _, reduce := range []bool{false, true} {
		tt.SetReduceMotion(reduce)
		settle(tt)
		al := pullAlbum(s, 9)
		s.navigate(albumPath(al.value.ID))
		tt.Frame()
		tt.Advance(32 * time.Millisecond)
		mid, ok := tt.Find(al.value.Tracks[0].Title)
		settle(tt)
		end, done := tt.Find(al.value.Tracks[0].Title)
		if !ok || !done || reduce && mid != end || !reduce && mid.X <= end.X {
			t.Fatalf("reduce %t: album %v -> %v", reduce, mid, end)
		}
		s.router.Back()
		settle(tt)
	}
}

// A sleeve can enter the clipping outline before InView reports it visible.
// Give it a known white bitmap and sample the first exposed strip.
func TestPhoneOpeningKeepsCover(t *testing.T) {
	asDevice(t, "android", 393, 873)
	s := newTestShell(t)
	tr := testTracks[0]
	const url = "https://covers.test/sleeve"
	tr.Artwork = []media.Image{{URL: url, Width: 480, Height: 480}}
	for _, px := range artBuckets {
		s.art.m[artKey{url: url, px: px}] = &artEntry{bmp: ui.NewBitmap(solidWhiteCover(24))}
	}
	s.p.PlayTracks([]media.Track{tr}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 393, 873)
	tt.SetInsets(32, 0, 24, 0)
	settle(tt)
	bar := sheetControl(t, tt, locales.PlayerOpenNowPlaying())
	pt := ui.Point{X: bar.X + 24, Y: bar.Y + 20}
	tt.FingerDown(pt)
	tt.FingerUp(pt)
	for range 12 {
		tt.Frame()
		for _, node := range tt.AccessAll() {
			if node.Name != s.lyricsTitle() || node.Bounds.W < 200 {
				continue
			}
			y := int(node.Bounds.Y) + 12
			if y > int(bar.Y+bar.H)-4 || y < 400 {
				continue
			}
			if got := tt.Image().RGBAAt(196, y); got.R < 210 {
				t.Fatalf("cover at %v missing during expansion: %v", node.Bounds, got)
			}
			return
		}
	}
	t.Fatal("no intermediate frame with an exposed sleeve")
}

// A fast movement followed by a hold is a deliberate placement, not a fling.
func TestPhoneTabHoldCancelsVelocity(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	settle(tt)
	p := ui.Point{X: 59, Y: 810}
	tt.FingerDown(p)
	tt.Advance(16 * time.Millisecond)
	p.X += 24
	tt.FingerMove(p)
	tt.Advance(220 * time.Millisecond)
	tt.FingerUp(p)
	settle(tt)
	if s.phone.tab != 0 || abs32(s.phone.indicator.Peek()) > 0.01 {
		t.Fatalf("stationary release jumped to tab %d", s.phone.tab)
	}
}
