package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

type jellyfinSourceFixture struct {
	server    *httptest.Server
	mu        sync.Mutex
	serverID  string
	token     string
	libraries []jellyfin.Library
	items     map[string][]jellyfin.Item
	audio     []byte
	queries   []url.Values
	paths     []string
	tokens    []string
	streams   int
	users     map[string]jellyfin.User
}

func newJellyfinSourceFixture(t *testing.T, serverID, token string) *jellyfinSourceFixture {
	t.Helper()
	audio, err := os.ReadFile(filepath.Join("..", "audio", "testdata", "tone.mp3"))
	if err != nil {
		t.Fatalf("read the test audio: %v", err)
	}
	f := &jellyfinSourceFixture{
		serverID: serverID,
		token:    token,
		audio:    audio,
		libraries: []jellyfin.Library{
			{ID: "lib-shared", Name: "Music", CollectionType: "music"},
			{ID: "lib-other", Name: "Other", CollectionType: "music"},
		},
		users: map[string]jellyfin.User{},
		items: map[string][]jellyfin.Item{
			"lib-shared": {
				{ID: "song1", Name: "Blue in Green", Album: "Kind of Blue", AlbumID: "alb1", AlbumArtist: "Miles Davis",
					Artists: []string{"Miles Davis"}, Ticks: 3370000000, Track: 3, Disc: 1, Year: 1959, Container: "mp3"},
				{ID: "song2", Name: "Red Clay", Album: "Red Clay", AlbumID: "alb2", AlbumArtist: "Freddie Hubbard",
					Artists: []string{"Freddie Hubbard"}, Ticks: 2000000000, Track: 1, Disc: 1, Year: 1970, Container: "mp3"},
			},
			"lib-other": {
				{ID: "other1", Name: "Blue Other", Album: "Elsewhere", AlbumID: "alb3", AlbumArtist: "Other Artist",
					Artists: []string{"Other Artist"}, Ticks: 1000000000, Track: 1, Disc: 1, Year: 2000, Container: "mp3"},
			},
		},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *jellyfinSourceFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	id, wantToken := f.serverID, f.token
	f.paths = append(f.paths, r.URL.Path)
	f.queries = append(f.queries, r.URL.Query())
	f.tokens = append(f.tokens, r.Header.Get("X-Emby-Token"))
	user, hasUser := f.users[r.Header.Get("X-Emby-Token")]
	libs := append([]jellyfin.Library(nil), f.libraries...)
	items := map[string][]jellyfin.Item{}
	for k, v := range f.items {
		items[k] = append([]jellyfin.Item(nil), v...)
	}
	audio := f.audio
	f.mu.Unlock()
	if r.Header.Get("X-Emby-Token") != wantToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == "/System/Info":
		fmt.Fprint(w, `{"ServerName":"Home"}`)
	case r.URL.Path == "/System/Info/Public":
		fmt.Fprintf(w, `{"ServerName":"Home","Version":"10.9","Id":%q}`, id)
	case r.URL.Path == "/Users/Me":
		if !hasUser {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"Message":"Token is not owned by a user."}`)
			return
		}
		_ = json.NewEncoder(w).Encode(user)
	case r.URL.Path == "/Library/MediaFolders":
		_ = json.NewEncoder(w).Encode(struct {
			Items []jellyfin.Library `json:"Items"`
		}{libs})
	case r.URL.Path == "/Items":
		q := r.URL.Query()
		lib := q.Get("ParentId")
		var found []jellyfin.Item
		if ids := q.Get("Ids"); ids != "" {
			for _, item := range items[lib] {
				if item.ID == ids {
					item.ServerID = id
					found = append(found, item)
				}
			}
		} else {
			term := strings.ToLower(q.Get("searchTerm"))
			for _, item := range items[lib] {
				if strings.Contains(strings.ToLower(item.Name), term) {
					item.ServerID = id
					found = append(found, item)
				}
			}
		}
		_ = json.NewEncoder(w).Encode(struct {
			Items            []jellyfin.Item `json:"Items"`
			TotalRecordCount int             `json:"TotalRecordCount"`
			StartIndex       int             `json:"StartIndex"`
		}{found, len(found), 0})
	case strings.HasPrefix(r.URL.Path, "/Audio/") && strings.HasSuffix(r.URL.Path, "/stream"):
		if r.URL.Query().Get("static") != "true" {
			http.Error(w, "transcoding is not part of this test", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.streams++
		f.mu.Unlock()
		http.ServeContent(w, r, "tone.mp3", time.Time{}, bytes.NewReader(audio))
	default:
		http.NotFound(w, r)
	}
}

func (f *jellyfinSourceFixture) setServerID(id string) {
	f.mu.Lock()
	f.serverID = id
	f.mu.Unlock()
}

func (f *jellyfinSourceFixture) countPath(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, p := range f.paths {
		if p == path {
			n++
		}
	}
	return n
}

func (f *jellyfinSourceFixture) streamCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.streams
}

func (f *jellyfinSourceFixture) queriesFor(path string) []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []url.Values
	for i, p := range f.paths {
		if p == path {
			out = append(out, f.queries[i])
		}
	}
	return out
}

func newJellyfinSourceApp(t *testing.T, keeper *fakeKeeper, dir string) *App {
	t.Helper()
	if dir == "" {
		dir = t.TempDir()
	}
	settingsPath := filepath.Join(dir, "settings.json")

	prefs, err := store.Open(settingsPath, settings.Default())
	if err != nil {
		t.Fatal(err)
	}
	lib, err := library.Open(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{
		settings:      prefs,
		library:       lib,
		jellyfin:      jellyfin.New(),
		jellyfinStore: jsonSecret[jellyfinCredential]{&secretStore{key: jellyfinSecret, keep: keeper}},
		spotify:       spotify.NewClient(spotify.NewAuth("")),
		youtube:       youtube.New(),
	}
	a.PluginSources().StartProviders(nil)
	return a
}

func installTestJellyfin(t *testing.T, a *App) func() {
	t.Helper()
	remove, err := a.PluginSources().RegisterProvider("jellyfin", func(_ context.Context, method string, input any) (json.RawMessage, error) {
		switch method {
		case "browse":
			return json.Marshal(map[string]int{"limit": 100})
		case "search":
			return json.Marshal(map[string]any{"searchTerm": input, "limit": 50})
		case "results":
			data := input.(map[string]any)
			cred := jellyfinCredential{ServerID: data["server"].(string), LibraryID: data["library"].(string)}
			var out media.SearchResults
			for _, item := range data["items"].([]jellyfin.Item) {
				out.Tracks = append(out.Tracks, jellyfinTrack(cred, item))
			}
			return json.Marshal(out)
		default:
			return json.Marshal("jf")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return remove
}

func connectJellyfinSource(t *testing.T, a *App, f *jellyfinSourceFixture, libraryID string) {
	t.Helper()
	ctx := t.Context()
	accounts := &Accounts{a}
	if _, err := accounts.JellyfinConnect(ctx, f.server.URL, f.token); err != nil {
		t.Fatalf("connect: %v", err)
	}
	if libraryID != "" {
		if err := accounts.JellyfinSelectLibrary(ctx, libraryID); err != nil {
			t.Fatalf("select library: %v", err)
		}
	}
}

func TestJellyfinSearchUsesSelectedLibrary(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinSourceFixture(t, "srv-a", "tok-a")
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	ctx := t.Context()
	connectJellyfinSource(t, a, f, "lib-shared")

	res, err := (&Catalog{a: a}).Search(ctx, "blue")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	tracks := res.Additional[media.SourceJellyfin].Tracks
	if len(tracks) != 1 {
		t.Fatalf("Jellyfin tracks = %+v, want one from the selected library", tracks)
	}
	track := tracks[0]
	if track.Title != "Blue in Green" || track.ID != media.ID(media.SourceJellyfin, "srv-a.lib-shared.song1") ||
		track.Source != media.SourceJellyfin || track.DurationMs != 337000 || track.Album == nil || track.Album.Name != "Kind of Blue" || track.Album.ID != "" ||
		len(track.Artists) != 1 || track.Artists[0].Name != "Miles Davis" {
		t.Fatalf("Jellyfin track = %+v", track)
	}
	if strings.Contains(track.Title, "Other") {
		t.Fatal("another library's song was returned")
	}
	if track.URL != "" || track.Album.ID != "" || len(track.Artists) != 1 || track.Artists[0].ID != "" {
		t.Fatalf("track has a navigable or foreign reference: %+v", track)
	}
	var searchQuery url.Values
	for _, q := range f.queriesFor("/Items") {
		if q.Get("searchTerm") != "" {
			searchQuery = q
		}
	}
	if searchQuery.Get("ParentId") != "lib-shared" || searchQuery.Get("searchTerm") != "blue" {
		t.Fatalf("search query = %v", searchQuery)
	}
	if f.streamCount() != 0 {
		t.Fatal("search opened the audio stream")
	}
}

func TestJellyfinSearchNeedsSelectedLibrary(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinSourceFixture(t, "srv-a", "tok-a")
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	connectJellyfinSource(t, a, f, "")

	if sources := (&Catalog{a: a}).searchFuncs().Sources(); slices.Contains(sources, media.SourceJellyfin) {
		t.Fatalf("Jellyfin registered without a selected library: %v", sources)
	}
	if _, err := a.jellyfinSearch(t.Context(), "blue"); !errors.Is(err, ErrJellyfinNoLibrary) {
		t.Fatalf("search without library = %v", err)
	}
	if f.countPath("/Items") != 0 {
		t.Fatal("search without a library reached the server")
	}
}

func TestJellyfinPlaysOriginalFileAndSeeks(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinSourceFixture(t, "srv-a", "tok-a")
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	ctx := t.Context()
	connectJellyfinSource(t, a, f, "lib-shared")

	res, err := (&Catalog{a: a}).Search(ctx, "blue")
	if err != nil {
		t.Fatal(err)
	}
	track := res.Additional[media.SourceJellyfin].Tracks[0]
	src, err := (&Player{a: a}).Prepare(ctx, track)
	if err != nil || src.Mode != PlaybackStream || !strings.Contains(src.URL, "/jellyfin/") {
		t.Fatalf("Prepare = %+v, %v", src, err)
	}
	stream, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	defer stream.Close()
	got, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read stream: %v", err)
	}
	if !bytes.Equal(got, f.audio) {
		t.Fatalf("played %d bytes, want the original %d bytes", len(got), len(f.audio))
	}
	offset := int64(len(f.audio) / 2)
	if pos, err := stream.Seek(offset, io.SeekStart); err != nil || pos != offset {
		t.Fatalf("Seek = %d, %v", pos, err)
	}
	part := make([]byte, 64)
	if _, err := io.ReadFull(stream, part); err != nil {
		t.Fatalf("read after seek: %v", err)
	}
	if !bytes.Equal(part, f.audio[offset:offset+int64(len(part))]) {
		t.Fatal("bytes after seek differ from the original file")
	}
	if f.streamCount() != 1 {
		t.Fatalf("stream requests = %d, want 1", f.streamCount())
	}
	for _, q := range f.queriesFor("/Audio/song1/stream") {
		if q.Get("static") != "true" {
			t.Fatalf("stream query = %v", q)
		}
		if strings.Contains(q.Encode(), "tok-a") {
			t.Fatalf("token in stream query: %v", q)
		}
	}
	f.mu.Lock()
	tokens := append([]string(nil), f.tokens...)
	f.mu.Unlock()
	for _, token := range tokens {
		if token != "tok-a" {
			t.Fatalf("server saw token %q", token)
		}
	}
}

func TestJellyfinSourceOffBlocksSearchAndPlayback(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinSourceFixture(t, "srv-a", "tok-a")
	a := newJellyfinSourceApp(t, keeper, "")
	uninstall := installTestJellyfin(t, a)
	ctx := t.Context()
	connectJellyfinSource(t, a, f, "lib-shared")
	res, err := (&Catalog{a: a}).Search(ctx, "blue")
	if err != nil {
		t.Fatal(err)
	}
	track := res.Additional[media.SourceJellyfin].Tracks[0]
	_, native, err := media.ParseID(track.ID)
	if err != nil {
		t.Fatal(err)
	}
	items, streams := f.countPath("/Items"), f.streamCount()

	uninstall()
	if sources := (&Catalog{a: a}).searchFuncs().Sources(); slices.Contains(sources, media.SourceJellyfin) {
		t.Fatalf("Jellyfin registered with source off: %v", sources)
	}
	if _, err := a.jellyfinSearch(ctx, "blue"); err == nil || err.Error() != "source disabled" {
		t.Fatalf("search with source off = %v", err)
	}
	if _, err := (&Player{a: a}).Prepare(ctx, track); err == nil || err.Error() != "source disabled" {
		t.Fatalf("Prepare with source off = %v", err)
	}
	if _, err := a.openJellyfinStream(ctx, native, nil); err == nil || err.Error() != "source disabled" {
		t.Fatalf("open with source off = %v", err)
	}
	if f.countPath("/Items") != items || f.streamCount() != streams {
		t.Fatal("source off reached the Jellyfin server")
	}

	installTestJellyfin(t, a)
	if _, err := a.jellyfinSearch(ctx, "blue"); err != nil {
		t.Fatalf("search after source on: %v", err)
	}
	if _, err := (&Player{a: a}).Prepare(ctx, track); err != nil {
		t.Fatalf("Prepare after source on: %v", err)
	}
}

func TestJellyfinCrossServerAndLibraryIsolation(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinSourceFixture(t, "srv-a", "tok-a")
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	ctx := t.Context()
	connectJellyfinSource(t, a, f, "lib-shared")
	res, err := (&Catalog{a: a}).Search(ctx, "blue")
	if err != nil {
		t.Fatal(err)
	}
	oldTrack := res.Additional[media.SourceJellyfin].Tracks[0]
	_, oldNative, _ := media.ParseID(oldTrack.ID)

	// The same address now answers as another server: old IDs, search and
	// playback are refused before any stream or item request.
	f.setServerID("srv-b")
	if _, err := (&Player{a: a}).Prepare(ctx, oldTrack); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("Prepare on changed server = %v", err)
	}
	if _, err := a.jellyfinSearch(ctx, "blue"); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("search on changed server = %v", err)
	}
	if _, err := a.openJellyfinStream(ctx, oldNative, nil); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("open on changed server = %v", err)
	}
	if f.streamCount() != 0 {
		t.Fatal("a track of the old server opened on the changed server")
	}

	// Reconnecting to server B clears the old library, and even the same
	// library and item IDs from server A remain foreign.
	connectJellyfinSource(t, a, f, "")
	if got := a.jellyfinAccount(); got.ServerID != "srv-b" || got.LibraryID != "" {
		t.Fatalf("reconnected account = %+v", got)
	}
	if err := (&Accounts{a: a}).JellyfinSelectLibrary(ctx, "lib-shared"); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Player{a: a}).Prepare(ctx, oldTrack); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("old server track on server B = %v", err)
	}
	otherLibrary := media.Track{ID: media.ID(media.SourceJellyfin, "srv-b.lib-other.other1"), Source: media.SourceJellyfin, Title: "Blue Other"}
	if _, err := (&Player{a: a}).Prepare(ctx, otherLibrary); !errors.Is(err, ErrJellyfinLibraryChanged) {
		t.Fatalf("other library track = %v", err)
	}
	res, err = (&Catalog{a: a}).Search(ctx, "blue")
	if err != nil {
		t.Fatal(err)
	}
	newTrack := res.Additional[media.SourceJellyfin].Tracks[0]
	if newTrack.ID == oldTrack.ID || !strings.Contains(newTrack.ID, "srv-b.lib-shared.song1") {
		t.Fatalf("new server track = %+v, old = %+v", newTrack, oldTrack)
	}
	if src, err := (&Player{a: a}).Prepare(ctx, newTrack); err != nil || !strings.Contains(src.URL, "/jellyfin/") {
		t.Fatalf("Prepare new server track = %+v, %v", src, err)
	}
}

func TestJellyfinSourceSurvivesRestartAndOffState(t *testing.T) {
	keeper := newKeeper()
	dir := t.TempDir()
	f := newJellyfinSourceFixture(t, "srv-a", "tok-a")
	a := newJellyfinSourceApp(t, keeper, dir)
	installTestJellyfin(t, a)
	ctx := t.Context()
	connectJellyfinSource(t, a, f, "lib-shared")
	res, err := (&Catalog{a: a}).Search(ctx, "blue")
	if err != nil {
		t.Fatal(err)
	}
	track := res.Additional[media.SourceJellyfin].Tracks[0]

	restarted := newJellyfinSourceApp(t, keeper, dir)
	installTestJellyfin(t, restarted)
	restarted.openJellyfin()
	if got := restarted.jellyfinAccount(); !got.SignedIn || got.ServerID != "srv-a" || got.LibraryID != "lib-shared" {
		t.Fatalf("restarted account = %+v", got)
	}
	res, err = (&Catalog{a: restarted}).Search(ctx, "blue")
	if err != nil || len(res.Additional[media.SourceJellyfin].Tracks) != 1 || res.Additional[media.SourceJellyfin].Tracks[0].ID != track.ID {
		t.Fatalf("search after restart = %+v, %v", res.Additional[media.SourceJellyfin], err)
	}
	if _, err := (&Player{a: restarted}).Prepare(ctx, track); err != nil {
		t.Fatalf("Prepare after restart: %v", err)
	}

	offRestart := newJellyfinSourceApp(t, keeper, dir)
	offRestart.openJellyfin()
	if sources := (&Catalog{a: offRestart}).searchFuncs().Sources(); slices.Contains(sources, media.SourceJellyfin) {
		t.Fatalf("Jellyfin registered after restart with source off: %v", sources)
	}
	if _, err := offRestart.jellyfinSearch(ctx, "blue"); err == nil || err.Error() != "source disabled" {
		t.Fatalf("search after off restart = %v", err)
	}
	if _, err := (&Player{a: offRestart}).Prepare(ctx, track); err == nil || err.Error() != "source disabled" {
		t.Fatalf("Prepare after off restart = %v", err)
	}
}
