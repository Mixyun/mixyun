package main

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

var searchPivots = []string{"all", "songs", "videos", "albums", "artists", "playlists", "podcasts"}

// searchPivotLabels are the names of searchPivots, in the language the app
// shows.
func searchPivotLabels() []string {
	return []string{
		locales.SearchPivotAll(), locales.SearchPivotSongs(), locales.SearchPivotVideos(), locales.SearchPivotAlbums(),
		locales.SearchPivotArtists(), locales.SearchPivotPlaylists(), locales.SearchPivotPodcasts(),
	}
}

// Scopes of the search, by their index in searchScopeLabels.
const (
	allScope = iota
	spotifyScope
	youtubeMusicScope
	// youtubeScope is YouTube's own search: the website's videos, which
	// YouTube Music doesn't list.
	youtubeScope
	jellyfinScope
	// Plugin scopes follow the built-in services and YouTube videos.
	pluginScopeBase
)

// searchScopeLabels follows the order of scopeSources after All.
func searchScopeLabels() []string {
	return []string{locales.SearchScopeAll(), "Spotify", "YouTube Music", "YouTube", "Jellyfin"}
}

// scopeSources are the sources of the scopes past allScope, in their
// order.
var scopeSources = []string{settings.SourceSpotify, settings.SourceYouTubeMusic, settings.SourceYouTube, settings.SourceJellyfin}

// searchScopes are the scopes the search offers, of the services on: All,
// then each of theirs, or, with one service on, that one's alone.
func (s *shell) searchScopes() []int {
	var on []int
	accounts := s.accounts()
	for i, src := range scopeSources {
		if !s.set.SourceOn(src) {
			continue
		}
		if src == settings.SourceJellyfin && (!accounts.Jellyfin.SignedIn || accounts.Jellyfin.LibraryID == "") {
			continue
		}
		on = append(on, allScope+1+i)
	}
	for i := range s.pluginSearchSources() {
		on = append(on, pluginScopeBase+i)
	}
	switch {
	case len(on) == 1 && on[0] == youtubeScope:
		return on
	case len(on) < 2:
		return []int{allScope}
	}
	return append([]int{allScope}, on...)
}

// ofSourcesOn is r without what the services turned off found, which
// a search made before they were turned off holds.
func (s *shell) ofSourcesOn(r app.SearchResponse) app.SearchResponse {
	if !s.sourceOn(media.SourceSpotify) {
		r.Spotify = media.SearchResults{}
	}
	if !s.sourceOn(media.SourceYouTube) {
		r.YouTube = media.SearchResults{}
	}
	if r.Additional == nil {
		return r
	}
	clone := false
	for source := range r.Additional {
		if _, _, plugin := media.ParsePluginSource(source); plugin && !s.pluginSourceOn(source) {
			clone = true
			break
		}
	}
	if !clone && !s.sourceOn(media.SourceJellyfin) {
		clone = true
	}
	if clone {
		r.Additional = maps.Clone(r.Additional)
		if !s.sourceOn(media.SourceJellyfin) {
			delete(r.Additional, media.SourceJellyfin)
		}
		for source := range r.Additional {
			if _, _, plugin := media.ParsePluginSource(source); plugin && !s.pluginSourceOn(source) {
				delete(r.Additional, source)
			}
		}
	}
	if len(r.Aggregated) > 0 {
		r.Aggregated = s.filterAggregatedSources(r.Aggregated)
	}
	return r
}

// interleave alternates the items of lists, so each service leads in turn,
// the first list's first.
func interleave[T any](lists ...[]T) []T {
	n, longest := 0, 0
	for _, l := range lists {
		n, longest = n+len(l), max(longest, len(l))
	}
	out := make([]T, 0, n)
	for i := range longest {
		for _, l := range lists {
			if i < len(l) {
				out = append(out, l[i])
			}
		}
	}
	return out
}

