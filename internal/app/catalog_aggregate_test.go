package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
)

func TestSearchResponseAggregatesAcrossPlatforms(t *testing.T) {
	core := catalog.SearchResponse{
		YouTube: media.SearchResults{Tracks: []media.Track{
			{ID: "yt:1", Source: media.SourceYouTube, Title: "晴天 (Remastered)", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000},
		}},
		Spotify: media.SearchResults{Tracks: []media.Track{
			{ID: "sp:1", Source: media.SourceSpotify, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦 (Jay Chou)"}}, DurationMs: 269000},
			{ID: "sp:2", Source: media.SourceSpotify, Title: "晴天 (Live)", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 300000},
		}},
		Additional: map[media.Source]media.SearchResults{
			media.SourceJellyfin: {Tracks: []media.Track{
				{ID: "jf:1", Source: media.SourceJellyfin, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000},
			}},
		},
	}
	res := searchResponseOf(core)
	if len(res.Aggregated) != 2 {
		t.Fatalf("aggregated %d entries, want 2 (studio and live): %+v", len(res.Aggregated), res.Aggregated)
	}
	var studio bool
	for _, g := range res.Aggregated {
		if len(g.Platforms) == 3 {
			studio = true
			for _, p := range g.Platforms {
				if p.Track.ID == "" || p.Source == "" {
					t.Errorf("platform entry lost its original track or source: %+v", p)
				}
			}
		}
	}
	if !studio {
		t.Errorf("no entry merged YouTube, Spotify and Jellyfin: %+v", res.Aggregated)
	}
}
