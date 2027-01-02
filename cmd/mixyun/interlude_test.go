package main

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/lyrics"
)

func TestInterludeSetting(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, settingsPath("", "interludes"))
	if s.set.LyricsInterludeComments {
		t.Fatal("automatic comment requests enabled by default")
	}
	clickSwitch(t, s, tt, "Show comments during interludes")
	if !newShell(s.a, s.p).set.LyricsInterludeComments {
		t.Fatal("interlude setting was not saved")
	}
}

func TestInterludeTiming(t *testing.T) {
	lines := []lyrics.Line{{TimeMs: 2000, Text: "one", Words: []lyrics.Word{{EndMs: 11000}, {EndMs: 8000}}}, {TimeMs: 18000, Text: "two"}, {TimeMs: 21000, Text: "three"}}
	for second, want := range map[int]int{0: -1, 10: -1, 11: 0, 16: 0, 17: -1, 19: -1, 40: -1} {
		pos := time.Duration(second) * time.Second
		if got := interludeSlot(lines, activeLyric(lines, pos), pos); got != want {
			t.Errorf("at %ds got %d, want %d", second, got, want)
		}
	}
}

func TestInterludeComments(t *testing.T) {
	for _, view := range []string{"desktop", "phone", "stage"} {
		t.Run(view, func(t *testing.T) {
			width, height := 1280, 820
			if view == "phone" {
				width, height = 393, 873
				asDevice(t, "android", 393, 873)
			} else if view == "stage" {
				asLargeScreen(t)
			}
			s := newTestShell(t)
			s.set.LyricsInterludeComments = true
			src := media.PluginSource("native-test", "reader")
			var calls atomic.Int32
			const first = "这段间奏让我想起放学后骑车回家的那条小路。"
			const second = "I always listen for the piano here."
			remove, err := s.a.PluginSources().Register("native-test", "Demo", "reader", "Reader", []string{"example.com"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{Comments: func(context.Context, string, string) (pluginsources.CommentPage, error) {
				calls.Add(1)
				return pluginsources.CommentPage{Items: []pluginsources.Comment{{ID: "a", Author: "小树", Text: first}, {ID: "b", Author: "Alex", Text: second}}}, nil
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer remove()
			track := media.Track{Source: src, ID: media.ID(src, "song"), Title: "Summer"}
			s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{{TimeMs: 2000, Text: "Verse"}, {TimeMs: 26000, Text: "Chorus"}}}}
			s.p.PlayTracks([]media.Track{track}, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := testerOf(t, s, width, height)
			switch view {
			case "phone":
				tt.SetLocale("zh-Hans")
				s.openNowSheet()
				s.phone.pages.pageSignal().Set(sheetLyrics)
			case "stage":
				s.toggleStage()
			default:
				show(s, tt, "/now-playing")
			}
			s.drain()
			tt.Frame()
			tt.Advance(time.Second)
			at := func(pos time.Duration) {
				s.p.Time(pos, 200*time.Second)
				s.settle(t, func(st player.State) bool { return st.Position == pos })
				tt.Frame()
			}
			at(4 * time.Second)
			if calls.Load() != 0 {
				t.Fatal("requested comments before the gap")
			}
			at(10 * time.Second)
			waitText(t, s, tt, first)
			if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
				saveRenderFrame(t, tt, dir, "interlude-"+view)
			}
			at(18 * time.Second)
			waitText(t, s, tt, second)
			at(25 * time.Second)
			if tt.HasText(second) || calls.Load() != 1 {
				t.Fatalf("comment still visible or reloaded: %d requests", calls.Load())
			}
			at(10 * time.Second)
			waitText(t, s, tt, first)
		})
	}
}