// mergeResults are the results of the services of scope: 0 all, 1 Spotify,
// 2 YouTube Music. YouTube's own search is asked apart, by youtubeResults.
func mergeResults(r app.SearchResponse, scope int, pluginSources ...media.Source) media.SearchResults {
	switch scope {
	case jellyfinScope:
		return r.Additional[media.SourceJellyfin]
	case spotifyScope:
		return r.Spotify
	case youtubeMusicScope:
		return r.YouTube
	}
	if source, ok := pluginScopeSource(scope, pluginSources); ok {
		return r.Additional[source]
	}
	tracks := [][]media.Track{r.Spotify.Tracks, r.YouTube.Tracks,
		r.Additional[media.SourceJellyfin].Tracks}
	videos := [][]media.Track{r.Spotify.Videos, r.YouTube.Videos}
	albums := [][]media.Album{r.Spotify.Albums, r.YouTube.Albums}
	artists := [][]media.Artist{r.Spotify.Artists, r.YouTube.Artists}
	playlists := [][]media.Playlist{r.Spotify.Playlists, r.YouTube.Playlists}
	for _, source := range pluginSources {
		found := r.Additional[source]
		tracks = append(tracks, found.Tracks)
		videos = append(videos, found.Videos)
		albums = append(albums, found.Albums)
		artists = append(artists, found.Artists)
		playlists = append(playlists, found.Playlists)
	}
	return media.SearchResults{
		Tracks:    interleave(tracks...),
		Videos:    interleave(videos...),
		Albums:    interleave(albums...),
		Artists:   interleave(artists...),
		Playlists: interleave(playlists...),
	}
}

