package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// testPlaylist is one synthetic local playlist of the fake library.
func testPlaylist(id, title string, tracks int) media.Playlist {
	p := media.Playlist{ID: media.ID(media.SourceLocal, id), Source: media.SourceLocal, Title: title, TrackCount: tracks, Tracks: []media.Track{}}
	for i := range tracks {
		p.Tracks = append(p.Tracks, media.Track{
			ID:      fmt.Sprintf("file:song%d", i),
			Source:  media.SourceFile,
			Title:   fmt.Sprintf("Song %d", i),
			Artists: []media.Ref{{Name: "Artist"}},
		})
	}
	return p
}

func testPlaylistService(playlists ...media.Playlist) Service {
	byKey := map[string]media.Playlist{}
	for _, p := range playlists {
		_, native, _ := media.ParseID(p.ID)
		byKey[native] = p
	}
	return Service{
		Playlists: func() []media.Playlist { return playlists },
		Playlist: func(id string) (media.Playlist, error) {
			p, ok := byKey[id]
			if !ok {
				return media.Playlist{}, errors.New("no playlist")
			}
			return p, nil
		},
	}
}

func TestPlaylistPagesReadOn(t *testing.T) {
	svc := testPlaylistService(testPlaylist("aaa", "Morning", 7), testPlaylist("bbb", "Empty", 0))
	read := func(offset, limit int) (Response, error) {
		t.Helper()
		return svc.execute(context.Background(), Request{Command: "playlist", ID: "mx:aaa", Offset: offset, Limit: limit})
	}
	for _, c := range []struct {
		offset, limit int
		want          int
		hasMore       bool
		pageOffset    int
	}{
		{0, 3, 3, true, 0},
		{3, 3, 3, true, 3},
		{6, 3, 1, false, 6},
		{9, 3, 0, false, 7}, // past the end: an empty page, not an error
		{0, 0, 7, false, 0}, // the default page size holds all seven
	} {
		res, err := read(c.offset, c.limit)
		if err != nil {
			t.Fatalf("offset %d limit %d: %v", c.offset, c.limit, err)
		}
		if len(res.Tracks) != c.want || res.Page == nil || res.Page.HasMore != c.hasMore || res.Page.Offset != c.pageOffset || res.Page.Total != 7 {
			t.Fatalf("offset %d limit %d: %d tracks, page %+v", c.offset, c.limit, len(res.Tracks), res.Page)
		}
		if res.Playlist == nil || res.Playlist.Title != "Morning" || res.Playlist.TrackCount != 7 {
			t.Fatalf("playlist summary = %+v", res.Playlist)
		}
		if c.want > 0 {
			wantID := fmt.Sprintf("file:song%d", c.pageOffset)
			if res.Tracks[0].ID != wantID {
				t.Fatalf("first track = %q, want %q", res.Tracks[0].ID, wantID)
			}
		}
	}
	// Every page together holds each track once, in order.
	var all []string
	for offset := 0; ; offset += 3 {
		res, err := read(offset, 3)
		if err != nil {
			t.Fatal(err)
		}
		for _, track := range res.Tracks {
			all = append(all, track.ID)
		}
		if !res.Page.HasMore {
			break
		}
	}
	if len(all) != 7 {
		t.Fatalf("pages held %v", all)
	}
}

