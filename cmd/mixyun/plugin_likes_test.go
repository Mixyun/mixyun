package main

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPluginLikeMenu(t *testing.T) {
	s := newTestShell(t)
	reg := s.a.PluginSources()
	src := media.PluginSource("native-test", "src")
	var account atomic.Value
	account.Store("001")
	var writes atomic.Int32
	remove, err := reg.Register("native-test", "Audio Test", "src", "Audio Test", []string{"*.example.com"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
		Auth: pluginsources.AuthHooks{Status: func(context.Context) (pluginsources.AccountStatus, error) {
			return pluginsources.AccountStatus{SignedIn: true, Name: "Listener", ID: account.Load().(string)}, nil
		}, SignOut: func(context.Context) error { return nil }},
		Liked: func(context.Context) ([]media.Track, error) { return nil, nil },
		SetLiked: func(_ context.Context, id string, on bool, expected string) error {
			if id != "song" || expected != "001" || on != (writes.Load() == 0) {
				t.Errorf("unexpected write %s %t %s", id, on, expected)
			}
			writes.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	song := media.Track{Source: src, ID: media.ID(src, "song"), Title: "Song to save"}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Album", Tracks: []media.Track{song}}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	choose := func(label string) {
		t.Helper()
		if err := tt.RightClick(song.Title); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatal(err)
		}
		tt.CloseMenu()
		waitText(t, s, tt, locales.PluginLikeConfirm(label, song.Title, "Listener (001)"))
	}
	add, removeLabel := locales.PluginLikeAdd("Audio Test"), locales.PluginLikeRemove("Audio Test")
	choose(add)
	click(t, s, tt, locales.ShortcutsCancel())
	if writes.Load() != 0 {
		t.Fatal("cancel wrote to service")
	}
	for i, label := range []string{add, removeLabel} {
		likedKey, listsKey := "plugin-liked:"+string(src), "plugin-lists:"+string(src)
		s.loads[likedKey] = &loaded[[]media.Track]{done: true}
		s.loads[listsKey] = &loaded[[]media.Playlist]{done: true}
		choose(label)
		click(t, s, tt, locales.PluginLikeOnce())
		until(t, s, tt, "favorite change", func() bool { return !s.pluginLikeBusy && writes.Load() == int32(i+1) })
		if s.a.IsLiked(song.ID) {
			t.Fatal("local heart changed")
		}
		if s.loads[likedKey] != nil || s.loads[listsKey] != nil {
			t.Fatal("remote favorites or playlist counts still cached")
		}
	}
	choose(add)
	account.Store("002")
	click(t, s, tt, locales.PluginLikeOnce())
	until(t, s, tt, "switch", func() bool { return !s.pluginLikeBusy })
	if writes.Load() != 2 {
		t.Fatal("changed account received a write")
	}
}
