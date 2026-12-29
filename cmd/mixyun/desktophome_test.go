package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// A full page of recent tracks should line up with the shortcuts and
// artwork below. Paging must not change which track the play button queues.
func TestDesktopHomeRecentTracks(t *testing.T) {
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.Layout, st.SidebarCollapsed, st.Panel = settings.LayoutBlend, true, "none"
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	setRenderProviders(t, s, settings.Customize{SourcesOff: []string{settings.SourceSpotify}})
	for i := range 16 {
		track := testTrack("yt:"+count(i), "Song "+count(i), "Artist", "Album", media.SourceYouTube)
		if err := s.svc.Collection.RecordPlay(track); err != nil {
			t.Fatal(err)
		}
	}
	tt := testerOf(t, s, 1101, 1200)
	defer tt.Close()
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(1, 12)}
	show(s, tt, "/")
	buttons := tt.AccessAll()
	find := func(title string) ui.Rect {
		t.Helper()
		for _, button := range buttons {
			if button.Role == ui.RoleButton && button.Name == title && button.Bounds.X >= s.railWidth() {
				return button.Bounds
			}
		}
		t.Fatalf("missing %q", title)
		return ui.Rect{}
	}
	last, liked, mixes := find(locales.HomePlayAgain("Song 15")), find(locales.RailLikedSongs()), find(locales.RailYourMixes())
	if last.Y != liked.Y || last.Y != mixes.Y || last.H > 90 || last.X+last.W > liked.X || liked.X+liked.W > mixes.X {
		t.Fatalf("shortcuts %v %v %v", last, liked, mixes)
	}
	first, ninth := find("Song 15"), find("Song 7")
	if first.Y > 300 || first.X != last.X || ninth.Y <= first.Y || abs32(ninth.X+ninth.W-mixes.X-mixes.W) > 1 {
		t.Errorf("recent tracks %v to %v under %v to %v", first, ninth, last, mixes)
	}
	sixth := find("Album 5")
	if abs32(sixth.X+sixth.W-mixes.X-mixes.W) > 1 || sixth.Y < ninth.Y+ninth.H {
		t.Errorf("sixth album at %v", sixth)
	}
	click(t, s, tt, locales.TilesScrollOn("Recently played"))
	tt.Advance(time.Second)
	click(t, s, tt, locales.TilesPlay("Song 0"))
	s.settle(t, func(st player.State) bool { return st.Playing && len(st.Queue) == 16 })
	state := s.p.State()
	if state.Index != 15 || state.Queue[15].Track.ID != "yt:0" || s.router.Path() != "/" {
		t.Errorf("played index %d on %s", state.Index, s.router.Path())
	}
}

func TestDesktopHomeCardMotion(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	defer tt.Close()
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(1, 8)}
	for _, reduce := range []bool{false, true} {
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
		show(s, tt, "/")
		r, ok := tt.Find("Album 1")
		if !ok {
			t.Fatal("missing album")
		}
		tt.MoveTo(r.Center())
		tt.Advance(time.Second)
		moved, _ := tt.Find("Album 1")
		if !tt.HasText(locales.TilesPlay("Album 1")) || (reduce && moved != r) || (!reduce && moved.Y >= r.Y) {
			t.Errorf("reduce motion %v, hover %v -> %v", reduce, r, moved)
		}
		tt.MoveTo(ui.Point{X: 2, Y: 2})
		tt.Advance(time.Second)
		if returned, _ := tt.Find("Album 1"); returned != r || tt.HasText(locales.TilesPlay("Album 1")) {
			t.Errorf("album did not settle at rest: %v -> %v", r, returned)
		}
	}
}
