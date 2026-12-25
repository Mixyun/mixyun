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
	for _, mode := range []string{"open", "reduce", "back"} {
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
			tt.SetPreferences(ui.Preferences{ReduceMotion: mode == "reduce"})
			show(s, tt, "/stats")
			coversLoad(t, s, tt)
			tt.Advance(time.Second)

			if err := tt.Click(locales.PlayerOpenNowPlaying()); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
			tt.Frame()
			if !s.desktopPlaying() {
				t.Fatal("cover did not open Now Playing")
			}
			tt.Advance(128 * time.Millisecond)
			mid, _ := tt.Find("Seek")
			if (s.move.cover.W > 0) != (mode != "reduce") {
				t.Fatalf("unexpected origin %v", s.move.cover)
			}
			if mode == "back" {
				s.router.Back()
				tt.Frame()
			}
			tt.Advance(time.Second)
			tt.Frame()
			if mode == "open" {
				end, ok := tt.Find("Seek")
				if !ok || mid.Y <= end.Y {
					t.Fatalf("controls did not rise: %v -> %v", mid, end)
				}
			}
			if s.move.cover.W != 0 || s.desktopPlaying() != (mode != "back") {
				t.Fatalf("entry left at %v on %s", s.move.cover, s.router.Path())
			}
		})
	}
}
