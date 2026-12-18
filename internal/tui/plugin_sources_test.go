package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
)

type pluginFakeBackend struct {
	*fakeBackend
	pluginSrc     media.Source
	pluginFailSrc media.Source
	pluginEnabled bool
	pluginFailErr error
	remoteSearch  bool
	sourceNames   map[media.Source]string
}

func (b *pluginFakeBackend) CanSearch() bool { return b.remoteSearch }

func (b *pluginFakeBackend) SourceName(src media.Source) string {
	return b.sourceNames[src]
}

func (b *pluginFakeBackend) SearchFuncs(only media.Source) catalog.SearchFuncs {
	fn := b.fakeBackend.SearchFuncs(only)
	if b.pluginEnabled && (only == "" || only == b.pluginSrc) {
		fn.RegisterDirect(b.pluginSrc, func(_ context.Context, q string) (media.SearchResults, error) {
			return media.SearchResults{
				Tracks: []media.Track{{
					ID:         media.PluginSourceID("mock", "demo", "t1"),
					Source:     b.pluginSrc,
					Title:      "Plugin Hit " + q,
					Artists:    []media.Ref{{Name: "Plugin Artist"}},
					DurationMs: 210000,
				}},
			}, nil
		})
	}
	if b.pluginFailSrc != "" && (only == "" || only == b.pluginFailSrc) {
		fn.RegisterDirect(b.pluginFailSrc, func(context.Context, string) (media.SearchResults, error) {
			if b.pluginFailErr != nil {
				return catalog.EmptyResults(), b.pluginFailErr
			}
			return media.SearchResults{
				Tracks: []media.Track{{
					ID:      media.PluginSourceID("mock", "flaky", "t2"),
					Source:  b.pluginFailSrc,
					Title:   "Recovered Track",
					Artists: []media.Ref{{Name: "Flaky Artist"}},
				}},
			}, nil
		})
	}
	return fn.Only(only)
}

func TestSourceBadgePluginFallback(t *testing.T) {
	same := media.PluginSource("kugou", "kugou")
	if got := sourceBadge(same); got != "kugou" && got != "Kugou Music" {
		t.Errorf("sourceBadge(%q) = %q", same, got)
	}
	diff := media.PluginSource("acme", "hi-res")
	if got := sourceBadge(diff); got != "acme/hi-res" {
		t.Errorf("sourceBadge(%q) = %q, want acme/hi-res", diff, got)
	}
}

