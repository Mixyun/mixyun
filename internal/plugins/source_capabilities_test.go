package plugins

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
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
    async availabilityBatch(ids) {
      return [{id: ids[1], state: "vip"}, {id: "other", state: "free"}, {id: ids[0], state: "preview"}];
    },
    async metadataBatch(ids) {
      if (ids.length !== 2 || ids[0] !== one || ids[1] !== two) throw Error("wrong batch");
      return [{ id: two, genre: " Pop " }, {id: "other", genre: "bad"},
        { id: one, moods: ["calm", "calm", "KTV"], tags: ["sad"], genres: [" Rock ", "Rock", "J-Pop"], language: "ja", releaseYear: 2023, isrc: "JP-ABC-23-12345", title: "changed" }];
    },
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
    auth: {
      status() { return { signedIn: true, id: "000123", name: " User ", avatar: "http://localhost/" }; },
      signOut() {},
      qr: {
        start() { return { url: "https://music.kugou.com/login?key=demo", key: "demo" }; },
        poll(key) { return { status: key === "demo" ? "confirm" : "unexpected" }; },
      },
    },
    library: {
      playlists() { return [{ id: "list-1", title: "Personal" }, { id: "../bad" }, { id: "list-1" }]; },
      liked() { return [mkTrack(two, "Liked")]; },
    },
    roamTags() { return [" Dream pop ", "dream pop", "liked"]; },
    roam(tag) { return { tracks: [{ ...mkTrack(one, tag), genre: " Dream pop ", explicit: true }] }; },
    home() {
      return [{ key: "daily", title: "Daily", tracks: [mkTrack(one, "Song")],
        playlists: [{ id: "list-1", title: "Recommended" }, { id: "../bad" }] }];
    },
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
	reg, ctx := h.a.PluginSources(), t.Context()
	if !entry.Auth || !entry.QR || !entry.LibraryLists || !entry.LibraryLiked || !entry.Roam || !entry.RoamTags {
		t.Fatalf("missing native capabilities: %+v", entry)
	}
	first := media.ID(source, "ABCDEF0123456789ABCDEF0123456789")
	second := media.ID(source, "ABCDEF0123456789ABCDEF0123456780")
	batch := []media.Track{{ID: first, Title: "original"}, {ID: second}, {ID: "file:private"}}
	reg.Enrich(ctx, source, batch, true)
	if !entry.Metadata || batch[0].Title != "original" || batch[0].Genre != "Rock" || len(batch[0].Genres) != 2 || batch[0].ISRC != "JPABC2312345" || batch[0].ReleaseYear != 2023 || batch[1].Genre != "Pop" || batch[2].Genre != "" {
		t.Fatalf("metadata: %+v", batch)
	}
	cached := []media.Track{{ID: first}}
	reg.Enrich(ctx, source, cached, false)
	if cached[0].Language != "ja" || len(cached[0].Moods) != 1 || cached[0].Moods[0] != "calm" {
		t.Fatal("missing cached metadata")
	}
	ids := []string{"first", "second"}
	access := reg.Availability(ctx, source, ids, true)
	if len(access) != 2 || access["first"] != "preview" || access["second"] != "vip" {
		t.Fatalf("unexpected access: %v", access)
	}
	if reg.Availability(ctx, source, ids, false)["second"] != "vip" {
		t.Fatal("missing cached access")
	}
	st, err := reg.Account(ctx, source)
	if err != nil || !st.SignedIn || st.ID != "000123" || st.Name != "User" || st.Avatar != "" {
		t.Fatalf("account = %+v, %v", st, err)
	}
	qr, err := reg.QRStart(ctx, source, entry.Generation)
	if err != nil || qr.Key != "demo" {
		t.Fatalf("QR = %+v, %v", qr, err)
	}
	if status, err := reg.QRPoll(ctx, source, entry.Generation, qr.Key); err != nil || status.Status != pluginsources.QRConfirm {
		t.Fatalf("QR poll = %+v, %v", status, err)
	}
	if _, err := reg.QRPoll(ctx, source, entry.Generation, "incorrect"); err == nil {
		t.Fatal("an invalid QR status was accepted")
	}
	if lists, err := reg.PersonalPlaylists(ctx, source); err != nil || len(lists) != 1 || lists[0].ID != media.ID(source, "list-1") {
		t.Fatalf("personal playlists = %+v, %v", lists, err)
	}
	if liked, err := reg.Liked(ctx, source); err != nil || len(liked) != 1 || liked[0].Source != source {
		t.Fatalf("liked = %+v, %v", liked, err)
	}
	if home, err := reg.Home(ctx, source); err != nil || !entry.Home || len(home) != 1 || home[0].Source != source ||
		len(home[0].Items) != 2 || home[0].Items[0].Track.Source != source || home[0].Items[1].Playlist.ID != media.ID(source, "list-1") {
		t.Fatalf("home = %+v, %v", home, err)
	}
	if tags, err := reg.Tags(ctx, source); err != nil || len(tags) != 1 || tags[0] != "Dream pop" {
		t.Fatalf("tags = %+v, %v", tags, err)
	}
	if tracks, err := reg.Roam(ctx, source, "Dream pop"); err != nil || len(tracks) != 1 || tracks[0].Title != "Dream pop" || tracks[0].Source != source ||
		tracks[0].Genre != "Dream pop" || !tracks[0].Explicit {
		t.Fatalf("roam = %+v, %v", tracks, err)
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
	if err := reg.SignOut(ctx, source); err != nil {
		t.Fatal(err)
	}
	if len(reg.Availability(ctx, source, ids, false)) != 0 {
		t.Fatal("stale access after sign-out")
	}
	h.enable()
	h.wait("the source to stop", func() bool { return !h.a.PluginSources().Has(source) })
	if _, err := cat.Album(t.Context(), media.ID(source, "album-1")); err == nil {
		t.Fatal("album still opens after the plugin stopped")
	}
}
