package main

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func swapBilibiliParts(t *testing.T, fn func(context.Context, string) ([]media.Track, error)) {
	t.Helper()
	old := bilibiliParts
	bilibiliParts = fn
	t.Cleanup(func() { bilibiliParts = old })
}

func watchNotices(t *testing.T, b *StandaloneBackend) <-chan player.Notice {
	t.Helper()
	ch := make(chan player.Notice, 8)
	cancel := b.Notices(func(n player.Notice) {
		select {
		case ch <- n:
		default:
		}
	})
	t.Cleanup(cancel)
	return ch
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; {
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitNotice(t *testing.T, ch <-chan player.Notice, want string) player.Notice {
	t.Helper()
	select {
	case n := <-ch:
		if !strings.Contains(n.Message, want) {
			t.Fatalf("notice %q, want %q", n.Message, want)
		}
		return n
	case <-time.After(5 * time.Second):
		t.Fatalf("no notice containing %q", want)
		return player.Notice{}
	}
}

func setBilibili(t *testing.T, b *StandaloneBackend, on bool) {
	t.Helper()
	if err := b.settingsFile.Update(func(st *settings.Settings) error {
		st.SourcesOff = nil
		if !on {
			st.SourcesOff = []string{settings.SourceBilibili}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestTerminalBilibiliPlayPartsFromSelected plays the video from the selected
// P2 through P3 in page order, with shuffle on and shuffle left on.
func TestTerminalBilibiliPlayPartsFromSelected(t *testing.T) {
	b := newStandaloneTB(t)
	pages := biliTestTracks()
	swapBilibiliParts(t, func(_ context.Context, id string) ([]media.Track, error) {
		if !strings.HasPrefix(id, "BV1Yiz3YxEJM") {
			t.Fatalf("pages read for %q", id)
		}
		return pages, nil
	})
	b.player.SetShuffle(true)
	waitFor(t, "shuffle on", func() bool { return b.player.State().Shuffle })
	b.PlayPartsFrom(pages[1])
	waitFor(t, "pages queued", func() bool {
		st := b.player.State()
		return len(st.Queue) == 3 && st.Index == 1
	})
	st := b.player.State()
	for i, want := range []string{"bv:BV1Yiz3YxEJM.101", "bv:BV1Yiz3YxEJM.202", "bv:BV1Yiz3YxEJM.303"} {
		if st.Queue[i].Track.ID != want {
			t.Fatalf("queue[%d] = %s, want %s", i, st.Queue[i].Track.ID, want)
		}
	}
	if !st.Shuffle {
		t.Fatal("playing the pages turned shuffle off")
	}
}

// TestTerminalBilibiliDisabledKeepsQueue turns the source off: no pages are
// read, single and multi-part plays are refused, and the queue stays.
func TestTerminalBilibiliDisabledKeepsQueue(t *testing.T) {
	b := newStandaloneTB(t)
	pages := biliTestTracks()
	var calls atomic.Int32
	swapBilibiliParts(t, func(context.Context, string) ([]media.Track, error) {
		calls.Add(1)
		return pages, nil
	})
	keep := media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "Keep"}
	b.Enqueue(biliTestTracks()[1])
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	uid := b.player.State().Queue[0].UID
	b.Enqueue(keep)
	if err := b.player.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := b.player.State()
	notices := watchNotices(t, b)
	setBilibili(t, b, false)

	b.PlayPartsFrom(pages[1])
	waitNotice(t, notices, errBilibiliOff.Error())
	b.PlayTracks([]media.Track{pages[1]}, 0)
	waitNotice(t, notices, errBilibiliOff.Error())
	b.PlayEntry(uid)
	waitNotice(t, notices, errBilibiliOff.Error())

	if calls.Load() != 0 {
		t.Fatalf("pages were read while the source was off: %d", calls.Load())
	}
	after := b.player.State()
	if len(after.Queue) != 2 || after.Index != before.Index || after.Queue[0].Track.ID != "bv:BV1Yiz3YxEJM.202" || after.Queue[1].Track.ID != "ne:42" {
		t.Fatalf("refused plays changed the queue: %+v", after)
	}
}

// TestTerminalBilibiliPartsSupersededByNewerChoice drops a page read when
// the user chose another track meanwhile.
func TestTerminalBilibiliPartsSupersededByNewerChoice(t *testing.T) {
	b := newStandaloneTB(t)
	pages := biliTestTracks()
	began, release := make(chan struct{}), make(chan struct{})
	swapBilibiliParts(t, func(context.Context, string) ([]media.Track, error) {
		close(began)
		<-release
		return pages, nil
	})
	b.PlayTracks([]media.Track{{ID: "ne:1", Source: media.SourceNetEase, Title: "Before"}}, 0)
	waitFor(t, "first play", func() bool {
		st := b.player.State()
		return len(st.Queue) == 1 && st.Index == 0
	})
	b.PlayPartsFrom(pages[1])
	select {
	case <-began:
	case <-time.After(5 * time.Second):
		t.Fatal("pages were never read")
	}
	b.PlayTracks([]media.Track{{ID: "ne:2", Source: media.SourceNetEase, Title: "Newer"}}, 0)
	waitFor(t, "newer play", func() bool {
		st := b.player.State()
		return len(st.Queue) == 1 && st.Queue[0].Track.ID == "ne:2"
	})
	close(release)
	time.Sleep(100 * time.Millisecond)
	st := b.player.State()
	if len(st.Queue) != 1 || st.Queue[0].Track.ID != "ne:2" {
		t.Fatalf("late pages replaced the newer choice: %+v", st.Queue)
	}
}

// TestTerminalBilibiliLatePartsKeepsNewerPlay keeps a play asked elsewhere
// (not by the terminal backend) from being replaced by late pages.
func TestTerminalBilibiliLatePartsKeepsNewerPlay(t *testing.T) {
	b := newStandaloneTB(t)
	pages := biliTestTracks()
	began, release := make(chan struct{}), make(chan struct{})
	swapBilibiliParts(t, func(context.Context, string) ([]media.Track, error) {
		close(began)
		<-release
		return pages, nil
	})
	b.PlayTracks([]media.Track{{ID: "ne:1", Source: media.SourceNetEase, Title: "Before"}}, 0)
	waitFor(t, "first play", func() bool {
		st := b.player.State()
		return len(st.Queue) == 1 && st.Index == 0
	})
	b.PlayPartsFrom(pages[1])
	select {
	case <-began:
	case <-time.After(5 * time.Second):
		t.Fatal("pages were never read")
	}
	b.player.PlayTracks([]media.Track{{ID: "ne:3", Source: media.SourceNetEase, Title: "Newer"}}, 0)
	waitFor(t, "newer play", func() bool {
		st := b.player.State()
		return len(st.Queue) == 1 && st.Queue[0].Track.ID == "ne:3"
	})
	close(release)
	time.Sleep(100 * time.Millisecond)
	st := b.player.State()
	if len(st.Queue) != 1 || st.Queue[0].Track.ID != "ne:3" {
		t.Fatalf("late pages replaced the newer play: %+v", st.Queue)
	}
}

// TestTerminalBilibiliOffWhileReading drops the answer when the source is
// turned off while its pages are on their way.
func TestTerminalBilibiliOffWhileReading(t *testing.T) {
	b := newStandaloneTB(t)
	pages := biliTestTracks()
	began, release := make(chan struct{}), make(chan struct{})
	swapBilibiliParts(t, func(context.Context, string) ([]media.Track, error) {
		close(began)
		<-release
		return pages, nil
	})
	notices := watchNotices(t, b)
	b.PlayPartsFrom(pages[1])
	select {
	case <-began:
	case <-time.After(5 * time.Second):
		t.Fatal("pages were never read")
	}
	setBilibili(t, b, false)
	close(release)
	waitNotice(t, notices, errBilibiliOff.Error())
	time.Sleep(50 * time.Millisecond)
	if st := b.player.State(); len(st.Queue) != 0 || st.Index != -1 {
		t.Fatalf("pages played after the source was turned off: %+v", st)
	}
}

// TestTerminalBilibiliMissingCIDRefusesToPlayAnotherPage reports a part the
// video no longer lists instead of playing the page number or the first.
func TestTerminalBilibiliMissingCIDRefusesToPlayAnotherPage(t *testing.T) {
	b := newStandaloneTB(t)
	swapBilibiliParts(t, func(context.Context, string) ([]media.Track, error) {
		return biliTestTracks(), nil
	})
	notices := watchNotices(t, b)
	gone := media.Track{ID: "bv:BV1Yiz3YxEJM.999", Source: media.SourceBilibili, Title: "P2 Gone", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=2"}
	b.PlayPartsFrom(gone)
	waitNotice(t, notices, bilibili.ErrPartUnavailable.Error())
	if st := b.player.State(); len(st.Queue) != 0 || st.Index != -1 {
		t.Fatalf("a vanished CID played another page: %+v", st)
	}
}
