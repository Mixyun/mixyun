package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestBilibiliRestartRestoresPartAndContinuesFromPart keeps a multi-part
// queue across a restart and plays a specified part on from there after it.
func TestBilibiliRestartRestoresPartAndContinuesFromPart(t *testing.T) {
	base := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", base)
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	pages := biliTestTracks()
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	swapBilibiliParts(t, func(context.Context, string) ([]media.Track, error) { return pages, nil })
	b.PlayPartsFrom(pages[1])
	waitFor(t, "pages queued", func() bool {
		st := b.player.State()
		return len(st.Queue) == 3 && st.Index == 1
	})
	if err := b.Flush(); err != nil {
		t.Fatal(err)
	}

	// A saved position and shuffle are restored from queue.json.
	queuePath := filepath.Join(dirs.Data, "queue.json")
	raw, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatal(err)
	}
	var saved player.Saved
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	saved.Position = 12000
	saved.Shuffle = true
	if raw, err = json.Marshal(saved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(queuePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	b2, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Flush()
	st := b2.player.State()
	cur, ok := st.Current()
	if len(st.Queue) != 3 || st.Index != 1 || !ok || cur.Track.ID != pages[1].ID ||
		st.Position != 12*time.Second || !st.Shuffle || st.Playing {
		t.Fatalf("restored %+v, current %+v", st, cur)
	}
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b2.player, Settings: b2.Settings, Parts: func(context.Context, media.Source, string) ([]media.Track, error) {
		return pages, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	var out bytes.Buffer
	if got := command(t.Context(), []string{"bilibili", "play", "BV1Yiz3YxEJM", "--part", "3", "--json"}, &out, &out); got != 0 {
		t.Fatalf("bilibili play --part 3: exit %d, %s", got, out.String())
	}
	var res control.Response
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || !res.OK {
		t.Fatalf("bilibili play --part 3: %+v %v", res, err)
	}
	st = b2.player.State()
	cur, ok = st.Current()
	if len(st.Queue) != 3 || st.Index != 2 || !ok || cur.Track.ID != pages[2].ID || !st.Shuffle {
		t.Fatalf("continued %+v, current %+v", st, cur)
	}
	for i, want := range []string{pages[0].ID, pages[1].ID, pages[2].ID} {
		if st.Queue[i].Track.ID != want {
			t.Fatalf("queue[%d] = %s, want %s", i, st.Queue[i].Track.ID, want)
		}
	}
}

// TestBilibiliRestartDisabledRefusesResumeAndSkip keeps a restored B-stream
// queue from playing the source the user turned off.
func TestBilibiliRestartDisabledRefusesResumeAndSkip(t *testing.T) {
	base := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", base)
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	pages := biliTestTracks()
	if err := os.WriteFile(filepath.Join(dirs.Data, "settings.json"), []byte(`{"sourcesOff":["bilibili"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	saved := player.Saved{Tracks: pages, Index: 1, Position: 30000}
	raw, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Data, "queue.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	unchanged := func(what string) {
		t.Helper()
		st := b.player.State()
		cur, ok := st.Current()
		if st.Playing || st.Loading || len(st.Queue) != 3 || st.Index != 1 || !ok || cur.Track.ID != pages[1].ID || st.Position != 30*time.Second {
			t.Fatalf("%s changed the queue: playing %v loading %v index %d pos %v queue %d", what, st.Playing, st.Loading, st.Index, st.Position, len(st.Queue))
		}
	}
	notices := watchNotices(t, b)
	b.Play()
	waitNotice(t, notices, errBilibiliOff.Error())
	unchanged("play")
	b.Toggle()
	waitNotice(t, notices, errBilibiliOff.Error())
	unchanged("toggle")
	b.Next()
	waitNotice(t, notices, errBilibiliOff.Error())
	unchanged("next")
	b.Previous()
	waitNotice(t, notices, errBilibiliOff.Error())
	unchanged("previous")
	b.Seek(10 * time.Second)
	waitNotice(t, notices, errBilibiliOff.Error())
	unchanged("seek")

	var calls atomic.Int32
	parts := func(context.Context, media.Source, string) ([]media.Track, error) {
		calls.Add(1)
		return pages, nil
	}
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b.player, Settings: b.Settings, Parts: parts})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, args := range [][]string{
		{"play", "--json"}, {"next", "--json"}, {"previous", "--json"},
		{"seek", "45", "--json"}, {"bilibili", "play", "BV1Yiz3YxEJM", "--part", "3", "--json"},
	} {
		var out bytes.Buffer
		if got := command(t.Context(), args, &out, &out); got != 1 {
			t.Fatalf("%v: exit %d, %s", args, got, out.String())
		}
		var res control.Response
		if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.OK || !strings.Contains(res.Error, "source disabled") {
			t.Fatalf("%v: %+v %v", args, res, err)
		}
		unchanged(args[0])
	}
	if calls.Load() != 0 {
		t.Fatalf("disabled source read pages %d times", calls.Load())
	}
}
