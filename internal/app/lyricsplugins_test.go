package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// onlySource switches every known source of lyrics off but key, which is
// first in the order.
func onlySource(t *testing.T, ls *lyricsSources, key string) {
	t.Helper()
	var sources []settings.LyricsSource
	sources = append(sources, settings.LyricsSource{Key: key})
	for _, k := range settings.LyricsSourceKeys {
		if k != key {
			sources = append(sources, settings.LyricsSource{Key: k, Off: true})
		}
	}
	withSources(t, ls, false, sources...)
}

// TestPluginLyricsProviderReplacesLegacyLRCLIB has a plugin provider answer
// LRCLIB's source in the user's order, without the legacy built-in lookup
// asking LRCLIB again.
func TestPluginLyricsProviderReplacesLegacyLRCLIB(t *testing.T) {
	ls := newLyricsSources(t)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	onlySource(t, ls, settings.LyricsLRCLIB)
	asks := atomic.Int32{}
	release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
		ID:   settings.LyricsLRCLIB,
		Name: "LRCLIB",
		Query: func(_ context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			asks.Add(1)
			return lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
				{TimeMs: 1000, Text: "From plugin " + q.Title},
				{TimeMs: 2000, Text: "Again"},
			}}, nil
		},
	})
	defer release()

	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || !l.Synced || l.Lines[0].Text != "From plugin Song" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if n := asks.Load(); n != 1 {
		t.Errorf("plugin provider asked %d times", n)
	}
	if n := ls.lrcAsks.Load(); n != 0 {
		t.Errorf("legacy LRCLIB asked %d times beside the plugin", n)
	}
	// Kept for the track, so the next read doesn't ask the plugin again.
	if _, err := ls.c.Lyrics(context.Background(), aSong); err != nil || asks.Load() != 1 {
		t.Errorf("plugin provider asked %d times after a second read, %v", asks.Load(), err)
	}
}

// TestPluginLyricsNativeFirst keeps a built-in source ahead of a plugin
// that registers its key.
func TestPluginLyricsNativeFirst(t *testing.T) {
	ls := newLyricsSources(t)
	ls.unison = status(http.StatusOK, unisonSynced)
	onlySource(t, ls, settings.LyricsUnison)
	asks := atomic.Int32{}
	release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
		ID:   settings.LyricsUnison,
		Name: "Plugin Unison",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			asks.Add(1)
			return lyrics.Lyrics{Synced: true, Source: "Plugin Unison", Lines: []lyrics.Line{{Text: "plugin"}}}, nil
		},
	})
	defer release()

	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || l.Source != "Unison" || l.Lines[0].Text != "From Unison" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if n := asks.Load(); n != 0 {
		t.Errorf("plugin provider for a native source asked %d times", n)
	}
}

// TestPluginLyricsNewSourceAfterNative adds a plugin source key of its own:
// it is asked after the native sources, and released with its registration.
func TestPluginLyricsNewSourceAfterNative(t *testing.T) {
	ls := newLyricsSources(t)
	onlySource(t, ls, settings.LyricsYouTubeMusic)
	asks := atomic.Int32{}
	release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
		ID:   "custom-lyrics",
		Name: "Custom",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			asks.Add(1)
			return lyrics.Lyrics{Synced: true, Source: "Custom", Lines: []lyrics.Line{
				{TimeMs: 1000, Text: "One"},
				{TimeMs: 2000, Text: "Two"},
			}}, nil
		},
	})
	defer release()

	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || l.Source != "Custom" || len(l.Lines) != 2 {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if n := asks.Load(); n != 1 {
		t.Errorf("custom source asked %d times", n)
	}
}

// TestPluginLyricsReleaseSkipsLegacy tells that turning a plugin off does
// not bring back the legacy built-in implementation the plugin replaced,
// and that the lyrics kept from before are not shown again.
func TestPluginLyricsReleaseSkipsLegacyLRCLIB(t *testing.T) {
	ls := newLyricsSources(t)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	onlySource(t, ls, settings.LyricsLRCLIB)

	release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
		ID:   settings.LyricsLRCLIB,
		Name: "LRCLIB",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
				{TimeMs: 1000, Text: "From plugin"},
				{TimeMs: 2000, Text: "Again"},
			}}, nil
		},
	})
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Lines[0].Text != "From plugin" {
		t.Fatalf("lyrics with the plugin = %+v, %v", l, err)
	}
	release()
	_, err := ls.c.Lyrics(context.Background(), aSong)
	if !errors.Is(err, lyrics.ErrNotFound) {
		t.Errorf("after release: err = %v, want not found", err)
	}
	if n := ls.lrcAsks.Load(); n != 0 {
		t.Errorf("legacy LRCLIB asked %d times after the plugin released its source", n)
	}
}

