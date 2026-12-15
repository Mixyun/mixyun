package main

import (
	"os"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestJellyfinSearchScope shows Jellyfin's selected-library results under
// All and its own scope, and hides them when the source is off.
func TestJellyfinSearchScope(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1400)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
		Jellyfin: app.JellyfinAccount{SignedIn: true, LibraryID: "lib-shared", LibraryName: "Music"},
	}}
	track := media.Track{ID: media.ID(media.SourceJellyfin, "srv-a.lib-shared.song1"), Source: media.SourceJellyfin, Title: "Blue in Green",
		Artists: []media.Ref{{Name: "Miles Davis"}}}
	response := app.SearchResponse{Additional: map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{track}}}}
	s.loads["search:blue"] = &loaded[app.SearchResponse]{done: true, value: response}
	s.searchScope = jellyfinScope
	show(s, tt, searchPath("blue"))
	if !tt.HasText(track.Title) || !tt.HasText("Jellyfin") {
		t.Fatalf("missing Jellyfin result: %q", tt.Texts())
	}
	if got := playedResults(response, allScope, s.shownResults); len(got.Tracks) != 1 || got.Tracks[0].ID != track.ID {
		t.Fatalf("playedResults = %+v", got)
	}
	s.set.SourcesOff = []string{settings.SourceJellyfin}
	if slices.Contains(s.searchScopes(), jellyfinScope) || len(mergeResults(s.ofSourcesOn(response), allScope).Tracks) != 0 {
		t.Error("disabled Jellyfin result visible")
	}
	if len(response.Additional[media.SourceJellyfin].Tracks) != 1 {
		t.Error("cached results mutated")
	}
}

// TestJellyfinSourceSettings keeps Jellyfin a music source the user may
// turn off, and hides its account form while it is off.
func TestJellyfinSourceSettings(t *testing.T) {
	if !slices.Contains(settings.MusicSources, settings.SourceJellyfin) {
		t.Fatal("Jellyfin is not a music source")
	}
	if sourceLabel(settings.SourceJellyfin) != "Jellyfin" || sourceName(media.SourceJellyfin) != "Jellyfin" {
		t.Errorf("labels = %q, %q", sourceLabel(settings.SourceJellyfin), sourceName(media.SourceJellyfin))
	}
	s := newTestShell(t)
	if !s.sourceOn(media.SourceJellyfin) {
		t.Error("Jellyfin is off by default")
	}
	s.set.SourcesOff = []string{settings.SourceJellyfin}
	s.forget("accounts")
	tt := testerOf(t, s, 1280, 2200)
	show(s, tt, "/settings/accounts")
	if tt.HasText("Connect to Jellyfin") || tt.HasText("Signed in to Jellyfin") {
		t.Fatalf("Jellyfin account form shows with source off: %q", tt.Texts())
	}
}

// TestJellyfinSourceRender draws the real Settings › Music sources entry and
// the Jellyfin search results to MIXMUSIC_RENDER, for isolated evidence.
func TestJellyfinSourceRender(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/settings/sources")
	if !tt.HasText("Jellyfin") {
		t.Fatalf("Settings › Music sources doesn't show Jellyfin: %q", tt.Texts())
	}
	renderTo(t, s, tt, dir, "jellyfin-source-switch")

	search := newTestShell(t)
	search.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
		Jellyfin: app.JellyfinAccount{SignedIn: true, LibraryID: "lib-shared", LibraryName: "Music"},
	}}
	track := media.Track{ID: media.ID(media.SourceJellyfin, "srv-a.lib-shared.song1"), Source: media.SourceJellyfin, Title: "Blue in Green",
		Artists: []media.Ref{{Name: "Miles Davis"}}, Album: &media.Ref{Name: "Kind of Blue"}, DurationMs: 337000}
	search.loads["search:blue"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		Additional: map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{track}}},
	}}
	search.searchScope = jellyfinScope
	st := testerOf(t, search, 1280, 1400)
	show(search, st, searchPath("blue"))
	if !st.HasText(track.Title) || !st.HasText("Jellyfin") {
		t.Fatalf("Jellyfin search entry doesn't show the selected-library result: %q", st.Texts())
	}
	renderTo(t, search, st, dir, "jellyfin-search-results")
}
