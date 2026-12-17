package main

import (
	"context"
	"maps"
	"slices"
	"strings"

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
	neteaseScope
	youtubeMusicScope
	// youtubeScope is YouTube's own search: the website's videos, which
	// YouTube Music doesn't list.
	youtubeScope
	bilibiliScope
	qqmusicScope
	jellyfinScope
	kugouScope
	// Plugin scopes follow the built-in services and YouTube videos.
	pluginScopeBase
)

// searchScopeLabels follows the order of scopeSources after All.
func searchScopeLabels() []string {
	return []string{locales.SearchScopeAll(), "Spotify", "网易云音乐", "YouTube Music", "YouTube", "Bilibili", "QQ 音乐", "Jellyfin", "酷狗音乐"}
}

// scopeSources are the sources of the scopes past allScope, in their
// order.
var scopeSources = []string{settings.SourceSpotify, settings.SourceNetEase, settings.SourceYouTubeMusic, settings.SourceYouTube, settings.SourceBilibili, settings.SourceQQMusic, settings.SourceJellyfin, settings.SourceKugou}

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
	if !s.sourceOn(media.SourceNetEase) {
		r.NetEase = media.SearchResults{}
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
	if !clone && (!s.sourceOn(media.SourceBilibili) || !s.sourceOn(media.SourceQQMusic) || !s.sourceOn(media.SourceJellyfin) || !s.sourceOn(media.SourceKugou)) {
		clone = true
	}
	if clone {
		r.Additional = maps.Clone(r.Additional)
		if !s.sourceOn(media.SourceBilibili) {
			delete(r.Additional, media.SourceBilibili)
		}
		if !s.sourceOn(media.SourceQQMusic) {
			delete(r.Additional, media.SourceQQMusic)
		}
		if !s.sourceOn(media.SourceKugou) {
			delete(r.Additional, media.SourceKugou)
		}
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

// mergeResults are the results of the services of scope: 0 both, 1
// Spotify, 2 NetEase Cloud Music, 3 YouTube Music. YouTube's own search
// is asked apart, by youtubeResults.
func mergeResults(r app.SearchResponse, scope int, pluginSources ...media.Source) media.SearchResults {
	switch scope {
	case bilibiliScope:
		return r.Additional[media.SourceBilibili]
	case qqmusicScope:
		return r.Additional[media.SourceQQMusic]
	case kugouScope:
		return r.Additional[media.SourceKugou]
	case jellyfinScope:
		return r.Additional[media.SourceJellyfin]
	case spotifyScope:
		return r.Spotify
	case neteaseScope:
		return r.NetEase
	case youtubeMusicScope:
		return r.YouTube
	}
	if source, ok := pluginScopeSource(scope, pluginSources); ok {
		return r.Additional[source]
	}
	tracks := [][]media.Track{r.NetEase.Tracks, r.Spotify.Tracks, r.YouTube.Tracks,
		r.Additional[media.SourceBilibili].Tracks, r.Additional[media.SourceQQMusic].Tracks, r.Additional[media.SourceJellyfin].Tracks, r.Additional[media.SourceKugou].Tracks}
	videos := [][]media.Track{r.NetEase.Videos, r.Spotify.Videos, r.YouTube.Videos}
	albums := [][]media.Album{r.NetEase.Albums, r.Spotify.Albums, r.YouTube.Albums}
	artists := [][]media.Artist{r.NetEase.Artists, r.Spotify.Artists, r.YouTube.Artists}
	playlists := [][]media.Playlist{r.NetEase.Playlists, r.Spotify.Playlists, r.YouTube.Playlists}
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
func (s *shell) searchPage(c *ui.Context, q string) {
	q = strings.TrimSpace(q)
	k := &s.lk
	s.pageScroll(c, func() {
		if q == "" {
			s.recentSearches(c)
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
			s.pageHeaderCounts(c, q, pivots, counts, pivotSel)
		}
		order := s.searchFilters(c, q, scopes, pivots)
		if s.searchScope == youtubeScope {
			s.youtubeResults(c, q, order)
			return
		}
		if s.searchScope == allScope && s.sourceOn(media.SourceFile) {
			s.computerResults(c, q, searchPivots[s.searchPivot])
		}
		if len(nasTracks) > 0 && s.searchPivot <= 1 {
			if s.searchPivot == 0 {
				nasTracks = nasTracks[:min(5, len(nasTracks))]
			}
			s.sectionTitle(c, locales.AccountSettingsNasTitle())
			s.trackList(c, "nas-results", nasTracks, trackListOptions{album: true})
		}
		switch {
		case run != nil:
			defer s.searchStatus(c, run)
			if len(run.order) == 0 {
				return
			}
		case !res.done:
			s.loading(c)
			return
		case res.err != nil:
			s.problem(c, res.err, func() { s.forget("search:" + q) })
			return
		}
		if !found.SpotifySignedIn && s.sourceOn(media.SourceSpotify) && (s.searchScope == allScope || s.searchScope == spotifyScope) {
			ui.RichText(c).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 16).Children(func() {
				ui.Text(c, locales.SearchNetEaseOnly())
				s.linkOf(c, locales.SearchSignInSpotify(), "/settings/accounts")
				ui.Text(c, locales.SearchSignInTail())
			})
		}
		if len(found.Errors) > 0 && run == nil {
			ui.Text(c, strings.Join(found.Errors, " · ")).FontSize(k.smallSize()).TextColor(k.danger).Margin(0, 0, 16)
		}
		r := s.shownResults(mergeResults(found, s.searchScope, s.pluginSearchSources()...))
		if run != nil && s.searchScope == allScope {
			r = s.shownResults(run.ordered(found))
		}
		if order == sortMostPlayed {
			r = playedResults(found, s.searchScope, s.shownResults, s.pluginSearchSources()...)
			// NetEase Cloud Music's songs have no counts either, signed in to
			// Spotify or not.
			if s.searchScope == allScope {
				s.sortNote(c)
			}
		}
		pivot := searchPivots[s.searchPivot]
		var target searchPlayTarget
		if run != nil {
			target, run.activePlay = run.activePlay, searchPlayTarget{}
		}
		sectionGap := float32(48)
		if s.phone.on {
			sectionGap = 24
		}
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
					s.sectionTitle(c, locales.SearchSongs())
					groups = groups[:min(len(groups), 10)]
				}
				tracks = s.primaryTracks(groups, order)
			} else {
				if activePlay != nil {
					target.keepPosition(tracks, pivot)
				}
				if pivot == "all" {
					s.sectionTitle(c, locales.SearchSongs())
					tracks = tracks[:min(len(tracks), 10)]
				}
			}
			o := trackListOptions{art: true, album: true, plays: true, empty: locales.SearchNoSongs(), activePlay: activePlay}
			// A Bilibili video's pages sit here as songs: the menu can
			// play them from the one picked on through the whole video,
			// while a click still plays that page alone.
			if slices.ContainsFunc(all, func(t media.Track) bool { return t.RecordingSource() == media.SourceBilibili }) {
				o.parts = func(i int, t media.Track) { s.playBilibiliPartsFrom(all, i, t) }
			}
			ui.Column(c.Key("search-songs-section")).Margin(0, 0, sectionGap).Children(func() {
				if useGroups {
					s.searchGroupList(c, "results", groups, tracks, order, o)
				} else {
					s.trackList(c, "results", tracks, o)
				}
			})
			if activePlay != nil && target.trackID != "" && target != *activePlay {
				c.Invalidate()
			}
		}
		// Videos are YouTube's own, as DJ sets and live recordings, which
		// aren't songs of YouTube Music's catalog: All shows the first few,
		// and the Videos pivot every one.
		if (pivot == "all" && len(r.Videos) > 0) || pivot == "videos" {
			videos := r.Videos
			if pivot == "all" {
				s.sectionTitle(c, locales.SearchVideos())
				videos = videos[:min(len(videos), 5)]
			}
			empty := locales.SearchNoVideos()
			if s.searchScope == spotifyScope {
				empty = locales.SearchOnlyYouTubeVideos()
			}
			ui.Column(c.Key("search-videos-section")).Margin(0, 0, sectionGap).Children(func() {
				s.trackList(c, "video-results", videos, trackListOptions{art: true, plays: true, empty: empty})
			})
		}
		switch pivot {
		case "all":
			if len(r.Artists) > 0 {
				s.shelf(c, "artists", locales.SearchArtists(), func() {
					for i, a := range r.Artists {
						s.artistTile(c, "artist-"+count(i), a)
					}
				})
			}
			if len(r.Albums) > 0 {
				s.shelf(c, "albums", locales.SearchAlbums(), func() { s.albumTiles(c, "album", r.Albums) })
			}
			if len(r.Playlists) > 0 {
				s.shelf(c, "playlists", locales.SearchPlaylists(), func() {
					for i, p := range r.Playlists {
						s.playlistTile(c, "playlist-"+count(i), p)
					}
				})
			}
		case "albums":
			s.tileWrap(c, func() {
				if s.searchSort.albums == sortNewest {
					s.newestAlbumTiles(c, "album", r.Albums)
					return
				}
				s.albumTiles(c, "album", r.Albums)
			})
		case "artists":
			s.tileWrap(c, func() {
				for i, a := range r.Artists {
					s.artistTile(c, "artist-"+count(i), a)
				}
			})
		case "playlists":
			// Spotify's search lists the playlists of others too, whose
			// tracks it shows apps none of: they're left out (#530).
			if s.searchScope == spotifyScope && found.SpotifySignedIn {
				ui.Text(c, locales.SearchSpotifyPlaylists()).
					FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 16)
			}
			s.tileWrap(c, func() {
				for i, p := range r.Playlists {
					s.playlistTile(c, "playlist-"+count(i), p)
				}
			})
		case "podcasts":
			s.podcastSearch(c, q)
		}
	})
}

