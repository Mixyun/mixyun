package plugins

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

const capabilityPluginJS = `
const one = "ABCDEF0123456789ABCDEF0123456789";
const two = "ABCDEF0123456789ABCDEF0123456780";
const mkTrack = (id, title) => ({
  id,
  title,
  artists: [{ id: "artist-1", name: "Artist" }],
  album: { id: "album-1", name: "Album" },
  durationMs: 1000,
  artwork: [{ url: "https://img.kugou.com/a.jpg" }, { url: "https://evil.example/x.jpg" }],
});
export default function activate(api) {
  api.sources.register({
    id: "demo",
    name: "Demo",
    hosts: ["*.kugou.com"],
    async search() { return []; },
    async resolve() { return { url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" }; },
    async album(id) {
      return { id, title: "Album", artists: [{ id: "artist-1", name: "Artist" }],
        artwork: [{ url: "https://img.kugou.com/a.jpg" }], tracks: [
          mkTrack(one, "Song"), { id: "../bad", title: "Bad" },
        ] };
    },
    async artist(id) {
      return { id, name: "Artist", topTracks: [mkTrack(one, "Top")],
        albums: [{ id: "album-1", title: "Album", tracks: [] }], singles: [],
        related: [{ id: "artist-2", name: "Other" }], artwork: [] };
    },
    async playlist(id) {
      return { id, title: "List", tracks: [mkTrack(one, "Song")], artwork: [] };
    },
    async radio(seed) { return { tracks: [mkTrack(two, "Like")] }; },
    async suggestions(query) { return { searches: ["a", "a", "b"], tracks: [mkTrack(one, "S")] }; },
  });
}
`

func TestPluginSourceExtendedCapabilities(t *testing.T) {
	h := newTestHost(t)
	h.install("caps", sourceManifest("caps", "network", "playback"), map[string]string{"index.js": capabilityPluginJS})
	h.enable("caps")
	source := media.PluginSource("caps", "demo")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })
	entry, ok := h.a.PluginSources().Get(source)
	if !ok || !entry.Album || !entry.Artist || !entry.Playlist || !entry.Radio || !entry.Suggestions {
		t.Fatalf("entry = %+v", entry)
	}
	info := source.Info()
	if !info.Playlists || !info.Radio || !info.Suggestions || !info.Search {
		t.Fatalf("info = %+v", info)
	}
	cat := h.a.Services().Catalog
	album, err := cat.Album(t.Context(), media.ID(source, "album-1"))
	if err != nil {
		t.Fatal(err)
	}
	if album.ID != media.ID(source, "album-1") || album.Source != source || len(album.Tracks) != 1 ||
		album.Tracks[0].ID != media.PluginSourceID("caps", "demo", "ABCDEF0123456789ABCDEF0123456789") {
		t.Fatalf("album = %+v", album)
	}
	if len(album.Tracks[0].Artwork) != 1 || album.Tracks[0].Artwork[0].URL != "https://img.kugou.com/a.jpg" {
		t.Fatalf("track artwork = %+v", album.Tracks[0].Artwork)
	}
	if album.Tracks[0].Artists[0].ID != media.ID(source, "artist-1") ||
		album.Tracks[0].Album == nil || album.Tracks[0].Album.ID != media.ID(source, "album-1") {
		t.Fatalf("track refs = %+v", album.Tracks[0])
	}
	artist, err := cat.Artist(t.Context(), media.ID(source, "artist-1"))
	if err != nil || artist.Name != "Artist" || len(artist.TopTracks) != 1 || len(artist.Albums) != 1 ||
		artist.Albums[0].ID != media.ID(source, "album-1") || len(artist.Related) != 1 ||
		artist.Related[0].ID != media.ID(source, "artist-2") {
		t.Fatalf("artist = %+v, %v", artist, err)
	}
	playlist, err := cat.Playlist(t.Context(), media.ID(source, "list-1"))
	if err != nil || playlist.Title != "List" || len(playlist.Tracks) != 1 {
		t.Fatalf("playlist = %+v, %v", playlist, err)
	}
	seed := media.Track{ID: media.PluginSourceID("caps", "demo", "ABCDEF0123456789ABCDEF0123456789"), Source: source, Title: "Seed"}
	radio, err := cat.Radio(t.Context(), seed)
	if err != nil || len(radio) != 1 || radio[0].Title != "Like" {
		t.Fatalf("radio = %+v, %v", radio, err)
	}
	if _, err := h.a.Services().Preferences.Update(func(s *settings.Settings) {
		s.SourcesOff = []string{settings.SourceSpotify, settings.SourceYouTubeMusic}
	}); err != nil {
		t.Fatal(err)
	}
	suggestions, err := cat.Suggestions(t.Context(), "q")
	if err != nil || len(suggestions.Searches) != 2 || suggestions.Searches[0] != "a" || suggestions.Searches[1] != "b" ||
		len(suggestions.Items) != 1 || suggestions.Items[0].Track == nil || suggestions.Items[0].Track.Title != "S" {
		t.Fatalf("suggestions = %+v, %v", suggestions, err)
	}
	h.enable()
	h.wait("the source to stop", func() bool { return !h.a.PluginSources().Has(source) })
	if _, err := cat.Album(t.Context(), media.ID(source, "album-1")); err == nil {
		t.Fatal("album still opens after the plugin stopped")
	}
}
