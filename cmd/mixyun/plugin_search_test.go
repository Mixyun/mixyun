package main

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

func registerDesktopSource(t testing.TB, s *shell, id, name string, search func(context.Context, string) ([]media.Track, error)) (func(), media.Source) {
	t.Helper()
	remove, err := s.a.PluginSources().Register(id, "Plugin", id, name, []string{"*.kugou.com"}, search,
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg"}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	return remove, media.PluginSource(id, id)
}

func TestPluginSourceDesktopSearchScopeAndPlay(t *testing.T) {
	s := newTestShell(t)
	search := func(context.Context, string) ([]media.Track, error) { return nil, nil }
	remove, source := registerDesktopSource(t, s, "kugou", "酷狗音乐", search)
	defer remove()
	track := media.Track{ID: media.PluginSourceID("kugou", "kugou", "ABCDEF0123456789ABCDEF0123456789"),
		Source: source, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000}
	response := app.SearchResponse{Additional: map[media.Source]media.SearchResults{source: {Tracks: []media.Track{track}}}}
	builtIn := media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Built-in search result"}
	response.YouTube.Tracks = []media.Track{builtIn}
	if got := mergeResults(response, allScope, source); len(got.Tracks) != 2 || got.Tracks[0].ID != builtIn.ID || got.Tracks[1].ID != track.ID {
		t.Fatalf("all sources = %+v", got.Tracks)
	}
	response.YouTube.Tracks = nil
	s.loads["search:晴天"] = &loaded[app.SearchResponse]{done: true, value: response}
	s.searchScope = pluginScopeBase
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("晴天"))
	if !tt.HasText(track.Title) || !tt.HasText("酷狗音乐") {
		t.Fatalf("plugin source scope didn't show: %q", tt.Texts())
	}
	if got := mergeResults(response, pluginScopeBase, s.pluginSearchSources()...); len(got.Tracks) != 1 || got.Tracks[0].ID != track.ID {
		t.Fatalf("scope results = %+v", got)
	}
	click(t, s, tt, locales.TracksPlay(track.Title))
	s.settle(t, func(st player.State) bool {
		return len(st.Queue) > 0 && st.Queue[0].Track.ID == track.ID
	})
	if got := s.p.State().Queue[0].Track.ID; got != track.ID {
		t.Fatalf("queue = %q, want %q", got, track.ID)
	}
	// Disabling the plugin drops its scope and its cached results, without
	// changing the cached answer itself.
	remove()
	show(s, tt, searchPath("晴天"))
	if !tt.HasText("No songs match.") || tt.HasText("酷狗音乐") {
		t.Fatalf("disabled plugin result still shows: %q", tt.Texts())
	}
	if got := mergeResults(s.ofSourcesOn(response), allScope, s.pluginSearchSources()...); len(got.Tracks) != 0 {
		t.Fatalf("disabled plugin still in results: %+v", got)
	}
	if len(response.Additional[source].Tracks) != 1 {
		t.Fatal("cached results were mutated")
	}
}

func TestPluginSourceSearchCancelsWhenLeaving(t *testing.T) {
	s := newTestShell(t)
	var calls atomic.Int32
	started, canceled := make(chan struct{}), make(chan struct{})
	search := func(ctx context.Context, _ string) ([]media.Track, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-ctx.Done()
			close(canceled)
		}
		return nil, ctx.Err()
	}
	remove, _ := registerDesktopSource(t, s, "kugou", "酷狗音乐", search)
	defer remove()
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("cancel"))
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the plugin source wasn't searched")
	}
	show(s, tt, "/library/liked")
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("leaving the search didn't cancel its plugin request")
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("the plugin source was searched %d times", got)
	}
}

func TestPluginSourceLargeListAsksOnce(t *testing.T) {
	s := newTestShell(t)
	var calls atomic.Int32
	search := func(context.Context, string) ([]media.Track, error) {
		calls.Add(1)
		return nil, nil
	}
	remove, source := registerDesktopSource(t, s, "kugou", "酷狗音乐", search)
	defer remove()
	tracks := make([]media.Track, 300)
	for i := range tracks {
		tracks[i] = media.Track{ID: media.PluginSourceID("kugou", "kugou", fmt.Sprintf("HASH%026d", i)),
			Source: source, Title: fmt.Sprintf("Song %03d", i), Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000}
	}
	s.loads["search:many"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		Additional: map[media.Source]media.SearchResults{source: {Tracks: tracks}},
	}}
	s.searchScope = pluginScopeBase
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("many"))
	for i := 0; i < 10; i++ {
		tt.Frame()
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("a cached search asked the plugin %d times", got)
	}
	if !tt.HasText("Song 000") {
		t.Fatalf("the plugin's results don't show: %q", tt.Texts())
	}
}

func TestPluginSourceFrameSnapshotStaysConsistent(t *testing.T) {
	s := newTestShell(t)
	remove, source := registerDesktopSource(t, s, "kugou", "Kugou plugin",
		func(context.Context, string) ([]media.Track, error) { return nil, nil })
	track := media.Track{ID: media.PluginSourceID("kugou", "kugou", "ABC"), Source: source, Title: "晴天"}
	response := app.SearchResponse{Additional: map[media.Source]media.SearchResults{source: {Tracks: []media.Track{track}}}}

	// A frame asks for scopes first. If the plugin unregisters the source
	// before the labels and the result selection are read, all three still
	// use the snapshot taken with the scopes.
	scopes := s.searchScopes()
	if !slices.Contains(scopes, pluginScopeBase) {
		t.Fatalf("no plugin scope in %v", scopes)
	}
	remove()
	labels := s.searchScopeLabels()
	if len(labels) <= pluginScopeBase || labels[pluginScopeBase] != "Kugou plugin" {
		t.Fatalf("labels %v do not name the plugin scope in %v", labels, scopes)
	}
	if got := mergeResults(response, pluginScopeBase, s.pluginSearchSources()...); len(got.Tracks) != 1 || got.Tracks[0].ID != track.ID {
		t.Fatalf("snapshot result = %+v", got)
	}

	// The next frame takes a new snapshot: the source and its cached
	// results are gone together.
	show(s, testerOf(t, s, 1280, 1400), searchPath("晴天"))
	if slices.Contains(s.searchScopes(), pluginScopeBase) || slices.Contains(s.searchScopeLabels(), "Kugou plugin") {
		t.Fatalf("the next frame kept a stale scope: %v / %v", s.searchScopes(), s.searchScopeLabels())
	}
	if got := mergeResults(s.ofSourcesOn(response), allScope, s.pluginSearchSources()...); len(got.Tracks) != 0 {
		t.Fatalf("the next frame still selects plugin results: %+v", got)
	}
}

// BenchmarkFrameInputs measures recurring work shared by all desktop pages.
func BenchmarkFrameInputs(b *testing.B) {
	s := newTestShell(b)
	for i := range 6 {
		id := fmt.Sprintf("source%d", i)
		remove, _ := registerDesktopSource(b, s, id, id, func(context.Context, string) ([]media.Track, error) { return nil, nil })
		b.Cleanup(remove)
	}
	s.captureSearchSources()
	cmds := s.commands()
	s.set.Shortcuts = map[string]string{"player.toggle": "Ctrl+Space", "player.next": "Alt+ArrowRight"}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		s.captureSearchSources()
		for _, cmd := range cmds {
			for _, keys := range s.shortcutsOf(cmd, &[2]string{}) {
				parseShortcut(keys)
			}
		}
	}
}
