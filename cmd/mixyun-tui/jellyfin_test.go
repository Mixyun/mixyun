package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"context"
	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/core/secrets"
	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/media"
)

type jellyfinTestKeeper struct {
	mu   sync.Mutex
	kept map[string][]byte
}

func newJellyfinTestKeeper() *jellyfinTestKeeper {
	return &jellyfinTestKeeper{kept: map[string][]byte{}}
}

func (k *jellyfinTestKeeper) Get(key string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.kept[key]
	if !ok {
		return nil, secrets.ErrNotFound
	}
	return bytes.Clone(v), nil
}

func (k *jellyfinTestKeeper) Set(key string, v []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kept[key] = bytes.Clone(v)
	return nil
}

func (k *jellyfinTestKeeper) Delete(key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.kept, key)
	return nil
}

type terminalJellyfinFixture struct {
	server   *httptest.Server
	mu       sync.Mutex
	serverID string
	token    string
	items    map[string][]jellyfin.Item
	audio    []byte
	paths    []string
	queries  []url.Values
	tokens   []string
	streams  int
}

func newTerminalJellyfinFixture(t *testing.T, serverID, token string) *terminalJellyfinFixture {
	t.Helper()
	audio, err := os.ReadFile("../../internal/audio/testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	f := &terminalJellyfinFixture{
		serverID: serverID,
		token:    token,
		audio:    audio,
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

func (f *terminalJellyfinFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	id, wantToken := f.serverID, f.token
	f.paths = append(f.paths, r.URL.Path)
	f.queries = append(f.queries, r.URL.Query())
	f.tokens = append(f.tokens, r.Header.Get("X-Emby-Token"))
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
	case r.URL.Path == "/Library/MediaFolders":
		_ = json.NewEncoder(w).Encode(struct {
			Items []jellyfin.Library `json:"Items"`
		}{[]jellyfin.Library{
			{ID: "lib-shared", Name: "Music", CollectionType: "music"},
			{ID: "lib-other", Name: "Other", CollectionType: "music"},
		}})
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

func (f *terminalJellyfinFixture) setServerID(id string) {
	f.mu.Lock()
	f.serverID = id
	f.mu.Unlock()
}

func (f *terminalJellyfinFixture) counts() (items, streams int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.paths {
		if p == "/Items" {
			items++
		}
	}
	return items, f.streams
}

func openTerminalJellyfin(t *testing.T, dir string) *StandaloneBackend {
	t.Helper()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func installTestJellyfin(t *testing.T, b *StandaloneBackend) func() {
	t.Helper()
	remove, err := b.PluginSources().RegisterProvider("jellyfin", func(_ context.Context, method string, input any) (json.RawMessage, error) {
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

func seedTerminalJellyfin(t *testing.T, b *StandaloneBackend, keeper *jellyfinTestKeeper, cred jellyfinCredential) {
	t.Helper()
	b.keeper = keeper
	b.getJellyfin()
	if err := b.jellyfinStore.Save(cred); err != nil {
		t.Fatal(err)
	}
	b.reloadJellyfin()
}

func TestTerminalJellyfinCLISearchPlayAndSeek(t *testing.T) {
	dir := t.TempDir()
	f := newTerminalJellyfinFixture(t, "srv-a", "tok-a")
	keeper := newJellyfinTestKeeper()
	b := openTerminalJellyfin(t, dir)
	defer b.Flush()
	remove := installTestJellyfin(t, b)
	defer remove()
	seedTerminalJellyfin(t, b, keeper, jellyfinCredential{
		Server: f.server.URL, Token: "tok-a", ServerID: "srv-a", LibraryID: "lib-shared", LibraryName: "Music",
	})

	if sources := b.SearchFuncs("").Sources(); len(sources) != 1 || sources[0] != media.SourceJellyfin {
		t.Fatalf("standalone search sources = %v", sources)
	}
	stop, err := control.Listen(b.dirs.Data, "tui", control.Service{
		Player: b.player, Settings: b.Settings, Search: b.SearchFuncs,
		Lookup: control.Clients{Jellyfin: b.jellyfinLookupNative}.Lookup,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	call := func(args ...string) control.Response {
		t.Helper()
		var out bytes.Buffer
		code := command(t.Context(), append(args, "--json"), &out, &out)
		var res control.Response
		if json.Unmarshal(out.Bytes(), &res) != nil || code != 0 || !res.OK {
			t.Fatalf("%v: exit %d, %s", args, code, out.String())
		}
		return res
	}
	res := call("search", "blue", "--source", "jellyfin")
	if len(res.Tracks) != 1 || res.Tracks[0].ID != media.ID(media.SourceJellyfin, "srv-a.lib-shared.song1") ||
		res.Tracks[0].Title != "Blue in Green" {
		t.Fatalf("CLI search = %+v", res.Tracks)
	}
	trackID := res.Tracks[0].ID
	call("play", "--id", trackID)
	waitFor(t, "Jellyfin stream playing", func() bool {
		st := b.player.State()
		cur, ok := st.Current()
		return ok && cur.Track.ID == trackID && st.Playing && !st.Loading && st.Error == ""
	})

	_, native, err := media.ParseID(trackID)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := b.openAudioSource(t.Context(), "stream://mixyun/jellyfin/"+native, func() bool { return false })
	if err != nil {
		t.Fatalf("open Jellyfin stream: %v", err)
	}
	defer stream.Close()
	got, err := io.ReadAll(stream)
	if err != nil || !bytes.Equal(got, f.audio) {
		t.Fatalf("read %d bytes, %v; want original %d", len(got), err, len(f.audio))
	}
	offset := int64(len(f.audio) / 2)
	if pos, err := stream.Seek(offset, io.SeekStart); err != nil || pos != offset {
		t.Fatalf("Seek = %d, %v", pos, err)
	}
	part := make([]byte, 64)
	if _, err := io.ReadFull(stream, part); err != nil || !bytes.Equal(part, f.audio[offset:offset+int64(len(part))]) {
		t.Fatalf("seek read = %v, %v", part, err)
	}
	items, streams := f.counts()
	if items == 0 || streams == 0 {
		t.Fatalf("mock server saw items=%d streams=%d", items, streams)
	}
	f.mu.Lock()
	queries := append([]url.Values(nil), f.queries...)
	paths := append([]string(nil), f.paths...)
	tokens := append([]string(nil), f.tokens...)
	f.mu.Unlock()
	for i, q := range queries {
		if paths[i] == "/Items" && q.Get("searchTerm") != "" && q.Get("ParentId") != "lib-shared" {
			t.Fatalf("search query = %v", q)
		}
		if paths[i] == "/Audio/song1/stream" && q.Get("static") != "true" {
			t.Fatalf("stream query = %v", q)
		}
		if strings.Contains(q.Encode(), "tok-a") {
			t.Fatalf("token in query: %v", q)
		}
	}
	for _, token := range tokens {
		if token != "tok-a" {
			t.Fatalf("server saw token %q", token)
		}
	}
}

func TestTerminalJellyfinSourceOffAndRestart(t *testing.T) {
	dir := t.TempDir()
	f := newTerminalJellyfinFixture(t, "srv-a", "tok-a")
	keeper := newJellyfinTestKeeper()
	b := openTerminalJellyfin(t, dir)
	remove := installTestJellyfin(t, b)
	defer remove()
	seedTerminalJellyfin(t, b, keeper, jellyfinCredential{
		Server: f.server.URL, Token: "tok-a", ServerID: "srv-a", LibraryID: "lib-shared", LibraryName: "Music",
	})
	res, err := b.jellyfinSearch(t.Context(), "blue")
	if err != nil || len(res.Tracks) != 1 {
		t.Fatalf("search = %+v, %v", res, err)
	}
	track := res.Tracks[0]
	keep := media.Track{ID: "sp:42", Source: media.SourceSpotify, Title: "Keep"}
	b.Enqueue(keep)
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	remove()
	items, streams := f.counts()
	notices := watchNotices(t, b)
	if _, err := b.jellyfinSearch(t.Context(), "blue"); !errors.Is(err, errJellyfinOff) {
		t.Fatalf("search with source off = %v", err)
	}
	if _, err := b.prepareJellyfinStream(t.Context(), track); !errors.Is(err, errJellyfinOff) {
		t.Fatalf("prepare with source off = %v", err)
	}
	b.PlayTracks([]media.Track{track}, 0)
	waitNotice(t, notices, errJellyfinOff.Error())
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := b.player.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("queue changed with source off: %+v", st.Queue)
	}
	if gotItems, gotStreams := f.counts(); gotItems != items || gotStreams != streams {
		t.Fatalf("source off reached server: items %d->%d streams %d->%d", items, gotItems, streams, gotStreams)
	}

	if err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	restarted := openTerminalJellyfin(t, dir)
	defer restarted.Flush()
	restarted.keeper = keeper
	restarted.getJellyfin()
	if restarted.Settings().MediaOn(media.SourceJellyfin) {
		t.Fatal("source turned back on after restart")
	}
	if _, err := restarted.jellyfinSearch(t.Context(), "blue"); !errors.Is(err, errJellyfinOff) {
		t.Fatalf("search after off restart = %v", err)
	}
	if _, err := restarted.prepareJellyfinStream(t.Context(), track); !errors.Is(err, errJellyfinOff) {
		t.Fatalf("prepare after off restart = %v", err)
	}
}

func TestTerminalJellyfinIsolationRestartAndLogout(t *testing.T) {
	dir := t.TempDir()
	f := newTerminalJellyfinFixture(t, "srv-a", "tok-a")
	keeper := newJellyfinTestKeeper()
	b := openTerminalJellyfin(t, dir)
	remove := installTestJellyfin(t, b)
	defer remove()
	seedTerminalJellyfin(t, b, keeper, jellyfinCredential{
		Server: f.server.URL, Token: "tok-a", ServerID: "srv-a", LibraryID: "lib-shared", LibraryName: "Music",
	})
	res, err := b.jellyfinSearch(t.Context(), "blue")
	if err != nil || len(res.Tracks) != 1 {
		t.Fatalf("search = %+v, %v", res, err)
	}
	oldTrack := res.Tracks[0]
	if oldTrack.Album == nil || oldTrack.Album.ID != "" || len(oldTrack.Artists) == 0 || oldTrack.Artists[0].ID != "" {
		t.Fatalf("track has a navigable or foreign reference: %+v", oldTrack)
	}
	_, oldNative, _ := media.ParseID(oldTrack.ID)

	f.setServerID("srv-b")
	if _, err := b.prepareJellyfinStream(t.Context(), oldTrack); !errors.Is(err, errJellyfinServerChanged) {
		t.Fatalf("old track on changed server = %v", err)
	}
	if _, err := b.jellyfinSearch(t.Context(), "blue"); !errors.Is(err, errJellyfinServerChanged) {
		t.Fatalf("search on changed server = %v", err)
	}
	if _, err := b.openJellyfinStream(t.Context(), oldNative, nil); !errors.Is(err, errJellyfinServerChanged) {
		t.Fatalf("open on changed server = %v", err)
	}
	if _, streams := f.counts(); streams != 0 {
		t.Fatal("old server track opened on changed server")
	}

	// Reconnect to server B with the same library ID: old server A IDs stay
	// foreign, while fresh results carry server B's ID.
	if err := b.jellyfinStore.Save(jellyfinCredential{
		Server: f.server.URL, Token: "tok-a", ServerID: "srv-b", LibraryID: "lib-shared", LibraryName: "Music",
	}); err != nil {
		t.Fatal(err)
	}
	b.reloadJellyfin()
	if _, err := b.prepareJellyfinStream(t.Context(), oldTrack); !errors.Is(err, errJellyfinServerChanged) {
		t.Fatalf("server A track after reconnect = %v", err)
	}
	res, err = b.jellyfinSearch(t.Context(), "blue")
	if err != nil || len(res.Tracks) != 1 || res.Tracks[0].ID != media.ID(media.SourceJellyfin, "srv-b.lib-shared.song1") {
		t.Fatalf("server B search = %+v, %v", res, err)
	}
	newTrack := res.Tracks[0]
	if _, err := b.prepareJellyfinStream(t.Context(), newTrack); err != nil {
		t.Fatalf("server B track = %v", err)
	}

	// Switching the selected library refuses tracks of the old library.
	if err := b.jellyfinStore.Save(jellyfinCredential{
		Server: f.server.URL, Token: "tok-a", ServerID: "srv-b", LibraryID: "lib-other", LibraryName: "Other",
	}); err != nil {
		t.Fatal(err)
	}
	b.reloadJellyfin()
	if _, err := b.prepareJellyfinStream(t.Context(), newTrack); !errors.Is(err, errJellyfinLibraryChanged) {
		t.Fatalf("old library track = %v", err)
	}
	res, err = b.jellyfinSearch(t.Context(), "blue")
	if err != nil || len(res.Tracks) != 1 || res.Tracks[0].Title != "Blue Other" ||
		res.Tracks[0].ID != media.ID(media.SourceJellyfin, "srv-b.lib-other.other1") {
		t.Fatalf("other library search = %+v, %v", res, err)
	}
	otherTrack := res.Tracks[0]
	if _, err := b.prepareJellyfinStream(t.Context(), otherTrack); err != nil {
		t.Fatalf("other library track = %v", err)
	}

	// Restart restores the selected library; logout survives the next
	// restart without bringing the account back.
	if err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	restarted := openTerminalJellyfin(t, dir)
	installTestJellyfin(t, restarted)
	restarted.keeper = keeper
	restarted.getJellyfin()
	if got := restarted.jellyfinCredentialState(); got.LibraryID != "lib-other" || got.ServerID != "srv-b" {
		t.Fatalf("restarted credential = %+v", got)
	}
	if res, err := restarted.jellyfinSearch(t.Context(), "blue"); err != nil || len(res.Tracks) != 1 || res.Tracks[0].ID != otherTrack.ID {
		t.Fatalf("search after restart = %+v, %v", res, err)
	}
	if err := restarted.jellyfinStore.Clear(); err != nil {
		t.Fatal(err)
	}
	restarted.reloadJellyfin()
	if _, err := restarted.jellyfinSearch(t.Context(), "blue"); !errors.Is(err, jellyfin.ErrSignedOut) {
		t.Fatalf("search after logout = %v", err)
	}
	if _, err := restarted.prepareJellyfinStream(t.Context(), otherTrack); !errors.Is(err, jellyfin.ErrSignedOut) {
		t.Fatalf("prepare after logout = %v", err)
	}
	if err := restarted.Flush(); err != nil {
		t.Fatal(err)
	}
	afterLogout := openTerminalJellyfin(t, dir)
	installTestJellyfin(t, afterLogout)
	defer afterLogout.Flush()
	afterLogout.keeper = keeper
	afterLogout.getJellyfin()
	if got := afterLogout.jellyfinCredentialState(); got.Server != "" || got.Token != "" {
		t.Fatalf("logout did not survive restart: %+v", got)
	}
	if _, err := afterLogout.jellyfinSearch(t.Context(), "blue"); !errors.Is(err, jellyfin.ErrSignedOut) {
		t.Fatalf("search after logout restart = %v", err)
	}
}
