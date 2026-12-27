package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/fzn0x/mixmusic/internal/media"
)

type jfTestPlaylist struct {
	Info       jellyfin.Playlist
	ItemIDs    []string
	SharedWith []string
}

type jellyfinPlaylistFixture struct {
	server    *httptest.Server
	mu        sync.Mutex
	serverID  string
	tokens    map[string]jellyfin.User
	items     map[string][]jellyfin.Item
	playlists map[string]jfTestPlaylist
	pageSize  int
	audio     []byte
	paths     []string
	queries   []url.Values
	seen      []string

	gatePath    string
	gateStarted chan struct{}
	gateRelease chan struct{}
	gateOnce    sync.Once
}

func newJellyfinPlaylistFixture(t *testing.T) *jellyfinPlaylistFixture {
	t.Helper()
	audio, err := os.ReadFile(filepath.Join("..", "audio", "testdata", "tone.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	f := &jellyfinPlaylistFixture{
		serverID: "srv-a",
		pageSize: 2,
		audio:    audio,
		tokens: map[string]jellyfin.User{
			"tok-a":   {ID: "user-a", Name: "Alice"},
			"tok-b":   {ID: "user-b", Name: "Bob"},
			"api-key": {},
		},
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
				{ID: "other2", Name: "Other Two", Album: "Elsewhere", AlbumID: "alb3", AlbumArtist: "Other Artist",
					Artists: []string{"Other Artist"}, Ticks: 1100000000, Track: 2, Disc: 1, Year: 2000, Container: "mp3"},
			},
		},
		playlists: map[string]jfTestPlaylist{
			"evening": {Info: jellyfin.Playlist{ID: "evening", Name: "Evening Mix", Overview: "Read-only list", OwnerID: "user-a", ChildCount: 4},
				ItemIDs: []string{"song1", "other1", "song2", "other2"}},
			"empty": {Info: jellyfin.Playlist{ID: "empty", Name: "Empty Mix", OwnerID: "user-a"}},
			"shared": {Info: jellyfin.Playlist{ID: "shared", Name: "Shared Mix", OwnerID: "user-b", ChildCount: 1},
				ItemIDs: []string{"song1"}, SharedWith: []string{"user-a"}},
			"open": {Info: jellyfin.Playlist{ID: "open", Name: "Open Mix", OwnerID: "user-b", OpenAccess: true, ChildCount: 1},
				ItemIDs: []string{"song2"}},
			"private": {Info: jellyfin.Playlist{ID: "private", Name: "Private Mix", OwnerID: "user-b", ChildCount: 1},
				ItemIDs: []string{"song1"}},
			"foreign": {Info: jellyfin.Playlist{ID: "foreign", Name: "Other Library First", OwnerID: "user-a", ChildCount: 3},
				ItemIDs: []string{"other1", "other2", "song1"}},
		},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *jellyfinPlaylistFixture) setServerID(id string) {
	f.mu.Lock()
	f.serverID = id
	f.mu.Unlock()
}

func (f *jellyfinPlaylistFixture) block(path string) (started, release chan struct{}) {
	f.mu.Lock()
	f.gatePath = path
	f.gateStarted = make(chan struct{})
	f.gateRelease = make(chan struct{})
	f.gateOnce = sync.Once{}
	started, release = f.gateStarted, f.gateRelease
	f.mu.Unlock()
	return started, release
}

func (f *jellyfinPlaylistFixture) gate(path string) {
	f.mu.Lock()
	gate := f.gatePath == path
	started, release := f.gateStarted, f.gateRelease
	f.mu.Unlock()
	if !gate || started == nil {
		return
	}
	f.gateOnce.Do(func() { close(started) })
	<-release
}