func TestTUISearchFilterPluginSourceAndDisabledGraceful(t *testing.T) {
	ctx := t.Context()
	sim := newSimScreen(t, 80, 24)
	pluginSrc := media.PluginSource("mock", "demo")
	failSrc := media.PluginSource("mock", "flaky")
	fb := &pluginFakeBackend{
		fakeBackend:   newFakeBackend(time.Now()),
		pluginSrc:     pluginSrc,
		pluginFailSrc: failSrc,
		pluginEnabled: true,
		pluginFailErr: errors.New("plugin upstream down"),
		sourceNames: map[media.Source]string{
			pluginSrc: "Mock Demo",
			failSrc:   "Mock Flaky",
		},
	}
	app := New(Options{Screen: sim, Backend: fb, Locale: "en"})
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, '4', 0))
	deadline := time.After(5 * time.Second)
	for !app.availSourcesLoaded {
		select {
		case msg := <-app.asyncCh:
			msg.fn(app)
		case <-deadline:
			t.Fatal("available sources did not finish loading")
		}
	}
	app.RenderNow()
	if txt := screenText(sim); !strings.Contains(txt, "[All]") {
		t.Fatalf("expected [All] source filter on Search view:\n%s", txt)
	}

	// Cycle 'f' until Mock Demo is selected (source list loads asynchronously).
	for i := 0; i < 6 && app.searchSource != pluginSrc; i++ {
		app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'f', 0))
		for len(app.asyncCh) > 0 {
			(<-app.asyncCh).fn(app)
		}
	}
	if app.searchSource != pluginSrc {
		t.Fatalf("could not cycle filter to %s (avail=%v)", pluginSrc, app.availSources)
	}
	app.RenderNow()
	if txt := screenText(sim); !strings.Contains(txt, "[Mock Demo]") {
		t.Fatalf("expected [Mock Demo] filter pill:\n%s", txt)
	}

	// Search while filtered to Mock Demo.
	app.startSearch(ctx, "sky")
	finishSearch(t, app)
	app.RenderNow()
	if len(app.searchRes.Tracks) != 1 || app.searchRes.Tracks[0].Source != pluginSrc {
		t.Fatalf("filtered search tracks = %+v", app.searchRes.Tracks)
	}
	if txt := screenText(sim); !strings.Contains(txt, "Plugin Hit sky") || !strings.Contains(txt, "Mock Demo 1") {
		t.Fatalf("missing plugin search output:\n%s", txt)
	}

	// Play selected plugin track.
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if st := fb.Snapshot(); st.Track == nil || st.Track.ID != "pl:mock/demo:t1" || !st.Playing {
		t.Fatalf("failed to play plugin track: %+v", st)
	}

	// Disable the plugin source while filter is still set and search again:
	// TUI should show an error state gracefully instead of hanging or crashing.
	fb.pluginEnabled = false
	app.startSearch(ctx, "sky")
	finishSearch(t, app)
	app.RenderNow()
	if txt := screenText(sim); !strings.Contains(txt, "Mock Demo !") || !strings.Contains(txt, "Search failed") {
		t.Fatalf("expected graceful disabled source failure:\n%s", txt)
	}

	// Switch back to All, verify flaky plugin source error + retry ('R') recovers.
	app.searchSource = ""
	app.startSearch(ctx, "sky")
	finishSearch(t, app)
	app.RenderNow()
	if txt := screenText(sim); !strings.Contains(txt, "Mock Flaky ! R Retry") {
		t.Fatalf("expected retry banner for failing plugin source:\n%s", txt)
	}
	fb.pluginFailErr = nil
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'R', 0))
	finishSearch(t, app)
	app.RenderNow()
	if txt := screenText(sim); !strings.Contains(txt, "Recovered Track") {
		t.Fatalf("expected recovered track after retry:\n%s", txt)
	}
}

func TestTUIRemoteModeSearchWhenSupported(t *testing.T) {
	ctx := t.Context()
	sim := newSimScreen(t, 80, 24)
	pluginSrc := media.PluginSource("mock", "demo")
	fb := &pluginFakeBackend{
		fakeBackend:   newFakeBackend(time.Now()),
		pluginSrc:     pluginSrc,
		pluginEnabled: true,
		remoteSearch:  true,
		sourceNames:   map[media.Source]string{pluginSrc: "Mock Demo"},
	}
	fb.snap.RemoteMode = true
	fb.snap.RemoteName = "Desktop"

	app := New(Options{Screen: sim, Backend: fb, Locale: "en"})
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, '/', 0))
	if app.view != ViewSearch || !app.searchTyping {
		t.Fatalf("expected RemoteMode search input active when CanSearch=true: view=%v typing=%v", app.view, app.searchTyping)
	}
	for _, r := range "moon" {
		app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	finishSearch(t, app)
	app.RenderNow()
	if txt := screenText(sim); !strings.Contains(txt, "Plugin Hit moon") {
		t.Fatalf("remote search missing plugin track:\n%s", txt)
	}

	// Cycle filter to plugin source and enqueue + play.
	for i := 0; i < 6 && app.searchSource != pluginSrc; i++ {
		app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'f', 0))
	}
	app.startSearch(ctx, "moon")
	finishSearch(t, app)
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'a', 0))
	if len(fb.enqueued) != 1 || fb.enqueued[0].ID != "pl:mock/demo:t1" {
		t.Fatalf("remote enqueue = %+v", fb.enqueued)
	}
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if st := fb.Snapshot(); st.Track == nil || st.Track.ID != "pl:mock/demo:t1" {
		t.Fatalf("remote play = %+v", st.Track)
	}
}
