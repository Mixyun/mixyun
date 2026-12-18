package tui

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
)

type countingSearchBackend struct {
	*fakeBackend
	calls atomic.Int32
}

func (b *countingSearchBackend) SearchFuncs(only media.Source) catalog.SearchFuncs {
	b.calls.Add(1)
	return b.fakeBackend.SearchFuncs(only)
}

type errorSearchBackend struct {
	*fakeBackend
	fail atomic.Bool
}

func (b *errorSearchBackend) SearchFuncs(only media.Source) catalog.SearchFuncs {
	if b.fail.Load() {
		return catalog.SearchFuncs{Settings: b.set, Error: errors.New("sources unavailable")}
	}
	return b.fakeBackend.SearchFuncs(only)
}

func TestCycleSearchSourceUsesCachedSources(t *testing.T) {
	ctx := t.Context()
	fb := &countingSearchBackend{fakeBackend: newFakeBackend(time.Now())}
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb, Locale: "en"})
	app.view = ViewSearch
	app.availSources = []media.Source{media.SourceSpotify}
	app.availSourcesLoaded = true
	fb.calls.Store(0)

	app.cycleSearchSource(ctx, 1)
	if app.searchSource != media.SourceSpotify {
		t.Fatalf("searchSource = %q, want spotify", app.searchSource)
	}
	app.cycleSearchSource(ctx, 1)
	if app.searchSource != "" {
		t.Fatalf("searchSource = %q, want all", app.searchSource)
	}
	if n := fb.calls.Load(); n != 0 {
		t.Fatalf("cycleSearchSource called SearchFuncs %d times, want 0", n)
	}
}

func TestEnsureAvailSourcesRetriesAfterError(t *testing.T) {
	ctx := t.Context()
	fb := &errorSearchBackend{fakeBackend: newFakeBackend(time.Now())}
	fb.fail.Store(true)
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb, Locale: "en"})
	waitAsync := func() {
		t.Helper()
		select {
		case msg := <-app.asyncCh:
			msg.fn(app)
		case <-time.After(5 * time.Second):
			t.Fatal("source list did not finish loading")
		}
	}

	app.ensureAvailSources(ctx)
	waitAsync()
	if app.availSourcesLoaded {
		t.Fatal("failed source fetch marked the source list as loaded")
	}
	if app.availSourcesLoading {
		t.Fatal("source list stayed loading after failure")
	}

	// Pressing f must retry fetching sources rather than treating the failed
	// empty list as loaded.
	app.view = ViewSearch
	fb.fail.Store(false)
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'f', 0))
	waitAsync()
	if !app.availSourcesLoaded {
		t.Fatal("retry did not mark sources loaded")
	}
	if len(app.availSources) == 0 {
		t.Fatal("retry did not load source list")
	}
}

func TestSearchWholeFailureShowsFailedAndRetries(t *testing.T) {
	ctx := t.Context()
	sim := newSimScreen(t, 80, 24)
	fb := &errorSearchBackend{fakeBackend: newFakeBackend(time.Now())}
	fb.fail.Store(true)
	app := New(Options{Screen: sim, Backend: fb, Locale: "en"})
	app.view = ViewSearch
	app.startSearch(ctx, "晴天")
	finishSearch(t, app)
	app.RenderNow()
	txt := screenText(sim)
	if !strings.Contains(txt, "Search failed") || strings.Contains(txt, "No results") {
		t.Fatalf("whole search failure not shown as failed:\n%s", txt)
	}
	if app.searchError == nil {
		t.Fatal("searchError was not recorded")
	}

	fb.fail.Store(false)
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'R', 0))
	finishSearch(t, app)
	app.RenderNow()
	if txt := screenText(sim); !strings.Contains(txt, "晴天") {
		t.Fatalf("retry did not recover results:\n%s", txt)
	}
}

