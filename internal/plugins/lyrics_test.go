package plugins

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/lyrics"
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

func TestBiliLyricsProviderQuery(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("lyr", manifest("lyr", "network"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({ id: "lrclib", name: "LRCLIB", query(track, q) {
    if (!q.parsedTitle || q.title !== "晴天" || q.artist !== "周杰伦" || q.durationMs !== 269000 ||
        track.artists[0].name !== "搬运频道") return null;
    const indexes = q.rankSongs([{title:"晴天", artists:[{name:"别人"}], durationMs:269000},
      {title:"晴天", artists:[{name:"周杰倫"}], durationMs:269000}]);
    if (indexes.length !== 1 || indexes[0] !== 1) return null;
    return { synced: true, lines: [{timeMs: 1000, text: "匹配成功"}] };
  }});
  api.ui.toast("ready");
}`})
	h.enable("lyr")
	h.wait("provider", func() bool { return h.ui.said("ready") })
	track := media.Track{ID: "pl:bilibili/bilibili:BV19P4y1P75w.42", Source: media.PluginSource("bilibili", "bilibili"),
		Title: "合集 — 03. 周杰伦《晴天》【高音质】", Artists: []media.Ref{{Name: "搬运频道"}}, DurationMs: 269000}
	l, err := h.a.Services().Catalog.Lyrics(t.Context(), track)
	if err != nil || len(l.Lines) != 1 || l.Lines[0].Text != "匹配成功" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
}

func TestBiliTaggedClipLyrics(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("lyr", manifest("lyr", "network"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({ id: "lrclib", name: "LRCLIB", async query(track, q) {
    if (!q.parsedTitle || q.title !== "娃娃脸" || q.artist || track.artists[0].name !== "频道" ||
        track.title !== "娃娃脸【歌手A】") return null;
    await null;
    if (!track.id.endsWith(".3")) {
      const indexes = q.rankSongs([{title:"娃娃脸", artists:[{name:"乙"}], durationMs:199000}]);
      if (indexes.length !== 1 || indexes[0] !== 0) return null;
    }
    return { synced:true, lines:[{timeMs:1000, text:"test", translation:"译文", words:[{text:"test",startMs:1000,endMs:1500}]}] };
  }});
  api.ui.toast("ready");
}`})
	h.enable("lyr")
	h.wait("provider", func() bool { return h.ui.said("ready") })
	track := media.Track{ID: "pl:bilibili/bilibili:BV19P4y1P75w", Title: "娃娃脸【歌手A】", Artists: []media.Ref{{Name: "频道"}}, DurationMs: 120000}
	l, err := h.a.Services().Catalog.Lyrics(t.Context(), track)
	if err != nil || l.Synced || l.Note == "" || len(l.Lines) != 1 || l.Lines[0].TimeMs != 0 || len(l.Lines[0].Words) != 0 || l.Lines[0].Translation != "译文" {
		t.Fatalf("clip = %+v, %v", l, err)
	}
	track.ID, track.DurationMs = "pl:bilibili/bilibili:BV19P4y1P75w.2", 198000
	l, err = h.a.Services().Catalog.Lyrics(t.Context(), track)
	if err != nil || !l.Synced || l.Note != "" || !l.WordTimed() {
		t.Fatalf("full recording = %+v, %v", l, err)
	}
	track.ID, track.DurationMs = "pl:bilibili/bilibili:BV19P4y1P75w.3", 120000
	l, err = h.a.Services().Catalog.Lyrics(t.Context(), track)
	if err != nil || l.Synced || l.Note == "" {
		t.Fatalf("cached ID without timing information = %+v, %v", l, err)
	}
}

