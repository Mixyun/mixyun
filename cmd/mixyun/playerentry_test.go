package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestPlayerCoverEntry(t *testing.T) {
	for _, mode := range []string{"open", "reduce", "back", "button", "tall"} {
		t.Run(mode, func(t *testing.T) {
			s := newTestShell(t)
			track := testTracks[0]
			track.Artwork = []media.Image{{URL: stageCoverURL, Width: 600, Height: 600}}
			s.art.src = stageCover{}
			s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Lines: stageSong}}
			s.p.PlayTracks([]media.Track{track}, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			s.panel = ""
			tt := tester(t, s)
			defer tt.Close()
			if mode == "tall" {
				tt.Resize(1600, 1265)
				s.p.Pause()
				s.settle(t, func(st player.State) bool { return !st.Playing })
			}
			tt.SetPreferences(ui.Preferences{ReduceMotion: mode == "reduce"})
			show(s, tt, "/stats")
			coversLoad(t, s, tt)
			tt.Advance(time.Second)

			toggle := locales.PlayerPause()
			if mode == "tall" {
				toggle = locales.PlayerPlay()
			}
			start, _ := tt.Find(toggle)
			barSeek, _ := tt.Find("Seek")
			if err := tt.Click(locales.PlayerOpenNowPlaying()); err != nil {
				t.Fatal(err)
			}
			var first ui.Rect
			for range 8 {
				tt.Frame()
				if first.W == 0 {
					first, _ = tt.Find(toggle)
				}
			}
			if !s.desktopPlaying() {
				t.Fatal("cover did not open Now Playing")
			}
			tt.Advance(48 * time.Millisecond)
			mid, _ := tt.Find("Seek")
			moving, _ := tt.Find(toggle)
			if s.move.fromBar != (mode != "reduce") {
				t.Fatalf("unexpected origin %v", s.move.fromBar)
			}
			if mode == "back" {
				tt.Key(0, ui.KeyBack)
				tt.Frame()
			}
			tt.Advance(time.Second)
			tt.Frame()
			if mode != "back" {
				end, ok := tt.Find(toggle)
				seek, found := tt.Find("Seek")
				if !ok || !found {
					t.Fatal("missing controls on Now Playing")
				}
				if mode == "reduce" {
					if moving != end || mid != seek {
						t.Fatalf("controls moved with reduced motion: %v, %v", moving, mid)
					}
				} else if first.Y > start.Y+0.5 || moving.X <= end.X || moving.X >= start.X || mid.Y <= seek.Y || mid.Y >= barSeek.Y {
					t.Fatalf("toggle %v -> %v -> %v -> %v; seek %v -> %v -> %v", start, first, moving, end, barSeek, mid, seek)
				}
				if mode == "button" {
					tt.MoveTo(ui.Point{X: 350, Y: 20})
					tt.Advance(time.Second)
					if err := tt.Click(locales.TopbarBack()); err != nil {
						t.Fatal(err)
					}
				} else {
					tt.Key(0, ui.KeyBack)
				}
				tt.Frame()
				tt.Advance(70 * time.Millisecond)
				if back, ok := tt.Find(toggle); mode != "reduce" && (!ok || back.X <= end.X || back.X >= start.X) {
					t.Fatalf("toggle did not return toward the bar: %v -> %v -> %v", end, back, start)
				}
				if s.move.leaving != (mode != "reduce") {
					t.Fatalf("unexpected exit transition: %v", s.move.leaving)
				}
				tt.Advance(time.Second)
				tt.Frame()
			}
			if s.move.leaving || s.move.fromBar || s.router.Path() != "/stats" {
				t.Fatalf("entry left at %v on %s", s.move.fromBar, s.router.Path())
			}
		})
	}
}