// TestPluginLyricsErrors keeps the distinction between a source with no
// lyrics and one that couldn't answer.
func TestPluginLyricsErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want error
	}{
		"not found yet": {lyrics.ErrNotFoundYet, lyrics.ErrNotFoundYet},
		"not asked":     {errNotAsked, lyrics.ErrNotFound},
		"unavailable":   {lyrics.ErrUnavailable, lyrics.ErrUnavailable},
	} {
		ls := newLyricsSources(t)
		onlySource(t, ls, settings.LyricsLRCLIB)
		release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
			ID:   settings.LyricsLRCLIB,
			Name: "LRCLIB",
			Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
				return lyrics.Lyrics{}, tc.err
			},
		})
		_, err := ls.c.Lyrics(context.Background(), aSong)
		release()
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

// TestPluginLRCLIBKeepsVideoTimeline checks that a plugin of the lrclib
// source keeps the original music-video behavior: LRCLIB has the song's
// lyrics, so the provider is asked with the song's metadata, and synced
// lines that don't match the video show untimed with the video's note.
func TestPluginLRCLIBKeepsVideoTimeline(t *testing.T) {
	v := newVideoLyrics(t)
	onlySource(t, v.lyricsSources, settings.LyricsLRCLIB)
	var asked atomic.Value
	release := v.c.a.RegisterLyricsProvider(LyricsProvider{
		ID:   settings.LyricsLRCLIB,
		Name: "LRCLIB",
		Query: func(_ context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			asked.Store(q)
			return lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
				{TimeMs: 1000, Text: "From plugin"},
				{TimeMs: 4000, Text: "Again"},
			}}, nil
		},
	})
	defer release()

	video := instantCrushVideo
	video.DurationMs = (5*60 + 38 + 29) * 1000 // longer than its song
	l, err := v.c.Lyrics(t.Context(), video)
	if err != nil || l.Synced || l.Source != "LRCLIB" || l.Note == "" || len(l.Lines) != 2 || l.Lines[1].TimeMs != 0 {
		t.Fatalf("plugin video lyrics = %+v, %v", l, err)
	}
	// The provider was asked for the song, not the longer video.
	if q, _ := asked.Load().(lyrics.Query); q.Duration != 338*1e9 || q.Title == "" {
		t.Errorf("provider asked %+v, want the song's length 338s", q)
	}
	// The built-in client wasn't asked at all, and the plugin's query is
	// still the only one that reached a lyrics source.
	if n := v.lrcAsks.Load(); n != 0 {
		t.Errorf("legacy LRCLIB asked %d times beside the plugin", n)
	}
	if q, _ := v.lrclibAsked.Load().(url.Values); q != nil {
		t.Errorf("legacy LRCLIB server asked %v", q)
	}
}

// TestNoLegacyRequestAfterRelease is what disabling or uninstalling the
// plugin does at the app's level: the host releases the provider on both,
// and from then on the source is not asked, with no legacy fallback.
func TestNoLegacyRequestAfterRelease(t *testing.T) {
	ls := newLyricsSources(t)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	onlySource(t, ls, settings.LyricsLRCLIB)
	release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
		ID:   settings.LyricsLRCLIB,
		Name: "LRCLIB",
		Query: func(_ context.Context, _ media.Track, _ lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
				{TimeMs: 1000, Text: "From plugin"}, {TimeMs: 2000, Text: "Again"},
			}}, nil
		},
	})
	if _, err := ls.c.Lyrics(context.Background(), aSong); err != nil {
		t.Fatal(err)
	}
	if n := ls.lrcAsks.Load(); n != 0 {
		t.Fatalf("legacy LRCLIB asked %d times while the plugin ran", n)
	}
	release()
	if _, err := ls.c.Lyrics(context.Background(), aSong); err == nil {
		t.Fatal("lyrics loaded after release, from the legacy fallback")
	}
	if n := ls.lrcAsks.Load(); n != 0 {
		t.Errorf("legacy LRCLIB asked %d times after release", n)
	}
}

// TestLegacyLRCLIBOnFreshAppWithoutPlugin is the restart and no-plugin
// platform case: with no provider registered, an old install still has its
// built-in LRCLIB and keeps working.
func TestLegacyLRCLIBOnFreshAppWithoutPlugin(t *testing.T) {
	ls := newLyricsSources(t)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || l.Source != "LRCLIB" || !l.Synced {
		t.Fatalf("fresh app without plugin: %+v, %v", l, err)
	}
	if n := ls.lrcAsks.Load(); n != 1 {
		t.Errorf("legacy LRCLIB asked %d times, want 1", n)
	}
}

