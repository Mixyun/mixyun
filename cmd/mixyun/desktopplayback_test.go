package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// Watch a different shelf from the tracks being played. A cache hit alone
// isn't enough: the cover must be present on the very first frame.
func TestDesktopTransportKeepsShelf(t *testing.T) {
	for _, path := range []string{"/", "/explore"} {
		t.Run(path, func(t *testing.T) {
			s := newTestShell(t)
			const url = "fixture:shelf"
			src := &scriptedArt{}
			s.art.src = src
			for _, px := range artBuckets {
				s.art.m[artKey{url: url, px: px}] = &artEntry{bmp: ui.NewBitmap(solidWhiteCover(24))}
			}
			tracks := append([]media.Track(nil), testTracks[3:]...)
			for i := range tracks {
				tracks[i].Artwork = []media.Image{{URL: url, Width: 480, Height: 480}}
			}
			s.p.PlayTracks(testTracks[:3], 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := testerOf(t, s, 1280, 1350)
			defer tt.Close()
			key := "home:youtube"
			if path != "/" {
				key = "explore"
			}
			s.loads[key] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{Title: "Other shelf", Items: itemsOfTracks(tracks...)}}}
			show(s, tt, path)
			settle(tt)
			r, ok := tt.Find(tracks[1].Title)
			if !ok {
				t.Fatal("missing shelf tile")
			}
			x, y := int(r.X+r.W/2), int(r.Y+60)
			visible := func() {
				t.Helper()
				p := tt.Image().RGBAAt(x, y)
				if p.R < 230 || p.G < 230 || p.B < 230 {
					t.Fatalf("shelf cover disappeared at (%d,%d): %v", x, y, p)
				}
			}
			visible()
			window := s.windowKey()
			check := func(label string, ready func(player.State) bool) {
				t.Helper()
				switch label {
				case "Space":
					tt.Key(0, ui.KeySpace)
				case "Enqueue":
					s.p.Enqueue(testTracks[3:4])
				default:
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
				}
				visible()
				s.settle(t, ready)
				for range 4 {
					s.drain()
					tt.Frame()
					visible()
				}
				if s.windowKey() != window {
					t.Fatalf("%s invalidated the desktop window", label)
				}
			}
			check(locales.PlayerPause(), func(st player.State) bool { return !st.Playing })
			check(locales.PlayerPlay(), func(st player.State) bool { return st.Playing })
			check(locales.PlayerNext(), func(st player.State) bool { return st.Index == 1 && st.Playing && !st.Loading })
			check(locales.PlayerShuffle(), func(st player.State) bool { return st.Shuffle })
			_, off := repeatOf(player.RepeatOff)
			check(off, func(st player.State) bool { return st.Repeat == player.RepeatAll })
			_, all := repeatOf(player.RepeatAll)
			if _, ok := tt.Find(all); !ok {
				t.Fatal("repeat button did not update")
			}
			check("Enqueue", func(st player.State) bool { return len(st.Queue) == 4 })
			if _, ok := tt.Find(locales.PanelPlayTrack(testTracks[3].Title)); !ok {
				t.Fatal("queued track is missing")
			}
			check("Space", func(st player.State) bool { return !st.Playing })
			if _, ok := tt.Find(locales.PlayerPlay()); !ok {
				t.Fatal("space did not update the toggle")
			}
			// A legitimate page rebuild must also paint the cached art immediately.
			gen := s.collectGen
			s.refreshChrome()
			tt.Frame()
			if s.collectGen == gen {
				t.Fatal("expected a fresh page")
			}
			visible()
			if n := src.count(url); n != 0 {
				t.Fatalf("reloaded cached cover %d times", n)
			}
		})
	}
}
