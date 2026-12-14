package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
)

func stubQQSearch(t *testing.T, songs []qqmusic.Song, err error) {
	t.Setenv("MIXMUSIC_DATA_DIR", t.TempDir())
	t.Helper()
	previous := qqSearchSongs
	qqSearchSongs = func(_ context.Context, _ string, limit int) ([]qqmusic.Song, error) {
		if limit < 1 || limit > 100 {
			t.Errorf("backend limit %d", limit)
		}
		return songs, err
	}
	t.Cleanup(func() { qqSearchSongs = previous })
}

func qqJSON(t *testing.T, wantCode int, args ...string) qqSearchResponse {
	t.Helper()
	var out, errOut bytes.Buffer
	got := command(t.Context(), append(args, "--json"), &out, &errOut)
	var res qqSearchResponse
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("%v: exit %d, bad JSON %q: %v", args, got, out.String(), err)
	}
	if got != wantCode {
		t.Fatalf("%v: exit %d, want %d: %s", args, got, wantCode, out.String())
	}
	if wantCode != 2 && (res.Source != qqSourceName || res.Playable != res.OK) {
		t.Fatalf("%v: source %q playable %v", args, res.Source, res.Playable)
	}
	if res.OK != (wantCode == 0) {
		t.Fatalf("%v: ok %v on exit %d", args, res.OK, got)
	}
	return res
}

