package app

import (
	"context"
	"errors"
	"net/http"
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