// TestLyricsProviderRegisterAndRelease runs a plugin that provides LRCLIB's
// lyrics, asks for them through the catalog, and turns the plugin off: the
// provider goes with it and no query follows.
func TestLyricsProviderRegisterAndRelease(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("lyr", manifest("lyr", "network"), map[string]string{"index.js": `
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
	h.install("missing", manifest("missing", "network"), map[string]string{"index.js": `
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
	h.install("blank", manifest("blank", "network"), map[string]string{"index.js": `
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
	h.install("inst", manifest("inst", "network"), map[string]string{"index.js": `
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
	h.install("recurse", manifest("recurse", "network"), map[string]string{"index.js": `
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

// TestTwoLyricsProvidersFallbackIsBounded has two plugins that each use
// api.catalog.lyrics as their fallback. The exclusion chain crosses both,
// so each is asked once instead of passing the track back and forth.
func TestTwoLyricsProvidersFallbackIsBounded(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	plugin := func(id, key, toast string) string {
		return `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "` + key + `", name: "` + id + `",
    async query(track) {
      api.ui.toast("` + toast + `");
      await new Promise(r => setTimeout(r, 20));
      try { return await api.catalog.lyrics(track); }
      catch (err) { return null; }
    },
  });
  api.ui.toast("ready");
}`
	}
	h.install("a", manifest("a", "network"), map[string]string{"index.js": plugin("A", "lrclib", "callA")})
	h.install("b", manifest("b", "network"), map[string]string{"index.js": plugin("B", "custom-lyrics", "callB")})
	h.enable("a", "b")
	h.wait("both providers", func() bool {
		return h.ui.said("ready") && providerCount(h) == 2
	})
	song := media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Song"}
	if _, err := h.a.Services().Catalog.Lyrics(context.Background(), song); err == nil {
		t.Fatal("mutual fallback produced lyrics")
	}
	// Give any nested work a moment to settle, then count the calls.
	time.Sleep(100 * time.Millisecond)
	h.ui.mu.Lock()
	ca, cb := 0, 0
	for _, msg := range h.ui.toasts {
		if msg == "info: callA" {
			ca++
		}
		if msg == "info: callB" {
			cb++
		}
	}
	h.ui.mu.Unlock()
	if ca != 1 || cb != 1 {
		t.Errorf("A ran %d times, B %d; a provider fallback asks no plugin, so each runs once", ca, cb)
	}
}

func providerCount(h *testHost) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.providers)
}

// TestLyricsProviderFallbackCancellation stops the caller while both
// plugins are passing a track to each other: the lookup ends at once with
// the caller's error and the chain does not keep starting new work.
func TestLyricsProviderFallbackCancellation(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	provider := func(key, toast string) string {
		return `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "` + key + `", name: "` + key + `",
    async query(track) {
      api.ui.toast("` + toast + `");
      await new Promise(r => setTimeout(r, 300));
      try { return await api.catalog.lyrics(track); }
      catch (err) { return null; }
    },
  });
  api.ui.toast("ready");
}`
	}
	h.install("a", manifest("a", "network"), map[string]string{"index.js": provider("lrclib", "callA")})
	h.install("b", manifest("b", "network"), map[string]string{"index.js": provider("custom-lyrics", "callB")})
	h.enable("a", "b")
	h.wait("both providers", func() bool { return providerCount(h) == 2 })

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	song := media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Song"}
	_, err := h.a.Services().Catalog.Lyrics(ctx, song)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled lookup returned %v", err)
	}
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("cancelled lookup took %v", took)
	}
	time.Sleep(150 * time.Millisecond)
	h.ui.mu.Lock()
	ca, cb := 0, 0
	for _, msg := range h.ui.toasts {
		if msg == "info: callA" {
			ca++
		}
		if msg == "info: callB" {
			cb++
		}
	}
	h.ui.mu.Unlock()
	if ca != 1 || cb != 0 {
		t.Errorf("after cancellation A ran %d times and B %d; B must not be dispatched", ca, cb)
	}
}

// TestLyricsProviderConcurrentCancellationIsolated has two lookups of one
// plugin in flight together. Cancelling B leaves A alone: no shared scope
// means B's context and sources cannot leak into A.
func TestLyricsProviderConcurrentCancellationIsolated(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("slow", manifest("slow", "network"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib", name: "LRCLIB",
    async query(track) {
      await new Promise(r => setTimeout(r, 80));
      return { synced: true, source: "LRCLIB", lines: [
        { timeMs: 1000, text: "For " + track.title },
        { timeMs: 2000, text: "Line two" },
      ] };
    },
  });
  api.ui.toast("ready");
}`})
	h.enable("slow")
	h.wait("the plugin's provider", func() bool { return h.ui.said("ready") })

	a := media.Track{ID: "yt:aaaaaaaaaaa", Source: media.SourceYouTube, Title: "A"}
	b := media.Track{ID: "yt:bbbbbbbbbbb", Source: media.SourceYouTube, Title: "B"}
	ctxB, cancelB := context.WithCancel(context.Background())
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancelB()
	}()
	type result struct {
		l   lyrics.Lyrics
		err error
	}
	outA, outB := make(chan result, 1), make(chan result, 1)
	go func() {
		l, err := h.a.Services().Catalog.Lyrics(context.Background(), a)
		outA <- result{l, err}
	}()
	go func() {
		l, err := h.a.Services().Catalog.Lyrics(ctxB, b)
		outB <- result{l, err}
	}()
	gotB := <-outB
	if !errors.Is(gotB.err, context.Canceled) {
		t.Fatalf("cancelled lookup B = %+v, %v", gotB.l, gotB.err)
	}
	gotA := <-outA
	if gotA.err != nil || !gotA.l.Synced || gotA.l.Lines[0].Text != "For A" {
		t.Fatalf("lookup A after B was cancelled = %+v, %v", gotA.l, gotA.err)
	}
}

