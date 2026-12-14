package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
)

// newStandaloneTB opens a terminal player on a data directory of its own,
// silent and anonymous.
func newStandaloneTB(t *testing.T) *StandaloneBackend {
	t.Helper()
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
	t.Cleanup(func() { _ = b.Flush() })
	return b
}

// swapQQPlay gives the test a fake of the QQ Music access question a play
// asks, and puts the real one back after.
func swapQQPlay(t *testing.T, fn func(context.Context, string) (media.Track, error)) {
	t.Helper()
	old := qqPlayLookup
	qqPlayLookup = fn
	t.Cleanup(func() { qqPlayLookup = old })
}

// TestTerminalQQMusicRestrictedPlayKeepsQueue plays a QQ Music recording
// anonymous listeners may not play from the terminal player: the queue
// keeps what it had, and the notice says why.
func TestTerminalQQMusicRestrictedPlayKeepsQueue(t *testing.T) {
	b := newStandaloneTB(t)
	swapQQPlay(t, func(context.Context, string) (media.Track, error) {
		return media.Track{}, fmt.Errorf("%w (code 104003)", qqmusic.ErrRestricted)
	})
	keep := media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "Keep"}
	b.Enqueue(keep)
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	notified := make(chan player.Notice, 1)
	defer b.Notices(func(n player.Notice) {
		select {
		case notified <- n:
		default:
		}
	})()
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	b.PlayTracks([]media.Track{qq}, 0)
	select {
	case n := <-notified:
		if !n.Error || !strings.Contains(n.Message, "restricted") {
			t.Fatalf("the notice is %+v", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the terminal player said nothing of a refused play")
	}
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := b.player.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a song that can't play replaced the queue: %+v", st.Queue)
	}
}

// TestTerminalQQMusicDisabledPlayAsksNothing plays a QQ Music song while
// the source is off: nobody is asked, the queue stays, and the player says
// so.
func TestTerminalQQMusicDisabledPlayAsksNothing(t *testing.T) {
	base := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", base)
	t.Setenv("MIXMUSIC_SILENT", "1")
	if err := os.MkdirAll(filepath.Join(base, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "data", "settings.json"), []byte(`{"sourcesOff":["qqmusic"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Flush() })
	var asked atomic.Bool
	swapQQPlay(t, func(context.Context, string) (media.Track, error) {
		asked.Store(true)
		return media.Track{}, nil
	})
	notified := make(chan player.Notice, 1)
	defer b.Notices(func(n player.Notice) {
		select {
		case notified <- n:
		default:
		}
	})()
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	b.PlayTracks([]media.Track{qq}, 0)
	select {
	case n := <-notified:
		if !strings.Contains(n.Message, "source disabled") {
			t.Fatalf("the notice is %+v", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the terminal player said nothing of a source turned off")
	}
	if asked.Load() {
		t.Error("QQ Music was asked with the source off")
	}
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := b.player.State(); len(st.Queue) != 0 {
		t.Fatalf("the queue changed with the source off: %+v", st.Queue)
	}
}

// TestTerminalQQMusicLateAnswerIsStale skips while a QQ Music question is
// out: the late answer changes nothing.
func TestTerminalQQMusicLateAnswerIsStale(t *testing.T) {
	b := newStandaloneTB(t)
	release := make(chan struct{})
	swapQQPlay(t, func(_ context.Context, mid string) (media.Track, error) {
		<-release
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	b.PlayTracks([]media.Track{qq}, 0)
	b.Next()
	close(release)
	time.Sleep(50 * time.Millisecond)
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := b.player.State(); len(st.Queue) != 0 {
		t.Fatalf("a stale answer replaced the queue: %+v", st.Queue)
	}
}
