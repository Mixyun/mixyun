package main

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestBilibiliPartsCLI(t *testing.T) {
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
	parts := func(_ context.Context, source media.Source, id string) ([]media.Track, error) {
		if source != media.SourceBilibili || id != "BV1Yiz3YxEJM" {
			return nil, media.ErrBadID
		}
		return []media.Track{
			{ID: "bv:BV1Yiz3YxEJM.101", Source: media.SourceBilibili, Title: "P1 One", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=1"},
			{ID: "bv:BV1Yiz3YxEJM.202", Source: media.SourceBilibili, Title: "P2 Two", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=2"},
			{ID: "bv:BV1Yiz3YxEJM.303", Source: media.SourceBilibili, Title: "P3 Three", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=3"},
		}, nil
	}
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b.player, Settings: b.Settings, Parts: parts})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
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
	if got := call(0, "bilibili", "parts", "BV1Yiz3YxEJM"); len(got.Tracks) != 3 || got.Tracks[2].ID != "bv:BV1Yiz3YxEJM.303" {
		t.Fatal(got)
	}
	call(0, "bilibili", "queue", "BV1Yiz3YxEJM")
	q := call(0, "queue")
	if len(q.Tracks) != 3 || q.Tracks[0].ID != "bv:BV1Yiz3YxEJM.101" || q.Tracks[2].ID != "bv:BV1Yiz3YxEJM.303" {
		t.Fatalf("queue order: %+v", q.Tracks)
	}
	for _, bad := range [][]string{{"bilibili"}, {"bilibili", "play", "BV1Yiz3YxEJM", "--part", "0"}, {"bilibili", "parts", "ne:42"}, {"bilibili", "queue", "BV1Yiz3YxEJM", "extra"}} {
		call(2, bad...)
	}
}

func biliTestTracks() []media.Track {
	return []media.Track{
		{ID: "bv:BV1Yiz3YxEJM.101", Source: media.SourceBilibili, Title: "P1 One", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=1"},
		{ID: "bv:BV1Yiz3YxEJM.202", Source: media.SourceBilibili, Title: "P2 Two", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=2"},
		{ID: "bv:BV1Yiz3YxEJM.303", Source: media.SourceBilibili, Title: "P3 Three", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=3"},
	}
}

// TestBilibiliSourceDisabled keeps a turned-off source from listing pages or
// touching the queue.
func TestBilibiliSourceDisabled(t *testing.T) {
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
	var calls atomic.Int32
	parts := func(context.Context, media.Source, string) ([]media.Track, error) {
		calls.Add(1)
		return biliTestTracks(), nil
	}
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b.player, Settings: b.Settings, Parts: parts})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err := b.settingsFile.Update(func(st *settings.Settings) error {
		st.SourcesOff = []string{settings.SourceBilibili}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"bilibili", "parts", "BV1Yiz3YxEJM"}, {"bilibili", "play", "BV1Yiz3YxEJM", "--part", "2"}} {
		var buf bytes.Buffer
		if got := command(t.Context(), append(args, "--json"), &buf, &buf); got != 1 {
			t.Fatalf("%v: exit %d, %s", args, got, buf.String())
		}
		var res control.Response
		if json.Unmarshal(buf.Bytes(), &res) != nil || res.OK || res.Error != "source disabled" {
			t.Fatalf("%v: %+v", args, res)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("parts read despite the source being off: %d calls", calls.Load())
	}
	if state := b.player.State(); len(state.Queue) != 0 || state.Index != -1 {
		t.Fatalf("turned-off source touched the queue: %+v", state)
	}
}

// TestBilibiliCancelKeepsQueue has a canceled request return pages anyway,
// as a reader that ignores its context can, and expects them to play nothing.
func TestBilibiliCancelKeepsQueue(t *testing.T) {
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
	var returned, once sync.Once
	began, done := make(chan struct{}), make(chan struct{})
	parts := func(ctx context.Context, _ media.Source, _ string) ([]media.Track, error) {
		once.Do(func() { close(began) })
		<-ctx.Done()
		returned.Do(func() { close(done) })
		return biliTestTracks(), nil
	}
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b.player, Settings: b.Settings, Parts: parts})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	ctx, cancel := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = control.Call(ctx, dirs.Data, control.Request{Command: "bilibili-play", ID: "bv:BV1Yiz3YxEJM", Part: 2})
	}()
	select {
	case <-began:
	case <-time.After(5 * time.Second):
		t.Fatal("parts was never read")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not reach the parts reader")
	}
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("canceled call did not return")
	}
	time.Sleep(100 * time.Millisecond)
	if state := b.player.State(); len(state.Queue) != 0 || state.Index != -1 {
		t.Fatalf("canceled request played pages: %+v", state)
	}
}

