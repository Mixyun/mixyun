package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/media"
)

type terminalPlaylistFixture struct {
	server    *httptest.Server
	mu        sync.Mutex
	serverID  string
	tokens    map[string]jellyfin.User
	pageSize  int
	items     map[string][]jellyfin.Item
	playlists map[string]terminalPlaylist
	batches   [][]string
}

type terminalPlaylist struct {
	Info       jellyfin.Playlist
	ItemIDs    []string
	SharedWith []string
}

func newTerminalPlaylistFixture(t *testing.T) *terminalPlaylistFixture {
	t.Helper()
	f := &terminalPlaylistFixture{
		serverID: "srv-a",
		pageSize: 2,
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
		playlists: map[string]terminalPlaylist{
			"evening": {Info: jellyfin.Playlist{ID: "evening", Name: "Evening Mix", Overview: "Read-only list", OwnerID: "user-a", ChildCount: 4},
				ItemIDs: []string{"song1", "other1", "song2", "other2"}},
			"empty": {Info: jellyfin.Playlist{ID: "empty", Name: "Empty Mix", OwnerID: "user-a"}},
			"shared": {Info: jellyfin.Playlist{ID: "shared", Name: "Shared Mix", OwnerID: "user-b", ChildCount: 1},
				ItemIDs: []string{"song1"}, SharedWith: []string{"user-a"}},
			"open": {Info: jellyfin.Playlist{ID: "open", Name: "Open Mix", OwnerID: "user-b", OpenAccess: true, ChildCount: 1},
				ItemIDs: []string{"song2"}},
			"private": {Info: jellyfin.Playlist{ID: "private", Name: "Private Mix", OwnerID: "user-b", ChildCount: 1},
				ItemIDs: []string{"song1"}},
		},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *terminalPlaylistFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	id := f.serverID
	token := r.Header.Get("X-Emby-Token")
	user, known := f.tokens[token]
	pageSize := f.pageSize
	playlists := map[string]terminalPlaylist{}
	for k, v := range f.playlists {
		playlists[k] = terminalPlaylist{
			Info:       v.Info,
			ItemIDs:    append([]string(nil), v.ItemIDs...),
			SharedWith: append([]string(nil), v.SharedWith...),
		}
	}
	items := map[string][]jellyfin.Item{}
	for k, v := range f.items {
		items[k] = append([]jellyfin.Item(nil), v...)
	}
	f.mu.Unlock()
	if !known {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	accessible := func(p terminalPlaylist, userID string) bool {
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
			start := terminalAtoi(q.Get("StartIndex"))
			limit := terminalAtoi(q.Get("Limit"))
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
			parts := strings.Split(ids, ",")
			f.mu.Lock()
			f.batches = append(f.batches, parts)
			f.mu.Unlock()
			wanted := map[string]bool{}
			for _, itemID := range parts {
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
			start := terminalAtoi(r.URL.Query().Get("StartIndex"))
			limit := terminalAtoi(r.URL.Query().Get("Limit"))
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
	default:
		http.NotFound(w, r)
	}
}

func terminalAtoi(s string) int {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil || n < 0 {
		return 0
	}
	return n
}

func TestTerminalJellyfinPlaylistsAndUserIsolation(t *testing.T) {
	dir := t.TempDir()
	f := newTerminalPlaylistFixture(t)
	keeper := newJellyfinTestKeeper()
	b := openTerminalJellyfin(t, dir)
	defer b.Flush()
	onlyJellyfinSource(t, b, true)
	// Old credential without a user identity resolves /Users/Me and persists.
	seedTerminalJellyfin(t, b, keeper, jellyfinCredential{
		Server: f.server.URL, Token: "tok-a", ServerID: "srv-a", LibraryID: "lib-shared", LibraryName: "Music",
	})
	groups, err := b.ServicePlaylists(t.Context())
	if err != nil {
		t.Fatalf("ServicePlaylists: %v", err)
	}
	var jfGroup *struct {
		Title string
		Pls   []media.Playlist
	}
	var jfPls []media.Playlist
	for _, g := range groups {
		if g.Service == "Jellyfin" {
			jfPls = g.Playlists
		}
	}
	if len(jfPls) != 4 {
		t.Fatalf("Jellyfin playlists = %+v, groups = %+v", jfPls, groups)
	}
	_ = jfGroup
	var evening, empty media.Playlist
	for _, p := range jfPls {
		switch p.Title {
		case "Evening Mix":
			evening = p
		case "Empty Mix":
			empty = p
		}
	}
	if evening.ID == "" || empty.ID == "" {
		t.Fatalf("missing playlists: %+v", jfPls)
	}
	if got := b.jellyfinCredentialState(); got.UserID != "user-a" || got.UserName != "Alice" {
		t.Fatalf("standalone resolved user = %+v", got)
	}
	tracks, err := b.PlaylistTracks(t.Context(), evening.ID)
	if err != nil || len(tracks) != 2 || tracks[0].Title != "Blue in Green" || tracks[1].Title != "Red Clay" {
		t.Fatalf("Evening Mix tracks = %+v, %v", tracks, err)
	}
	if tracks, err := b.PlaylistTracks(t.Context(), empty.ID); err != nil || len(tracks) != 0 {
		t.Fatalf("Empty Mix tracks = %+v, %v", tracks, err)
	}
	privateID := media.ID(media.SourceJellyfin, "srv-a.user-a.private")
	if _, err := b.PlaylistTracks(t.Context(), privateID); !errors.Is(err, jellyfin.ErrForbidden) {
		t.Fatalf("private playlist = %v, want forbidden", err)
	}

	// Source off refuses playlists and omits the Jellyfin group.
	onlyJellyfinSource(t, b, false)
	if _, err := b.PlaylistTracks(t.Context(), evening.ID); !errors.Is(err, errJellyfinOff) {
		t.Fatalf("playlist with source off = %v", err)
	}
	groups, _ = b.ServicePlaylists(t.Context())
	for _, g := range groups {
		if g.Service == "Jellyfin" {
			t.Fatalf("Jellyfin group with source off: %+v", g)
		}
	}
	onlyJellyfinSource(t, b, true)

	// Another server and user reject old IDs.
	if err := b.jellyfinStore.Save(jellyfinCredential{
		Server: f.server.URL, Token: "tok-b", ServerID: "srv-b", UserID: "user-b", UserName: "Bob", LibraryID: "lib-shared", LibraryName: "Music",
	}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.serverID = "srv-b"
	f.mu.Unlock()
	b.reloadJellyfin()
	if _, err := b.PlaylistTracks(t.Context(), evening.ID); !errors.Is(err, errJellyfinServerChanged) {
		t.Fatalf("old server playlist = %v", err)
	}
	oldUserID := media.ID(media.SourceJellyfin, "srv-b.user-a.evening")
	if _, err := b.PlaylistTracks(t.Context(), oldUserID); !errors.Is(err, errJellyfinUserChanged) {
		t.Fatalf("old user playlist = %v", err)
	}
	privateB := media.ID(media.SourceJellyfin, "srv-b.user-b.private")
	if tracks, err := b.PlaylistTracks(t.Context(), privateB); err != nil || len(tracks) != 1 || tracks[0].Title != "Blue in Green" {
		t.Fatalf("user B private playlist = %+v, %v", tracks, err)
	}
}

func TestTerminalJellyfinAPIKeyKeepsSearchPlaybackAndNeedsUserToken(t *testing.T) {
	dir := t.TempDir()
	f := newTerminalPlaylistFixture(t)
	keeper := newJellyfinTestKeeper()
	b := openTerminalJellyfin(t, dir)
	defer b.Flush()
	onlyJellyfinSource(t, b, true)
	seedTerminalJellyfin(t, b, keeper, jellyfinCredential{
		Server: f.server.URL, Token: "api-key", ServerID: "srv-a", LibraryID: "lib-shared", LibraryName: "Music",
	})
	res, err := b.jellyfinSearch(t.Context(), "blue")
	if err != nil || len(res.Tracks) != 1 || res.Tracks[0].Title != "Blue in Green" {
		t.Fatalf("API key search = %+v, %v", res, err)
	}
	if _, err := b.prepareJellyfinStream(t.Context(), res.Tracks[0]); err != nil {
		t.Fatalf("API key prepare = %v", err)
	}
	if _, err := b.jellyfinPlaylists(t.Context()); !errors.Is(err, errJellyfinUserRequired) {
		t.Fatalf("API key playlists = %v, want user token required", err)
	}
	if _, err := b.PlaylistTracks(t.Context(), media.ID(media.SourceJellyfin, "srv-a.user-a.evening")); !errors.Is(err, errJellyfinUserRequired) {
		t.Fatalf("API key playlist tracks = %v", err)
	}
	var detail string
	for _, a := range b.AccountStatuses(t.Context()) {
		if a.ID == "jellyfin" {
			detail = a.Detail
		}
	}
	if !strings.Contains(detail, "user access token needed for playlists") {
		t.Fatalf("Jellyfin account detail = %q", detail)
	}
}

func TestTerminalJellyfinLargePlaylistBatchesLookups(t *testing.T) {
	dir := t.TempDir()
	f := newTerminalPlaylistFixture(t)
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
	f.playlists["big"] = terminalPlaylist{Info: jellyfin.Playlist{ID: "big", Name: "Big Mix", OwnerID: "user-a", ChildCount: len(ids)}, ItemIDs: ids}
	f.mu.Unlock()
	keeper := newJellyfinTestKeeper()
	b := openTerminalJellyfin(t, dir)
	defer b.Flush()
	onlyJellyfinSource(t, b, true)
	seedTerminalJellyfin(t, b, keeper, jellyfinCredential{
		Server: f.server.URL, Token: "tok-a", ServerID: "srv-a", LibraryID: "lib-shared", LibraryName: "Music",
	})
	pid := media.ID(media.SourceJellyfin, "srv-a.user-a.big")
	tracks, err := b.PlaylistTracks(t.Context(), pid)
	if err != nil {
		t.Fatalf("large playlist: %v", err)
	}
	if len(tracks) != 251 || tracks[0].Title != "Song 000" || tracks[249].Title != "Song 249" || tracks[250].Title != "Song 000" {
		t.Fatalf("large playlist tracks = %d, first=%q last=%q dup=%q", len(tracks), tracks[0].Title, tracks[249].Title, tracks[250].Title)
	}
	f.mu.Lock()
	batches := append([][]string(nil), f.batches...)
	f.mu.Unlock()
	if len(batches) != 3 {
		t.Fatalf("lookup batches = %d, want 3 (100+100+50)", len(batches))
	}
	for _, batch := range batches {
		if len(batch) > 100 {
			t.Fatalf("lookup batch had %d IDs", len(batch))
		}
	}
}
