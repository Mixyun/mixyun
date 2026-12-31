package main

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/core/catalog"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

type interactiveSearch struct {
	query, location string
	ctx             context.Context
	cancel          context.CancelFunc
	partial         app.SearchResponse
	sources, order  []media.Source
	failed          map[media.Source]error
	retrying        map[media.Source]bool
	result          *loaded[app.SearchResponse]
	activePlay      searchPlayTarget
	pages           map[media.Source]searchPageState
	// rev wakes the search page's retained results subtree as progressive
	// updates arrive directly on the run.
	rev ui.Signal[uint64]
	// pressing counts pointers held on a result, whose rev changes wait
	// until they lift, so a press stays on its button as results arrive.
	pressing     int
	pendingTouch bool
}

type searchPlayTarget struct {
	trackID string
	index   int
	pivot   string
}

func (target searchPlayTarget) keepPosition(tracks []media.Track, pivot string) {
	if target.trackID == "" || target.pivot != pivot || target.index >= len(tracks) {
		return
	}
	if tracks[target.index].ID == target.trackID {
		return
	}
	index := slices.IndexFunc(tracks, func(track media.Track) bool { return track.ID == target.trackID })
	if index < 0 {
		return
	}
	track := tracks[index]
	if index > target.index {
		copy(tracks[target.index+1:index+1], tracks[target.index:index])
	} else {
		copy(tracks[index:target.index], tracks[index+1:target.index+1])
	}
	tracks[target.index] = track
}

func (s *shell) stopSearch() {
	run := s.searchRun
	if run == nil {
		return
	}
	run.cancel()
	key := "search:" + run.query
	if s.loads[key] == run.result && (!run.result.done || len(run.failed) > 0 || len(run.retrying) > 0 || run.result.refreshing) {
		s.forget(key)
	}
	s.searchRun = nil
}

func (s *shell) searchResults(query string) (*loaded[app.SearchResponse], *interactiveSearch) {
	if !s.collecting {
		// A page sliding away may still render its last results.
		cached, _ := s.loads["search:"+query].(*loaded[app.SearchResponse])
		if cached == nil {
			cached = &loaded[app.SearchResponse]{}
		}
		return cached, nil
	}
	return s.startSearch(query, false)
}

