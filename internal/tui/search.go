package tui

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
)

var errSourceDisabled = errors.New("source disabled")

type sourceStatus struct {
	source  media.Source
	loading bool
	count   int
	err     error
}

func (a *App) stopSearch() {
	if a.searchCancel == nil {
		return
	}
	a.searchCancel()
	a.searchCancel = nil
	a.searchID++
	a.searchPending = 0
	a.searchContext = nil
	for i := range a.searchSources {
		if a.searchSources[i].loading {
			a.searchSources[i].loading = false
			a.searchSources[i].err = context.Canceled
		}
	}
}

func (a *App) startSearch(ctx context.Context, query string) {
	a.cancelDrill()
	a.stopSearch()
	a.searchQuery = query
	a.searchRes = media.SearchResults{}
	a.searchSources = nil
	a.searchRecorded = false
	a.searchCursor, a.searchTop = 0, 0
	a.searchDrill = nil
	if query != "" {
		a.searchContext, a.searchCancel = context.WithCancel(ctx)
		a.runSearch(a.searchSource, true)
	}
}

func (a *App) ensureAvailSources() {
	if a.availSourcesLoaded || a.availSourcesLoading {
		return
	}
	a.availSourcesLoading = true
	go func() {
		sources := a.backend.SearchFuncs("").Sources()
		a.postAsync(func(a *App) {
			a.availSources = sources
			a.availSourcesLoaded = true
			a.availSourcesLoading = false
		})
	}()
}

func (a *App) cycleSearchSource(ctx context.Context, step int) {
	sources := a.backend.SearchFuncs("").Sources()
	a.availSources = sources
	a.availSourcesLoaded = true
	a.availSourcesLoading = false
	options := make([]media.Source, 0, len(sources)+1)
	options = append(options, "")
	options = append(options, sources...)
	idx := slices.Index(options, a.searchSource)
	if idx < 0 {
		idx = 0
	}
	next := (idx + step + len(options)) % len(options)
	a.searchSource = options[next]
	if a.searchQuery != "" {
		a.startSearch(ctx, a.searchQuery)
	}
}

func (a *App) selectSearchSource(ctx context.Context, source media.Source) {
	if source == "" {
		return
	}
	if a.searchSource == source {
		a.searchSource = ""
	} else {
		a.searchSource = source
	}
	if a.searchQuery != "" {
		a.startSearch(ctx, a.searchQuery)
	}
}

func (a *App) failedSource() media.Source {
	for _, status := range a.searchSources {
		if status.err != nil {
			return status.source
		}
	}
	return ""
}

func (a *App) retrySearch(ctx context.Context, source media.Source) {
	if source == "" || a.searchDrill != nil || a.drillCancel != nil {
		return
	}
	for i, status := range a.searchSources {
		if status.source == source && status.err != nil {
			a.searchSources[i] = sourceStatus{source: source, loading: true}
			if a.searchContext == nil {
				a.searchContext, a.searchCancel = context.WithCancel(ctx)
			}
			a.runSearch(source, false)
			return
		}
	}
}

func (a *App) runSearch(only media.Source, fresh bool) {
	request, id, query := a.searchContext, a.searchID, a.searchQuery
	a.searchPending++
	// Backpressure matters here: losing a completion would leave a source loading forever.
	post := func(fn func(*App)) {
		select {
		case a.asyncCh <- asyncMsg{fn: func(a *App) {
			if a.searchID == id {
				fn(a)
			}
		}}:
		case <-request.Done():
		}
	}
	go func() {
		fn := a.backend.SearchFuncs(only)
		if request.Err() != nil {
			return
		}
		if fresh {
			sources := fn.Sources()
			post(func(a *App) {
				if only == "" {
					a.availSources = sources
					a.availSourcesLoaded = true
					a.availSourcesLoading = false
				}
				if len(sources) == 0 && only != "" {
					a.searchSources = []sourceStatus{{source: only, err: errSourceDisabled}}
					return
				}
				for _, source := range sources {
					a.searchSources = append(a.searchSources, sourceStatus{source: source, loading: true})
				}
			})
		}
		sctx, stop := context.WithTimeout(request, 20*time.Second)
		defer stop()
		completed := make(map[media.Source]bool)
		_, err := catalog.SearchProgress(sctx, query, fn, func(update catalog.SearchUpdate) {
			completed[update.Source] = true
			post(func(a *App) { a.applySearchUpdate(update) })
		})
		post(func(a *App) {
			a.searchPending--
			// A failed provider can already be retrying while the original
			// request times out. Only finish sources still owned by this run.
			for i, status := range a.searchSources {
				if !status.loading || completed[status.source] || (only != "" && status.source != only) {
					continue
				}
				a.searchSources[i].loading = false
				a.searchSources[i].err = err
			}
			if err == nil && len(completed) > 0 {
				a.recordSearch()
			}
		})
	}()
}

func (a *App) recordSearch() {
	if !a.searchRecorded {
		a.backend.RecordSearch(a.searchQuery)
		a.searchRecorded = true
	}
}

func resultCount(res media.SearchResults) int {
	return len(res.Tracks) + len(res.Albums) + len(res.Artists) + len(res.Playlists)
}

func (a *App) applySearchUpdate(update catalog.SearchUpdate) {
	res := update.Results
	count := resultCount(res)
	for i, status := range a.searchSources {
		if status.source == update.Source && status.loading {
			a.searchSources[i] = sourceStatus{source: update.Source, count: count, err: update.Err}
			if update.Err != nil || count == 0 {
				return
			}
			// Append only: late responses must never reorder a row under the cursor.
			a.searchRes.Tracks = append(a.searchRes.Tracks, res.Tracks...)
			a.searchRes.Albums = append(a.searchRes.Albums, res.Albums...)
			a.searchRes.Artists = append(a.searchRes.Artists, res.Artists...)
			a.searchRes.Playlists = append(a.searchRes.Playlists, res.Playlists...)
			a.recordSearch()
			return
		}
	}
}
