package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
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
	functions := SearchFuncs{Settings: settings.Default(), SpotifySignedIn: true}
	functions.Register(media.SourceNetEase, settings.SourceNetEase, func(context.Context, string) (media.SearchResults, error) {
		return media.SearchResults{Tracks: []media.Track{{ID: "ne:1"}}}, nil
	})
	functions.Register(media.SourceSpotify, settings.SourceSpotify, func(context.Context, string) (media.SearchResults, error) {
		return EmptyResults(), errors.New("offline")
	})
	functions.Register(media.SourceYouTube, settings.SourceYouTubeMusic, func(ctx context.Context, query string) (media.SearchResults, error) {
		select {
		case <-release:
			return EmptyResults(), nil
		case <-ctx.Done():
			return EmptyResults(), ctx.Err()
		}
	})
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
	functions := SearchFuncs{Settings: settings.Default()}
	functions.Register(media.SourceNetEase, settings.SourceNetEase, func(context.Context, string) (media.SearchResults, error) { cancel(); return EmptyResults(), nil })
	_, err := SearchProgress(ctx, "song", functions, func(SearchUpdate) { t.Fatal("published canceled result") })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSearchPartialFailureAndLocal(t *testing.T) {
	functions := SearchFuncs{Settings: settings.Default()}
	functions.Register(media.SourceNetEase, settings.SourceNetEase, func(context.Context, string) (media.SearchResults, error) {
		return media.SearchResults{Tracks: []media.Track{{ID: "ne:1", Source: media.SourceNetEase, Title: "NE Song"}}}, nil
	})
	functions.Register(media.SourceYouTube, settings.SourceYouTubeMusic, func(context.Context, string) (media.SearchResults, error) {
		return EmptyResults(), errors.New("yt timeout")
	})
	functions.Register(media.SourceFile, settings.SourceFiles, func(context.Context, string) (media.SearchResults, error) {
		return media.SearchResults{Tracks: []media.Track{{ID: "file:1", Source: media.SourceFile, Title: "Local Song"}}}, nil
	})
	res, err := Search(t.Context(), "hello", functions)
	if err != nil {
		t.Fatalf("expected partial success without top-level error, got %v", err)
	}
	if len(res.NetEase.Tracks) != 1 || len(res.Local.Tracks) != 1 || len(res.Errors) != 1 {
		t.Fatalf("unexpected search results: %+v", res)
	}
}

func TestRegisteredSearchSources(t *testing.T) {
	config := settings.Default()
	config.SourcesOff = []string{"disabled"}
	fn := SearchFuncs{Settings: config}
	unexpected := func(context.Context, string) (media.SearchResults, error) {
		t.Error("unexpected search")
		return EmptyResults(), nil
	}
	fn.Register("disabled", "disabled", unexpected)
	fn.Register(media.SourceSpotify, settings.SourceSpotify, unexpected)
	var calls [11]atomic.Int32
	for i := range calls {
		source := media.Source(fmt.Sprintf("catalog%d", i))
		fn.Register(source, string(source), func(ctx context.Context, query string) (media.SearchResults, error) {
			calls[i].Add(1)
			if i == 2 || i == 8 {
				return EmptyResults(), errors.New(string(source))
			}
			return media.SearchResults{Tracks: []media.Track{{ID: string(source), Title: query}}}, nil
		})
		fn.Register(source, string(source), unexpected)
	}
	seen := map[media.Source]int{}
	res, err := SearchProgress(t.Context(), " song ", fn, func(update SearchUpdate) { seen[update.Source]++ })
	if err != nil || len(seen) != 11 || len(res.Additional) != 11 || !slices.Equal(res.Errors, []string{"catalog2", "catalog8"}) {
		t.Fatalf("updates %v errors %v: %v", seen, res.Errors, err)
	}
	for i, source := range fn.Sources() {
		if seen[source] != 1 || calls[i].Load() != 1 {
			t.Fatalf("%s count %d", source, seen[source])
		}
		if tracks := res.Additional[source].Tracks; i != 2 && i != 8 && (len(tracks) != 1 || tracks[0].Title != "song") {
			t.Fatalf("%s: %v", source, tracks)
		}
	}
	if _, err := fn.Retry(t.Context(), "song", "disabled"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := fn.Retry(t.Context(), "song", "catalog2"); err == nil || calls[2].Load() != 2 {
		t.Fatal("retry did not reach failed source")
	}
}

func TestCancelQueuedSearches(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var calls atomic.Int32
	fn := SearchFuncs{}
	for i := range 11 {
		fn.Register(media.Source(fmt.Sprint(i)), "", func(ctx context.Context, _ string) (media.SearchResults, error) {
			if calls.Add(1) == maxConcurrentSearches {
				cancel()
			}
			<-ctx.Done()
			return EmptyResults(), ctx.Err()
		})
	}
	_, err := SearchProgress(ctx, "song", fn, func(SearchUpdate) { t.Error("published canceled search") })
	if !errors.Is(err, context.Canceled) || calls.Load() != maxConcurrentSearches {
		t.Fatalf("calls %d: %v", calls.Load(), err)
	}
}

func TestSearchTimeoutReleasesQueuedSource(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fn := SearchFuncs{}
		for i := range maxConcurrentSearches {
			fn.Register(media.Source(fmt.Sprint(i)), "", func(ctx context.Context, _ string) (media.SearchResults, error) {
				<-ctx.Done()
				return EmptyResults(), ctx.Err()
			})
		}
		fn.Register("queued", "", func(ctx context.Context, _ string) (media.SearchResults, error) {
			return media.SearchResults{Tracks: []media.Track{{ID: "queued:1"}}}, ctx.Err()
		})
		start := time.Now()
		res, err := Search(t.Context(), "song", fn)
		if err != nil || len(res.Errors) != maxConcurrentSearches || len(res.Additional["queued"].Tracks) != 1 || time.Since(start) != sourceTimeout {
			t.Fatalf("queued search after %s: %v, %v", time.Since(start), res.Errors, err)
		}
	})
}