func (f *jellyfinPlaylistFixture) countPath(path string) int {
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

func (f *jellyfinPlaylistFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	id := f.serverID
	token := r.Header.Get("X-Emby-Token")
	user, knownToken := f.tokens[token]
	f.paths = append(f.paths, r.URL.Path)
	f.queries = append(f.queries, r.URL.Query())
	f.seen = append(f.seen, token)
	playlists := map[string]jfTestPlaylist{}
	for k, v := range f.playlists {
		playlists[k] = jfTestPlaylist{
			Info:       v.Info,
			ItemIDs:    append([]string(nil), v.ItemIDs...),
			SharedWith: append([]string(nil), v.SharedWith...),
		}
	}
	items := map[string][]jellyfin.Item{}
	for k, v := range f.items {
		items[k] = append([]jellyfin.Item(nil), v...)
	}
	pageSize := f.pageSize
	audio := f.audio
	f.mu.Unlock()
	if !knownToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.gate(r.URL.Path)
	accessible := func(p jfTestPlaylist, userID string) bool {
		return p.Info.OpenAccess || p.Info.OwnerID == userID || slices.Contains(p.SharedWith, userID)
	}
	switch {
	case r.URL.Path == "/System/Info":
		fmt.Fprint(w, `{"ServerName":"Home"}`)
	case r.URL.Path == "/System/Info/Public":
		fmt.Fprintf(w, `{"ServerName":"Home","Version":"10.9","Id":%q}`, id)
	case r.URL.Path == "/Users/Me":
		if user.ID == "" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"Message":"Token is not owned by a user."}`)
			return
		}
		_ = json.NewEncoder(w).Encode(user)
	case r.URL.Path == "/Library/MediaFolders":
		_ = json.NewEncoder(w).Encode(struct {
			Items []jellyfin.Library `json:"Items"`
		}{[]jellyfin.Library{
			{ID: "lib-shared", Name: "Music", CollectionType: "music"},
			{ID: "lib-other", Name: "Other", CollectionType: "music"},
		}})
	case r.URL.Path == "/Items":
		q := r.URL.Query()
		if q.Get("IncludeItemTypes") == "Playlist" {
			uid := q.Get("userId")
			if user.ID != "" && uid != user.ID {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			var all []jellyfin.Playlist
			for _, key := range []string{"evening", "empty", "shared", "open", "private"} {
				p := playlists[key]
				if accessible(p, uid) {
					info := p.Info
					info.ServerID = id
					info.ChildCount = len(p.ItemIDs)
					all = append(all, info)
				}
			}
			start := atoiDefault(q.Get("StartIndex"))
			limit := atoiDefault(q.Get("Limit"))
			if pageSize > 0 && (limit <= 0 || limit > pageSize) {
				limit = pageSize
			}
			if start > len(all) {
				start = len(all)
			}
			end := min(len(all), start+limit)
			_ = json.NewEncoder(w).Encode(struct {
				Items            []jellyfin.Playlist `json:"Items"`
				TotalRecordCount int                 `json:"TotalRecordCount"`
				StartIndex       int                 `json:"StartIndex"`
			}{all[start:end], len(all), start})
			return
		}
		lib := q.Get("ParentId")
		var found []jellyfin.Item
		if ids := q.Get("Ids"); ids != "" {
			wanted := map[string]bool{}
			for _, itemID := range strings.Split(ids, ",") {
				wanted[itemID] = true
			}
			for _, item := range items[lib] {
				if wanted[item.ID] {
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
	case strings.HasPrefix(r.URL.Path, "/Playlists/"):
		rest := strings.TrimPrefix(r.URL.Path, "/Playlists/")
		if pid, ok := strings.CutSuffix(rest, "/Items"); ok {
			p, exists := playlists[pid]
			if !exists {
				http.NotFound(w, r)
				return
			}
			uid := r.URL.Query().Get("userId")
			if user.ID != "" && uid != user.ID {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if !accessible(p, uid) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			start := atoiDefault(r.URL.Query().Get("StartIndex"))
			limit := atoiDefault(r.URL.Query().Get("Limit"))
			if pageSize > 0 && (limit <= 0 || limit > pageSize) {
				limit = pageSize
			}
			if start > len(p.ItemIDs) {
				start = len(p.ItemIDs)
			}
			end := min(len(p.ItemIDs), start+limit)
			var out []jellyfin.Item
			for _, itemID := range p.ItemIDs[start:end] {
				for _, lib := range []string{"lib-shared", "lib-other"} {
					for _, item := range items[lib] {
						if item.ID == itemID {
							item.ServerID = id
							out = append(out, item)
						}
					}
				}
			}
			_ = json.NewEncoder(w).Encode(struct {
				Items            []jellyfin.Item `json:"Items"`
				TotalRecordCount int             `json:"TotalRecordCount"`
				StartIndex       int             `json:"StartIndex"`
			}{out, len(p.ItemIDs), start})
			return
		}
		p, exists := playlists[rest]
		if !exists {
			http.NotFound(w, r)
			return
		}
		if !accessible(p, user.ID) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		info := p.Info
		info.ServerID = id
		info.ChildCount = len(p.ItemIDs)
		_ = json.NewEncoder(w).Encode(info)
	case strings.HasPrefix(r.URL.Path, "/Audio/") && strings.HasSuffix(r.URL.Path, "/stream"):
		http.ServeContent(w, r, "tone.mp3", time.Time{}, bytes.NewReader(audio))
	default:
		http.NotFound(w, r)
	}
}

func atoiDefault(s string) int {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil || n < 0 {
		return 0
	}
	return n
}

func connectPlaylistUser(t *testing.T, a *App, f *jellyfinPlaylistFixture, token string) JellyfinAccount {
	t.Helper()
	accounts := &Accounts{a}
	if _, err := accounts.JellyfinConnect(t.Context(), f.server.URL, token); err != nil {
		t.Fatalf("connect %s: %v", token, err)
	}
	if err := accounts.JellyfinSelectLibrary(t.Context(), "lib-shared"); err != nil {
		t.Fatalf("select library: %v", err)
	}
	return a.jellyfinAccount()
}

func findPlaylist(pls []media.Playlist, title string) (media.Playlist, bool) {
	for _, p := range pls {
		if p.Title == title {
			return p, true
		}
	}
	return media.Playlist{}, false
}

func TestJellyfinUserIdentityPlaylistPaginationAndFiltering(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinPlaylistFixture(t)
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	acc := connectPlaylistUser(t, a, f, "tok-a")
	if !acc.SignedIn || acc.UserID != "user-a" || acc.UserName != "Alice" {
		t.Fatalf("connected account = %+v", acc)
	}

	pls, err := (&Collection{a: a}).JellyfinPlaylists(t.Context())
	if err != nil {
		t.Fatalf("playlists: %v", err)
	}
	if len(pls) != 4 {
		t.Fatalf("playlists = %+v, want 4 accessible", pls)
	}
	for _, want := range []string{"Evening Mix", "Empty Mix", "Shared Mix", "Open Mix"} {
		if _, ok := findPlaylist(pls, want); !ok {
			t.Fatalf("playlist %q missing from %+v", want, pls)
		}
	}
	if _, ok := findPlaylist(pls, "Private Mix"); ok {
		t.Fatal("private playlist of another user was listed")
	}
	evening, _ := findPlaylist(pls, "Evening Mix")
	if !strings.HasPrefix(evening.ID, media.ID(media.SourceJellyfin, "srv-a.user-a.")) || evening.Owner != "Alice" || evening.TrackCount != 4 {
		t.Fatalf("Evening Mix = %+v", evening)
	}
	page1, err := (&Accounts{a: a}).JellyfinPlaylists(t.Context(), 2, 0)
	if err != nil || page1.Total != 4 || page1.Start != 0 || page1.Count != 2 || len(page1.Playlists) != 2 {
		t.Fatalf("playlist page 1 = %+v, %v", page1, err)
	}
	page2, err := (&Accounts{a: a}).JellyfinPlaylists(t.Context(), 2, 2)
	if err != nil || page2.Total != 4 || page2.Start != 2 || page2.Count != 2 || len(page2.Playlists) != 2 {
		t.Fatalf("playlist page 2 = %+v, %v", page2, err)
	}

	p, err := (&Catalog{a: a}).PlaylistStart(t.Context(), evening.ID)
	if err != nil {
		t.Fatalf("PlaylistStart: %v", err)
	}
	if p.Title != "Evening Mix" || p.Description != "Read-only list" || p.Owner != "Alice" ||
		p.TrackCount != 4 || len(p.Tracks) != 1 || p.Tracks[0].Title != "Blue in Green" ||
		p.Unplayable.Gone != 1 {
		t.Fatalf("first page = %+v", p)
	}
	bound, offset, err := parseJellyfinPlaylistMore(p.More)
	if err != nil || bound.libraryID != "lib-shared" || offset != 2 {
		t.Fatalf("first page More = %q, %+v, %d, %v", p.More, bound, offset, err)
	}
	whole, err := (&Catalog{a: a}).ReadOn(t.Context(), p, nil)
	if err != nil {
		t.Fatalf("ReadOn: %v", err)
	}
	if lens := len(whole.Tracks); lens != 2 || whole.Tracks[0].Title != "Blue in Green" || whole.Tracks[1].Title != "Red Clay" ||
		whole.More != "" || whole.Unplayable.Gone != 2 {
		t.Fatalf("whole playlist = %+v", whole)
	}
	all, err := (&Catalog{a: a}).Playlist(t.Context(), evening.ID)
	if err != nil || len(all.Tracks) != 2 || all.More != "" {
		t.Fatalf("Playlist = %+v, %v", all, err)
	}

	empty, _ := findPlaylist(pls, "Empty Mix")
	ep, err := (&Catalog{a: a}).PlaylistStart(t.Context(), empty.ID)
	if err != nil || len(ep.Tracks) != 0 || ep.TrackCount != 0 || ep.More != "" {
		t.Fatalf("empty playlist = %+v, %v", ep, err)
	}
	for _, title := range []string{"Shared Mix", "Open Mix"} {
		pl, _ := findPlaylist(pls, title)
		if _, err := (&Catalog{a: a}).PlaylistStart(t.Context(), pl.ID); err != nil {
			t.Fatalf("%s playable: %v", title, err)
		}
	}
	privateID := media.ID(media.SourceJellyfin, "srv-a.user-a.private")
	if _, err := (&Catalog{a: a}).Playlist(t.Context(), privateID); !errors.Is(err, jellyfin.ErrForbidden) {
		t.Fatalf("private playlist = %v, want forbidden", err)
	}

	f.mu.Lock()
	queries := append([]url.Values(nil), f.queries...)
	paths := append([]string(nil), f.paths...)
	seen := append([]string(nil), f.seen...)
	f.mu.Unlock()
	for i, q := range queries {
		if strings.HasPrefix(paths[i], "/Playlists/") && strings.HasSuffix(paths[i], "/Items") {
			if q.Get("userId") != "user-a" {
				t.Fatalf("playlist items query = %v", q)
			}
		}
		if paths[i] == "/Items" && q.Get("IncludeItemTypes") == "Playlist" && q.Get("userId") != "user-a" {
			t.Fatalf("playlists query = %v", q)
		}
		if strings.Contains(q.Encode(), "tok-a") {
			t.Fatalf("token in query: %v", q)
		}
	}
	for _, token := range seen {
		if token != "tok-a" {
			t.Fatalf("server saw token %q", token)
		}
	}
}

func TestJellyfinAPIKeyKeepsSearchAndPlaybackAndNeedsUserToken(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinPlaylistFixture(t)
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	acc := connectPlaylistUser(t, a, f, "api-key")
	if acc.UserID != "" || acc.UserName != "" {
		t.Fatalf("API key account = %+v, want no user identity", acc)
	}
	res, err := (&Catalog{a: a}).Search(t.Context(), "blue")
	if err != nil || len(res.Additional[media.SourceJellyfin].Tracks) != 1 {
		t.Fatalf("API key search = %+v, %v", res.Additional[media.SourceJellyfin], err)
	}
	track := res.Additional[media.SourceJellyfin].Tracks[0]
	if src, err := (&Player{a: a}).Prepare(t.Context(), track); err != nil || src.Mode != PlaybackStream {
		t.Fatalf("API key Prepare = %+v, %v", src, err)
	}
	if _, err := (&Accounts{a: a}).JellyfinPlaylists(t.Context(), 10, 0); !errors.Is(err, ErrJellyfinUserRequired) {
		t.Fatalf("API key playlists = %v, want ErrJellyfinUserRequired", err)
	}
	if _, err := (&Catalog{a: a}).Playlist(t.Context(), media.ID(media.SourceJellyfin, "srv-a.user-a.evening")); !errors.Is(err, ErrJellyfinUserRequired) {
		t.Fatalf("API key playlist = %v, want ErrJellyfinUserRequired", err)
	}
	if f.countPath("/Playlists/evening/Items") != 0 {
		t.Fatal("API key reached playlist items")
	}
	if _, err := (&Catalog{a: a}).Search(t.Context(), "blue"); err != nil {
		t.Fatalf("search after playlist refusal: %v", err)
	}
}

func TestJellyfinOldCredentialResolvesUserAndPersists(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinPlaylistFixture(t)
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	legacy := []byte(fmt.Sprintf(`{"server":%q,"token":"tok-a","serverId":"srv-a","libraryId":"lib-shared","libraryName":"Music"}`, f.server.URL))
	if err := keeper.Set(jellyfinSecret, legacy); err != nil {
		t.Fatal(err)
	}
	a.openJellyfin()
	if got := a.jellyfinAccount(); !got.SignedIn || got.UserID != "" || got.LibraryID != "lib-shared" {
		t.Fatalf("opened legacy credential = %+v", got)
	}
	pls, err := (&Collection{a: a}).JellyfinPlaylists(t.Context())
	if err != nil || len(pls) != 4 {
		t.Fatalf("legacy playlists = %+v, %v", pls, err)
	}
	if got := a.jellyfinAccount(); got.UserID != "user-a" || got.UserName != "Alice" {
		t.Fatalf("resolved legacy account = %+v", got)
	}
	if stored, err := a.jellyfinStore.Load(); err != nil || stored.UserID != "user-a" || stored.UserName != "Alice" {
		t.Fatalf("stored resolved credential = %+v, %v", stored, err)
	}

	restarted := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, restarted)
	restarted.openJellyfin()
	if got := restarted.jellyfinAccount(); got.UserID != "user-a" || got.UserName != "Alice" || got.LibraryID != "lib-shared" {
		t.Fatalf("restarted legacy account = %+v", got)
	}
	if res, err := (&Catalog{a: restarted}).Search(t.Context(), "blue"); err != nil || len(res.Additional[media.SourceJellyfin].Tracks) != 1 {
		t.Fatalf("search after legacy restart = %+v, %v", res.Additional[media.SourceJellyfin], err)
	}
}

func TestJellyfinOldAPICredentialKeepsSearchAndNeedsUserToken(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinPlaylistFixture(t)
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	legacy := []byte(fmt.Sprintf(`{"server":%q,"token":"api-key","serverId":"srv-a","libraryId":"lib-shared","libraryName":"Music"}`, f.server.URL))
	if err := keeper.Set(jellyfinSecret, legacy); err != nil {
		t.Fatal(err)
	}
	a.openJellyfin()
	if _, err := (&Catalog{a: a}).Search(t.Context(), "blue"); err != nil {
		t.Fatalf("old API key search: %v", err)
	}
	if _, err := (&Accounts{a: a}).JellyfinPlaylists(t.Context(), 10, 0); !errors.Is(err, ErrJellyfinUserRequired) {
		t.Fatalf("old API key playlists = %v", err)
	}
	if got := a.jellyfinAccount(); !got.SignedIn || got.UserID != "" || got.LibraryID != "lib-shared" {
		t.Fatalf("API key account = %+v, want signed in without user identity", got)
	}
}

func TestJellyfinPlaylistSourceServerAndUserIsolation(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinPlaylistFixture(t)
	a := newJellyfinSourceApp(t, keeper, "")
	uninstall := installTestJellyfin(t, a)
	connectPlaylistUser(t, a, f, "tok-a")
	pls, err := (&Collection{a: a}).JellyfinPlaylists(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	evening, _ := findPlaylist(pls, "Evening Mix")
	p, err := (&Catalog{a: a}).PlaylistStart(t.Context(), evening.ID)
	if err != nil || p.More == "" {
		t.Fatalf("playlist start = %+v, %v", p, err)
	}

	uninstall()
	if _, err := (&Accounts{a: a}).JellyfinPlaylists(t.Context(), 10, 0); err == nil || err.Error() != "source disabled" {
		t.Fatalf("playlists with source off = %v", err)
	}
	if _, err := (&Catalog{a: a}).PlaylistStart(t.Context(), evening.ID); err == nil || err.Error() != "source disabled" {
		t.Fatalf("playlist with source off = %v", err)
	}
	if _, err := (&Catalog{a: a}).ReadOn(t.Context(), p, nil); err == nil || err.Error() != "source disabled" {
		t.Fatalf("ReadOn with source off = %v", err)
	}
	installTestJellyfin(t, a)

	f.setServerID("srv-b")
	if _, err := (&Accounts{a: a}).JellyfinPlaylists(t.Context(), 10, 0); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("playlists on changed server = %v", err)
	}
	if _, err := (&Catalog{a: a}).PlaylistStart(t.Context(), evening.ID); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("playlist on changed server = %v", err)
	}

	// Reconnect to server B; old server A playlist IDs are refused even when
	// the same user, library and playlist IDs exist there.
	acc := connectPlaylistUser(t, a, f, "tok-a")
	if acc.ServerID != "srv-b" || acc.LibraryID != "lib-shared" {
		t.Fatalf("reconnected account = %+v", acc)
	}
	if _, err := (&Catalog{a: a}).PlaylistStart(t.Context(), evening.ID); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("old server playlist ID = %v", err)
	}
	plsB, err := (&Collection{a: a}).JellyfinPlaylists(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	eveningB, _ := findPlaylist(plsB, "Evening Mix")
	if !strings.Contains(eveningB.ID, "srv-b.user-a.evening") {
		t.Fatalf("server B playlist ID = %q", eveningB.ID)
	}
	if _, err := (&Catalog{a: a}).PlaylistStart(t.Context(), eveningB.ID); err != nil {
		t.Fatalf("server B playlist: %v", err)
	}

	// Switching to user B rejects user A's playlist IDs, while user B's
	// private playlist is readable.
	acc = connectPlaylistUser(t, a, f, "tok-b")
	if acc.UserID != "user-b" || acc.UserName != "Bob" || acc.ServerID != "srv-b" {
		t.Fatalf("user B account = %+v", acc)
	}
	if _, err := (&Catalog{a: a}).PlaylistStart(t.Context(), eveningB.ID); !errors.Is(err, ErrJellyfinUserChanged) {
		t.Fatalf("user A playlist as user B = %v", err)
	}
	privateB := media.ID(media.SourceJellyfin, "srv-b.user-b.private")
	if p, err := (&Catalog{a: a}).PlaylistStart(t.Context(), privateB); err != nil || len(p.Tracks) != 1 || p.Tracks[0].Title != "Blue in Green" {
		t.Fatalf("user B private playlist = %+v, %v", p, err)
	}
}

func TestJellyfinPlaylistLateLogoutAndAccountSwitch(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinPlaylistFixture(t)
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	accounts := &Accounts{a}
	connectPlaylistUser(t, a, f, "tok-a")

	// A playlist list in flight when the user logs out must not repopulate
	// the account or return stale data.
	started, release := f.block("/Items")
	done := make(chan error, 1)
	go func() {
		_, err := accounts.JellyfinPlaylists(t.Context(), 10, 0)
		done <- err
	}()
	<-started
	if err := accounts.JellyfinLogout(t.Context()); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; !errors.Is(err, ErrJellyfinSessionChanged) {
		t.Fatalf("late playlist list after logout = %v", err)
	}
	if got := a.jellyfinAccount(); got.SignedIn {
		t.Fatalf("late playlist list restored account: %+v", got)
	}
	if _, err := a.jellyfinStore.Load(); err == nil {
		t.Fatal("late playlist list restored credential")
	}

	// A playlist page in flight when another user signs in must not publish
	// the old user's playlist.
	connectPlaylistUser(t, a, f, "tok-a")
	pls, err := (&Collection{a: a}).JellyfinPlaylists(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	evening, _ := findPlaylist(pls, "Evening Mix")
	started, release = f.block("/Playlists/evening/Items")
	pageDone := make(chan error, 1)
	go func() {
		_, err := (&Catalog{a: a}).PlaylistStart(t.Context(), evening.ID)
		pageDone <- err
	}()
	<-started
	if _, err := accounts.JellyfinConnect(t.Context(), f.server.URL, "tok-b"); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-pageDone; !errors.Is(err, ErrJellyfinSessionChanged) {
		t.Fatalf("late playlist page after user switch = %v", err)
	}
	if got := a.jellyfinAccount(); got.UserID != "user-b" || got.UserName != "Bob" {
		t.Fatalf("account after switch = %+v", got)
	}
}

func TestJellyfinPlaylistBatchesLookupsAndKeepsOrder(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinPlaylistFixture(t)
	f.mu.Lock()
	f.pageSize = 100
	items := f.items["lib-shared"]
	ids := make([]string, 0, 251)
	for i := range 250 {
		id := fmt.Sprintf("big%03d", i)
		ids = append(ids, id)
		items = append(items, jellyfin.Item{ID: id, Name: fmt.Sprintf("Song %03d", i), Album: "Big", AlbumID: "alb-big",
			AlbumArtist: "Artist", Artists: []string{"Artist"}, Ticks: 10000000, Track: i + 1, Disc: 1, Year: 2020, Container: "mp3"})
	}
	ids = append(ids, "big000")
	f.items["lib-shared"] = items
	f.playlists["big"] = jfTestPlaylist{Info: jellyfin.Playlist{ID: "big", Name: "Big Mix", OwnerID: "user-a", ChildCount: len(ids)}, ItemIDs: ids}
	f.mu.Unlock()
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	connectPlaylistUser(t, a, f, "tok-a")
	pid := media.ID(media.SourceJellyfin, "srv-a.user-a.big")
	p, err := (&Catalog{a: a}).Playlist(t.Context(), pid)
	if err != nil {
		t.Fatalf("Playlist(big): %v", err)
	}
	if len(p.Tracks) != 251 || p.Tracks[0].Title != "Song 000" || p.Tracks[249].Title != "Song 249" || p.Tracks[250].Title != "Song 000" {
		t.Fatalf("big playlist tracks = %d, first=%q last=%q dup=%q", len(p.Tracks), p.Tracks[0].Title, p.Tracks[249].Title, p.Tracks[250].Title)
	}
	f.mu.Lock()
	queries := append([]url.Values(nil), f.queries...)
	paths := append([]string(nil), f.paths...)
	f.mu.Unlock()
	batches := 0
	for i, q := range queries {
		if paths[i] != "/Items" {
			continue
		}
		if ids := q.Get("Ids"); ids != "" {
			batches++
			parts := strings.Split(ids, ",")
			if len(parts) > jellyfinLibraryBatchSize || q.Get("ParentId") != "lib-shared" || q.Get("IncludeItemTypes") != "Audio" {
				t.Fatalf("batch query = %v (%d ids)", q, len(parts))
			}
			if strings.Contains(q.Encode(), "tok-a") {
				t.Fatalf("token in query: %v", q)
			}
		}
	}
	if batches != 3 {
		t.Fatalf("lookup batches = %d, want 3 (100+100+50)", batches)
	}
}

func TestJellyfinPlaylistContinuationBindsLibraryAndSession(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinPlaylistFixture(t)
	a := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a)
	connectPlaylistUser(t, a, f, "tok-a")
	foreignID := media.ID(media.SourceJellyfin, "srv-a.user-a.foreign")
	p, err := (&Catalog{a: a}).PlaylistStart(t.Context(), foreignID)
	if err != nil || len(p.Tracks) != 0 || p.More == "" || p.Unplayable.Gone != 2 {
		t.Fatalf("foreign-first page = %+v, %v", p, err)
	}
	if err := (&Accounts{a: a}).JellyfinSelectLibrary(t.Context(), "lib-other"); err != nil {
		t.Fatal(err)
	}
	got, err := (&Catalog{a: a}).ReadOn(t.Context(), p, nil)
	if !errors.Is(err, ErrJellyfinLibraryChanged) || len(got.Tracks) != 0 {
		t.Fatalf("ReadOn after library switch = %d tracks, %v; want library changed and no append", len(got.Tracks), err)
	}

	// Reconnecting the same session also invalidates the continuation.
	a2 := newJellyfinSourceApp(t, keeper, "")
	installTestJellyfin(t, a2)
	connectPlaylistUser(t, a2, f, "tok-a")
	p2, err := (&Catalog{a: a2}).PlaylistStart(t.Context(), foreignID)
	if err != nil || p2.More == "" || len(p2.Tracks) != 0 {
		t.Fatalf("second first page = %+v, %v", p2, err)
	}
	if _, err := (&Accounts{a: a2}).JellyfinConnect(t.Context(), f.server.URL, "tok-a"); err != nil {
		t.Fatal(err)
	}
	if err := (&Accounts{a: a2}).JellyfinSelectLibrary(t.Context(), "lib-shared"); err != nil {
		t.Fatal(err)
	}
	got2, err := (&Catalog{a: a2}).ReadOn(t.Context(), p2, nil)
	if !errors.Is(err, ErrJellyfinSessionChanged) || len(got2.Tracks) != 0 {
		t.Fatalf("ReadOn after reconnect = %d tracks, %v; want session changed", len(got2.Tracks), err)
	}
}
