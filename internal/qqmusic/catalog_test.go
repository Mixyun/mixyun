package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func useClient(t *testing.T, c *Client) {
	t.Helper()
	old := client
	t.Cleanup(func() { client = old })
	client = c
}

func TestSearchMapsSongs(t *testing.T) {
	srv := answerServer(t, searchAnswer)
	defer srv.Close()
	useClient(t, &Client{BaseURL: srv.URL})

	results, err := Search(context.Background(), " 晴天 ")
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Tracks) != 2 {
		t.Fatalf("tracks = %d, want 2: %+v", len(results.Tracks), results.Tracks)
	}
	track := results.Tracks[0]
	if track.ID != "qq:"+testMID || track.Source != media.SourceQQMusic {
		t.Errorf("id = %q, source = %q", track.ID, track.Source)
	}
	if track.Title != "晴天" || track.DurationMs != 269000 {
		t.Errorf("track = %+v", track)
	}
	if len(track.Artists) != 1 || track.Artists[0].Name != "周杰伦" {
		t.Errorf("artists = %+v", track.Artists)
	}
	if track.Album == nil || track.Album.Name != "叶惠美" {
		t.Errorf("album = %+v", track.Album)
	}
	if track.URL != "https://y.qq.com/n/ryqq/songDetail/"+testMID {
		t.Errorf("url = %q", track.URL)
	}
	if len(track.Artwork) != 1 || track.Artwork[0].URL != "https://y.qq.com/music/photo_new/T002R300x300M000000MkMni19ClKG.jpg" {
		t.Errorf("artwork = %+v", track.Artwork)
	}
}

func TestSearchFallsBackToSuggestions(t *testing.T) {
	var searchCalls, suggestCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/cgi-bin/musicu.fcg") {
			searchCalls++
			io.WriteString(w, `{"code":0,"req":{"code":2001,"data":{"body":{}}}}`)
			return
		}
		suggestCalls++
		io.WriteString(w, suggestBody)
	}))
	defer srv.Close()
	useClient(t, &Client{BaseURL: srv.URL + "/cgi-bin/musicu.fcg", HTTP: &http.Client{Transport: toServer{srv}}})

	results, err := Search(context.Background(), "春日影")
	if err != nil {
		t.Fatal(err)
	}
	if searchCalls != 1 || suggestCalls != 1 {
		t.Errorf("calls = search %d, suggest %d; want 1 and 1", searchCalls, suggestCalls)
	}
	if len(results.Tracks) != 1 || results.Tracks[0].ID != "qq:004Fy3wu3A1gHG" {
		t.Fatalf("tracks = %+v", results.Tracks)
	}
	if results.Tracks[0].URL != "https://y.qq.com/n/ryqq/songDetail/004Fy3wu3A1gHG" {
		t.Errorf("url = %q", results.Tracks[0].URL)
	}
}

