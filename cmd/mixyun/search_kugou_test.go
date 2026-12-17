package main

import (
	"context"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestKugouSearchScope shows Kugou's results under All and its own scope,
// and leaves them out once the source is turned off, without changing the
// cached response.
func TestKugouSearchScope(t *testing.T) {
	s := newTestShell(t)
	if s.sourceOn(media.SourceKugou) {
		t.Fatal("Kugou is on by default")
	}
	s.set.SourcesOff = slices.DeleteFunc(s.set.SourcesOff, func(k string) bool { return k == settings.SourceKugou })
	tt := testerOf(t, s, 1280, 1400)
	track := media.Track{ID: "kg:0123456789ABCDEF0123456789ABCDEF", Source: media.SourceKugou, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}}
	response := app.SearchResponse{Additional: map[media.Source]media.SearchResults{media.SourceKugou: {Tracks: []media.Track{track}}}}
	s.loads["search:qingtian"] = &loaded[app.SearchResponse]{done: true, value: response}
	s.searchScope = kugouScope
	show(s, tt, searchPath("qingtian"))
	if !tt.HasText(track.Title) || !tt.HasText("酷狗音乐") {
		t.Fatalf("missing Kugou result: %q", tt.Texts())
	}
	if got := mergeResults(s.ofSourcesOn(response), kugouScope); len(got.Tracks) != 1 || got.Tracks[0].ID != track.ID {
		t.Fatal(got)
	}
	s.set.SourcesOff = []string{settings.SourceKugou}
	if slices.Contains(s.searchScopes(), kugouScope) || len(mergeResults(s.ofSourcesOn(response), allScope).Tracks) != 0 {
		t.Error("disabled Kugou result visible")
	}
	if len(response.Additional[media.SourceKugou].Tracks) != 1 {
		t.Error("cached results mutated")
	}
}

func TestKugouAndPluginSearchScopes(t *testing.T) {
	s := newTestShell(t)
	s.set.SourcesOff = slices.DeleteFunc(s.set.SourcesOff, func(k string) bool { return k == settings.SourceKugou })
	remove, source := registerDesktopSource(t, s, "kugou", "Kugou plugin",
		func(context.Context, string) ([]media.Track, error) { return nil, nil })
	t.Cleanup(remove)
	native := media.Track{ID: "kg:0123456789ABCDEF0123456789ABCDEF", Source: media.SourceKugou}
	plugin := media.Track{ID: media.PluginSourceID("kugou", "kugou", "ABC"), Source: source}
	response := app.SearchResponse{Additional: map[media.Source]media.SearchResults{
		media.SourceKugou: {Tracks: []media.Track{native}},
		source:            {Tracks: []media.Track{plugin}},
	}}
	scopes, labels := s.searchScopes(), s.searchScopeLabels()
	for _, tc := range []struct {
		scope int
		label string
		track media.Track
	}{
		{kugouScope, "酷狗音乐", native},
		{pluginScopeBase, "Kugou plugin", plugin},
	} {
		if !slices.Contains(scopes, tc.scope) || tc.scope >= len(labels) || labels[tc.scope] != tc.label {
			t.Fatalf("scope %d: want label %q, scopes %v have labels %v", tc.scope, tc.label, scopes, labels)
		}
		got := mergeResults(response, tc.scope, s.pluginSearchSources()...)
		if len(got.Tracks) != 1 || got.Tracks[0].ID != tc.track.ID {
			t.Errorf("scope %q: want %q, got %+v", tc.label, tc.track.ID, got.Tracks)
		}
	}
	if got := mergeResults(response, allScope, s.pluginSearchSources()...); len(got.Tracks) != 2 {
		t.Errorf("All should include both sources, got %+v", got.Tracks)
	}
}

// TestKugouSourceSettings keeps Kugou a music source the user may turn on
// and off, shown by its Chinese name, and Reset to default keeps it off.
func TestKugouSourceSettings(t *testing.T) {
	if !slices.Contains(settings.MusicSources, settings.SourceKugou) {
		t.Fatal("Kugou is not a music source")
	}
	if sourceLabel(settings.SourceKugou) != "酷狗音乐" || sourceName(media.SourceKugou) != "酷狗音乐" {
		t.Errorf("labels = %q, %q", sourceLabel(settings.SourceKugou), sourceName(media.SourceKugou))
	}
	s := newTestShell(t)
	if s.sourceOn(media.SourceKugou) || s.sourcesChanged() {
		t.Error("Kugou is on or changed by default")
	}
	s.set.SourcesOff = slices.DeleteFunc(s.set.SourcesOff, func(k string) bool { return k == settings.SourceKugou })
	if !s.sourceOn(media.SourceKugou) || !s.sourcesChanged() {
		t.Error("Kugou cannot be turned on")
	}
	s.set.SourcesOff = []string{settings.SourceKugou}
	if s.sourcesChanged() {
		t.Error("new install reads as changed")
	}
	s.set.SourcesOff = []string{settings.SourceKugou, settings.SourceYouTube}
	if !s.sourcesChanged() {
		t.Error("YouTube off reads as default")
	}
}

// TestKugouFavoriteEntry adds a Kugou search result to liked songs from its
// menu, lists it under Liked, and takes it back out, without asking Kugou's
// servers for the library write.
func TestKugouFavoriteEntry(t *testing.T) {
	s := newTestShell(t)
	s.set.SourcesOff = slices.DeleteFunc(s.set.SourcesOff, func(k string) bool { return k == settings.SourceKugou })
	track := media.Track{ID: "kg:0123456789ABCDEF0123456789ABCDEF", Source: media.SourceKugou, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000}
	response := app.SearchResponse{Additional: map[media.Source]media.SearchResults{media.SourceKugou: {Tracks: []media.Track{track}}}}
	s.loads["search:qingtian"] = &loaded[app.SearchResponse]{done: true, value: response}
	s.searchScope = kugouScope
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("qingtian"))
	if !tt.HasText(track.Title) {
		t.Fatalf("missing Kugou search result: %q", tt.Texts())
	}
	if err := tt.RightClick(track.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.PanelLike()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	eventually(t, s, "the Kugou favorite", func() bool { return s.a.IsLiked(track.ID) })
	show(s, tt, "/library/liked")
	if !tt.HasText(track.Title) {
		t.Fatalf("Liked songs doesn't list the Kugou favorite: %q", tt.Texts())
	}
	if err := tt.RightClick(track.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.PanelUnlike()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	eventually(t, s, "the Kugou favorite taken back", func() bool { return !s.a.IsLiked(track.ID) })
}
