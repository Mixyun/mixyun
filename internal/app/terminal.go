package app

import (
	"context"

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
		Local:     a.localFiles.Tracks,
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
	parts := func(ctx context.Context, source media.Source, id string) ([]media.Track, error) {
		if source != media.SourceBilibili {
			return nil, media.ErrBadID
		}
		return bilibili.Parts(ctx, id)
	}
	return control.Listen(a.opts.DataDir, datalock.KindDesktop, control.Service{Player: a.GoPlayer(), Search: search, Lookup: clients.Lookup, Parts: parts, Settings: a.settings.Get})
}
