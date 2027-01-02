package main

import (
	"context"
	"os"
	"strings"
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
	clickSwitch(t, s, tt, "Show top comments in quiet parts")
	if !newShell(s.a, s.p).set.LyricsInterludeComments {
		t.Fatal("interlude setting was not saved")
	}
}

func TestQuietSlots(t *testing.T) {
	quiets := []lyrics.Quiet{{From: 0, To: 20 * time.Second}, {From: 32 * time.Second, To: 40 * time.Second}}
	for _, test := range []struct {
		at   time.Duration
		want int
	}{
		{0, -1},
		{1150 * time.Millisecond, -1},
		{1200 * time.Millisecond, 0},
		{10 * time.Second, 0},
		{11 * time.Second, 1},
		{19 * time.Second, -1},
		{33200 * time.Millisecond, 2},
		{39 * time.Second, -1},
	} {
		if got := quietSlotIndex(quiets, test.at); got != test.want {
			t.Errorf("at %v got slot %d, want %d", test.at, got, test.want)
		}
	}
}

func TestQuietTopComments(t *testing.T) {
	items := []pluginsources.Comment{
		{ID: "unliked", Text: "No likes", Likes: 0},
		{ID: "long", Text: strings.Repeat("长", quietCommentRunes+1), Likes: 500},
		{ID: "lower", Text: "Lower", Likes: 20},
		{ID: "hot", Text: "Hot", Likes: 80},
		{ID: "tie", Text: "Tie", Likes: 80},
	}
	got := quietTopComments(items)
	if len(got) != 3 || got[0].ID != "hot" || got[1].ID != "tie" || got[2].ID != "lower" {
		t.Fatalf("top comments: %+v", got)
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
				return pluginsources.CommentPage{Items: []pluginsources.Comment{
					{ID: "a", Author: "小树", Text: first, Likes: 200},
					{ID: "b", Author: "Alex", Text: second, Likes: 100},
					{ID: "unliked", Text: "Not a top comment"},
				}}, nil
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer remove()
			track := media.Track{Source: src, ID: media.ID(src, "song"), Title: "Summer", DurationMs: 200000}
			s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{
				{TimeMs: 2000, Text: "Verse"},
				{TimeMs: 14000, Text: "作词：Demo"},
				{TimeMs: 26000, Text: "Chorus"},
			}}}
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
			until(t, s, tt, "comments preloaded", func() bool { return calls.Load() == 1 })
			if tt.HasText(first) {
				t.Fatal("comment visible before the quiet part")
			}
			at(10 * time.Second)
			waitText(t, s, tt, first)
			tt.Frame()
			tt.Advance(quietFadeDuration + 50*time.Millisecond)
			tt.Frame()
			if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
				saveRenderFrame(t, tt, dir, "interlude-"+view)
			}
			at(18 * time.Second)
			waitText(t, s, tt, second)
			at(25 * time.Second)
			if tt.HasText(second) || calls.Load() != 1 {
				t.Fatalf("comment still visible or reloaded: %d requests", calls.Load())
			}
			if tt.HasText("Not a top comment") {
				t.Fatal("showed a comment without likes")
			}
			at(10 * time.Second)
			waitText(t, s, tt, first)
			if err := tt.Click(first); err != nil {
				t.Fatal(err)
			}
			until(t, s, tt, "comment dialog", func() bool { return s.comments != nil })
			if s.comments == nil || s.comments.track.ID != track.ID {
				t.Fatal("clicking the comment did not open that track's comments")
			}
			s.closeComments()
		})
	}
}
