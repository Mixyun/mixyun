package control

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/kugou"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/subsonic"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// Clients are lazy so a local command never opens unrelated credentials.
type Clients struct {
	NetEase   func() *netease.Client
	YouTube   func() *youtube.Client
	Spotify   func() *spotify.Client
	Navidrome func() *subsonic.Client
	Jellyfin  func(context.Context, string) (media.Track, error)
	Local     func() []media.Track
	Library   func() []media.Track
	Plugins   *pluginsources.Registry
}

func (c Clients) Lookup(ctx context.Context, source media.Source, id string) (media.Track, error) {
	if plugin, srcID, ok := media.ParsePluginSource(source); ok {
		if c.Plugins == nil || !c.Plugins.Has(source) {
			return media.Track{}, pluginsources.ErrDisabled
		}
		key := media.PluginSourceID(plugin, srcID, id)
		if track, ok := c.Plugins.LookupTrack(key); ok {
			return track, nil
		}
		if c.Library != nil {
			for _, t := range c.Library() {
				if t.ID == key {
					return t, nil
				}
			}
		}
		return media.Track{ID: key, Source: source}, nil
	}
	switch source {
	case media.SourceBilibili:
		return bilibili.Lookup(ctx, id)
	case media.SourceNetEase:
		return c.NetEase().Song(ctx, id)
	case media.SourceQQMusic:
		return qqmusic.Lookup(ctx, id)
	case media.SourceKugou:
		return kugou.Lookup(ctx, id)
	case media.SourceYouTube:
		return c.YouTube().Song(ctx, id)
	case media.SourceSpotify:
		if sp := c.Spotify(); sp.SignedIn() {
			return sp.Track(ctx, id)
		}
	case media.SourceNavidrome:
		if nd := c.Navidrome(); nd != nil {
			song, err := nd.Song(ctx, id)
			return song.MediaTrack(), err
		}
	case media.SourceJellyfin:
		if c.Jellyfin != nil {
			return c.Jellyfin(ctx, id)
		}
	case media.SourceFile:
		key := media.ID(source, id)
		for _, t := range c.Local() {
			if t.ID == key {
				return t, nil
			}
		}
	}
	return media.Track{}, media.ErrBadID
}