func TestSearchRefusedWithoutSuggestions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/cgi-bin/musicu.fcg") {
			io.WriteString(w, `{"code":0,"req":{"code":2001,"data":{"body":{}}}}`)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"song":{"itemlist":[]}}}`)
	}))
	defer srv.Close()
	useClient(t, &Client{BaseURL: srv.URL + "/cgi-bin/musicu.fcg", HTTP: &http.Client{Transport: toServer{srv}}})

	results, err := Search(context.Background(), "晴天")
	if !errors.Is(err, ErrRefused) || len(results.Tracks) != 0 {
		t.Fatalf("results = %+v, err = %v; want ErrRefused and no tracks", results, err)
	}
}

func TestSearchBlankQueryAsksNothing(t *testing.T) {
	useClient(t, &Client{HTTP: &http.Client{Transport: failTransport{t}}})
	results, err := Search(context.Background(), " \t ")
	if err != nil || len(results.Tracks) != 0 {
		t.Fatalf("results = %+v, err = %v", results, err)
	}
}

func TestLookup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(playAnswerJSON(t))
	}))
	defer srv.Close()
	useClient(t, &Client{BaseURL: srv.URL})

	track, err := Lookup(context.Background(), testMID)
	if err != nil {
		t.Fatal(err)
	}
	if track.ID != "qq:"+testMID || track.Title != "晴天" || track.Source != media.SourceQQMusic {
		t.Errorf("track = %+v", track)
	}
	if track.Album == nil || track.Album.Name != "叶惠美" {
		t.Errorf("album = %+v", track.Album)
	}
	if track.URL != "https://y.qq.com/n/ryqq/songDetail/"+testMID || strings.Contains(track.URL, "vkey") {
		t.Errorf("url = %q", track.URL)
	}
}

func TestLookupRejectsBadMID(t *testing.T) {
	useClient(t, &Client{HTTP: &http.Client{Transport: failTransport{t}}})
	if _, err := Lookup(context.Background(), "qq:"+testMID); !errors.Is(err, media.ErrBadID) {
		t.Fatalf("err = %v, want ErrBadID", err)
	}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(map[string]any)
		wantErr  error
		wantCode string
	}{
		{name: "full"},
		{name: "restricted", wantErr: ErrRestricted, wantCode: "104003", mutate: func(a map[string]any) {
			track := a["req_0"].(map[string]any)["data"].(map[string]any)["track_info"].(map[string]any)
			track["pay"] = map[string]any{"pay_play": 1}
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
				map[string]any{"songmid": testMID, "filename": "M500" + testMID + ".mp3", "purl": "", "result": 104003},
			}
		}},
		{name: "unavailable code", wantErr: ErrUnavailable, wantCode: "2001", mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
				map[string]any{"songmid": testMID, "filename": "M500" + testMID + ".mp3", "purl": "", "result": 2001},
			}
		}},
		{name: "no address", wantErr: ErrUnavailable, mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{}
		}},
		{name: "preview filename", wantErr: ErrPreview, mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
				map[string]any{"songmid": testMID, "filename": "RS02" + testMID + ".mp3",
					"purl": "RS02" + testMID + ".mp3?vkey=abc", "result": 0},
			}
		}},
		{name: "suspected preview address", wantErr: ErrPreview, mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
				map[string]any{"songmid": testMID, "filename": "M500" + testMID + ".mp3",
					"purl": "RS02" + testMID + ".mp3?vkey=abc", "result": 0},
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				a := playAnswerJSON(t)
				if tt.mutate != nil {
					tt.mutate(a)
				}
				json.NewEncoder(w).Encode(a)
			}))
			defer srv.Close()
			useClient(t, &Client{BaseURL: srv.URL})

			if _, err := Lookup(t.Context(), testMID); !errors.Is(err, tt.wantErr) {
				t.Fatalf("lookup = %v, want %v", err, tt.wantErr)
			}
			link, err := Resolve(context.Background(), testMID)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				if tt.wantCode != "" && !strings.Contains(err.Error(), tt.wantCode) {
					t.Errorf("err = %q, want code %s", err, tt.wantCode)
				}
				if strings.Contains(err.Error(), "vkey=") {
					t.Errorf("err leaks the address: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(link, "https://dl.stream.tc.qq.com/") || !strings.Contains(link, testMID) {
				t.Errorf("link = %q", link)
			}
		})
	}
}

func TestResolveRejectsBadMID(t *testing.T) {
	useClient(t, &Client{HTTP: &http.Client{Transport: failTransport{t}}})
	for _, mid := range []string{"qq:" + testMID, "short", "0039MnYb0qxY-V"} {
		if _, err := Resolve(context.Background(), mid); err == nil {
			t.Errorf("Resolve(%q) succeeded", mid)
		}
	}
}

func TestTrackOf(t *testing.T) {
	song := Song{
		MID: testMID, Title: "晴天", Singers: []string{"周杰伦", " "},
		Album: "叶惠美", DurationMS: 269000,
		Artwork: "https://y.qq.com/music/photo_new/T002R300x300M000000MkMni19ClKG.jpg",
		URL:     "https://y.qq.com/n/ryqq/songDetail/" + testMID,
	}
	track, ok := trackOf(song)
	if !ok || track.ID != "qq:"+testMID || len(track.Artists) != 1 || track.Album == nil {
		t.Fatalf("track = %+v, ok = %v", track, ok)
	}
	if track.URL != song.URL || strings.Contains(track.URL, "vkey") {
		t.Errorf("url = %q", track.URL)
	}
	foreign := song
	foreign.Artwork = "https://example.com/cover.jpg"
	if artwork := artwork(foreign.Artwork); len(artwork) != 0 {
		t.Errorf("foreign artwork accepted: %+v", artwork)
	}
	for _, bad := range []Song{{MID: "short", Title: "x"}, {MID: testMID, Title: " "}} {
		if _, ok := trackOf(bad); ok {
			t.Errorf("accepted %+v", bad)
		}
	}
}
