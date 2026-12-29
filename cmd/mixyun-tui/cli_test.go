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
	"time"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/lyrics"
)

func installTestFiles(t *testing.T, b *StandaloneBackend) {
	t.Helper()
	_, err := b.PluginSources().RegisterProvider("files", func(_ context.Context, method string, input any) (json.RawMessage, error) {
		if method == "search" {
			plan := input.(map[string]any)
			plan["kinds"] = []string{"tracks", "albums", "artists"}
			return json.Marshal(plan)
		}
		return json.Marshal("file")
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCLICommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	call := func(code int, args ...string) control.Response {
		t.Helper()
		var buf bytes.Buffer
		got := command(t.Context(), append(args, "--json"), &buf, &buf)
		var res control.Response
		if json.Unmarshal(buf.Bytes(), &res) != nil || got != code || res.OK != (code == 0) {
			t.Fatalf("%v: exit %d, %s", args, got, buf.String())
		}
		return res
	}
	call(1, "status")
	for _, bad := range [][]string{{"seek", "NaN"}, {"volume", "101"}, {"search", ""}, {"search", "song", "--limit", "0"}, {"play", "--query", "a", "--id", "sp:2"}, {"unknown"}} {
		call(2, bad...)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	installTestFiles(t, b)
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b.player, Settings: b.Settings, Search: b.SearchFuncs})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	call(1, "play")
	call(0, "search", "nothing", "--source", "file")
	if st := call(0, "volume", "38").Status; st.Volume != 38 || st.Playing {
		t.Fatal(st)
	}
	b.Enqueue(media.Track{ID: "sp:42", Source: media.SourceSpotify, Title: "First"})
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := call(0, "queue"); len(got.Tracks) != 1 || got.Tracks[0].ID != "sp:42" {
		t.Fatal(got)
	}
	stop()
	call(1, "status")
}

func TestCLILocalPlayback(t *testing.T) {
	t.Setenv("MIXMUSIC_DATA_DIR", t.TempDir())
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	installTestFiles(t, b)
	data, err := os.ReadFile("../../internal/audio/testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "CLI Test.mp3"), data, 0600); err != nil {
		t.Fatal(err)
	}
	index := b.getLocalFiles()
	if err := index.Scan(t.Context(), []string{folder}); err != nil {
		t.Fatal(err)
	}
	clients := control.Clients{Local: index.Tracks}
	stop, err := control.Listen(dirs.Data, "daemon", control.Service{Player: b.player, Settings: b.Settings, Search: b.SearchFuncs, Lookup: clients.Lookup,
		Local: b.library, UpdateAudio: b.updateAudio, Devices: func(context.Context) ([]control.Device, error) {
			return []control.Device{{ID: "sink:1", Name: "Test"}}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	request := func(r control.Request) control.Response {
		t.Helper()
		res, err := control.Call(t.Context(), dirs.Data, r)
		if err != nil || !res.OK {
			t.Fatalf("%+v: %v, %s", r, err, res.Error)
		}
		return res
	}
	res := request(control.Request{Command: "search", Query: "CLI Test", Source: media.SourceFile})
	if len(res.Tracks) != 1 {
		t.Fatalf("search: %+v", res)
	}
	id := res.Tracks[0].ID
	for _, r := range []control.Request{{Command: "play", ID: id}, {Command: "play", Query: "CLI Test", Source: media.SourceFile}} {
		st := request(r).Status
		if st.Track == nil || st.Track.ID != id {
			t.Fatalf("wrong song: %+v", st)
		}
		deadline := time.Now().Add(5 * time.Second)
		for !st.Playing || st.Loading {
			if st.Error != "" || time.Now().After(deadline) {
				t.Fatalf("playback: %+v", st)
			}
			time.Sleep(10 * time.Millisecond)
			st = request(control.Request{Command: "status"}).Status
		}
		if request(control.Request{Command: "pause"}).Status.Playing {
			t.Error("still playing")
		}
	}
	edit := func(want int, args ...string) control.Response {
		t.Helper()
		var buf bytes.Buffer
		code := command(t.Context(), append(args, "--json"), &buf, &buf)
		var res control.Response
		if code != want || json.Unmarshal(buf.Bytes(), &res) != nil || res.OK != (want == 0) {
			t.Fatalf("%s: %d %s", args, code, buf.String())
		}
		return res
	}
	original := edit(0, "queue").Tracks[0].UID
	if r := edit(0, "like"); r.Liked == nil || !*r.Liked || !b.library.IsLiked(id) {
		t.Fatal(r)
	}
	if r := edit(0, "liked", "--id", id); r.Liked == nil || !*r.Liked {
		t.Fatal(r)
	}
	if r := edit(0, "unlike", "--id", id); r.Liked == nil || *r.Liked || b.library.IsLiked(id) {
		t.Fatal(r)
	}
	pl := edit(0, "playlist", "create", "Evening mix").Playlist
	if pl == nil || pl.Title != "Evening mix" {
		t.Fatal(pl)
	}
	edit(0, "playlist", "add", pl.ID)
	if r := edit(0, "playlist", "add", pl.ID, "--id", id); r.Playlist == nil || r.Playlist.TrackCount != 1 {
		t.Fatal(r)
	}
	edit(2, "playlist", "add", "sp:cloud")
	edit(2, "like", "--id", "")
	edit(2, "auto-pause", "invalid")
	for _, arg := range []string{"off", "on"} {
		edit(0, "auto-pause", arg)
		if got := edit(0, "auto-pause").AutoPause; got == nil || *got != (arg == "on") || *got != b.Settings().AutoPause {
			t.Fatalf("auto-pause %s was not applied", arg)
		}
	}
	edit(2, "quality", "invalid")
	edit(0, "quality", "saver")
	if edit(0, "quality").Quality != settings.QualitySaver || b.resolver.Quality() != "saver" {
		t.Fatal("quality not applied")
	}
	edit(0, "device", "sink:1")
	edit(1, "device", "missing")
	if r := edit(0, "devices"); len(r.Devices) != 1 || r.Output == nil || r.Output.ID != "sink:1" {
		t.Fatal(r)
	}
	if r := edit(0, "device", "default"); r.Output == nil || r.Output.ID != "" {
		t.Fatal(r)
	}
	edit(0, "queue", "add", id)
	tail := edit(0, "queue").Tracks[1].UID
	edit(0, "queue", "next", id)
	q := edit(0, "queue", "list")
	if len(q.Tracks) != 3 || q.Status.Playing || q.Tracks[0].UID != original || q.Tracks[2].UID != tail {
		t.Fatalf("wrong insertion: %+v", q)
	}
	edit(0, "queue", "move", "2", "1")
	if edit(0, "queue").Tracks[1].UID != tail {
		t.Fatal("wrong duplicate moved")
	}
	edit(0, "queue", "remove", "@"+tail)
	edit(1, "queue", "remove", "@"+tail)
	edit(1, "queue", "move", "1", "0")
	edit(1, "queue", "remove", "0")
	edit(1, "queue", "remove", "20")
	if got := edit(0, "queue"); len(got.Tracks) != 2 || got.Tracks[0].UID != original || got.Tracks[1].UID != q.Tracks[1].UID {
		t.Fatalf("unexpected edit: %+v", got)
	}

}

// TestCLILyrics reads the current lyric line over IPC, with the player's
// position, as JSON and as text, for a TUI and a daemon endpoint alike.
func TestCLILyrics(t *testing.T) {
	lines := lyrics.Lyrics{Synced: true, Source: "Test", Lines: []lyrics.Line{
		{TimeMs: 1000, Text: "first"}, {TimeMs: 5000, Text: "second"}, {TimeMs: 9000, Text: "third"},
	}}
	for _, kind := range []string{"tui", "daemon"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("MIXMUSIC_DATA_DIR", dir)
			dirs, err := paths.Resolve()
			if err != nil {
				t.Fatal(err)
			}
			track := media.Track{ID: "sp:7", Source: media.SourceSpotify, Title: "Song", Artists: []media.Ref{{Name: "Artist"}}}
			p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{},
				player.Saved{Tracks: []media.Track{track}, Index: 0, Position: 5200})
			t.Cleanup(p.Close)
			svc := control.Service{Player: p, Settings: settings.Default, Lyrics: func(context.Context, media.Track) (control.LyricSource, error) {
				return control.LyricSource{Lyrics: lines}, nil
			}}
			stop, err := control.Listen(dirs.Data, kind, svc)
			if err != nil {
				t.Fatal(err)
			}
			defer stop()
			var buf bytes.Buffer
			if code := command(t.Context(), []string{"lyrics", "--json"}, &buf, &buf); code != 0 {
				t.Fatalf("exit %d: %s", code, buf.String())
			}
			var res control.Response
			if err := json.Unmarshal(buf.Bytes(), &res); err != nil || !res.OK || res.Instance != kind {
				t.Fatalf("%s: %v", buf.String(), err)
			}
			l := res.Lyrics
			if l == nil || l.State != control.LyricSynced || l.Line != "second" || l.LineIndex != 1 ||
				l.LineTimeMs != 5000 || l.PositionMs != 5200 || l.TrackID != "sp:7" {
				t.Fatalf("lyrics = %+v", l)
			}
			buf.Reset()
			if code := command(t.Context(), []string{"lyrics"}, &buf, &buf); code != 0 || buf.String() != "5.2s\tsecond\n" {
				t.Fatalf("exit %d: %q", code, buf.String())
			}
		})
	}
	// No current track is a state of its own, not an error.
	t.Run("no track", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("MIXMUSIC_DATA_DIR", dir)
		dirs, err := paths.Resolve()
		if err != nil {
			t.Fatal(err)
		}
		p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{})
		t.Cleanup(p.Close)
		stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: p, Settings: settings.Default})
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		var buf bytes.Buffer
		if code := command(t.Context(), []string{"lyrics", "--json"}, &buf, &buf); code != 0 {
			t.Fatalf("exit %d: %s", code, buf.String())
		}
		var res control.Response
		if err := json.Unmarshal(buf.Bytes(), &res); err != nil || !res.OK || res.Lyrics == nil || res.Lyrics.State != control.LyricNoTrack {
			t.Fatalf("lyrics = %+v, %v", res.Lyrics, err)
		}
		buf.Reset()
		if code := command(t.Context(), []string{"lyrics"}, &buf, &buf); code != 0 || buf.String() != "no track\n" {
			t.Fatalf("exit %d: %q", code, buf.String())
		}
	})
}