func (s *shell) searchFilters(c *ui.Context, q string, scopes []int, pivots []string) string {
	order := sortBestMatch
	row := ui.Row(c.Key("search-filters")).AlignItems(ui.Center)
	if s.phone.on {
		row.Gap(6).Margin(0, 0, 14)
	} else {
		row.Margin(0, 0, 24).Wrap().GapX(16).GapY(12)
	}
	row.Children(func() {
		if s.phone.on && len(pivots) > 0 {
			label := pivots[s.searchPivot]
			if s.searchPivot == 0 {
				label = locales.SearchAllResults()
			}
			s.phoneMenuButton(c, "search-type", label, label, func(m *ui.Menu) {
				for i, name := range pivots {
					if i == 0 {
						name = locales.SearchAllResults()
					}
					if m.Item(name).Checked(i == s.searchPivot).Chosen() {
						s.searchPivot = i
					}
				}
			})
		}
		if len(scopes) > 1 {
			all := s.searchScopeLabels()
			if s.phone.on {
				all[allScope] = locales.SearchAllServices()
				label := all[s.searchScope]
				s.phoneMenuButton(c, "search-source", label, locales.SearchServices()+" · "+label, func(m *ui.Menu) {
					for _, scope := range scopes {
						if m.Item(all[scope]).Checked(scope == s.searchScope).Chosen() {
							s.searchScope = scope
						}
					}
				})
			} else {
				labels := make([]string, len(scopes))
				for i, scope := range scopes {
					labels[i] = all[scope]
				}
				at := slices.Index(scopes, s.searchScope)
				s.segmented(c, "scope", locales.SearchServices(), &at, labels...)
				s.searchScope = scopes[at]
			}
		}
		pivot := searchPivots[s.searchPivot]
		if s.searchScope == youtubeScope {
			pivot = "videos"
		}
		order = s.sortSelect(c, q, pivot, s.searchScope)
	})
	return order
}

