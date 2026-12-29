package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestSearchPagesRetryAndAppend(t *testing.T) {
	s := newTestShell(t)
	var calls atomic.Int32
	source := media.PluginSource("paged", "test")
	first := media.Track{ID: "first", Title: "Original", Artists: []media.Ref{{Name: "Alice"}}}
	second := media.Track{ID: "second", Title: "Another song", Artists: []media.Ref{{Name: "Bob"}}}
	remove, err := s.a.PluginSources().RegisterCatalog("paged", "Plugin", "test", "Paged", []string{"example.org"}, func(ctx context.Context, q, cursor string) (pluginsources.SearchPage, error) {
		n := calls.Add(1)
		if q != "songs" {
			t.Errorf("query %q", q)
		}
		if cursor == "" {
			return pluginsources.SearchPage{Tracks: []media.Track{first}, NextCursor: "two"}, nil
		}
		if cursor != "two" {
			t.Errorf("cursor %q", cursor)
		}
		if n == 2 {
			return pluginsources.SearchPage{}, errors.New("offline")
		}
		return pluginsources.SearchPage{Tracks: []media.Track{first, second, second}}, nil
	}, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	results, err := s.svc.Catalog.RetrySource(t.Context(), "songs", source)
	if err != nil || results.NextTracks == nil {
		t.Fatalf("catalog: %v", err)
	}
	other := media.Track{ID: "yt:other", Title: "Other source", Source: media.SourceYouTube}
	cache := &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{Additional: map[media.Source]media.SearchResults{source: results}, YouTube: media.SearchResults{Tracks: []media.Track{other}}}}
	s.loads["search:songs"] = cache
	s.searchPivot = 1
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("songs"))
	more, retry := locales.SearchMoreSongs("Paged"), locales.SearchMoreRetry("Paged")
	click(t, s, tt, more)
	waitText(t, s, tt, retry)
	if !tt.HasText(first.Title) || len(cache.value.Additional[source].Tracks) != 1 {
		t.Fatal("lost first page")
	}
	click(t, s, tt, retry)
	waitText(t, s, tt, second.Title)
	got := cache.value.Additional[source]
	if len(got.Tracks) != 2 || got.Tracks[0].Title != first.Title || got.Tracks[1].Title != second.Title || got.NextTracks != nil || len(cache.value.YouTube.Tracks) != 1 || calls.Load() != 3 || len(results.Tracks) != 1 {
		t.Fatalf("after retry: %+v (%d calls)", got, calls.Load())
	}
	if tt.HasText(more) || tt.HasText(retry) {
		t.Fatal("unexpected next page")
	}
}

func TestSearchPagesConcurrentAndCancel(t *testing.T) {
	s := newTestShell(t)
	cache := &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{Additional: map[media.Source]media.SearchResults{}}}
	s.loads["search:more"] = cache
	var calls atomic.Int32
	a, b := media.PluginSource("alpha", "alpha"), media.PluginSource("beta", "beta")
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)
	for _, id := range []string{"alpha", "beta"} {
		remove, source := registerDesktopSource(t, s, id, id, func(context.Context, string) ([]media.Track, error) {
			t.Error("repeated first search")
			return nil, nil
		})
		defer remove()
		cache.value.Additional[source] = media.SearchResults{
			Tracks: []media.Track{{ID: media.ID(source, "1"), Source: source, Title: id + " one"}},
			NextTracks: func(ctx context.Context) (media.SearchResults, error) {
				calls.Add(1)
				select {
				case <-release:
				case <-ctx.Done():
					return media.SearchResults{}, ctx.Err()
				}
				return media.SearchResults{Tracks: []media.Track{{ID: media.ID(source, "2"), Source: source, Title: id + " two"}}, NextTracks: func(ctx context.Context) (media.SearchResults, error) {
					started <- struct{}{}
					<-ctx.Done()
					canceled <- struct{}{}
					return media.SearchResults{Tracks: []media.Track{{ID: media.ID(source, "3"), Source: source, Title: "stale"}}}, nil
				}}, nil
			},
		}
	}
	s.searchPivot = 1
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("more"))
	run := s.searchRun
	if run == nil {
		t.Fatal("missing cached run")
	}
	s.loadMoreSongs(run, a)
	s.loadMoreSongs(run, a)
	s.loadMoreSongs(run, b)
	close(release)
	waitFor(t, s, func() bool { return len(run.pages) == 0 })
	if calls.Load() != 2 || len(cache.value.Additional[a].Tracks) != 2 || len(cache.value.Additional[b].Tracks) != 2 {
		t.Fatalf("lost concurrent updates: %+v", cache.value.Additional)
	}
	s.loadMoreSongs(run, b)
	waitFor(t, s, func() bool { return len(started) == 1 })
	show(s, tt, "/library/liked")
	waitFor(t, s, func() bool { return len(canceled) == 1 })
	if len(cache.value.Additional[b].Tracks) != 2 || s.searchRun != nil {
		t.Fatal("stale result after leaving")
	}
}

func TestSearchPagesFromUnifiedSearch(t *testing.T) {
	s := newTestShell(t)
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceYouTubeMusic, settings.SourceYouTube, settings.SourceSpotify}
	})
	var calls atomic.Int32
	remove, err := s.a.PluginSources().RegisterCatalog("fresh", "Plugin", "test", "Fresh", []string{"example.org"}, func(ctx context.Context, q, cursor string) (pluginsources.SearchPage, error) {
		calls.Add(1)
		if cursor == "" {
			return pluginsources.SearchPage{Tracks: []media.Track{{ID: "a", Title: "First song"}}, NextCursor: "b"}, nil
		}
		return pluginsources.SearchPage{Tracks: []media.Track{{ID: "b", Title: "Second song"}}}, nil
	}, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	s.searchPivot = 1
	tt := testerOf(t, s, 1280, 1200)
	show(s, tt, searchPath("fresh"))
	more := locales.SearchMoreSongs("Fresh")
	waitText(t, s, tt, more)
	click(t, s, tt, more)
	waitText(t, s, tt, "Second song")
	if !tt.HasText("First song") || calls.Load() != 2 {
		t.Fatalf("calls=%d, songs=%q", calls.Load(), tt.Texts())
	}
}
