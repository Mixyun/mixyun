package main

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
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
	key := "search:" + query
	cached, _ := s.loads[key].(*loaded[app.SearchResponse])
	if !s.collecting {
		if cached == nil {
			cached = &loaded[app.SearchResponse]{}
		}
		return cached, nil
	}
	if cached != nil && !cached.again {
		s.showing[key] = true
		if s.searchRun != nil && s.searchRun.result == cached {
			return cached, s.searchRun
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
	run := &interactiveSearch{query: query, location: s.router.Location(), ctx: ctx, cancel: cancel, failed: map[media.Source]error{}, retrying: map[media.Source]bool{}}
	accounts := s.accounts()
	run.partial.SpotifySignedIn = accounts.Spotify.SignedIn
	jellyfinReady := accounts.Jellyfin.SignedIn && accounts.Jellyfin.LibraryID != ""
	for _, source := range []media.Source{media.SourceYouTube, media.SourceSpotify, media.SourceJellyfin} {
		if s.sourceOn(source) && (source != media.SourceSpotify || run.partial.SpotifySignedIn) && (source != media.SourceJellyfin || jellyfinReady) {
			run.sources = append(run.sources, source)
		}
	}
	// A plugin source's search is issued once, by Catalog.SearchProgress,
	// together with the built-in services; the run only tracks it here so
	// its status shows while the answer is on its way.
	run.sources = append(run.sources, s.pluginSearchSources()...)
	s.searchRun = run
	run.result = fetch(s, key, func(parent context.Context) (app.SearchResponse, error) {
		request, stop := context.WithCancel(parent)
		defer stop()
		detach := context.AfterFunc(ctx, stop)
		defer detach()
		response, err := s.svc.Catalog.SearchProgress(request, query, func(update catalog.SearchUpdate) {
			s.update(func() {
				if s.searchRun == run {
					run.accept(update)
				}
			})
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

func (run *interactiveSearch) accept(update catalog.SearchUpdate) {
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
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, source := range run.sources {
		if !s.sourceOn(source) {
			continue
		}
		if _, _, plugin := media.ParsePluginSource(source); plugin && !s.pluginSourceOn(source) {
			continue
		}
		label := s.searchScopeSourceLabel(source)
		if err := run.failed[source]; err != nil {
			// TODO(mygo 1.0): .Gap(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(k.danger.Alpha(0.12).Over(k.bg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(tok.RadiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Row().Style(style.Align(style.Center), style.Gap(tok.Space3), style.Padding(tok.Space3), style.Background(k.danger.Alpha(0.12).Over(k.bg)), style.Radius(tok.RadiusSm)).Margin(0, 0, tok.Space2).
				Children(func() {
					// TODO(mygo 1.0): .FontSize(tok.TypeBody) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label+" · "+err.Error()).Style(style.Grow(1), style.MinWidth(0), style.FontSize(tok.TypeBody), style.TextColor(k.text))
					s.button("retry-search-"+string(source), locales.DownloadsRetry(), false).Style(style.NoShrink(true)).Disabled(!run.result.done).OnClick(func() {
						s.retrySearchSource(run, source)
					})
				})
			continue
		}
		if !slices.Contains(run.order, source) {
			if !run.result.done || run.retrying[source] {
				// TODO(mygo 1.0): .Gap(tok.Space2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .PaddingY(tok.Space1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Gap(tok.Space2), style.Padding(tok.Space1, 0, tok.Space1, 0), style.Align(style.Center)).Children(func() {
					ui.Spinner()
					// TODO(mygo 1.0): .FontSize(tok.TypeSmall) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label+" · "+locales.WidgetsLoading()).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted))
				})
			}
			continue
		}
		found := sourceResults(run.partial, source)
		total := len(found.Tracks) + len(found.Videos) + len(found.Artists) + len(found.Albums) + len(found.Playlists)
		// TODO(mygo 1.0): .FontSize(tok.TypeSmall) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingY(tok.Space1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label+" · "+count(total)).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted), style.Padding(tok.Space1, 0, tok.Space1, 0))
	}
}

func (s *shell) retrySearchSource(run *interactiveSearch, source media.Source) {
	delete(run.failed, source)
	run.retrying[source] = true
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
