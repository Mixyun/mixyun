package app

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The sources of lyrics, which Settings › Playback › Lyrics puts in order
// and switches off (settings.Lyrics.SourceOrder), and how Catalog.Lyrics
// asks them: one at a time, in the user's order, those that are on.

// lyricsLookup asks a source of lyrics for those of track, which q names.
type lyricsLookup func(c *Catalog, ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error)

// lyricsLookups are the built-in sources of lyrics, by their keys in
// settings.LyricsSourceKeys. They are native to Mixyun and take precedence
// over a plugin that registers the same key.
var lyricsLookups = map[string]lyricsLookup{
	settings.LyricsBetterLyrics: func(c *Catalog, ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
		if !c.a.betterLyrics.Asks(q) {
			return lyrics.Lyrics{}, errNotAsked
		}
		return c.a.betterLyrics.Get(ctx, q)
	},
	settings.LyricsUnison: func(c *Catalog, ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
		return c.a.unison.Get(ctx, q)
	},
	settings.LyricsYouTubeMusic: func(c *Catalog, ctx context.Context, track media.Track, _ lyrics.Query) (lyrics.Lyrics, error) {
		return c.youtubeLyrics(ctx, track)
	},
	settings.LyricsCaptions: (*Catalog).captionLyrics,
}

// legacyLyricsLookups are built-in implementations of sources that moved to
// plugins. They are only a fallback for old installs and platforms without
// the plugin, and are skipped once a plugin registers that source or the
// source has been managed by a plugin.
var legacyLyricsLookups = map[string]lyricsLookup{
	settings.LyricsLRCLIB: (*Catalog).lrclibLyrics,
}

// errNotAsked is a source of lyrics a track isn't looked up on, as Better
// Lyrics for one without an album.
var errNotAsked = lyricssources.ErrNotAsked

// lyricsBound returns the lookup of every source this catalog can ask:
// native sources, plugin providers (unless ctx is a plugin's native-only
// fallback) and legacy implementations of sources that moved to plugins.
func (c *Catalog) lyricsBound(ctx context.Context) map[string]lyricssources.Lookup {
	providers, managed, _ := c.a.lyricsPluginSnapshot()
	nativeOnly := NativeOnlyLyrics(ctx)
	bound := make(map[string]lyricssources.Lookup, len(lyricsLookups)+len(providers)+len(legacyLyricsLookups))
	for k, fn := range lyricsLookups {
		fn := fn
		bound[k] = func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			return fn(c, ctx, track, q)
		}
	}
	for k, p := range providers {
		if _, native := lyricsLookups[k]; native || nativeOnly {
			continue // native first; a fallback asks no plugin provider
		}
		p := p
		query := p.Query
		if k == settings.LyricsLRCLIB {
			query = func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
				return c.lrclibLookup(ctx, track, q, p.Query)
			}
		}
		bound[k] = func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			l, err := query(ctx, track, q)
			if err == nil && l.Source == "" {
				if l.Source = p.Name; l.Source == "" {
					l.Source = p.ID
				}
			}
			return l, err
		}
	}
	for k, fn := range legacyLyricsLookups {
		if _, has := providers[k]; has || managed[k] {
			continue
		}
		fn := fn
		bound[k] = func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			return fn(c, ctx, track, q)
		}
	}
	return bound
}

// askLyrics delegates to internal/core/lyricssources.Ask so desktop and TUI
// share one canonical copy of the lyrics source ordering and ranking logic.
func (c *Catalog) askLyrics(ctx context.Context, track media.Track, q lyrics.Query, set settings.Lyrics) (lyrics.Lyrics, error) {
	return lyricssources.Ask(ctx, track, q, set, c.lyricsBound(ctx))
}

func betterLyrics(l, best lyrics.Lyrics, words bool) bool {
	return lyricssources.BetterLyrics(l, best, words)
}

func lyricsNone(err error) bool { return lyricssources.IsNone(err) }

func lookupFailure(errs []error) error { return lyricssources.LookupFailure(errs) }

func lyricsSetup(set settings.Lyrics) string { return lyricssources.SetupKey(set) }
