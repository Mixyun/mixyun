package main

import (
	"os"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func jellyfinAccountLoads(s *shell, acc app.JellyfinAccount) {
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Jellyfin: acc}}
}

// TestJellyfinPlaylistsLibraryEntry shows the real Library › Jellyfin entry
// with playlists and opens an empty playlist without error.
func TestJellyfinPlaylistsLibraryEntry(t *testing.T) {
	s := newTestShell(t)
	jellyfinAccountLoads(s, app.JellyfinAccount{SignedIn: true, ServerID: "srv-a", UserID: "user-a", UserName: "Alice", LibraryID: "lib-shared", LibraryName: "Music"})
	evening := media.Playlist{ID: media.ID(media.SourceJellyfin, "srv-a.user-a.evening"), Source: media.SourceJellyfin, Title: "Evening Mix", Owner: "Alice", TrackCount: 4, Tracks: []media.Track{}}
	empty := media.Playlist{ID: media.ID(media.SourceJellyfin, "srv-a.user-a.empty"), Source: media.SourceJellyfin, Title: "Empty Mix", Owner: "Alice", Tracks: []media.Track{}}
	s.loads["jellyfin:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{evening, empty}}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/library/jellyfin")
	if !tt.HasText("Jellyfin") || !tt.HasText("Evening Mix") || !tt.HasText("Empty Mix") {
		t.Fatalf("Library › Jellyfin doesn't show playlists: %q", tt.Texts())
	}
	if !slices.Contains(librarySections, "jellyfin") || librarySectionLabel("jellyfin") != "Jellyfin" {
		t.Fatalf("library section missing: %v", librarySections)
	}
}

// TestJellyfinAPIKeyPromptOnAccountsAndLibrary tells that an API key has no
// user identity while keeping search and playback; playlists say a user
// access token is needed.
func TestJellyfinAPIKeyPromptOnAccountsAndLibrary(t *testing.T) {
	s := newTestShell(t)
	jellyfinAccountLoads(s, app.JellyfinAccount{SignedIn: true, ServerID: "srv-a", LibraryID: "lib-shared", LibraryName: "Music"})
	s.loads["jellyfin:libraries"] = &loaded[[]app.JellyfinLibrary]{done: true, value: []app.JellyfinLibrary{{ID: "lib-shared", Name: "Music"}}}
	tt := testerOf(t, s, 1280, 2200)
	show(s, tt, "/settings/accounts")
	if !tt.HasText(locales.AccountSettingsJellyfinUserTokenNeeded()) {
		t.Fatalf("Accounts doesn't tell API key needs a user token: %q", tt.Texts())
	}

	s.loads["jellyfin:playlists"] = &loaded[[]media.Playlist]{done: true, err: app.ErrJellyfinUserRequired}
	tt.Frame()
	show(s, tt, "/library/jellyfin")
	if !tt.HasText(app.ErrJellyfinUserRequired.Error()) {
		t.Fatalf("Library › Jellyfin doesn't tell API key needs a user token: %q", tt.Texts())
	}
	// The source switch still controls the Jellyfin library pivot.
	s.set.SourcesOff = []string{settings.SourceJellyfin}
	s.refresh()
	delete(s.loads, "jellyfin:playlists")
	show(s, tt, "/library")
	if tt.HasText("Jellyfin") {
		t.Fatalf("Jellyfin library pivot shows with source off: %q", tt.Texts())
	}
}

// TestJellyfinPlaylistRender draws the real Library › Jellyfin entry and the
// API key prompt to MIXMUSIC_RENDER, for isolated evidence.
func TestJellyfinPlaylistRender(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	s := newTestShell(t)
	jellyfinAccountLoads(s, app.JellyfinAccount{SignedIn: true, ServerID: "srv-a", UserID: "user-a", UserName: "Alice", LibraryID: "lib-shared", LibraryName: "Music"})
	evening := media.Playlist{ID: media.ID(media.SourceJellyfin, "srv-a.user-a.evening"), Source: media.SourceJellyfin, Title: "Evening Mix", Owner: "Alice", TrackCount: 4, Tracks: []media.Track{}}
	s.loads["jellyfin:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{
		evening,
		{ID: media.ID(media.SourceJellyfin, "srv-a.user-a.empty"), Source: media.SourceJellyfin, Title: "Empty Mix", Owner: "Alice", Tracks: []media.Track{}},
	}}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/library/jellyfin")
	if !tt.HasText("Evening Mix") {
		t.Fatalf("Library › Jellyfin missing playlists: %q", tt.Texts())
	}
	renderTo(t, s, tt, dir, "jellyfin-playlists-library")

	s.loads["playlist:"+evening.ID] = &loaded[media.Playlist]{done: true, value: media.Playlist{ID: evening.ID, Source: media.SourceJellyfin, Title: "Evening Mix", Owner: "Alice", TrackCount: 4,
		Tracks: []media.Track{{ID: media.ID(media.SourceJellyfin, "srv-a.lib-shared.song1"), Source: media.SourceJellyfin, Title: "Blue in Green", Artists: []media.Ref{{Name: "Miles Davis"}}, Album: &media.Ref{Name: "Kind of Blue"}, DurationMs: 337000}}}}
	show(s, tt, playlistPath(evening.ID))
	if !tt.HasText("Blue in Green") {
		t.Fatalf("Jellyfin playlist page missing track: %q", tt.Texts())
	}
	renderTo(t, s, tt, dir, "jellyfin-playlist-page")

	apiKey := newTestShell(t)
	jellyfinAccountLoads(apiKey, app.JellyfinAccount{SignedIn: true, ServerID: "srv-a", LibraryID: "lib-shared", LibraryName: "Music"})
	apiKey.loads["jellyfin:libraries"] = &loaded[[]app.JellyfinLibrary]{done: true, value: []app.JellyfinLibrary{{ID: "lib-shared", Name: "Music"}}}
	at := testerOf(t, apiKey, 1280, 1600)
	show(apiKey, at, "/settings/accounts")
	renderTo(t, apiKey, at, dir, "jellyfin-api-key-user-token-needed")
}
