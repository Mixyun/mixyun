package control

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/kugou"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
)

const testKugouHash = "0123456789ABCDEF0123456789ABCDEF"

func kugouQueryService(t *testing.T, searchTrack, lookupTrack media.Track) (Service, *player.Player, media.Track) {
	t.Helper()
	keep := media.Track{ID: "yt:dQw4w9WgXcQ", Source: media.SourceYouTube, Title: "Keep"}
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{Tracks: []media.Track{keep}})
	t.Cleanup(p.Close)
	prefs := settings.Default()
	prefs.SourcesOff = nil
	svc := Service{
		Player:   p,
		Settings: func() settings.Settings { return prefs },
		Search: func(media.Source) catalog.SearchFuncs {
			fn := catalog.SearchFuncs{Settings: prefs}
			fn.Register(media.SourceKugou, func(context.Context, string) (media.SearchResults, error) {
				return media.SearchResults{Tracks: []media.Track{searchTrack}}, nil
			})
			return fn
		},
		Lookup: func(context.Context, media.Source, string) (media.Track, error) {
			return lookupTrack, nil
		},
	}
	return svc, p, keep
}

func TestKugouQueryExcerptDoesNotReplaceSearchTrack(t *testing.T) {
	searchTrack := media.Track{
		ID: media.ID(media.SourceKugou, testKugouHash), Source: media.SourceKugou,
		Title: "春日影", Artists: []media.Ref{{Name: "MyGO!!!!!"}}, DurationMs: 256000,
		Album: &media.Ref{Name: "Search Album"},
	}
	lookup := searchTrack
	lookup.DurationMs = 30000
	lookup.Album = &media.Ref{Name: "Playback Album"}
	svc, p, keep := kugouQueryService(t, searchTrack, lookup)
	_, err := svc.execute(context.Background(), Request{Command: "play", Query: "春日影", Source: media.SourceKugou})
	if !errors.Is(err, kugou.ErrUnverified) {
		t.Fatalf("excerpt lookup error = %v, want ErrUnverified", err)
	}
	if st := p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("queue changed for an excerpt: %+v", st.Queue)
	}
}

func TestKugouQueryKeepsSearchMetadata(t *testing.T) {
	searchTrack := media.Track{
		ID: media.ID(media.SourceKugou, testKugouHash), Source: media.SourceKugou,
		Title: "春日影", Artists: []media.Ref{{Name: "MyGO!!!!!"}}, DurationMs: 256000,
		Album: &media.Ref{Name: "Search Album"},
	}
	lookup := searchTrack
	lookup.Album = &media.Ref{Name: "Playback Album"}
	svc, p, _ := kugouQueryService(t, searchTrack, lookup)
	if _, err := svc.execute(context.Background(), Request{Command: "play", Query: "春日影", Source: media.SourceKugou}); err != nil {
		t.Fatalf("play query: %v", err)
	}
	st := p.State()
	if len(st.Queue) != 1 {
		t.Fatalf("queue = %+v", st.Queue)
	}
	got := st.Queue[0].Track
	if got.ID != searchTrack.ID || got.Title != searchTrack.Title || got.DurationMs != searchTrack.DurationMs || got.Album == nil || got.Album.Name != "Search Album" {
		t.Fatalf("queue kept lookup metadata instead of search metadata: %+v", got)
	}
}

// TestKugouLowercaseIDCanonicalizes keeps valid lowercase hashes usable
// for play --id and queue add/next: the queue stores the canonical
// uppercase ID instead of rejecting the lookup result.
func TestKugouLowercaseIDCanonicalizes(t *testing.T) {
	upper := media.ID(media.SourceKugou, testKugouHash)
	lower := media.ID(media.SourceKugou, strings.ToLower(testKugouHash))
	track := media.Track{ID: upper, Source: media.SourceKugou, Title: "春日影", Artists: []media.Ref{{Name: "MyGO!!!!!"}}, DurationMs: 256000}
	keep := media.Track{ID: "yt:dQw4w9WgXcQ", Source: media.SourceYouTube, Title: "Keep"}
	prefs := settings.Default()
	prefs.SourcesOff = nil
	for _, cmd := range []string{"queue-add", "queue-next"} {
		t.Run(cmd, func(t *testing.T) {
			p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{Tracks: []media.Track{keep}})
			t.Cleanup(p.Close)
			svc := Service{
				Player:   p,
				Settings: func() settings.Settings { return prefs },
				Lookup: func(_ context.Context, source media.Source, id string) (media.Track, error) {
					if source != media.SourceKugou || id != strings.ToUpper(testKugouHash) {
						t.Errorf("looked up %q of %q", id, source)
					}
					return track, nil
				},
			}
			res, err := svc.execute(context.Background(), Request{Command: cmd, ID: lower})
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			st := p.State()
			found := false
			for _, it := range st.Queue {
				if it.Track.ID == upper {
					found = true
				}
			}
			if !found {
				t.Fatalf("queue lacks canonical uppercase track %q: %+v (%+v)", upper, st.Queue, res)
			}
		})
	}
	// play --id with a lowercase hash also reaches the player's queue.
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{})
	t.Cleanup(p.Close)
	svc := Service{
		Player:   p,
		Settings: func() settings.Settings { return prefs },
		Lookup: func(context.Context, media.Source, string) (media.Track, error) {
			return track, nil
		},
	}
	if _, err := svc.execute(context.Background(), Request{Command: "play", ID: lower}); err != nil {
		t.Fatalf("play lowercase ID: %v", err)
	}
	if st := p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != upper {
		t.Fatalf("play queue = %+v, want canonical %q", st.Queue, upper)
	}
}