// TestLyricsProviderHangingPromiseIsCleanedUp cancels a provider whose
// promise never settles, then swaps in one that answers: no scope or state
// of the cancelled query is left to block the next lookup.
func TestLyricsProviderHangingPromiseIsCleanedUp(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("hang", manifest("hang", "network"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib", name: "LRCLIB", query: () => new Promise(() => {}),
  });
  api.ui.toast("ready");
}`})
	h.enable("hang")
	h.wait("the plugin's provider", func() bool { return h.ui.said("ready") })

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	hung := media.Track{ID: "yt:ccccccccccc", Source: media.SourceYouTube, Title: "Hung"}
	if _, err := h.a.Services().Catalog.Lyrics(ctx, hung); !errors.Is(err, context.Canceled) {
		t.Fatalf("hanging lookup = %v", err)
	}

	h.enable() // disable the plugin whose promise never settles
	h.install("hang", manifest("hang", "network"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib", name: "LRCLIB", query: () => ({
      synced: true, source: "LRCLIB", lines: [
        { timeMs: 1000, text: "Now it answers" },
        { timeMs: 2000, text: "Line two" },
      ],
    }),
  });
  api.ui.toast("ready");
}`})
	h.enable("hang")
	h.wait("the new plugin's provider", func() bool { return providerCount(h) == 1 })
	next := media.Track{ID: "yt:ddddddddddd", Source: media.SourceYouTube, Title: "Next"}
	l, err := h.a.Services().Catalog.Lyrics(context.Background(), next)
	if err != nil || !l.Synced || l.Lines[0].Text != "Now it answers" {
		t.Fatalf("after the cancelled provider = %+v, %v", l, err)
	}
}

// TestDisplayOnlyPluginReadsProvidedLyrics keeps api.catalog.lyrics useful
// for plugins that only show lyrics: it isn't a provider fallback, so it
// asks every source, gets the plugin-provided LRCLIB answer, and reads the
// memo on a second call.
func TestDisplayOnlyPluginReadsProvidedLyrics(t *testing.T) {
	h := newTestHost(t)
	onlyLyricsSource(t, h)
	h.install("lrclib", manifest("lrclib", "network"), map[string]string{"index.js": `
export default function activate(api) {
  api.lyrics.registerProvider({
    id: "lrclib", name: "LRCLIB",
    query() {
      api.ui.toast("provided");
      return { synced: true, source: "LRCLIB", lines: [
        { timeMs: 1000, text: "From provider" }, { timeMs: 2000, text: "Line two" },
      ] };
    },
  });
  api.ui.toast("provider ready");
}`})
	h.install("display", manifest("display", "network"), map[string]string{"index.js": `
export default function activate(api) {
  const song = { id: "yt:abcdefghijk", source: "youtube", title: "Song",
    artists: [{ name: "Artist" }], durationMs: 200400, artwork: [] };
  let reads = 0;
  api.commands.register({ id: "read", title: "Read", run: async () => {
    const l = await api.catalog.lyrics(song);
    api.ui.toast(l && l.source === "LRCLIB" && l.lines[0].text === "From provider"
      ? "display got it " + (++reads) : "display missed");
  } });
  api.ui.toast("ready");
}`})
	h.enable("lrclib", "display")
	h.wait("both plugins", func() bool {
		return h.ui.said("provider ready") && len(h.Commands()) == 1
	})
	read := h.Commands()[0]
	read.Run()
	h.wait("the display plugin's read", func() bool { return h.ui.said("display got it 1") })
	read.Run()
	h.wait("the second read", func() bool { return h.ui.said("display got it 2") })
	h.ui.mu.Lock()
	provided := 0
	for _, msg := range h.ui.toasts {
		if msg == "info: provided" {
			provided++
		}
	}
	h.ui.mu.Unlock()
	if provided != 1 {
		t.Errorf("the provider was asked %d times for two display reads, want 1", provided)
	}
}
