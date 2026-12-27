package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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
	tapTab(s, tt, 390, 844, 0, 3)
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
	list := s.lyricsView.sheet.list
	gen := s.collectGen
	r := sheetControl(t, tt, locales.PlayerPause())
	tap(s, tt, r.X+r.W/2, r.Y+r.H/2)
	settle(tt)
	if s.p.State().Playing || gen != s.collectGen || list != s.lyricsView.sheet.list || !s.phone.sheet {
		t.Fatal("pause replaced lyrics, rebuilt the underlying page or failed to pause")
	}
}

func TestPhoneLikeUpdatesBothPlayers(t *testing.T) {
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
	if _, ok := tt.Find(locales.PlayerUnlike()); !ok {
		t.Fatal("mini player missed the rating change")
	}
}
