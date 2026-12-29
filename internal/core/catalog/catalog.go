// Package catalog provides MyGo-free multi-service search and suggestion
// merging shared between Mixyun's desktop app and mixyun-tui.
package catalog

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// SearchResponse holds search results across every queried service.
type SearchResponse struct {
	Additional      map[media.Source]media.SearchResults `json:"additional,omitempty"`
	YouTube         media.SearchResults                  `json:"youtube"`
	Spotify         media.SearchResults                  `json:"spotify"`
	Local           media.SearchResults                  `json:"local,omitempty"`
	Navidrome       media.SearchResults                  `json:"navidrome,omitempty"`
	SpotifySignedIn bool                                 `json:"spotifySignedIn"`
	Errors          []string                             `json:"errors"`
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

// Keep the original five-way parallelism. Give queued sources a chance
// to run within the terminal's 20 s overall search deadline.
const maxConcurrentSearches = 5
const sourceTimeout = 6 * time.Second

type SearchFunc func(context.Context, string) (media.SearchResults, error)

// SearchFuncs keeps enabled callbacks in registration order, also the priority
// for reporting errors when all services fail.
type SearchFuncs struct {
	Settings        settings.Settings
	SpotifySignedIn bool
	// Error is why sources couldn't be listed or prepared as a whole, when
	// no per-source provider can carry the failure.
	Error     error
	providers []provider
}

type provider struct {
	source media.Source
	search SearchFunc
}

// Register binds a client's search capability after the caller has checked
// any required server connection. Spotify also requires a signed-in user.
func (fn *SearchFuncs) Register(source media.Source, search SearchFunc) {
	if !source.Info().Search || !fn.Settings.MediaOn(source) {
		return
	}
	if source == media.SourceSpotify && !fn.SpotifySignedIn {
		return
	}
	fn.register(source, search)
}

func (fn *SearchFuncs) register(source media.Source, search SearchFunc) {
	if search == nil {
		return
	}
	if fn.lookup(source) == nil {
		fn.providers = append(fn.providers, provider{source, search})
	}
}

// RegisterDirect binds a search callback without consulting the current
// process's media registry, for proxy backends such as remote TUI.
func (fn *SearchFuncs) RegisterDirect(source media.Source, search SearchFunc) {
	fn.register(source, search)
}

func (fn SearchFuncs) lookup(source media.Source) SearchFunc {
	for _, p := range fn.providers {
		if p.source == source {
			return p.search
		}
	}
	return nil
}

func (fn SearchFuncs) Sources() []media.Source {
	sources := make([]media.Source, 0, len(fn.providers))
	for _, p := range fn.providers {
		sources = append(sources, p.source)
	}
	return sources
}

func (search SearchFunc) run(ctx context.Context, query string) (media.SearchResults, error) {
	request, cancel := context.WithTimeout(ctx, sourceTimeout)
	defer cancel()
	if err := request.Err(); err != nil {
		return EmptyResults(), err
	}
	results, err := search(request, query)
	if err == nil {
		err = request.Err()
	}
	if err != nil {
		return EmptyResults(), err
	}
	return results, nil
}

func (fn SearchFuncs) Retry(ctx context.Context, query string, source media.Source) (media.SearchResults, error) {
	if err := ctx.Err(); err != nil {
		return EmptyResults(), err
	}
	if search := fn.lookup(source); search != nil {
		return search.run(ctx, query)
	}
	return EmptyResults(), context.Canceled
}

type SearchUpdate struct {
	Source  media.Source
	Results media.SearchResults
	Err     error
}

// NextPage gives an explicit continuation the same deadline and cancellation
// checks as the initial request. It does not repeat the multi-source search.
func NextPage(ctx context.Context, previous media.SearchResults) (media.SearchResults, error) {
	if previous.NextTracks == nil {
		return EmptyResults(), nil
	}
	read := SearchFunc(func(ctx context.Context, _ string) (media.SearchResults, error) { return previous.NextTracks(ctx) })
	return read.run(ctx, "")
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
		Spotify:         EmptyResults(),
		Local:           EmptyResults(),
		Navidrome:       EmptyResults(),
		SpotifySignedIn: fn.SpotifySignedIn,
		Errors:          []string{},
	}
	if query == "" {
		return res, nil
	}

	// Every worker can finish sending after the caller cancels, including
	// callbacks that don't observe the request context themselves.
	updates := make(chan SearchUpdate, len(fn.providers))
	jobs := make(chan provider, len(fn.providers))
	for _, p := range fn.providers {
		jobs <- p
	}
	close(jobs)
	for range min(maxConcurrentSearches, len(fn.providers)) {
		go func() {
			for p := range jobs {
				if publish != nil && ctx.Err() != nil {
					return
				}
				results, err := p.search.run(ctx, query)
				updates <- SearchUpdate{Source: p.source, Results: results, Err: err}
			}
		}()
	}
	var canceled <-chan struct{}
	if publish != nil {
		canceled = ctx.Done()
	}
	failures := make(map[media.Source]error)
	onlineSucceeded := false
	for range fn.providers {
		select {
		case <-canceled:
			return res, ctx.Err()
		case update := <-updates:
			if publish != nil && ctx.Err() != nil {
				return res, ctx.Err()
			}
			res.setResults(update.Source, update.Results)
			if update.Err != nil {
				failures[update.Source] = update.Err
			} else if update.Source != media.SourceFile {
				onlineSucceeded = true
			}
			if publish != nil {
				publish(update)
			}
		}
	}
	var first error
	for _, p := range fn.providers {
		if err := failures[p.source]; err != nil {
			if first == nil {
				first = err
			}
			res.Errors = append(res.Errors, err.Error())
		}
	}
	hasLocal := len(res.Local.Tracks) > 0 || len(res.Local.Albums) > 0 || len(res.Local.Artists) > 0
	if !onlineSucceeded && !hasLocal {
		return res, first
	}
	return res, nil
}

// Keep the existing JSON fields for clients that consume a complete response.
func (res *SearchResponse) setResults(source media.Source, results media.SearchResults) {
	switch source {
	case media.SourceYouTube:
		res.YouTube = results
	case media.SourceSpotify:
		res.Spotify = results
	case media.SourceNavidrome:
		res.Navidrome = results
	case media.SourceFile:
		res.Local = results
	default:
		if res.Additional == nil {
			res.Additional = make(map[media.Source]media.SearchResults)
		}
		res.Additional[source] = results
	}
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

// Only narrows a search to one registered source. An empty source means all.
func (fn SearchFuncs) Only(source media.Source) SearchFuncs {
	if source != "" {
		search := fn.lookup(source)
		fn.providers = nil
		fn.register(source, search)
	}
	return fn
}

// Without omits a failed source from a search for alternatives.
func (fn SearchFuncs) Without(source media.Source) SearchFuncs {
	providers := fn.providers
	fn.providers = nil
	for _, p := range providers {
		if p.source != source {
			fn.providers = append(fn.providers, p)
		}
	}
	return fn
}