// TestBilibiliLatePartsKeepsNewerCrossSourcePlay has a multi-part read
// finish after a newer play of another source, and expects that newer play to
// stay: the pages it would play are stale by then.
func TestBilibiliLatePartsKeepsNewerCrossSourcePlay(t *testing.T) {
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
	first := []media.Track{
		{ID: "bv:BV1Yiz3YxEJM.101", Source: media.SourceBilibili, Title: "P1 One", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=1"},
		{ID: "bv:BV1Yiz3YxEJM.202", Source: media.SourceBilibili, Title: "P2 Two", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=2"},
	}
	newer := media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "Newer"}
	var once sync.Once
	began, release := make(chan struct{}), make(chan struct{})
	parts := func(_ context.Context, _ media.Source, id string) ([]media.Track, error) {
		once.Do(func() { close(began) })
		<-release
		return first, nil
	}
	lookup := func(_ context.Context, source media.Source, id string) (media.Track, error) {
		if source != media.SourceNetEase || id != "42" {
			return media.Track{}, media.ErrBadID
		}
		return newer, nil
	}
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b.player, Settings: b.Settings, Lookup: lookup, Parts: parts})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = control.Call(t.Context(), dirs.Data, control.Request{Command: "bilibili-play", ID: "bv:BV1Yiz3YxEJM", Part: 1})
	}()
	select {
	case <-began:
	case <-time.After(5 * time.Second):
		t.Fatal("the pages were never read")
	}
	res, err := control.Call(t.Context(), dirs.Data, control.Request{Command: "play", ID: "ne:42"})
	if err != nil || !res.OK {
		t.Fatalf("newer play: %v %+v", err, res)
	}
	close(release)
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the multi-part read did not finish")
	}
	time.Sleep(100 * time.Millisecond)
	state := b.player.State()
	cur, ok := state.Current()
	if !ok || cur.Track.ID != "ne:42" || len(state.Queue) != 1 {
		t.Fatalf("late pages replaced the newer play: current %+v, queue %+v", cur, state.Queue)
	}
}

// TestBilibiliPlayKeepsPageOrderOnShuffle plays from P2 with shuffle on:
// the pages keep their order, from the chosen one, and shuffle stays on.
func TestBilibiliPlayKeepsPageOrderOnShuffle(t *testing.T) {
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
	parts := func(context.Context, media.Source, string) ([]media.Track, error) { return biliTestTracks(), nil }
	stop, err := control.Listen(dirs.Data, "tui", control.Service{Player: b.player, Settings: b.Settings, Parts: parts})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	b.player.SetShuffle(true)
	for deadline := time.Now().Add(5 * time.Second); !b.player.State().Shuffle; {
		if time.Now().After(deadline) {
			t.Fatal("shuffle did not turn on")
		}
		time.Sleep(time.Millisecond)
	}
	call := func(args ...string) control.Response {
		t.Helper()
		var buf bytes.Buffer
		if got := command(t.Context(), append(args, "--json"), &buf, &buf); got != 0 {
			t.Fatalf("%v: exit %d, %s", args, got, buf.String())
		}
		var res control.Response
		if json.Unmarshal(buf.Bytes(), &res) != nil || !res.OK {
			t.Fatalf("%v: %+v", args, res)
		}
		return res
	}
	call("bilibili", "play", "BV1Yiz3YxEJM", "--part", "2")
	q := call("queue")
	var ids []string
	for _, tr := range q.Tracks {
		ids = append(ids, tr.ID)
	}
	if len(ids) != 3 || ids[0] != "bv:BV1Yiz3YxEJM.101" || ids[1] != "bv:BV1Yiz3YxEJM.202" || ids[2] != "bv:BV1Yiz3YxEJM.303" {
		t.Fatalf("queue order %v", ids)
	}
	if st := b.player.State(); st.Index != 1 || !st.Shuffle {
		t.Fatalf("state index %d shuffle %v, want index 1 and shuffle still on", st.Index, st.Shuffle)
	}
}
