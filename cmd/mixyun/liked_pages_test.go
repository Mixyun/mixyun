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

func registerLikedPages(t *testing.T, s *shell, id string, read pluginsources.LikedPageFunc) media.Source {
	t.Helper()
	remove, err := s.a.PluginSources().Register(id, id, "src", id, []string{"example.org"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
		pluginsources.Options{Liked: func(context.Context) ([]media.Track, error) { t.Error("loaded the whole library"); return nil, nil }, LikedPage: read})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(remove)
	return media.PluginSource(id, "src")
}

func TestLikedPagesInLibrary(t *testing.T) {
	s := newTestShell(t)
	var first, next atomic.Int32
	src := registerLikedPages(t, s, "online", func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
		a := media.Track{ID: "a", Title: "First remote"}
		if cursor == "" {
			first.Add(1)
			return pluginsources.LikedPage{Tracks: []media.Track{a}, NextCursor: "next"}, nil
		}
		if next.Add(1) == 1 {
			return pluginsources.LikedPage{}, errors.New("secret failure")
		}
		return pluginsources.LikedPage{Tracks: []media.Track{a, {ID: "b", Title: "Second remote"}}}, nil
	})
	local := testTracks[0]
	if err := s.svc.Collection.SetLiked(t.Context(), local, true); err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 1280, 1200)
	show(s, tt, "/library/liked")
	waitText(t, s, tt, "First remote")
	if first.Load() != 1 || next.Load() != 0 || !tt.HasText(local.Title) {
		t.Fatal(tt.Texts())
	}
	more := s.lk.sentence(locales.LibraryMoreLiked("online", "1"))
	click(t, s, tt, more)
	waitText(t, s, tt, locales.PluginDiagnosticsReason("PLUGIN_ERROR"))
	if !tt.HasText("First remote") || tt.HasText("secret failure") {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, s.lk.sentence(locales.SearchMoreRetry("online")))
	waitText(t, s, tt, "Second remote")
	if len(s.tools["liked"].view.tracks) != 3 || tt.HasText(more) || s.a.IsLiked(media.ID(src, "b")) {
		t.Fatal(tt.Texts())
	}
	show(s, tt, libraryPath(string(src)))
	waitText(t, s, tt, "Second remote")
	if first.Load() != 1 || next.Load() != 2 {
		t.Fatalf("cache missed: %d %d", first.Load(), next.Load())
	}
}

func TestLikedPagesCancel(t *testing.T) {
	for _, action := range []string{"leave", "refresh"} {
		t.Run(action, func(t *testing.T) {
			s := newTestShell(t)
			var first, next atomic.Int32
			canceled := make(chan struct{}, 2)
			src := registerLikedPages(t, s, "demo", func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
				if cursor == "" {
					title := "Before"
					if first.Add(1) > 1 {
						title = "Updated"
					}
					return pluginsources.LikedPage{Tracks: []media.Track{{ID: "one", Title: title}}, NextCursor: "more"}, nil
				}
				next.Add(1)
				<-ctx.Done()
				canceled <- struct{}{}
				return pluginsources.LikedPage{Tracks: []media.Track{{ID: "late", Title: "Late"}}}, nil
			})
			tt := tester(t, s)
			show(s, tt, "/library/liked")
			waitText(t, s, tt, "Before")
			key, l := s.pluginLiked(src)
			s.nextLiked(key, src, l)
			s.nextLiked(key, src, l)
			until(t, s, tt, "next page requested", func() bool { return next.Load() > 0 })
			if action == "leave" {
				show(s, tt, "/library/history")
			} else {
				pressRefresh(t, tt)
				waitText(t, s, tt, "Updated")
			}
			until(t, s, tt, "canceled", func() bool { return len(canceled) == 1 && len(s.likedRequests) == 0 })
			if action == "leave" {
				show(s, tt, "/library/liked")
				waitText(t, s, tt, "Before")
			}
			if tt.HasText("Late") || next.Load() != 1 {
				t.Fatal(tt.Texts())
			}
		})
	}
}

func TestLikedPagesPhoneAndConcurrentSources(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	release := make(chan struct{})
	for _, name := range []string{"alpha", "beta"} {
		registerLikedPages(t, s, name, func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
			if cursor == "" {
				return pluginsources.LikedPage{Tracks: []media.Track{{ID: "1", Title: name + " first"}}, NextCursor: "more"}, nil
			}
			if name == "alpha" {
				select {
				case <-ctx.Done():
					return pluginsources.LikedPage{}, ctx.Err()
				case <-release:
				}
			}
			return pluginsources.LikedPage{Tracks: []media.Track{{ID: "2", Title: name + " second"}}}, nil
		})
	}
	tt := testerOf(t, s, 360, 800)
	tapTab(s, tt, 360, 800, 0, 2)
	for _, name := range []string{"alpha", "beta"} {
		label := s.lk.sentence(locales.LibraryMoreLiked(name, "1"))
		waitText(t, s, tt, label)
		tapOn(t, s, tt, label)
	}
	waitText(t, s, tt, "beta second")
	close(release)
	waitText(t, s, tt, "alpha second")
	if len(s.tools["liked"].view.tracks) != 4 || !tt.HasText("beta second") {
		t.Fatal(tt.Texts())
	}
}
