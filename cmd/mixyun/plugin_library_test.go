package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

func TestLibraryAccountRecovery(t *testing.T) {
	for _, tab := range []string{"liked", "mixes"} {
		t.Run(tab, func(t *testing.T) {
			s := newTestShell(t)
			var checks, reads, healthy atomic.Int32
			register := func(id string, opts pluginsources.Options) {
				t.Helper()
				remove, err := s.a.PluginSources().Register(id, id, "src", id, []string{"example.org"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, opts)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(remove)
			}
			for _, name := range []string{"working", "offline"} {
				var opts pluginsources.Options
				if name == "offline" {
					opts.Auth = pluginsources.AuthHooks{Status: func(context.Context) (pluginsources.AccountStatus, error) {
						if checks.Add(1) == 1 {
							return pluginsources.AccountStatus{}, context.DeadlineExceeded
						}
						return pluginsources.AccountStatus{SignedIn: true, ID: "123"}, nil
					}, SignOut: func(context.Context) error { return nil }}
				}
				load := func() error {
					if name == "working" {
						healthy.Add(1)
						return nil
					}
					if reads.Add(1) == 1 {
						return errors.New("private provider message")
					}
					return nil
				}
				if tab == "liked" {
					opts.Liked = func(context.Context) ([]media.Track, error) {
						return []media.Track{{ID: "song", Title: name + " result"}}, load()
					}
				} else {
					opts.Playlists = func(context.Context) ([]media.Playlist, error) {
						return []media.Playlist{{ID: "mix", Title: name + " result"}}, load()
					}
					opts.Playlist = func(context.Context, string) (media.Playlist, error) { return media.Playlist{}, nil }
				}
				register(name, opts)
			}
			tt := testerOf(t, s, 1280, 1600)
			show(s, tt, libraryPath(tab))
			waitText(t, s, tt, "working result")
			waitText(t, s, tt, locales.PluginDiagnosticsReason("TIMEOUT"))
			if reads.Load() != 0 {
				t.Fatal("requested a collection before confirming the account")
			}
			retry := func() { click(t, s, tt, s.lk.sentence(locales.WidgetsTryAgain())) }
			retry()
			waitText(t, s, tt, locales.PluginDiagnosticsReason("PLUGIN_ERROR"))
			if tt.HasText("private provider message") || !tt.HasText("working result") {
				t.Fatal(tt.Texts())
			}
			retry()
			waitText(t, s, tt, "offline result")
			if !tt.HasText("working result") || checks.Load() != 2 || reads.Load() != 2 || healthy.Load() != 1 {
				t.Fatalf("checks=%d reads=%d healthy=%d: %v", checks.Load(), reads.Load(), healthy.Load(), tt.Texts())
			}
		})
	}
}

func TestLibraryAccountFailureIsNotEmpty(t *testing.T) {
	s := newTestShell(t)
	remove, err := s.a.PluginSources().Register("reader", "Demo", "src", "Demo", []string{"example.org"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
		Auth: pluginsources.AuthHooks{Status: func(context.Context) (pluginsources.AccountStatus, error) {
			return pluginsources.AccountStatus{}, context.DeadlineExceeded
		}, SignOut: func(context.Context) error { return nil }},
		Liked: func(context.Context) ([]media.Track, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	tt := tester(t, s)
	show(s, tt, "/library/liked")
	waitText(t, s, tt, locales.PluginDiagnosticsReason("TIMEOUT"))
	if tt.HasText(s.lk.words(locales.LibraryNothingLiked())) {
		t.Fatal("failed request displayed an empty library")
	}
	show(s, tt, "/library/mixes")
	if tt.HasText(locales.PluginDiagnosticsReason("TIMEOUT")) {
		t.Fatal("liked-only error shown among playlists")
	}
}

func TestLibraryReadRedactsErrors(t *testing.T) {
	for code, err := range map[string]error{
		"AUTH_EXPIRED": &plugins.SourceError{Code: "AUTH_EXPIRED"},
		"TIMEOUT":      context.DeadlineExceeded,
		"PLUGIN_ERROR": errors.New("private URL"),
	} {
		value, safe := libraryRead("unconfirmed", err)
		if value != "" || safe == nil || safe.Error() != locales.PluginDiagnosticsReason(code) {
			t.Fatalf("%q: %q, %v", code, value, safe)
		}
	}
}

func TestPhoneLibraryPlaylistFailure(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	var calls atomic.Int32
	remove, err := s.a.PluginSources().Register("lists", "Demo", "src", "Demo", []string{"example.org"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
			Playlists: func(context.Context) ([]media.Playlist, error) {
				if calls.Add(1) == 1 {
					return nil, context.DeadlineExceeded
				}
				return []media.Playlist{{ID: "a", Title: "Recovered playlist"}}, nil
			}, Playlist: func(context.Context, string) (media.Playlist, error) { return media.Playlist{}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	tt := testerOf(t, s, 360, 800)
	tapTab(s, tt, 360, 800, 0, 2)
	tapOn(t, s, tt, s.lk.words(locales.LibraryMixes()))
	waitText(t, s, tt, locales.PluginDiagnosticsReason("TIMEOUT"))
	if tt.HasText(locales.HomeEditNoPlaylists()) {
		t.Fatal("failed playlist read displayed as empty")
	}
	tapOn(t, s, tt, s.lk.sentence(locales.WidgetsTryAgain()))
	waitText(t, s, tt, "Recovered playlist")
	if calls.Load() != 2 || s.router.CanGoBack() {
		t.Fatal("retry reopened library or repeated the request")
	}
}