// TestNoLegacyRequestWhenSourceOff switches LRCLIB off in Settings: it is
// never asked, with or without a plugin registered for it.
func TestNoLegacyRequestWhenSourceOff(t *testing.T) {
	ls := newLyricsSources(t)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	ls.unison = status(http.StatusNotFound, unisonMiss)
	withSources(t, ls, false,
		settings.LyricsSource{Key: settings.LyricsUnison},
		settings.LyricsSource{Key: settings.LyricsLRCLIB, Off: true},
	)
	release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
		ID:   settings.LyricsLRCLIB,
		Name: "LRCLIB",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			t.Error("a plugin of a source switched off was asked")
			return lyrics.Lyrics{}, lyrics.ErrNotFound
		},
	})
	defer release()
	if _, err := ls.c.Lyrics(context.Background(), aSong); err == nil {
		t.Fatal("lyrics loaded with LRCLIB switched off")
	}
	if n := ls.lrcAsks.Load(); n != 0 {
		t.Errorf("legacy LRCLIB asked %d times while switched off", n)
	}
}

// TestExcludedLyricsProviderSkippedInNestedLookup is what a provider's own
// api.catalog.lyrics fallback relies on: the nested lookup leaves its
// provider out, so it can't ask itself again, while ordinary lookups still
// ask it.
func TestExcludedLyricsProviderSkippedInNestedLookup(t *testing.T) {
	ls := newLyricsSources(t)
	onlySource(t, ls, settings.LyricsLRCLIB)
	calls := atomic.Int32{}
	release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
		ID:   settings.LyricsLRCLIB,
		Name: "LRCLIB",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			calls.Add(1)
			return lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
				{TimeMs: 1000, Text: "One"}, {TimeMs: 2000, Text: "Two"},
			}}, nil
		},
	})
	defer release()

	ctx := WithExcludedLyricsProviders(context.Background(), []string{settings.LyricsLRCLIB})
	if _, err := ls.c.Lyrics(ctx, aSong); err == nil {
		t.Fatal("nested lookup found lyrics from the excluded provider")
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("excluded provider asked %d times", n)
	}
	if n := ls.lrcAsks.Load(); n != 0 {
		t.Fatalf("legacy LRCLIB asked %d times in the nested lookup", n)
	}
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "LRCLIB" {
		t.Fatalf("ordinary lookup = %+v, %v", l, err)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("provider asked %d times in an ordinary lookup", n)
	}
}

// TestRestrictedLyricsLookupDoesNotShareMemo covers both orders. A nested
// lookup that leaves a provider out must not read an ordinary cached answer
// nor leave its own lower-priority answer for the desktop to read.
func TestRestrictedLyricsLookupDoesNotShareMemo(t *testing.T) {
	newApp := func(t *testing.T) (*lyricsSources, func(), *atomic.Int32) {
		t.Helper()
		ls := newLyricsSources(t)
		onlySource(t, ls, settings.LyricsLRCLIB)
		calls := &atomic.Int32{}
		release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
			ID:   settings.LyricsLRCLIB,
			Name: "LRCLIB",
			Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
				calls.Add(1)
				return lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
					{TimeMs: 1000, Text: "From plugin"}, {TimeMs: 2000, Text: "Again"},
				}}, nil
			},
		})
		return ls, release, calls
	}
	restricted := WithExcludedLyricsProviders(context.Background(), []string{settings.LyricsLRCLIB})

	// Ordinary first: it caches the provider's answer; the restricted
	// lookup must not read it from the memo.
	ls, release, calls := newApp(t)
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "LRCLIB" {
		t.Fatalf("ordinary lookup = %+v, %v", l, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("provider asked %d times in the ordinary lookup", calls.Load())
	}
	if _, err := ls.c.Lyrics(restricted, aSong); err == nil {
		t.Fatal("a restricted lookup read the ordinary memo")
	}
	if calls.Load() != 1 {
		t.Errorf("provider asked %d times after the restricted lookup", calls.Load())
	}
	release()

	// Restricted first: it leaves no answer for the ordinary lookup, which
	// must ask the provider itself.
	ls, release, calls = newApp(t)
	defer release()
	if _, err := ls.c.Lyrics(restricted, aSong); err == nil {
		t.Fatal("a restricted lookup found lyrics from the excluded provider")
	}
	if calls.Load() != 0 {
		t.Fatalf("excluded provider asked %d times", calls.Load())
	}
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "LRCLIB" {
		t.Fatalf("ordinary lookup after a restricted one = %+v, %v", l, err)
	}
	if calls.Load() != 1 {
		t.Errorf("provider asked %d times in the ordinary lookup", calls.Load())
	}
}
