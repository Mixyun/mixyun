package app

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/datalock"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/subsonic"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// StartTerminalControl shares the desktop player's queue with the terminal.
func (a *App) StartTerminalControl() (func(), error) {
	clients := control.Clients{
		NetEase:   func() *netease.Client { return a.netease },
		Spotify:   func() *spotify.Client { return a.spotify },
		YouTube:   func() *youtube.Client { return a.youtube },
		Navidrome: func() *subsonic.Client { return a.navidrome },
		Jellyfin:  a.jellyfinLookupNative,
		Local:     a.localFiles.Tracks,
		Library: func() []media.Track {
			liked := a.library.Liked()
			recent := a.library.RecentTracks(100)
			out := make([]media.Track, 0, len(liked)+len(recent))
			out = append(out, liked...)
			out = append(out, recent...)
			return out
		},
		Plugins: a.PluginSources(),
	}
	search := func(only media.Source) catalog.SearchFuncs {
		fn := (&Catalog{a}).searchFuncs()
		fn.Register(media.SourceFile, func(_ context.Context, q string) (media.SearchResults, error) {
			return a.localFiles.Search(q, 100), nil
		})
		if a.navidromeAccount().SignedIn {
			fn.Register(media.SourceNavidrome, a.navidrome.SearchTracks)
		}
		return fn.Only(only)
	}
	lyrics := func(ctx context.Context, t media.Track) (control.LyricSource, error) {
		c := &Catalog{a}
		l, err := c.Lyrics(ctx, t)
		if err != nil {
			return control.LyricSource{}, err
		}
		// The track's own timing, and settings' timing of every song apart:
		// the terminal scales the latter by the speed it plays at, as the
		// desktop's lyricsShift does.
		own := int(c.LyricsOffset(t, l) / time.Millisecond)
		every := a.settings.Get().LyricsOffset
		return control.LyricSource{Lyrics: l, OffsetMs: own + every, EveryMs: every}, nil
	}
	parts := func(ctx context.Context, source media.Source, id string) ([]media.Track, error) {
		if source != media.SourceBilibili {
			return nil, media.ErrBadID
		}
		return bilibili.Parts(ctx, id)
	}
	return control.Listen(a.opts.DataDir, datalock.KindDesktop, control.Service{Player: a.GoPlayer(), Search: search, Lookup: clients.Lookup, PluginSources: a.PluginSources(), Settings: a.settings.Get, Lyrics: lyrics,
		Playlists: func() []media.Playlist { return a.library.Playlists() },
		Playlist:  func(id string) (media.Playlist, error) { return a.library.Playlist(id) },
		Parts:     parts,
	})
}