// searchPage searches both services at once, with the query as the page's
// word; with nothing to search, it shows the recent searches.
func (s *shell) searchPage(q string) {
	c := ui.Current()
	q = strings.TrimSpace(q)
	k := &s.lk
	s.pageScroll(func() {
		if q == "" {
			s.recentSearches()
			return
		}
		res, run := s.searchResults(q)
		if run != nil && (res.refreshing || (res.done && len(run.order) == 0 && len(run.failed) == 0 && len(run.retrying) == 0)) {
			run = nil
		}
		found := s.ofSourcesOn(res.value)
		if run != nil && (!res.done || res.err != nil) {
			found = s.ofSourcesOn(run.partial)
		}
		scopes := s.searchScopes()
		if !slices.Contains(scopes, s.searchScope) {
			s.searchScope = scopes[0]
		}
		var counts []int
		var nasTracks []media.Track
		if s.searchScope == allScope {
			nasTracks = s.nasMatches(q)
		}
		if !s.phone.on && (res.done || run != nil) && res.err == nil && s.searchScope != youtubeScope {
			r := s.shownResults(mergeResults(found, s.searchScope, s.pluginSearchSources()...))
			// An album counts once, however many versions it has.
			albums := len(s.albumGroups("album", r.Albums))
			songsCount := len(r.Tracks)
			if s.searchScope == allScope && len(found.Aggregated) > 0 {
				songsCount = len(s.searchSongGroups(found, r))
			}
			counts = []int{-1, songsCount + len(nasTracks), len(r.Videos), albums, len(r.Artists), len(r.Playlists), s.podcastCount(q)}
		}
		// YouTube's own search lists videos only, so it has no pivots.
		pivots, pivotSel := searchPivotLabels(), &s.searchPivot
		if !s.set.SourceOn(settings.SourcePodcasts) {
			// Podcasts, turned off, lose their pivot, the last.
			pivots = pivots[:len(pivots)-1]
			s.searchPivot = min(s.searchPivot, len(pivots)-1)
			if counts != nil {
				counts = counts[:len(pivots)]
			}
		}
		if s.searchScope == youtubeScope {
			pivots, pivotSel = nil, nil
		}
		if !s.phone.on {
			s.pageHeaderCounts(q, pivots, counts, pivotSel)
		}
		order := s.searchFilters(q, scopes, pivots)
		if s.searchScope == youtubeScope {
			s.youtubeResults(q, order)
			return
		}
		if s.searchScope == allScope && s.sourceOn(media.SourceFile) {
			s.computerResults(q, searchPivots[s.searchPivot])
		}
		if len(nasTracks) > 0 && s.searchPivot <= 1 {
			if s.searchPivot == 0 {
				nasTracks = nasTracks[:min(5, len(nasTracks))]
			}
			s.sectionTitle(locales.AccountSettingsNasTitle())
			s.trackList("nas-results", nasTracks, trackListOptions{art: true, album: true})
		}
		switch {
		case run != nil:
			defer s.searchStatus(run)
			if len(run.order) == 0 {
				return
			}
		case !res.done:
			s.loading()
			return
		case res.err != nil:
			s.problem(res.err, func() { s.forget("search:" + q) })
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !found.SpotifySignedIn && s.sourceOn(media.SourceSpotify) && (s.searchScope == allScope || s.searchScope == spotifyScope) {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.RichText(func() {
				s.linkOf(locales.SearchSignInSpotify(), "/settings/accounts")
				ui.Text(locales.SearchSignInTail())
			}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 16)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(found.Errors) > 0 && run == nil {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(strings.Join(found.Errors, " · ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger)).Margin(0, 0, 16)
		}
		r := s.shownResults(mergeResults(found, s.searchScope, s.pluginSearchSources()...))
		if run != nil && s.searchScope == allScope {
			r = s.shownResults(run.ordered(found))
		}
		if order == sortMostPlayed {
			r = playedResults(found, s.searchScope, s.shownResults, s.pluginSearchSources()...)
			// Spotify's songs have no counts either, signed in or not.
			if s.searchScope == allScope {
				s.sortNote()
			}
		}
		pivot := searchPivots[s.searchPivot]
		var target searchPlayTarget
		if run != nil {
			target, run.activePlay = run.activePlay, searchPlayTarget{}
		}
		sectionGap := k.tokens().Space6
		if s.phone.on {
			sectionGap = 24
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if pivot == "all" || pivot == "songs" {
			all := r.Tracks
			tracks := all
			var activePlay *searchPlayTarget
			if run != nil && order == sortMostPlayed && s.searchScope == allScope {
				activePlay = &run.activePlay
			}
			useGroups := s.searchScope == allScope && len(found.Aggregated) > 0
			var groups []searchSongGroup
			if useGroups {
				s.searchGroups.prepare(q, order)
				groups = s.searchSongGroups(found, r)
				if activePlay != nil {
					target.keepGroupPosition(groups, pivot)
				}
				if pivot == "all" {
					s.sectionTitle(locales.SearchSongs())
					groups = groups[:min(len(groups), 10)]
				}
				tracks = s.primaryTracks(groups, order)
			} else {
				if activePlay != nil {
					target.keepPosition(tracks, pivot)
				}
				if pivot == "all" {
					s.sectionTitle(locales.SearchSongs())
					tracks = tracks[:min(len(tracks), 10)]
				}
			}
			o := trackListOptions{art: true, album: true, plays: true, empty: locales.SearchNoSongs(), activePlay: activePlay}
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Column().Key("search-songs-section").Margin(0, 0, sectionGap).Children(func() {
				if useGroups {
					s.searchGroupList("results", groups, tracks, order, o)
				} else {
					s.trackList("results", tracks, o)
				}
			})
			if activePlay != nil && target.trackID != "" && target != *activePlay {
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				c.Invalidate()
			}
		}
		// Videos are YouTube's own, as DJ sets and live recordings, which
		// aren't songs of YouTube Music's catalog: All shows the first few,
		// and the Videos pivot every one.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if (pivot == "all" && len(r.Videos) > 0) || pivot == "videos" {
			videos := r.Videos
			if pivot == "all" {
				s.sectionTitle(locales.SearchVideos())
				videos = videos[:min(len(videos), 5)]
			}
			empty := locales.SearchNoVideos()
			if s.searchScope == spotifyScope {
				empty = locales.SearchOnlyYouTubeVideos()
			}
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Column().Key("search-videos-section").Margin(0, 0, sectionGap).Children(func() {
				s.trackList("video-results", videos, trackListOptions{art: true, plays: true, empty: empty})
			})
		}
		if res.done && !res.refreshing && run == nil && len(found.Errors) == 0 {
			if pivot == "albums" && len(r.Albums) == 0 || pivot == "artists" && len(r.Artists) == 0 ||
				pivot == "playlists" && len(r.Playlists) == 0 && !(s.searchScope == spotifyScope && found.SpotifySignedIn) {
				s.emptyLine(locales.HomeNothingYet())
				return
			}
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch pivot {
		case "all":
			if len(r.Artists) > 0 {
				s.shelf("artists", locales.SearchArtists(), func() {
					for i, a := range r.Artists {
						s.artistTile("artist-"+count(i), a)
					}
				})
			}
			if len(r.Albums) > 0 {
				s.shelf("albums", locales.SearchAlbums(), func() { s.albumTiles("album", r.Albums) })
			}
			if len(r.Playlists) > 0 {
				s.shelf("playlists", locales.SearchPlaylists(), func() {
					for i, p := range r.Playlists {
						s.playlistTile("playlist-"+count(i), p)
					}
				})
			}
		case "albums":
			s.tileWrap(func() {
				if s.searchSort.albums == sortNewest {
					s.newestAlbumTiles("album", r.Albums)
					return
				}
				s.albumTiles("album", r.Albums)
			})
		case "artists":
			s.tileWrap(func() {
				for i, a := range r.Artists {
					s.artistTile("artist-"+count(i), a)
				}
			})
		case "playlists":
			// Spotify's search lists the playlists of others too, whose
			// tracks it shows apps none of: they're left out (#530).
			if s.searchScope == spotifyScope && found.SpotifySignedIn {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Text(locales.SearchSpotifyPlaylists()).
					Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 16)
			}
			s.tileWrap(func() {
				for i, p := range r.Playlists {
					s.playlistTile("playlist-"+count(i), p)
				}
			})
		case "podcasts":
			s.podcastSearch(q)
		}
	})
}

func (s *shell) searchFilters(q string, scopes []int, pivots []string) string {
	c := ui.Current()
	order := sortBestMatch
	row := ui.Row().Key("search-filters").Style(style.Align(style.Center))
	if s.phone.on {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		row.Gap(6).Margin(0, 0, 14)
	} else {
		tok := s.lk.tokens()
		// TODO(mygo 1.0): .GapY is an attribute now: put s.GapY(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .GapX is an attribute now: put s.GapX(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Wrap is an attribute now: put s.Wrap(true) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		row.Margin(0, 0, tok.Space4).Wrap().GapX(tok.Space4).GapY(tok.Space2)
	}
	row.Children(func() {
		if s.phone.on && len(pivots) > 0 {
			label := pivots[s.searchPivot]
			if s.searchPivot == 0 {
				label = locales.SearchAllResults()
			}
			s.phoneMenuButton("search-type", label, label, func(m *ui.Menu) {
				for i, name := range pivots {
					if i == 0 {
						name = locales.SearchAllResults()
					}
					// TODO(mygo 1.0): this handler changes s.searchPivot, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					m.Item(name).Checked(i == s.searchPivot).OnClick(func() {
						s.searchPivot = i
					})
				}
			})
		}
		if len(scopes) > 1 {
			all := s.searchScopeLabels()
			if s.phone.on {
				all[allScope] = locales.SearchAllServices()
				label := all[s.searchScope]
				s.phoneMenuButton("search-source", label, locales.SearchServices()+" · "+label, func(m *ui.Menu) {
					for _, scope := range scopes {
						// TODO(mygo 1.0): this handler changes s.searchScope, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						m.Item(all[scope]).Checked(scope == s.searchScope).OnClick(func() {
							s.searchScope = scope
						})
					}
				})
			} else {
				labels := make([]string, len(scopes))
				for i, scope := range scopes {
					labels[i] = all[scope]
				}
				at := slices.Index(scopes, s.searchScope)
				// The segmented control clips its children; let long service lists wrap.
				needed := float32(4)
				for _, label := range labels {
					// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
					w, _ := c.MeasureText(0, ui.Span{Text: s.lk.sentence(s.lk.words(label)), Style: style.Of(style.Font(s.lk.body), style.FontSize(s.lk.smallSize()))})
					needed += w + 28
				}
				if needed > s.catalogWidth() {
					for i, label := range labels {
						labels[i] = s.lk.words(label)
					}
					// TODO(mygo 1.0): chips no longer takes a context: give the key to the element it makes with .Key
					s.chips(labels, nil, &at)
				} else {
					s.segmented("scope", locales.SearchServices(), &at, labels...)
				}
				s.searchScope = scopes[at]
			}
		}
		pivot := searchPivots[s.searchPivot]
		if s.searchScope == youtubeScope {
			pivot = "videos"
		}
		order = s.sortSelect(q, pivot, s.searchScope)
	})
	return order
}

