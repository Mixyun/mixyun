// Package catalog provides MyGo-free multi-service search and suggestion
// merging shared between Mixyun's desktop app and mixyun-tui.
package catalog

import (
	"cmp"
	"context"
	"math"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// SearchResponse holds search results across every queried service.
type SearchResponse struct {
	YouTube         media.SearchResults `json:"youtube"`
	NetEase         media.SearchResults `json:"netease"`
	Spotify         media.SearchResults `json:"spotify"`
	Local           media.SearchResults `json:"local,omitempty"`
	Navidrome       media.SearchResults `json:"navidrome,omitempty"`
	SpotifySignedIn bool                `json:"spotifySignedIn"`
	Errors          []string            `json:"errors"`
}

// EmptyResults returns an initialized empty SearchResults struct.
func EmptyResults() media.SearchResults {
	return media.SearchResults{
		Tracks:    []media.Track{},
		Videos:    []media.Track{},
		Albums:    []media.Album{},
		Artists:   []media.Artist{},
		Playlists: []media.Playlist{},
	}
}

// SearchFuncs holds the per-service search callbacks invoked concurrently by Search.
// Nil callbacks are skipped.
type SearchFuncs struct {
	Settings        settings.Settings
	SpotifySignedIn bool
	NetEase         func(ctx context.Context, query string) (media.SearchResults, error)
	YouTube         func(ctx context.Context, query string) (media.SearchResults, error)
	Spotify         func(ctx context.Context, query string) (media.SearchResults, error)
	Local           func(query string) media.SearchResults
	Navidrome       func(ctx context.Context, query string) (media.SearchResults, error)
}

type SearchUpdate struct {
	Source  media.Source
	Results media.SearchResults
	Err     error
}

// Search queries enabled services concurrently and merges errors so partial
// results still return when at least one service succeeds.
func Search(ctx context.Context, query string, fn SearchFuncs) (SearchResponse, error) {
	return SearchProgress(ctx, query, fn, nil)
}

func SearchProgress(ctx context.Context, query string, fn SearchFuncs, publish func(SearchUpdate)) (SearchResponse, error) {
	query = strings.TrimSpace(query)
	res := SearchResponse{
		YouTube:         EmptyResults(),
		NetEase:         EmptyResults(),
		Spotify:         EmptyResults(),
		Local:           EmptyResults(),
		Navidrome:       EmptyResults(),
		SpotifySignedIn: fn.SpotifySignedIn,
		Errors:          []string{},
	}
	if query == "" {
		return res, nil
	}

	var neErr, ytErr, spErr, nErr error
	ne := fn.NetEase != nil && fn.Settings.SourceOn(settings.SourceNetEase)
	yt := fn.YouTube != nil && fn.Settings.SourceOn(settings.SourceYouTubeMusic)
	sp := fn.Spotify != nil && fn.SpotifySignedIn && fn.Settings.SourceOn(settings.SourceSpotify)
	nd := fn.Navidrome != nil
	loc := fn.Local != nil

	updates := make(chan SearchUpdate, 5)
	pending := 0
	start := func(enabled bool, source media.Source, search func(context.Context, string) (media.SearchResults, error)) {
		if !enabled {
			return
		}
		pending++
		go func() {
			results, err := search(ctx, query)
			if err != nil {
				results = EmptyResults()
			}
			updates <- SearchUpdate{Source: source, Results: results, Err: err}
		}()
	}
	start(ne, media.SourceNetEase, fn.NetEase)
	start(yt, media.SourceYouTube, fn.YouTube)
	start(sp, media.SourceSpotify, fn.Spotify)
	start(nd, media.SourceNavidrome, fn.Navidrome)
	start(loc, media.SourceFile, func(_ context.Context, query string) (media.SearchResults, error) { return fn.Local(query), nil })
	var canceled <-chan struct{}
	if publish != nil {
		canceled = ctx.Done()
	}
	for range pending {
		select {
		case <-canceled:
			return res, ctx.Err()
		case update := <-updates:
			if publish != nil && ctx.Err() != nil {
				return res, ctx.Err()
			}
			switch update.Source {
			case media.SourceNetEase:
				res.NetEase, neErr = update.Results, update.Err
			case media.SourceYouTube:
				res.YouTube, ytErr = update.Results, update.Err
			case media.SourceSpotify:
				res.Spotify, spErr = update.Results, update.Err
			case media.SourceNavidrome:
				res.Navidrome, nErr = update.Results, update.Err
			case media.SourceFile:
				res.Local = update.Results
			}
			if publish != nil {
				publish(update)
			}
		}
	}

	if neErr != nil {
		res.NetEase = EmptyResults()
		res.Errors = append(res.Errors, neErr.Error())
	}
	if ytErr != nil {
		res.YouTube = EmptyResults()
		res.Errors = append(res.Errors, ytErr.Error())
	}
	if spErr != nil {
		res.Spotify = EmptyResults()
		res.Errors = append(res.Errors, spErr.Error())
	}
	if nErr != nil {
		res.Navidrome = EmptyResults()
		res.Errors = append(res.Errors, nErr.Error())
	}

	// Local files succeed without error; if online services all failed and there
	// are no local results, report the first online error.
	allOnlineFailed := (neErr != nil || !ne) && (ytErr != nil || !yt) && (spErr != nil || !sp) && (nErr != nil || !nd)
	hasLocal := len(res.Local.Tracks) > 0 || len(res.Local.Albums) > 0 || len(res.Local.Artists) > 0
	if err := cmp.Or(neErr, ytErr, spErr, nErr); err != nil && allOnlineFailed && !hasLocal {
		return res, err
	}
	return res, nil
}

// MergeSuggestions interleaves suggestions across services, deduplicating
// search strings case-insensitively.
func MergeSuggestions(lists ...media.Suggestions) media.Suggestions {
	var searches [][]string
	var items [][]media.Item
	for _, l := range lists {
		searches, items = append(searches, l.Searches), append(items, l.Items)
	}
	out := media.Suggestions{
		Searches: []string{},
		Items:    Interleave(math.MaxInt, items...),
	}
	seen := map[string]bool{}
	for _, v := range Interleave(math.MaxInt, searches...) {
		if k := strings.ToLower(strings.TrimSpace(v)); k != "" && !seen[k] {
			seen[k] = true
			out.Searches = append(out.Searches, v)
		}
	}
	return out
}

// Interleave takes elements round-robin from lists up to limit items.
func Interleave[T any](limit int, lists ...[]T) []T {
	out := make([]T, 0)
	for i := 0; len(out) < limit; i++ {
		any := false
		for _, list := range lists {
			if i < len(list) {
				out = append(out, list[i])
				any = true
				if len(out) >= limit {
					break
				}
			}
		}
		if !any {
			break
		}
	}
	return out
}