// The page and the artist picker share a search run and its cache. A picker
// previews text as it changes, so partial names stay out of recent searches.
func (s *shell) startSearch(query string, preview bool) (*loaded[app.SearchResponse], *interactiveSearch) {
	key := "search:" + query
	cached, _ := s.loads[key].(*loaded[app.SearchResponse])
	if cached != nil && !cached.again {
		if !preview && cached.done && cached.err == nil {
			s.svc.Catalog.CommitSearch(query, &cached.value)
		}
		s.loadClock++
		cached.used = s.loadClock
		if s.collecting {
			s.showing[key] = true
		}
		if s.searchRun != nil && s.searchRun.result == cached {
			return cached, s.searchRun
		}
		// A cached first page can be continued without repeating the search.
		for _, results := range cached.value.Additional {
			if results.NextTracks != nil {
				s.stopSearch()
				ctx, cancel := context.WithCancel(context.Background())
				s.searchRun = &interactiveSearch{
					query: query, location: ui.Untrack(s.router.Location), ctx: ctx, cancel: cancel, result: cached,
				}
				return cached, s.searchRun
			}
		}
		return cached, nil
	}
	if cached != nil && s.searchRun != nil && s.searchRun.result == cached {
		s.searchRun.cancel()
		s.searchRun = nil
	} else {
		s.stopSearch()
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &interactiveSearch{query: query, location: ui.Untrack(s.router.Location), ctx: ctx, cancel: cancel, failed: map[media.Source]error{}, retrying: map[media.Source]bool{}}
	accounts := s.accounts()
	run.partial.SpotifySignedIn = accounts.Spotify.SignedIn
	jellyfinReady := accounts.Jellyfin.SignedIn && accounts.Jellyfin.LibraryID != ""
	for _, source := range []media.Source{media.SourceYouTube, media.SourceSpotify, media.SourceJellyfin, media.SourceNavidrome} {
		if s.sourceOn(source) && (source != media.SourceSpotify || run.partial.SpotifySignedIn) && (source != media.SourceJellyfin || jellyfinReady) && (source != media.SourceNavidrome || accounts.Navidrome.SignedIn) {
			run.sources = append(run.sources, source)
		}
	}
	// A plugin source's search is issued once by the catalog,
	// together with the built-in services; the run only tracks it here so
	// its status shows while the answer is on its way.
	run.sources = append(run.sources, s.pluginSearchSources()...)
	s.searchRun = run
	run.result = fetch(s, key, func(parent context.Context) (app.SearchResponse, error) {
		request, stop := context.WithCancel(parent)
		defer stop()
		detach := context.AfterFunc(ctx, stop)
		defer detach()
		search := s.svc.Catalog.SearchProgress
		if preview {
			search = s.svc.Catalog.SearchPreview
		}
		response, err := search(request, query, func(update catalog.SearchUpdate) {
			s.updateWith(func() {
				if s.searchRun == run {
					run.accept(update)
				}
			}, func() bool { return !preview && s.searchRun == run })
		})
		if request.Err() == context.DeadlineExceeded {
			s.update(func() {
				if s.searchRun != run {
					return
				}
				for _, source := range run.sources {
					if !slices.Contains(run.order, source) && run.failed[source] == nil {
						run.failed[source] = context.DeadlineExceeded
					}
				}
			})
		}
		return response, err
	})
	return run.result, run
}

func (run *interactiveSearch) touch() {
	if run.pressing > 0 {
		run.pendingTouch = true
		return
	}
	run.rev.Set(run.rev.Peek() + 1)
}

func (run *interactiveSearch) press(down bool) {
	if down {
		run.pressing++
		return
	}
	if run.pressing > 0 {
		run.pressing--
	}
	if run.pressing == 0 && run.pendingTouch {
		run.pendingTouch = false
		c := ui.Current()
		c.Post(run.touch)
	}
}

func (run *interactiveSearch) accept(update catalog.SearchUpdate) {
	defer run.touch()
	if !slices.Contains(run.sources, update.Source) {
		run.sources = append(run.sources, update.Source)
	}
	if update.Err != nil {
		run.failed[update.Source] = update.Err
		return
	}
	delete(run.failed, update.Source)
	if !slices.Contains(run.order, update.Source) {
		run.order = append(run.order, update.Source)
	}
	switch update.Source {
	case media.SourceSpotify:
		run.partial.Spotify = update.Results
		run.partial.SpotifySignedIn = true
	case media.SourceYouTube:
		run.partial.YouTube = update.Results
	default:
		if run.partial.Additional == nil {
			run.partial.Additional = make(map[media.Source]media.SearchResults)
		}
		run.partial.Additional[update.Source] = update.Results
	}
	run.partial.Aggregated = aggregateSearchResponse(run.partial)
}

func sourceResults(response app.SearchResponse, source media.Source) media.SearchResults {
	switch source {
	case media.SourceSpotify:
		return response.Spotify
	case media.SourceYouTube:
		return response.YouTube
	default:
		return response.Additional[source]
	}
}

func (run *interactiveSearch) ordered(response app.SearchResponse) media.SearchResults {
	var merged media.SearchResults
	for _, source := range run.order {
		found := sourceResults(response, source)
		merged.Tracks = append(merged.Tracks, found.Tracks...)
		merged.Videos = append(merged.Videos, found.Videos...)
		merged.Albums = append(merged.Albums, found.Albums...)
		merged.Artists = append(merged.Artists, found.Artists...)
		merged.Playlists = append(merged.Playlists, found.Playlists...)
	}
	return merged
}

func (s *shell) searchStatus(run *interactiveSearch) {
	k := &s.lk
	tok := k.tokens()
	for _, source := range run.sources {
		if !s.sourceOn(source) {
			continue
		}
		if _, _, plugin := media.ParsePluginSource(source); plugin && !s.pluginSourceOn(source) {
			continue
		}
		label := s.searchScopeSourceLabel(source)
		if err := run.failed[source]; err != nil {
			ui.Row().Style(style.Align(style.Center), style.Gap(tok.Space3), style.Padding(tok.Space3), style.Background(k.danger.Alpha(0.12).Over(k.bg)), style.Radius(tok.RadiusSm), style.Margin(0, 0, tok.Space2)).
				Children(func() {
					ui.Text(label+" · "+err.Error()).Style(style.Grow(1), style.MinWidth(0), style.FontSize(tok.TypeBody), style.TextColor(k.text))
					s.button("retry-search-"+string(source), locales.DownloadsRetry(), false).Style(style.NoShrink(true)).Disabled(!run.result.done).OnClick(func() {
						s.retrySearchSource(run, source)
					})
				})
			continue
		}
		if !slices.Contains(run.order, source) {
			if !run.result.done || run.retrying[source] {
				ui.Row().Style(style.Gap(tok.Space2), style.Padding(tok.Space1, 0, tok.Space1, 0), style.Align(style.Center)).Children(func() {
					ui.Spinner()
					ui.Text(label+" · "+locales.WidgetsLoading()).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted))
				})
			}
			continue
		}
		found := sourceResults(run.partial, source)
		total := len(found.Tracks) + len(found.Videos) + len(found.Artists) + len(found.Albums) + len(found.Playlists)
		ui.Text(label+" · "+count(total)).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted), style.Padding(tok.Space1, 0, tok.Space1, 0))
	}
}

func (s *shell) retrySearchSource(run *interactiveSearch, source media.Source) {
	delete(run.failed, source)
	run.retrying[source] = true
	run.touch()
	go func() {
		ctx, cancel := context.WithTimeout(run.ctx, time.Minute)
		defer cancel()
		results, err := s.svc.Catalog.RetrySource(ctx, run.query, source)
		s.update(func() {
			if s.searchRun != run {
				return
			}
			delete(run.retrying, source)
			run.accept(catalog.SearchUpdate{Source: source, Results: results, Err: err})
			if err == nil {
				run.result.value = run.partial
				run.result.err = nil
			}
		})
	}()
}
