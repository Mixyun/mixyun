package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPluginCommentsDialog(t *testing.T) {
	s := newTestShell(t)
	reg := s.a.PluginSources()
	src := media.PluginSource("native-test", "reader")
	var calls atomic.Int32
	canceled := make(chan struct{})
	remove, err := reg.Register("native-test", "Demo", "reader", "Reader", []string{"example.com"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
		Comments: func(ctx context.Context, id, cursor string) (pluginsources.CommentPage, error) {
			if id != "song" {
				return pluginsources.CommentPage{}, errors.New("unexpected track")
			}
			n := calls.Add(1)
			if n == 1 && cursor == "" {
				return pluginsources.CommentPage{Items: []pluginsources.Comment{{ID: "a", Text: "First comment"}}, NextCursor: "two"}, nil
			}
			if n == 2 {
				return pluginsources.CommentPage{}, errors.New("sensitive failure")
			}
			if n == 3 && cursor == "two" {
				return pluginsources.CommentPage{Items: []pluginsources.Comment{{ID: "b", Text: "Second comment"}}, NextCursor: "three"}, nil
			}
			<-ctx.Done()
			close(canceled)
			return pluginsources.CommentPage{}, ctx.Err()
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	song := media.Track{Source: src, ID: media.ID(src, "song"), Title: "Commented song"}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Album", Tracks: []media.Track{song}}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	if err := tt.RightClick(song.Title); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatal("menu queried provider")
	}
	if err := tt.ChooseMenuItem(locales.PluginCommentsMenu()); err != nil {
		t.Fatal(err)
	}
	tt.CloseMenu()
	waitText(t, s, tt, "First comment")
	next := func() { click(t, s, tt, locales.AccountSettingsNasNext()) }
	next()
	waitText(t, s, tt, locales.PluginCommentsFailed())
	waitText(t, s, tt, "First comment")
	click(t, s, tt, locales.DownloadsRetry())
	waitText(t, s, tt, "Second comment")
	click(t, s, tt, locales.AccountSettingsNasPrevious())
	waitText(t, s, tt, "First comment")
	next()
	waitText(t, s, tt, "Second comment")
	if calls.Load() != 3 {
		t.Fatal("re-read cached pages")
	}
	next()
	until(t, s, tt, "in flight", func() bool { return calls.Load() == 4 })
	v := s.comments
	s.readComments(v)
	click(t, s, tt, locales.TrackInfoClose())
	until(t, s, tt, "canceled", func() bool {
		select {
		case <-canceled:
			return s.comments == nil && len(v.pages) == 0 && calls.Load() == 4
		default:
			return false
		}
	})
}
