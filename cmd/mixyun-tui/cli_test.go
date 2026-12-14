package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
)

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
	for _, bad := range [][]string{{"seek", "NaN"}, {"volume", "101"}, {"search", ""}, {"search", "song", "--limit", "0"}, {"play", "--query", "a", "--id", "ne:2"}, {"unknown"}} {
		call(2, bad...)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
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
	b.Enqueue(media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "First"})
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := call(0, "queue"); len(got.Tracks) != 1 || got.Tracks[0].ID != "ne:42" {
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
	stop, err := control.Listen(dirs.Data, "daemon", control.Service{Player: b.player, Settings: b.Settings, Search: b.SearchFuncs, Lookup: clients.Lookup})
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
}
