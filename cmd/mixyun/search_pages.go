package main

import (
	"errors"
	"maps"
	"slices"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

type searchPageState struct{ loading, failed, stale bool }

// Show one control per source in Songs. A page failure leaves both the
// original results and that source's continuation in place for a retry.
func (s *shell) moreSearchSongs(run *interactiveSearch) {
	if run == nil || !run.result.done || run.result.pending || run.result.refreshing || run.result.err != nil {
		return
	}
	for i, info := range s.pluginSearchSourceInfos() {
		if s.searchScope != allScope && s.searchScope != pluginScopeBase+i {
			continue
		}
		source := info.Source
		if run.result.value.Additional[source].NextTracks == nil || !s.pluginSourceOn(source) {
			continue
		}
		state := run.pages[source]
		label := locales.SearchMoreSongs(info.Name)
		if state.failed {
			label = locales.SearchMoreRetry(info.Name)
		}
		if state.stale {
			label = locales.SearchMoreRefresh(info.Name)
		}
		if state.loading {
			label = info.Name + " · " + locales.WidgetsLoading()
		}
		s.button("search-more-"+string(source), label, false).Disabled(state.loading).OnClick(func() { s.loadMoreSongs(run, source) })
	}
}

func (s *shell) loadMoreSongs(run *interactiveSearch, source media.Source) {
	if s.searchRun != run || run.result.pending || run.pages[source].loading || !s.pluginSourceOn(source) {
		return
	}
	if run.pages[source].stale {
		s.refetch("search:" + run.query)
		return
	}
	previous := run.result.value.Additional[source]
	if previous.NextTracks == nil {
		return
	}
	if run.pages == nil {
		run.pages = make(map[media.Source]searchPageState)
	}
	ask := run.result.asks
	run.pages[source] = searchPageState{loading: true}
	run.touch()
	go func() {
		page, err := catalog.NextPage(run.ctx, previous)
		s.update(func() {
			if s.searchRun != run || run.ctx.Err() != nil || s.loads["search:"+run.query] != run.result {
				return
			}
			defer run.touch()
			delete(run.pages, source)
			if run.result.asks != ask || !s.pluginSourceOn(source) {
				return
			}
			if err != nil {
				run.pages[source] = searchPageState{failed: true, stale: errors.Is(err, pluginsources.ErrAccountChanged)}
				return
			}
			// Read the latest response here: another source may have completed
			// while this page was in flight. Keep existing row IDs and ordering.
			result := run.result.value
			result.Additional = maps.Clone(result.Additional)
			result.Additional[source] = appendSearchSongs(previous, page)
			result.Aggregated = aggregateSearchResponse(result)
			run.result.value = result
			run.partial = result
		})
	}()
}

func appendSearchSongs(previous, page media.SearchResults) media.SearchResults {
	seen := make(map[string]bool, len(previous.Tracks))
	for _, t := range previous.Tracks {
		seen[t.ID] = true
	}
	size := len(previous.Tracks)
	previous.Tracks = slices.Clip(previous.Tracks)
	for _, t := range page.Tracks {
		if !seen[t.ID] {
			previous.Tracks = append(previous.Tracks, t)
			seen[t.ID] = true
		}
	}
	previous.NextTracks = nil
	if len(previous.Tracks) > size {
		previous.NextTracks = page.NextTracks
	}
	return previous
}