func TestRetryDisabledPluginSourceKeepsError(t *testing.T) {
	ctx := t.Context()
	sim := newSimScreen(t, 80, 24)
	pluginSrc := media.PluginSource("mock", "demo")
	fb := &pluginFakeBackend{
		fakeBackend:   newFakeBackend(time.Now()),
		pluginSrc:     pluginSrc,
		pluginEnabled: true,
		sourceNames:   map[media.Source]string{pluginSrc: "Mock Demo"},
	}
	app := New(Options{Screen: sim, Backend: fb, Locale: "en"})
	app.view = ViewSearch
	app.availSources = []media.Source{pluginSrc}
	app.availSourcesLoaded = true
	fb.pluginEnabled = false
	app.searchSource = pluginSrc
	app.startSearch(ctx, "sky")
	finishSearch(t, app)
	app.RenderNow()
	if app.failedSource() != pluginSrc {
		t.Fatalf("failedSource = %q, want %q", app.failedSource(), pluginSrc)
	}
	// Retrying a still-disabled filtered source must keep its error state,
	// not clear it to an empty successful result.
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'R', 0))
	finishSearch(t, app)
	app.RenderNow()
	if app.failedSource() != pluginSrc {
		t.Fatalf("retry cleared disabled source error: sources=%+v", app.searchSources)
	}
	if txt := screenText(sim); !strings.Contains(txt, "Mock Demo !") || !strings.Contains(txt, "Search failed") {
		t.Fatalf("disabled retry lost error UI:\n%s", txt)
	}
}

func renderRowText(t *testing.T, app *App, sim tcell.SimulationScreen, draw func()) string {
	t.Helper()
	app.canvas.Resize()
	app.canvas.Clear(app.theme.Base)
	draw()
	app.canvas.Flush()
	return screenText(sim)
}

func TestLongSourceNameDoesNotOverlapTrackArtist(t *testing.T) {
	pluginSrc := media.PluginSource("mock", "demo")
	fb := &pluginFakeBackend{
		fakeBackend: newFakeBackend(time.Now()),
		sourceNames: map[media.Source]string{pluginSrc: "VeryLongPluginSourceName"},
	}
	sim := newSimScreen(t, 80, 24)
	app := New(Options{Screen: sim, Backend: fb, Locale: "en"})
	track := media.Track{
		ID:         media.PluginSourceID("mock", "demo", "t1"),
		Source:     pluginSrc,
		Title:      "Song Title",
		Artists:    []media.Ref{{Name: "Artist Name"}},
		DurationMs: 200000,
	}
	txt := renderRowText(t, app, sim, func() {
		app.renderTrackRow(track, "", false, false, 0, 80)
	})
	line := strings.Split(txt, "\n")[0]
	wantSource := TruncateWidth("VeryLongPluginSourceName", 10)
	if !strings.Contains(line, wantSource) {
		t.Fatalf("truncated source %q missing from overlapping row: %q", wantSource, line)
	}
	if !strings.Contains(line, "Artist Name") || !strings.Contains(line, "Song Title") {
		t.Fatalf("track row missing title/artist: %q", line)
	}
}

func TestListViewsUseFriendlySourceLabel(t *testing.T) {
	pluginSrc := media.PluginSource("mock", "demo")
	fb := &pluginFakeBackend{
		fakeBackend: newFakeBackend(time.Now()),
		sourceNames: map[media.Source]string{pluginSrc: "Friendly Source"},
	}
	cases := []struct {
		name string
		draw func(*App)
	}{
		{"playlist", func(a *App) {
			a.renderPlaylistList([]media.Playlist{{ID: "pl1", Source: pluginSrc, Title: "Playlist", TrackCount: 2}}, 0, 80, 0, 5)
		}},
		{"album", func(a *App) {
			a.renderAlbumList([]media.Album{{ID: "al1", Source: pluginSrc, Title: "Album", Artists: []media.Ref{{Name: "Band"}}}}, 0, 80, 0, 5)
		}},
		{"artist", func(a *App) {
			a.renderArtistList([]media.Artist{{ID: "ar1", Source: pluginSrc, Name: "Artist"}}, 0, 80, 0, 5)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sim := newSimScreen(t, 80, 24)
			app := New(Options{Screen: sim, Backend: fb, Locale: "en"})
			txt := renderRowText(t, app, sim, func() { tc.draw(app) })
			line := strings.Split(txt, "\n")[0]
			if !strings.Contains(line, "Friendly Source") || strings.Contains(line, "plugin:mock/demo") {
				t.Fatalf("%s row did not use friendly source label: %q", tc.name, line)
			}
		})
	}
}