func TestParseQueueCommand(t *testing.T) {
	for _, tc := range []struct {
		args string
		want control.Request
	}{
		{"queue", control.Request{Command: "queue"}},
		{"queue list", control.Request{Command: "queue"}},
		{"queue add sp:42", control.Request{Command: "queue-add", ID: "sp:42"}},
		{"queue next yt:abc-DEF_123", control.Request{Command: "queue-next", ID: "yt:abc-DEF_123"}},
		{"queue remove 0", control.Request{Command: "queue-remove"}},
		{"queue move 5 2", control.Request{Command: "queue-move", Index: 5, To: 2}},
		{"queue move @first @second", control.Request{Command: "queue-move", UID: "first", ToUID: "second"}},
	} {
		got, err := parseCommand(strings.Fields(tc.args))
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v %v", tc.args, got, err)
		}
	}
	for _, args := range []string{"queue add sp:42 sp:43", "queue next sp:42 sp:43"} {
		r, err := parseCommand(strings.Fields(args))
		if err != nil || r.IDs == nil || strings.Join(*r.IDs, ",") != "sp:42,sp:43" {
			t.Errorf("%s: %+v %v", args, r, err)
		}
	}
	for _, args := range []string{"watch extra", "queue list extra", "queue add", "queue add sp:42 sp:", "queue next 42", "queue next sp:", "queue remove -1", "queue remove 1.5", "queue remove @", "queue move 2", "queue move 3 x", "queue move 2 -1", "queue move 1 2 3", "queue unknown", "queue-remove"} {
		if _, err := parseCommand(strings.Fields(args)); err == nil {
			t.Errorf("accepted %s", args)
		}
	}
}