// youtubeResults shows what YouTube's own search found: videos only, in
// the order it ranks them. It is asked apart from the music catalog's
// search, so that a slow or blocked youtube.com never holds that one up.
func (s *shell) youtubeResults(c *ui.Context, q, order string) {
	res := fetch(s, "searchweb:"+q, func(ctx context.Context) (media.SearchResults, error) {
		return s.svc.Catalog.SearchYouTube(ctx, q)
	})
	switch {
	case !res.done:
		s.loading(c)
		return
	case res.err != nil:
		s.problem(c, res.err, func() { s.forget("searchweb:" + q) })
		return
	}
	videos := s.shownResults(res.value).Videos
	if order == sortMostPlayed {
		videos = sortTracks(videos)
	}
	ui.Column(c).Margin(0, 0, 48).Children(func() {
		s.trackList(c, "youtube-results", videos, trackListOptions{art: true, plays: true, empty: locales.SearchNoVideos()})
	})
}

// tileWrap lays artwork tiles in rows that wrap.
func (s *shell) tileWrap(c *ui.Context, tiles func()) {
	ui.Row(c).Wrap().GapX(s.lk.gap).GapY(1.5 * s.lk.gap).AlignItems(ui.Start).Children(tiles)
}

// recentSearches invites a search, and lists the recent ones.
func (s *shell) recentSearches(c *ui.Context) {
	k := &s.lk
	searches := s.svc.Collection.Searches()
	if !s.phone.on {
		s.pageHeader(c, locales.SearchTitle(), nil, nil)
		ui.Column(c).Gap(16).Margin(0, 0, 48).Children(func() {
			ui.Text(c, k.words(locales.SearchFindAnything())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
			ui.Text(c, locales.SearchIntro()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight()).MaxWidth(640)
			if s.button(c, "start-typing", locales.SearchStartTyping(), true).Clicked() {
				s.searchBox.Focus()
			}
		})
	} else if len(searches) == 0 {
		s.emptyLine(c, locales.SearchIntro())
	}
	if len(searches) == 0 {
		return
	}
	ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
		ui.Column(c).Grow(1).Children(func() { s.sectionTitle(c, locales.SearchRecent()) })
	})
	ui.Row(c).Wrap().Gap(8).Children(func() {
		for i, q := range searches {
			chip := s.buttonBase(c.Key("recent-" + count(i))).Height(34).PaddingX(14).
				Radius(k.round(34)).Label(q).Cursor(ui.CursorPointer)
			switch {
			case k.tonal && chip.Hovered():
				chip.Background(k.surface3)
			case k.tonal:
				chip.Background(k.surface2)
			case chip.Hovered():
				chip.Background(k.hover).Border(2, k.outline)
			default:
				chip.Border(2, k.outline)
			}
			if chip.Clicked() {
				s.query = q
				s.navigate(searchPath(q))
			}
			chip.Children(func() { ui.Text(c, q).FontSize(k.smallSize()).SingleLine() })
		}
	})
	clear := s.buttonBase(c.Key("clear-searches")).Margin(16, 0, 0).AlignSelf(ui.Start).Label(locales.SearchClearRecent()).Cursor(ui.CursorPointer)
	if clear.Clicked() {
		if err := s.svc.Collection.ClearSearches(); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		}
	}
	clear.Children(func() { ui.Text(c, locales.SearchClear()).FontSize(k.smallSize()).TextColor(k.accent) })
}
