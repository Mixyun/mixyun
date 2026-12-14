package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

type progressBackend struct {
	*fakeBackend
	release           chan struct{}
	started           chan struct{}
	canceled          chan struct{}
	fast, slow, retry atomic.Int32
}

func (b *progressBackend) SearchFuncs(only media.Source) catalog.SearchFuncs {
	fn := catalog.SearchFuncs{Settings: b.set}
	if only == "" {
		fn.Register(media.SourceNetEase, settings.SourceNetEase, func(context.Context, string) (media.SearchResults, error) {
			b.fast.Add(1)
			var results media.SearchResults
			for i := 1; i <= 6; i++ {
				name := fmt.Sprintf("Fast %d", i)
				results.Tracks = append(results.Tracks, media.Track{ID: name, Title: name, Source: media.SourceNetEase})
			}
			return results, nil
		})
		fn.Register(media.SourceYouTube, settings.SourceYouTubeMusic, func(ctx context.Context, q string) (media.SearchResults, error) {
			b.slow.Add(1)
			close(b.started)
			select {
			case <-b.release:
				return b.searchRes.YouTube, nil
			case <-ctx.Done():
				close(b.canceled)
				return media.SearchResults{}, ctx.Err()
			}
		})
	}
	if only == "" || only == media.SourceSpotify {
		fn.SpotifySignedIn = true
		fn.Register(media.SourceSpotify, settings.SourceSpotify, func(context.Context, string) (media.SearchResults, error) {
			if b.retry.Add(1) == 1 {
				return media.SearchResults{}, errors.New("offline")
			}
			return media.SearchResults{Tracks: []media.Track{{ID: "retry", Title: "Retry song", Source: media.SourceSpotify}}}, nil
		})
	}
	return fn
}

func mouseClick(ctx context.Context, app *App, x, y int) {
	app.HandleEvent(ctx, tcell.NewEventMouse(x, y, tcell.Button1, 0))
	app.HandleEvent(ctx, tcell.NewEventMouse(x, y, tcell.ButtonNone, 0))
	app.RenderNow()
}

func TestMousePlaysFastResultAndRetryKeepsSelection(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	sim := newSimScreen(t, 44, 14)
	fb := &progressBackend{fakeBackend: newFakeBackend(time.Now()), release: make(chan struct{}), started: make(chan struct{}), canceled: make(chan struct{})}
	app := New(Options{Screen: sim, Backend: fb, Locale: "zh-Hans"})
	app.view = ViewSearch
	app.startSearch(ctx, "晴天")
	until := func(ready func() bool) {
		t.Helper()
		for !ready() {
			select {
			case msg := <-app.asyncCh:
				msg.fn(app)
			case <-ctx.Done():
				t.Fatal("blocked by slow source")
			}
		}
		app.RenderNow()
	}
	until(func() bool { return app.searchTotalCount() == 6 && app.failedSource() == media.SourceSpotify })
	if text := screenText(sim); !strings.Contains(text, "Spotify ! R 重试") || !strings.Contains(text, "YouTube …") {
		t.Fatal(text)
	}
	for range 5 {
		app.HandleEvent(ctx, tcell.NewEventMouse(3, 6, tcell.WheelDown, 0))
		app.RenderNow()
	}
	lastRow := func() string { return strings.Split(screenText(sim), "\n")[8] }
	if !strings.Contains(lastRow(), "Fast 6") {
		t.Fatal(screenText(sim))
	}
	mouseClick(ctx, app, 4, 8)
	if got := fb.Snapshot(); !got.Playing || got.Track.ID != "Fast 6" || len(got.Queue) != 6 {
		t.Fatalf("wrong early playback: %+v", got)
	}
	mouseClick(ctx, app, 4, 4)
	until(func() bool { return app.searchTotalCount() == 7 })
	if !strings.Contains(lastRow(), "Fast 6") || app.searchCursor != 5 {
		t.Fatal(screenText(sim))
	}
	close(fb.release)
	finishSearch(t, app)
	app.RenderNow()
	if !strings.Contains(lastRow(), "Fast 6") || app.searchCursor != 5 || app.searchTotalCount() != 8 || len(fb.Snapshot().Queue) != 6 {
		t.Fatal(screenText(sim))
	}
	if fb.fast.Load() != 1 || fb.slow.Load() != 1 || fb.retry.Load() != 2 || len(fb.queries) != 1 {
		t.Fatalf("source calls %d %d %d, history %v", fb.fast.Load(), fb.slow.Load(), fb.retry.Load(), fb.queries)
	}
	mouseClick(ctx, app, 4, 8)
	if fb.Snapshot().Track.ID != "Fast 6" {
		t.Fatal("same cell played different track")
	}
}

func TestLeavingSearchCancelsPendingProviders(t *testing.T) {
	fb := &progressBackend{fakeBackend: newFakeBackend(time.Now()), started: make(chan struct{}), canceled: make(chan struct{})}
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb})
	app.view = ViewSearch
	app.startSearch(t.Context(), "test")
	select {
	case <-fb.started:
	case <-time.After(5 * time.Second):
		t.Fatal("source never started")
	}
	app.HandleEvent(t.Context(), tcell.NewEventKey(tcell.KeyRune, '2', 0))
	select {
	case <-fb.canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("source still running")
	}
	for len(app.asyncCh) > 0 {
		(<-app.asyncCh).fn(app)
	}
	if app.searchPending != 0 || app.searchTotalCount() != 0 || len(fb.queries) != 0 {
		t.Fatal("canceled results accepted")
	}
}

func TestMouseTargetsFollowRenderedColumns(t *testing.T) {
	ctx := t.Context()
	sim := newSimScreen(t, 80, 24)
	fb := newFakeBackend(time.Now())
	app := New(Options{Screen: sim, Backend: fb, Locale: "zh-Hans"})
	app.RenderNow()
	clickText := func(y int, label string) {
		t.Helper()
		line := strings.Split(screenText(sim), "\n")[y]
		left, _, ok := strings.Cut(line, label)
		if !ok {
			t.Fatalf("missing %s in %s", label, line)
		}
		mouseClick(ctx, app, DisplayWidth(left)+1, y)
	}
	clickText(0, "播放队列")
	clickText(3, "Midnight City")
	if fb.lastPlayed != "q2" {
		t.Fatal("queue click missed")
	}
	clickText(0, "搜索")
	clickText(3, "歌手")
	if app.searchTab != SearchArtists {
		t.Fatal("category click missed")
	}
	clickText(2, "搜索")
	if !app.searchTyping {
		t.Fatal("input click missed")
	}
	mouseClick(ctx, app, 1, 21)
	if fb.Snapshot().Playing {
		t.Fatal("toggle missed")
	}
	clickText(22, "音量")
	if !fb.Snapshot().Muted {
		t.Fatal("mute missed")
	}
	sim.SetSize(32, 12)
	app.RenderNow()
	line := strings.Split(screenText(sim), "\n")[10]
	prefix, _, ok := strings.Cut(line, " 00:10/")
	if !ok {
		t.Fatal(line)
	}
	mouseClick(ctx, app, DisplayWidth(prefix)-1, 10)
	if fb.lastSeek != app.snap.Duration {
		t.Fatalf("seeked to %v, expected %v", fb.lastSeek, app.snap.Duration)
	}
	clickText(0, "帮助")
	mouseClick(ctx, app, 1, 9)
	if fb.Snapshot().Playing {
		t.Fatal("click leaked through help")
	}
}
