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

			if err := tt.Click(locales.PlayerOpenNowPlaying()); err != nil {
				t.Fatal(err)
			}
			var lowest float32
			for range 8 {
				tt.Frame()
				if mode == "tall" {
					if r, ok := tt.Find(locales.PlayerPlay()); ok {
						lowest = max(lowest, r.Y+r.H)
					}
				}
			}
			if !s.desktopPlaying() {
				t.Fatal("cover did not open Now Playing")
			}
			tt.Advance(48 * time.Millisecond)
			mid, _ := tt.Find("Seek")
			if s.move.fromBar != (mode != "reduce") {
				t.Fatalf("unexpected origin %v", s.move.fromBar)
			}
			if mode == "back" {
				tt.Key(0, ui.KeyBack)
				tt.Frame()
			}
			tt.Advance(time.Second)
			tt.Frame()
			if mode == "tall" {
				end, ok := tt.Find(locales.PlayerPlay())
				if !ok || lowest == 0 || lowest > end.Y+end.H+80.5 {
					t.Fatalf("play button bottom reached %v, settled at %v", lowest, end.Y+end.H)
				}
			}
			if mode == "open" {
				end, ok := tt.Find("Seek")
				if !ok || mid.Y <= end.Y {
					t.Fatalf("controls did not rise: %v -> %v", mid, end)
				}
			}
			if mode != "back" {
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
