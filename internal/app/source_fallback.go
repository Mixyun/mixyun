package app

import (
	"context"
	"strings"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
)

// FallbackTracks checks local indexes before querying online services. Private
// library metadata stays on the computer. Neither path records a user search.
func (s playerServices) FallbackTracks(ctx context.Context, track media.Track, local bool) []media.Track {
	source := track.RecordingSource()
	set := s.Settings()
	if local {
		var tracks []media.Track
		if source != media.SourceFile && set.MediaOn(media.SourceFile) && s.a.localFiles != nil {
			tracks = (&LocalFiles{s.a}).Search(track.Title, 50).Tracks
		}
		if source != media.SourceNAS && set.MediaOn(media.SourceNAS) && ctx.Err() == nil {
			if index, err := (&Accounts{s.a}).NASLibrary(ctx); err == nil && index != nil {
				tracks = append(tracks, (&Accounts{s.a}).SearchNAS(index, track.Title)...)
			}
		}
		return tracks
	}
	_, _, plugin := media.ParsePluginSource(source)
	if !plugin && source != media.SourceYouTube && source != media.SourceSpotify {
		return nil
	}
	if s.a.offline() || ctx.Err() != nil {
		return nil
	}
	fn := (&Catalog{s.a}).searchFuncs()
	var tracks []media.Track
	query := strings.TrimSpace(track.Title + " " + track.ArtistNames())
	catalog.SearchProgress(ctx, query, fn.Without(source), func(update catalog.SearchUpdate) {
		if update.Err == nil {
			tracks = append(tracks, update.Results.Tracks...)
		}
	})
	return tracks
}
