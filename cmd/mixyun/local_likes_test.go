package main

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

func TestManageLocalLikes(t *testing.T) {
	s := newTestShell(t)
	var writes atomic.Int32
	var want []string
	for _, name := range []string{"alpha", "beta"} {
		want = append(want, media.PluginSourceID(name, "music", "same"))
		remove, err := s.a.PluginSources().Register(name, name, "music", name, []string{"example.org"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
			Auth: pluginsources.AuthHooks{Status: func(context.Context) (pluginsources.AccountStatus, error) {
				return pluginsources.AccountStatus{SignedIn: true, ID: "1"}, nil
			}, SignOut: func(context.Context) error { return nil }},
			Liked: func(context.Context) ([]media.Track, error) {
				return []media.Track{{ID: "same", Title: name + " song"}}, nil
			},
			SetLiked: func(context.Context, string, bool, string) error { writes.Add(1); return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(remove)
	}
	tt := testerOf(t, s, 1280, 960)
	show(s, tt, "/library/liked")
	waitText(t, s, tt, "alpha song")
	waitText(t, s, tt, "beta song")
	clickRow(t, s, tt, ui.Cmd, "beta song")
	clickRow(t, s, tt, 0, "alpha song")
	choose := func(label, body string) {
		t.Helper()
		click(t, s, tt, s.lk.sentence(locales.TrackSelectLocal()))
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatalf("%v menu: %v", err, tt.Menu())
		}
		tt.CloseMenu()
		waitText(t, s, tt, body)
	}
	add := func() { choose(locales.TrackSelectLocalAdd(), locales.TrackSelectLocalAddConfirm(2)) }
	add()
	click(t, s, tt, locales.ShortcutsCancel())
	if len(s.svc.Collection.Liked()) != 0 {
		t.Fatal("saved before confirmation")
	}
	add()
	click(t, s, tt, locales.TrackSelectLocalSave())
	until(t, s, tt, "local save", func() bool { return !s.localLikesBusy && len(s.svc.Collection.Liked()) == 2 })
	if got := s.svc.Collection.LikedIDs(); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	if len(s.tools["liked"].view.tracks) != 2 {
		t.Fatal("duplicated remote likes")
	}
	choose(locales.TrackSelectLocalRemove(), locales.TrackSelectLocalRemoveConfirm(2))
	click(t, s, tt, locales.LibraryRemove())
	until(t, s, tt, "local removal", func() bool { return !s.localLikesBusy && len(s.svc.Collection.Liked()) == 0 })
	if writes.Load() != 0 || !tt.HasText("alpha song") || !tt.HasText("beta song") {
		t.Fatal(writes.Load(), tt.Texts())
	}
	add()
	if err := s.a.PluginSources().SignOut(t.Context(), media.PluginSource("alpha", "music")); err != nil {
		t.Fatal(err)
	}
	click(t, s, tt, locales.TrackSelectLocalSave())
	if s.localLikesBusy || len(s.svc.Collection.Liked()) != 0 || len(s.picks.ids) != 0 {
		t.Fatal("stale selection confirmed")
	}
}

func TestManageLocalLikesPhone(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	al := pullAlbum(s, 4).value
	tt := testerOf(t, s, 390, 844)
	show(s, tt, albumPath(al.ID))
	waitText(t, s, tt, al.Tracks[0].Title)
	s.pickClick("album", 0, al.Tracks[0], al.Tracks, ui.Cmd)
	settle(tt)
	tapOn(t, s, tt, s.lk.sentence(locales.TrackSelectLocal()))
	tapOn(t, s, tt, locales.TrackSelectLocalAdd())
	waitText(t, s, tt, locales.TrackSelectLocalAddConfirm(1))
	tapOn(t, s, tt, locales.TrackSelectLocalSave())
	until(t, s, tt, "saved", func() bool { return !s.localLikesBusy && s.a.IsLiked(al.Tracks[0].ID) })
}