func TestParseQQMusicSearch(t *testing.T) {
	got, err := parseCommand([]string{"search", "晴天", "--source", "qqmusic", "--limit", "5"})
	want := control.Request{Command: "search", Query: "晴天", Source: media.Source("qqmusic"), Limit: 5}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	if got, err := parseCommand([]string{"search", "晴天", "--source", "qqmusic"}); err != nil || got.Limit != 0 {
		t.Fatalf("default limit: %+v, %v", got, err)
	}
	if _, err := parseCommand([]string{"play", "--query", "春日影", "--source", "qqmusic"}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{

		{"play", "--id", "qq:123", "--source", "qqmusic"},
		{"search", "晴天", "--source", "qqmusic", "--id", "qq:123"},
		{"search", "", "--source", "qqmusic"},
		{"search", "晴天", "--source", "qqmusic", "--limit", "0"},
		{"search", "晴天", "--source", "qqmusic", "--limit", "101"},
		{"search", "晴天", "--source", "qqmusic", "--limit", "x"},
		{"search", "晴天", "--source", "qqmusic", "--unknown", "1"},
	} {
		if _, err := parseCommand(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestQQMusicSearchJSON(t *testing.T) {
	t.Setenv("MIXMUSIC_DATA_DIR", t.TempDir()) // no daemon: the lookup must not contact a player
	stubQQSearch(t, []qqmusic.Song{
		{MID: "0039MnYb0qxYhV", Title: "晴天", Singers: []string{"周杰伦"}, Album: "叶惠美", URL: "https://y.qq.com/n/ryqq/songDetail/001", DurationMS: 269000},
	}, nil)
	res := qqJSON(t, 0, "search", "周杰伦", "--source", "qqmusic", "--limit", "1")
	if len(res.Songs) != 1 {
		t.Fatalf("limit not applied: %+v", res.Songs)
	}
	song := res.Songs[0]
	if len(res.Tracks) != 1 || res.Tracks[0].ID != "qq:0039MnYb0qxYhV" {
		t.Fatal(res.Tracks)
	}
	if song.MID != "0039MnYb0qxYhV" || song.Title != "晴天" || len(song.Singers) != 1 || song.Singers[0] != "周杰伦" ||
		song.Album != "叶惠美" || song.URL != "https://y.qq.com/n/ryqq/songDetail/001" || song.DurationMS != 269000 {
		t.Fatalf("unexpected song: %+v", song)
	}
}

func TestQQMusicSearchPlain(t *testing.T) {
	stubQQSearch(t, []qqmusic.Song{{MID: "001", Title: "晴天", Singers: []string{"周杰伦"}, Album: "叶惠美", URL: "https://y.qq.com/n/ryqq/songDetail/001"}}, nil)
	var out, errOut bytes.Buffer
	if code := command(t.Context(), []string{"search", "晴天", "--source", "qqmusic"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	want := "晴天\t周杰伦\t叶惠美\thttps://y.qq.com/n/ryqq/songDetail/001\tqq:001\n"
	if out.String() != want || errOut.Len() != 0 {
		t.Fatalf("got %q, %q", out.String(), errOut.String())
	}
}

func TestQQMusicSearchErrors(t *testing.T) {
	stubQQSearch(t, nil, errors.New("qq music: upstream unavailable"))
	res := qqJSON(t, 1, "search", "晴天", "--source", "qqmusic")
	if res.Error != "qq music: upstream unavailable" || len(res.Songs) != 0 {
		t.Fatalf("unexpected error response: %+v", res)
	}
	var out, errOut bytes.Buffer
	if code := command(t.Context(), []string{"search", "晴天", "--source", "qqmusic"}, &out, &errOut); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), "qq music: upstream unavailable") {
		t.Fatalf("stderr %q stdout %q", errOut.String(), out.String())
	}

	stubQQSearch(t, nil, nil)
	res = qqJSON(t, 0, "search", "晴天", "--source", "qqmusic")
	if len(res.Songs) != 0 {
		t.Fatalf("empty result: %+v", res.Songs)
	}

	stubQQSearch(t, nil, nil)
	qqJSON(t, 2, "search", "晴天", "--source", "qqmusic", "--limit", "101")
}

func TestQQMusicLimitPassedToBackend(t *testing.T) {
	t.Setenv("MIXMUSIC_DATA_DIR", t.TempDir())
	var got int
	previous := qqSearchSongs
	qqSearchSongs = func(_ context.Context, _ string, limit int) ([]qqmusic.Song, error) {
		got = limit
		return nil, nil
	}
	t.Cleanup(func() { qqSearchSongs = previous })
	qqJSON(t, 0, "search", "晴天", "--source", "qqmusic")
	if got != 10 {
		t.Fatalf("default backend limit %d, want 10", got)
	}
	qqJSON(t, 0, "search", "晴天", "--source", "qqmusic", "--limit", "3")
	if got != 3 {
		t.Fatalf("backend limit %d, want 3", got)
	}
}

func TestQQMusicRefused(t *testing.T) {
	stubQQSearch(t, nil, qqmusic.ErrRefused)
	previous := qqSuggestSongs
	t.Cleanup(func() { qqSuggestSongs = previous })
	qqSuggestSongs = func(_ context.Context, query string, limit int) ([]qqmusic.Song, error) {
		if query != "晴天" || limit != 1 {
			t.Fatal(query, limit)
		}
		return []qqmusic.Song{{MID: "001", Title: "晴天"}}, nil
	}
	res := qqJSON(t, 0, "search", "晴天", "--source", "qqmusic", "--limit", "1")
	if res.Mode != "suggestions" || len(res.Songs) != 1 {
		t.Fatal(res)
	}
}

// TestQQMusicSearchOff asks QQ Music nothing once the user turned the
// source off: the search says so, and plays nothing.
func TestQQMusicSearchOff(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data", "settings.json"), []byte(`{"sourcesOff":["qqmusic"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	asked := false
	previous := qqSearchSongs
	qqSearchSongs = func(_ context.Context, _ string, _ int) ([]qqmusic.Song, error) {
		asked = true
		return []qqmusic.Song{{MID: "0039MnYb0qxYhV", Title: "晴天"}}, nil
	}
	t.Cleanup(func() { qqSearchSongs = previous })
	res := qqJSON(t, 1, "search", "晴天", "--source", "qqmusic")
	if asked {
		t.Error("QQ Music was asked with the source off")
	}
	if res.Mode != "search" || res.Playable || !strings.Contains(res.Error, "source disabled") || len(res.Songs) != 0 {
		t.Fatalf("unexpected response: %+v", res)
	}
}
