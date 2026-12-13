package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestSearchProgressBeforeSlowSource(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	release := make(chan struct{})
	updates := make(chan SearchUpdate, 3)
	finished := make(chan error, 1)
	functions := SearchFuncs{Settings: settings.Default(), SpotifySignedIn: true,
		NetEase: func(context.Context, string) (media.SearchResults, error) {
			return media.SearchResults{Tracks: []media.Track{{ID: "ne:1"}}}, nil
		},
		Spotify: func(context.Context, string) (media.SearchResults, error) {
			return EmptyResults(), errors.New("offline")
		},
		YouTube: func(ctx context.Context, query string) (media.SearchResults, error) {
			select {
			case <-release:
				return EmptyResults(), nil
			case <-ctx.Done():
				return EmptyResults(), ctx.Err()
			}
		},
	}
	go func() {
		_, err := SearchProgress(ctx, "song", functions, func(update SearchUpdate) { updates <- update })
		finished <- err
	}()
	for range 2 {
		select {
		case update := <-updates:
			switch update.Source {
			case media.SourceNetEase:
				if len(update.Results.Tracks) != 1 {
					t.Fatal("fast result missing")
				}
			case media.SourceSpotify:
				if update.Err == nil {
					t.Fatal("missing failure")
				}
			default:
				t.Fatal("slow response before release")
			}
		case <-ctx.Done():
			t.Fatal("fast source blocked")
		}
	}
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if update := <-updates; update.Source != media.SourceYouTube || update.Err != nil {
		t.Fatal(update)
	}
}

func TestSearchProgressCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	functions := SearchFuncs{Settings: settings.Default(), NetEase: func(context.Context, string) (media.SearchResults, error) { cancel(); return EmptyResults(), nil }}
	_, err := SearchProgress(ctx, "song", functions, func(SearchUpdate) { t.Fatal("published canceled result") })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSearchPartialFailureAndLocal(t *testing.T) {
	res, err := Search(context.Background(), "hello", SearchFuncs{
		Settings: settings.Default(),
		NetEase: func(context.Context, string) (media.SearchResults, error) {
			return media.SearchResults{Tracks: []media.Track{{ID: "ne:1", Source: media.SourceNetEase, Title: "NE Song"}}}, nil
		},
		YouTube: func(context.Context, string) (media.SearchResults, error) {
			return EmptyResults(), errors.New("yt timeout")
		},
		Local: func(string) media.SearchResults {
			return media.SearchResults{Tracks: []media.Track{{ID: "file:1", Source: media.SourceFile, Title: "Local Song"}}}
		},
	})
	if err != nil {
		t.Fatalf("expected partial success without top-level error, got %v", err)
	}
	if len(res.NetEase.Tracks) != 1 || len(res.Local.Tracks) != 1 || len(res.Errors) != 1 {
		t.Fatalf("unexpected search results: %+v", res)
	}
}