func TestCLIPlaylists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	playlist := media.Playlist{
		ID: "mx:abc", Source: media.SourceLocal, Title: "Night", TrackCount: 2,
		Tracks: []media.Track{
			{ID: "file:1", Source: media.SourceFile, Title: "One", Artists: []media.Ref{{Name: "A"}}},
			{ID: "file:2", Source: media.SourceFile, Title: "Two", Artists: []media.Ref{{Name: "B"}}},
		},
	}
	stop, err := control.Listen(dirs.Data, "tui", control.Service{
		Playlists: func() []media.Playlist { return []media.Playlist{playlist} },
		Playlist: func(id string) (media.Playlist, error) {
			if id != "abc" {
				return media.Playlist{}, errors.New("no playlist")
			}
			return playlist, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	run := func(args ...string) (int, string) {
		t.Helper()
		var buf bytes.Buffer
		code := command(t.Context(), args, &buf, &buf)
		return code, buf.String()
	}
	code, text := run("playlists")
	if code != 0 || text != "mx:abc\tNight\t2\n" {
		t.Fatalf("exit %d: %q", code, text)
	}
	code, text = run("playlist", "mx:abc", "--json")
	var res control.Response
	if err := json.Unmarshal([]byte(text), &res); err != nil || code != 0 || !res.OK {
		t.Fatalf("exit %d: %s", code, text)
	}
	if res.Playlist == nil || res.Playlist.Title != "Night" || len(res.Tracks) != 2 || res.Page == nil || res.Page.Total != 2 {
		t.Fatalf("playlist = %+v, page %+v, tracks %+v", res.Playlist, res.Page, res.Tracks)
	}
	if code, text = run("playlist", "mx:abc", "--limit", "1", "--offset", "1"); code != 0 || text != "file:2\tTwo\tB\n" {
		t.Fatalf("second page: exit %d: %q", code, text)
	}
	if code, _ = run("playlist", "mx:nope"); code != 1 {
		t.Fatalf("unknown playlist exit %d", code)
	}
	if code, _ = run("playlist", "yt:abc"); code != 2 {
		t.Fatalf("cloud playlist exit %d", code)
	}
	if code, _ = run("playlist", "file:1"); code != 2 {
		t.Fatalf("track ID as playlist exit %d", code)
	}
	if code, _ = run("playlists", "--limit", "0"); code != 2 {
		t.Fatalf("bad limit exit %d", code)
	}
	if code, _ = run("playlists", "--offset", "-2"); code != 2 {
		t.Fatalf("bad offset exit %d", code)
	}
	if code, _ = run("status"); code != 1 {
		t.Fatalf("status without a player exit %d", code)
	}
}

func TestCLIQualityChangesPlayingStream(t *testing.T) {
	t.Setenv("MIXMUSIC_DATA_DIR", t.TempDir())
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	_, err = b.PluginSources().RegisterProvider("youtube-music", func(context.Context, string, any) (json.RawMessage, error) { return json.Marshal("yt") })
	if err != nil {
		t.Fatal(err)
	}
	stop, err := control.Listen(dirs.Data, "daemon", control.Service{Player: b.player, Settings: b.Settings, UpdateAudio: b.updateAudio})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	const id = "ddddddddddd"
	b.initStream()
	saver := stream.StereoKey(id, stream.QualitySaver)
	data, err := os.ReadFile("../../webm/testdata/stereo-cues-front.webm")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{id, saver} {
		cp := b.cache.Begin(key, "audio/webm", int64(len(data)))
		if cp == nil {
			t.Fatal("cannot cache", key)
		}
		cp.Write(data)
		cp.Commit()
	}
	tr := media.Track{Source: media.SourceYouTube, ID: "yt:" + id, Title: "Song", DurationMs: 3000}
	b.player.PlayTracks([]media.Track{tr}, 0)
	wait := func(key string) player.State {
		t.Helper()
		for deadline := time.Now().Add(4 * time.Second); ; time.Sleep(time.Millisecond) {
			st := b.player.State()
			l, ok := b.getEngine().Loaded()
			if ok && l.Ready && l.CacheKey == key && st.Playing && !st.Loading && st.Position > 0 {
				return st
			}
			if st.Error != "" || time.Now().After(deadline) {
				t.Fatalf("waiting for %s: %+v %+v", key, st, l)
			}
		}
	}
	before := wait(id)
	var out bytes.Buffer
	if code := command(t.Context(), []string{"quality", "saver", "--json"}, &out, &out); code != 0 {
		t.Fatal(out.String())
	}
	after := wait(saver)
	if after.Queue[0].UID != before.Queue[0].UID || after.Position < before.Position || after.SeekRevision != before.SeekRevision {
		t.Fatalf("before: %+v, after: %+v", before, after)
	}
}
