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

// TestBilibiliRestartMixedQueueKeepsOtherSourcesAndPosition keeps a mixed
// queue usable after a restart with Bilibili off: other sources still play,
// moving to a disabled Bilibili entry loads nothing and keeps the current
// position, and pause still works.
func TestBilibiliRestartMixedQueueKeepsOtherSourcesAndPosition(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dirs.Data, "settings.json"), []byte(`{"sourcesOff":["bilibili"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	bili := biliTestTracks()
	otherA := media.Track{ID: "nas:a", Source: media.SourceNAS, Title: "Other A", DurationMs: 60000}
	otherB := media.Track{ID: "nas:b", Source: media.SourceNAS, Title: "Other B", DurationMs: 60000}
	tracks := []media.Track{bili[1], otherA, bili[2], otherB}
	writeQueue := func(index, position int) {
		t.Helper()
		raw, err := json.Marshal(player.Saved{Tracks: tracks, Index: index, Position: position})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dirs.Data, "queue.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// From a disabled Bilibili current entry, Next still switches to the
	// next enabled source.
	writeQueue(0, 30000)
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	notices := watchNotices(t, b)
	b.Play()
	waitNotice(t, notices, errBilibiliOff.Error())
	b.Next()
	waitFor(t, "switched to other source", func() bool {
		st := b.player.State()
		cur, ok := st.Current()
		return st.Index == 1 && ok && cur.Track.ID == otherA.ID
	})
	if st := b.player.State(); len(st.Queue) != 4 || st.Index != 1 {
		t.Fatalf("mixed switch changed queue: %+v", st)
	}
	if err := b.Flush(); err != nil {
		t.Fatal(err)
	}

	// From another source, every move onto the disabled Bilibili page is
	// refused without loading or moving its position.
	writeQueue(1, 1000)
	b2, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Flush()
	notices2 := watchNotices(t, b2)
	unchanged := func(what string) {
		t.Helper()
		st := b2.player.State()
		cur, ok := st.Current()
		if st.Loading || st.Playing || st.Index != 1 || st.Position != time.Second || !ok || cur.Track.ID != otherA.ID || len(st.Queue) != 4 {
			t.Fatalf("%s changed the current source: playing %v loading %v index %d pos %v queue %d", what, st.Playing, st.Loading, st.Index, st.Position, len(st.Queue))
		}
	}
	b2.Next()
	waitNotice(t, notices2, errBilibiliOff.Error())
	unchanged("next onto disabled Bilibili")
	b2.Previous()
	waitNotice(t, notices2, errBilibiliOff.Error())
	unchanged("previous onto disabled Bilibili")
	b2.PlayEntry(b2.player.State().Queue[2].UID)
	waitNotice(t, notices2, errBilibiliOff.Error())
	unchanged("entry onto disabled Bilibili")

	looked := atomic.Int32{}
	stop, err := control.Listen(dirs.Data, "tui", control.Service{
		Player: b2.player, Settings: b2.Settings,
		Parts: func(context.Context, media.Source, string) ([]media.Track, error) {
			return bili, nil
		},
		Lookup: func(_ context.Context, source media.Source, id string) (media.Track, error) {
			looked.Add(1)
			if source == media.SourceNAS && id == "b" {
				return otherB, nil
			}
			return media.Track{}, media.ErrBadID
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, args := range [][]string{
		{"next", "--json"}, {"previous", "--json"},
		{"play", "--id", "bv:BV1Yiz3YxEJM.303", "--json"},
		{"queue", "next", "bv:BV1Yiz3YxEJM.303", "--json"},
		{"queue", "add", "bv:BV1Yiz3YxEJM.303", "--json"},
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
	if looked.Load() != 0 {
		t.Fatalf("disabled Bilibili lookup ran %d times", looked.Load())
	}
	var out bytes.Buffer
	if got := command(t.Context(), []string{"pause", "--json"}, &out, &out); got != 0 {
		t.Fatalf("pause: exit %d, %s", got, out.String())
	}
	// Toggle on a playing Bilibili entry may pause it even with the source
	// off; it must not be refused as a play.
	b2.player.Playing(true)
	b2.Toggle()
	time.Sleep(50 * time.Millisecond)
	select {
	case n := <-notices2:
		if strings.Contains(n.Message, errBilibiliOff.Error()) {
			t.Fatalf("pausing was refused: %+v", n)
		}
	default:
	}
	b2.player.Playing(false)

	// Other sources remain usable: switching to another enabled entry works,
	// and control can play an enabled source by ID.
	b2.PlayEntry(b2.player.State().Queue[3].UID)
	waitFor(t, "switched to other entry", func() bool {
		st := b2.player.State()
		cur, ok := st.Current()
		return st.Index == 3 && ok && cur.Track.ID == otherB.ID
	})
	out.Reset()
	if got := command(t.Context(), []string{"play", "--id", "nas:b", "--json"}, &out, &out); got != 0 {
		t.Fatalf("play other source: exit %d, %s", got, out.String())
	}
	var res control.Response
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || !res.OK {
		t.Fatalf("play other source: %+v %v", res, err)
	}
	if looked.Load() != 1 {
		t.Fatalf("enabled source lookup ran %d times", looked.Load())
	}
}

// TestBilibiliRepeatOneManualNextMixedQueue keeps manual Next moving on
// under repeat one: it refuses a disabled Bilibili entry and lets an
// enabled entry be reached from a disabled Bilibili current entry.
func TestBilibiliRepeatOneManualNextMixedQueue(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dirs.Data, "settings.json"), []byte(`{"sourcesOff":["bilibili"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	bili := biliTestTracks()[1]
	other := media.Track{ID: "nas:a", Source: media.SourceNAS, Title: "Other", DurationMs: 60000}
	writeQueue := func(tracks []media.Track, index, position int) {
		t.Helper()
		raw, err := json.Marshal(player.Saved{Tracks: tracks, Index: index, Position: position, Repeat: player.RepeatOne})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dirs.Data, "queue.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	unchanged := func(b *StandaloneBackend, what string) {
		t.Helper()
		st := b.player.State()
		cur, ok := st.Current()
		if st.Index != 0 || st.Position != time.Second || !ok || cur.Track.ID != other.ID || len(st.Queue) != 2 || st.Repeat != player.RepeatOne {
			t.Fatalf("%s changed the queue: %+v current %+v", what, st, cur)
		}
	}

	// Enabled current, disabled Bilibili next: manual Next must not load it.
	writeQueue([]media.Track{other, bili}, 0, 1000)
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	notices := watchNotices(t, b)
	b.Next()
	waitNotice(t, notices, errBilibiliOff.Error())
	unchanged(b, "next onto disabled Bilibili")
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b.player, Settings: b.Settings})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if got := command(t.Context(), []string{"next", "--json"}, &out, &out); got != 1 {
		t.Fatalf("control next onto disabled Bilibili: exit %d, %s", got, out.String())
	}
	var res control.Response
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.OK || !strings.Contains(res.Error, "source disabled") {
		t.Fatalf("control next onto disabled Bilibili: %+v %v", res, err)
	}
	unchanged(b, "control next onto disabled Bilibili")
	stop()
	if err := b.Flush(); err != nil {
		t.Fatal(err)
	}

	// Disabled Bilibili current, enabled other next: manual Next must be
	// allowed to leave it for the enabled source.
	writeQueue([]media.Track{bili, other}, 0, 30000)
	b2, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	b2.Next()
	waitFor(t, "switched from disabled Bilibili", func() bool {
		st := b2.player.State()
		cur, ok := st.Current()
		return st.Index == 1 && ok && cur.Track.ID == other.ID && len(st.Queue) == 2
	})
	if err := b2.Flush(); err != nil {
		t.Fatal(err)
	}

	writeQueue([]media.Track{bili, other}, 0, 30000)
	b3, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b3.Flush()
	stop2, err := control.Listen(dirs.Data, "tui", control.Service{Player: b3.player, Settings: b3.Settings})
	if err != nil {
		t.Fatal(err)
	}
	defer stop2()
	out.Reset()
	if got := command(t.Context(), []string{"next", "--json"}, &out, &out); got != 0 {
		t.Fatalf("control next from disabled Bilibili: exit %d, %s", got, out.String())
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || !res.OK {
		t.Fatalf("control next from disabled Bilibili: %+v %v", res, err)
	}
	st := b3.player.State()
	cur, ok := st.Current()
	if st.Index != 1 || !ok || cur.Track.ID != other.ID || len(st.Queue) != 2 {
		t.Fatalf("control did not switch from disabled Bilibili: %+v current %+v", st, cur)
	}
}
