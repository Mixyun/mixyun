package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

func TestNativePluginAccountAndLibrary(t *testing.T) {
	s := newTestShell(t)
	var signedIn atomic.Bool
	var removedElsewhere atomic.Bool
	track := media.Track{ID: "track", Title: "Plugin favorite"}
	list := media.Playlist{ID: "personal", Title: "Plugin personal playlist", TrackCount: 1}
	reg := s.a.PluginSources()
	remove, err := reg.Register("native-test", "Audio Test", "src", "Audio Test", []string{"*.example.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
		pluginsources.Options{
			Auth: pluginsources.AuthHooks{
				Status: func(context.Context) (pluginsources.AccountStatus, error) {
					return pluginsources.AccountStatus{SignedIn: signedIn.Load(), Name: "Test listener"}, nil
				},
				SignOut: func(context.Context) error { signedIn.Store(false); return nil },
				Start: func(context.Context) (pluginsources.QRChallenge, error) {
					return pluginsources.QRChallenge{URL: "https://music.example.com/login?key=one", Key: "one"}, nil
				},
				Poll: func(context.Context, string) (pluginsources.QRResult, error) {
					signedIn.Store(true)
					return pluginsources.QRResult{Status: pluginsources.QRSignedIn}, nil
				},
			},
			Playlists: func(context.Context) ([]media.Playlist, error) { return []media.Playlist{list}, nil },
			Playlist: func(context.Context, string) (media.Playlist, error) {
				p := list
				p.Tracks = []media.Track{track}
				return p, nil
			},
			Liked: func(context.Context) ([]media.Track, error) {
				if removedElsewhere.Load() {
					return nil, nil
				}
				return []media.Track{track}, nil
			},
			Home: func(context.Context) ([]pluginsources.HomeShelf, error) {
				return []pluginsources.HomeShelf{{Key: "daily", Title: "Daily recommendations", Tracks: []media.Track{track}}}, nil
			},
		})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	defer s.cancelPluginQR()
	localTrack := media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Local favorite"}
	if err := s.svc.Collection.SetLiked(t.Context(), localTrack, true); err != nil {
		t.Fatal(err)
	}
	localList, err := s.svc.Collection.CreatePlaylist("Local playlist", "", []media.Track{localTrack})
	if err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 1280, 2000)
	source := media.PluginSource("native-test", "src")
	sourcePath := libraryPath(string(source))
	show(s, tt, "/library/mixes")
	click(t, s, tt, s.lk.words("Audio Test"))
	if got := s.router.Location(); got != sourcePath {
		t.Fatalf("source tab opened %q, want %q", got, sourcePath)
	}
	waitText(t, s, tt, locales.AccountSettingsPluginSignedOut())
	show(s, tt, "/settings/accounts")
	waitText(t, s, tt, locales.AccountSettingsPluginSignedOut())
	click(t, s, tt, locales.AccountSettingsPluginQRSignIn())
	waitText(t, s, tt, locales.AccountSettingsPluginQRWaiting())
	click(t, s, tt, locales.ShortcutsCancel())
	if signedIn.Load() || s.pluginQR != nil {
		t.Fatal("canceling left a login active")
	}
	click(t, s, tt, locales.AccountSettingsPluginQRSignIn())
	waitText(t, s, tt, locales.AccountSettingsSignedInAs("Test listener"))
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true}
	s.loads["home:spotify"] = &loaded[[]media.Shelf]{done: true}
	show(s, tt, "/")
	waitText(t, s, tt, locales.HomeSourcePlaylists("Audio Test"))
	waitText(t, s, tt, locales.TilesScrollOn("Daily recommendations"))
	click(t, s, tt, s.lk.words("Audio Test"))
	if s.set.HomePivot != string(source) || !tt.HasText(locales.TilesScrollOn("Daily recommendations")) {
		t.Fatal("plugin Home tab did not show its feed")
	}
	show(s, tt, "/library/liked")
	waitText(t, s, tt, track.Title)
	if !tt.HasText(localTrack.Title) || len(s.tools["liked"].view.tracks) != 2 {
		t.Fatal("local and plugin favorites should share the same track list")
	}
	// A second client removes and re-adds its favorite. Refresh the
	// visible library through the same shortcut as the listener.
	for _, removed := range []bool{true, false} {
		removedElsewhere.Store(removed)
		pressRefresh(t, tt)
		until(t, s, tt, "remote favorites refresh", func() bool {
			return !s.refreshing() && tt.HasText(track.Title) != removed
		})
		if !tt.HasText(localTrack.Title) || !s.a.IsLiked(localTrack.ID) || s.a.IsLiked(media.ID(source, track.ID)) {
			t.Fatal("refreshing remote favorites changed the local library")
		}
	}
	show(s, tt, "/library/mixes")
	waitText(t, s, tt, list.Title)
	if !tt.HasText(localList.Title) {
		t.Fatal("local playlist missing beside the plugin playlist")
	}
	click(t, s, tt, s.lk.words("Audio Test"))
	tt.Advance(time.Second)
	waitText(t, s, tt, list.Title)
	waitText(t, s, tt, track.Title)
	if tt.HasText(localTrack.Title) || !tt.HasText(locales.TilesScrollOn(locales.LibraryPlaylists())) {
		t.Fatalf("the plugin's own tab showed the wrong layout: %q", tt.Texts())
	}
	click(t, s, tt, list.Title)
	want := playlistPath(media.PluginSourceID("native-test", "src", list.ID))
	if got := s.router.Location(); got != want {
		t.Fatalf("opened %q, want %q", got, want)
	}
	waitText(t, s, tt, track.Title)
	click(t, s, tt, locales.TracksPlay(track.Title))
	s.settle(t, func(st player.State) bool {
		return len(st.Queue) == 1 && st.Queue[0].Track.ID == media.PluginSourceID("native-test", "src", track.ID)
	})
	if err := reg.SignOut(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	show(s, tt, "/library/mixes")
	if tt.HasText(list.Title) {
		t.Fatal("the signed-out account's playlist stayed in the library")
	}
	t.Run("phone", func(t *testing.T) {
		asDevice(t, "android", 390, 844)
		tt := testerOf(t, s, 390, 844)
		show(s, tt, "/library")
		label := s.lk.words("Audio Test")
		if !reveal(tt, label) {
			t.Fatal("the plugin source is unreachable below the playlist shelf")
		}
		tapOn(t, s, tt, label)
		if got := s.router.Location(); got != sourcePath {
			t.Fatalf("source row opened %q, want %q", got, sourcePath)
		}
		waitText(t, s, tt, locales.AccountSettingsPluginSignedOut())
	})
	remove()
	show(s, tt, sourcePath)
	if tt.HasText(s.lk.words("Audio Test")) || tt.HasText(list.Title) {
		t.Fatal("the removed source stayed in the library")
	}
}
