package app

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestLocalShelfKeys names Home's own shelves by their kind, which Home
// keeps them by, whatever their titles say.
func TestLocalShelfKeys(t *testing.T) {
	a := newQuietApp(t, nil)
	testProvider(t, a, "youtube-music", "yt")
	svc := a.Services()
	if got := svc.Catalog.LocalShelves(); len(got) != 0 {
		t.Fatalf("a new library's shelves: %+v", got)
	}
	track := media.Track{ID: "yt:1", Source: media.SourceYouTube, Title: "Midnight City"}
	if err := a.library.RecordPlay(track); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Collection.CreatePlaylist("Night drive", "", []media.Track{track}); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, sh := range svc.Catalog.LocalShelves() {
		keys = append(keys, sh.Key)
	}
	if want := []string{"recent", "recommendations", "mixes"}; !slices.Equal(keys, want) {
		t.Errorf("keys %q, want %q", keys, want)
	}
}

func TestLocalRecommendationsFromPlaylist(t *testing.T) {
	a := newQuietApp(t, nil)
	testProvider(t, a, "youtube-music", "yt")
	tracks := []media.Track{
		{ID: "yt:one", Source: media.SourceYouTube, Title: "One"},
		{ID: "yt:two", Source: media.SourceYouTube, Title: "Two"},
		{ID: "sp:off", Source: media.SourceSpotify, Title: "Disabled source"},
	}
	if _, err := a.Services().Collection.CreatePlaylist("Only here", "", tracks); err != nil {
		t.Fatal(err)
	}
	if _, err := a.library.SetDisliked(tracks[1], true); err != nil {
		t.Fatal(err)
	}
	shelves := a.Services().Catalog.LocalShelves()
	if len(shelves) != 2 || shelves[0].Key != "recommendations" || shelves[1].Key != "mixes" {
		t.Fatalf("playlist-only library: %+v", shelves)
	}
	if got := shelves[0].Items; len(got) != 1 || got[0].Track == nil || got[0].Track.ID != tracks[0].ID {
		t.Fatalf("recommendations: %+v", got)
	}
}