func TestPlaylistsPageAndSummary(t *testing.T) {
	svc := testPlaylistService(testPlaylist("aaa", "Morning", 2), testPlaylist("bbb", "Evening", 0))
	res, err := svc.execute(context.Background(), Request{Command: "playlists", Offset: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if res.Page == nil || res.Page.Total != 2 || res.Page.Offset != 1 || res.Page.HasMore {
		t.Fatalf("page = %+v", res.Page)
	}
	first, err := svc.execute(context.Background(), Request{Command: "playlists", Limit: 1})
	if err != nil || first.Page == nil || !first.Page.HasMore {
		t.Fatalf("first page = %+v %v", first.Page, err)
	}
	if len(res.Playlists) != 1 || res.Playlists[0].ID != "mx:bbb" || res.Playlists[0].TrackCount != 0 {
		t.Fatalf("playlists = %+v", res.Playlists)
	}
	// A page past the end is empty and final, not an error.
	res, err = svc.execute(context.Background(), Request{Command: "playlists", Offset: 9})
	if err != nil || len(res.Playlists) != 0 || res.Page.Offset != 2 || res.Page.HasMore {
		t.Fatalf("past the end: %+v %v", res, err)
	}
}

func TestPlaylistRequestValidation(t *testing.T) {
	svc := testPlaylistService(testPlaylist("aaa", "Morning", 1))
	bad := []Request{
		{Command: "playlist"},               // no ID
		{Command: "playlist", ID: "yt:abc"}, // another source's playlist
		{Command: "playlist", ID: "x:y"},    // malformed
		{Command: "playlist", ID: "mx:aaa", Source: media.SourceQQMusic},
		{Command: "playlist", ID: "mx:aaa", Query: "song"},
		{Command: "playlists", Offset: -1},
		{Command: "playlists", Limit: 101},
		{Command: "playlists", Query: "song"},
		{Command: "status", Offset: 1},
	}
	for _, r := range bad {
		if _, err := svc.execute(context.Background(), r); err == nil {
			t.Fatalf("%+v was accepted", r)
		}
	}
	// An unknown but local-looking playlist is a plain error, not an panic.
	if _, err := svc.execute(context.Background(), Request{Command: "playlist", ID: "mx:nope"}); err == nil {
		t.Fatal("unknown playlist was accepted")
	}
	if _, err := svc.execute(context.Background(), Request{Command: "playlist", ID: "nope"}); err == nil {
		t.Fatal("unknown bare playlist was accepted")
	}
}

func TestPlaylistsLeaveQueueAndProgress(t *testing.T) {
	keep := []media.Track{
		{ID: "yt:one", Source: media.SourceYouTube, Title: "One"},
		{ID: "ne:two", Source: media.SourceNetEase, Title: "Two"},
	}
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{},
		player.Saved{Tracks: keep, Index: 1, Position: 5200})
	t.Cleanup(p.Close)
	svc := testPlaylistService(testPlaylist("aaa", "Morning", 3))
	svc.Player = p
	svc.Settings = settings.Default

	before := p.State()
	queueIDs := func(s player.State) []string {
		ids := make([]string, len(s.Queue))
		for i, item := range s.Queue {
			ids[i] = item.UID + "|" + item.Track.ID
		}
		return ids
	}
	wantQueue := strings.Join(queueIDs(before), ",")
	for _, r := range []Request{
		{Command: "playlists"},
		{Command: "playlist", ID: "mx:aaa"},
		{Command: "playlist", ID: "aaa", Offset: 1, Limit: 1},
	} {
		res, err := svc.execute(context.Background(), r)
		if err != nil {
			t.Fatalf("%v: %v", r, err)
		}
		after := p.State()
		if got := strings.Join(queueIDs(after), ","); got != wantQueue {
			t.Fatalf("%v changed the queue: %v -> %v", r, wantQueue, got)
		}
		if after.Index != before.Index || after.Position != before.Position || after.Playing != before.Playing || after.Volume != before.Volume {
			t.Fatalf("%v changed progress: %+v -> %+v", r, before, after)
		}
		if res.Status == nil || res.Status.Total != 2 || res.Status.Index != 1 || res.Status.Position != 5200 {
			t.Fatalf("%v reported status %+v", r, res.Status)
		}
	}
}

func TestPlaylistsWithoutPlayer(t *testing.T) {
	svc := testPlaylistService(testPlaylist("aaa", "Morning", 1))
	res, err := svc.execute(context.Background(), Request{Command: "playlists"})
	if err != nil || !res.OK && res.Error != "" {
		t.Fatalf("error = %v", err)
	}
	if res.Status != nil {
		t.Fatalf("a playerless service reported status %+v", res.Status)
	}
	if _, err := svc.execute(context.Background(), Request{Command: "playlist", ID: "mx:aaa"}); err != nil {
		t.Fatal(err)
	}
}

// TestPlaylistResponseSize checks one page stays small enough for the local
// connection, even at the largest limit with long titles and artists.
func TestPlaylistResponseSize(t *testing.T) {
	p := testPlaylist("aaa", "Long", 0)
	for i := range maxPlaylistPage {
		p.Tracks = append(p.Tracks, media.Track{
			ID:      fmt.Sprintf("file:%d", i),
			Source:  media.SourceFile,
			Title:   strings.Repeat("T", 60),
			Artists: []media.Ref{{Name: strings.Repeat("A", 40)}},
		})
	}
	p.TrackCount = len(p.Tracks)
	svc := testPlaylistService(p)
	res, err := svc.execute(context.Background(), Request{Command: "playlist", ID: "mx:aaa", Limit: maxPlaylistPage})
	if err != nil || len(res.Tracks) != maxPlaylistPage {
		t.Fatalf("%d tracks: %v", len(res.Tracks), err)
	}
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 32<<10 {
		t.Fatalf("one page encoded to %d bytes", len(data))
	}
}

// TestLegacyResponseStillDecodes keeps the shape old callers read.
func TestLegacyResponseStillDecodes(t *testing.T) {
	var res Response
	if err := json.Unmarshal([]byte(`{"ok":true,"instance":"tui","tracks":[]}`), &res); err != nil || !res.OK || res.Tracks == nil {
		t.Fatalf("legacy JSON: %+v %v", res, err)
	}
	if res.Playlists != nil || res.Page != nil || res.Playlist != nil {
		t.Fatalf("legacy JSON grew fields: %+v", res)
	}
	out, err := json.Marshal(Response{OK: true, Tracks: []Track{}})
	if err != nil || string(out) != `{"ok":true,"tracks":[]}` {
		t.Fatalf("status response = %s (%v)", out, err)
	}
}