// youtubeResults shows what YouTube's own search found: videos only, in
// the order it ranks them. It is asked apart from the music catalog's
// search, so that a slow or blocked youtube.com never holds that one up.
func (s *shell) youtubeResults(q, order string) {
	res := fetch(s, "searchweb:"+q, func(ctx context.Context) (media.SearchResults, error) {
		return s.svc.Catalog.SearchYouTube(ctx, q)
	})
	switch {
	case !res.done:
		s.loading()
		return
	case res.err != nil:
		s.problem(res.err, func() { s.forget("searchweb:" + q) })
		return
	}
	videos := s.shownResults(res.value).Videos
	if order == sortMostPlayed {
		videos = sortTracks(videos)
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(0, 0, 48).Children(func() {
		s.trackList("youtube-results", videos, trackListOptions{art: true, plays: true, empty: locales.SearchNoVideos()})
	})
}

// tileWrap lays artwork tiles in rows that wrap.
func (s *shell) tileWrap(tiles func()) {
	// TODO(mygo 1.0): .GapX(s.lk.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapX(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .GapY(1.5 * s.lk.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapY(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Wrap(true), style.GapX(s.lk.gap), style.GapY(1.5*s.lk.gap), style.Align(style.Start)).Children(tiles)
}

// recentSearches invites a search, and lists the recent ones.
func (s *shell) recentSearches() {
	k := &s.lk
	searches := s.svc.Collection.Searches()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !s.phone.on {
		s.pageHeader(locales.SearchTitle(), nil, nil)
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Style(style.Gap(16)).Margin(0, 0, 48).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.SearchFindAnything())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.SearchIntro()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640))
			s.button("start-typing", locales.SearchStartTyping(), true).OnClick(func() {
				s.searchBox.Focus()
			})
		})
	} else if len(searches) == 0 {
		s.emptyLine(locales.SearchIntro())
	}
	if len(searches) == 0 {
		return
	}
	ui.Row().Style(style.Justify(style.SpaceBetween)).Children(func() {
		ui.Column().Style(style.Grow(1)).Children(func() { s.sectionTitle(locales.SearchRecent()) })
	})
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, q := range searches {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Radius(k.round(34)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			chip := s.buttonBase().Style(style.Height(34), style.Padding(0, 14, 0, 14), style.Radius(k.round(34)), style.Cursor(style.CursorPointer)).Label(q)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case k.tonal && chip.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(k.surface3)
			case k.tonal:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(k.surface2)
			case chip.Hovered():
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(k.hover).Border(2, k.outline)
			default:
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				chip.Border(2, k.outline)
			}
			// TODO(mygo 1.0): this handler changes s.query, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			chip.OnClick(func() {
				s.query = q
				s.navigate(searchPath(q))
			})
			chip.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(q).Style(style.FontSize(k.smallSize()), style.SingleLine(true))
			})
		}
	})
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	clear := s.buttonBase().Margin(16, 0, 0).Style(style.AlignSelf(style.Start), style.Cursor(style.CursorPointer)).Label(locales.SearchClearRecent())
	// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	clear.OnClick(func() {
		if err := s.svc.Collection.ClearSearches(); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		}
	})
	clear.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.SearchClear()).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
	})
}
