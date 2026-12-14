package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

func TestParseQueueCommand(t *testing.T) {
	for _, tc := range []struct {
		args string
		want control.Request
	}{
		{"queue", control.Request{Command: "queue"}},
		{"queue list", control.Request{Command: "queue"}},
		{"queue add ne:42", control.Request{Command: "queue-add", ID: "ne:42"}},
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
	for _, args := range []string{"queue list extra", "queue add", "queue add ne:42 ne:43", "queue next 42", "queue next ne:", "queue remove -1", "queue remove 1.5", "queue remove @", "queue move 2", "queue move 3 x", "queue move 2 -1", "queue move 1 2 3", "queue unknown", "queue-remove"} {
		if _, err := parseCommand(strings.Fields(args)); err == nil {
			t.Errorf("accepted %s", args)
		}
	}
}
