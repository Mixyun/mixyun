package plugins

import (
	"context"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// onlyLyricsSource makes lrclib the only enabled source of lyrics, so the
// test asks no other source over the network.
func onlyLyricsSource(t *testing.T, h *testHost) {
	t.Helper()
	_, err := h.a.Services().Preferences.Update(func(s *settings.Settings) {
		s.LyricsSources = []settings.LyricsSource{{Key: settings.LyricsLRCLIB}}
		for _, k := range settings.LyricsSourceKeys {
			if k != settings.LyricsLRCLIB {
				s.LyricsSources = append(s.LyricsSources, settings.LyricsSource{Key: k, Off: true})
			}
		}
		s.LyricsPreferWords = false
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestLyricsProviderRegisterAndRelease runs a plugin that provides LRCLIB's
// lyrics, asks for them through the catalog, and turns the plugin off: the
// provider goes with it and no query follows.
func TestLyricsProviderRegisterAndRelease(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("lyr", manifest("lyr"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib",
    name: "LRCLIB",
    async query(track, q) {
      api.ui.toast("asked " + track.title + " " + q.title + " " + q.artist + " " + q.album + " " + q.durationMs + " " + q.videoId);
      await null;
      return {
        synced: true,
        source: "LRCLIB",
        lines: [
          { timeMs: 1000, text: "From " + q.title },
          { timeMs: 2000, text: "Line two" },
        ],
      };
    },
  });
  api.ui.toast("ready");
  return () => api.ui.toast("stopped");
}`})
	h.enable("lyr")
	h.wait("the plugin's provider", func() bool { return h.ui.said("ready") })

	song := media.Track{
		ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Song",
		Artists: []media.Ref{{Name: "Artist"}}, Album: &media.Ref{Name: "Album"}, DurationMs: 200400,
	}
	l, err := h.a.Services().Catalog.Lyrics(context.Background(), song)
	if err != nil || !l.Synced || l.Source != "LRCLIB" || l.Lines[0].Text != "From Song" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	h.wait("the provider query", func() bool {
		return h.ui.said("asked Song Song Artist Album 200400 abcdefghijk")
	})
	// Read again: kept for the track, so the plugin is not asked twice.
	if _, err := h.a.Services().Catalog.Lyrics(context.Background(), song); err != nil {
		t.Fatal(err)
	}
	h.ui.mu.Lock()
	asked := 0
	for _, msg := range h.ui.toasts {
		if len(msg) >= 8 && msg[:8] == "info: as" {
			asked++
		}
	}
	h.ui.mu.Unlock()
	if asked != 1 {
		t.Errorf("provider asked %d times, want 1", asked)
	}

	h.enable()
	h.wait("the plugin to stop", func() bool { return h.ui.said("stopped") })
	if h.Running("lyr") {
		t.Fatal("the plugin still runs")
	}
	// The source is released: no plugin query, no legacy fallback, no
	// network.
	if _, err := h.a.Services().Catalog.Lyrics(context.Background(), song); err == nil {
		t.Error("lyrics still load after the provider stopped")
	}
	h.ui.mu.Lock()
	after := 0
	for _, msg := range h.ui.toasts {
		if len(msg) >= 8 && msg[:8] == "info: as" {
			after++
		}
	}
	h.ui.mu.Unlock()
	if after != 1 {
		t.Errorf("provider asked %d more times after stopping", after-1)
	}
}

// TestLyricsProviderExplicitUnregister removes a provider from JavaScript
// before the plugin stops, and maps thrown error codes to lyrics errors.
func TestLyricsProviderErrorCodes(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("missing", manifest("missing"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib",
    name: "LRCLIB",
    async query() {
      const err = new Error("busy");
      err.code = "not-found-yet";
      throw err;
    },
  });
  api.ui.toast("ready");
  api.lyrics.registerProvider({ id: "unused", name: "Unused", query: () => null })();
}`})
	h.enable("missing")
	h.wait("the plugin's provider", func() bool { return h.ui.said("ready") })

	song := media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Song"}
	if _, err := h.a.Services().Catalog.Lyrics(context.Background(), song); err == nil {
		t.Error("a provider that throws not-found-yet gave lyrics")
	} else if !contains(err.Error(), "No lyrics found") {
		t.Errorf("err = %v", err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestLyricsProviderEmptyAnswerFallsThrough: zero lines that aren't an
// instrumental are no lyrics, so another source can answer and the track
// isn't cached as blank. An instrumental with no lines is still valid.
func TestLyricsProviderEmptyAnswerFallsThrough(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("blank", manifest("blank"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib", name: "LRCLIB", query: () => ({ synced: true, source: "LRCLIB", lines: [] }),
  });
  api.ui.toast("ready");
}`})
	h.enable("blank")
	h.wait("the plugin's provider", func() bool { return h.ui.said("ready") })
	song := media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Song"}
	if _, err := h.a.Services().Catalog.Lyrics(context.Background(), song); err == nil {
		t.Error("empty non-instrumental lyrics were accepted")
	}
}

func TestLyricsProviderInstrumentalNeedsNoLines(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("inst", manifest("inst"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib", name: "LRCLIB",
    query: () => ({ synced: false, instrumental: true, source: "LRCLIB", lines: [] }),
  });
  api.ui.toast("ready");
}`})
	h.enable("inst")
	h.wait("the plugin's provider", func() bool { return h.ui.said("ready") })
	song := media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Song"}
	l, err := h.a.Services().Catalog.Lyrics(context.Background(), song)
	if err != nil || !l.Instrumental || len(l.Lines) != 0 {
		t.Fatalf("instrumental = %+v, %v", l, err)
	}
}

// TestLyricsProviderCannotRecurse: a provider that asks
// api.catalog.lyrics as its fallback is left out of that nested lookup, so
// one track lookup calls it once instead of starting an endless chain.
func TestLyricsProviderCannotRecurse(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("recurse", manifest("recurse"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib", name: "LRCLIB",
    async query(track) {
      api.ui.toast("call");
      try { return await api.catalog.lyrics(track); }
      catch (err) { return null; }
    },
  });
  api.ui.toast("ready");
}`})
	h.enable("recurse")
	h.wait("the plugin's provider", func() bool { return h.ui.said("ready") })
	song := media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Song"}
	if _, err := h.a.Services().Catalog.Lyrics(context.Background(), song); err == nil {
		t.Fatal("the recursive provider gave lyrics")
	}
	h.ui.mu.Lock()
	calls := 0
	for _, msg := range h.ui.toasts {
		if msg == "info: call" {
			calls++
		}
	}
	h.ui.mu.Unlock()
	if calls != 1 {
		t.Errorf("the provider ran %d times for one lookup, want 1", calls)
	}
}
