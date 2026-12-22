package main

import (
	"context"
	"net/url"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// librarySections are the library's pivots, by their paths' last part.
var librarySections = []string{"liked", "mixes", "podcasts", "artists", "downloads", "computer", "history", "disliked", "spotify", "youtube", "navidrome", "nas", "jellyfin"}

var phoneLibraryGroups = [][]string{
	{"liked", "mixes", "artists", "podcasts"},
	{"downloads", "computer", "history", "disliked"},
	{"spotify", "youtube", "navidrome", "nas", "jellyfin"},
}

var libraryIcons = map[string]string{
	"liked": "heart", "mixes": "queue", "artists": "user", "podcasts": "mic",
	"downloads": "download", "computer": "folder", "history": "clock", "disliked": "dislike",
	"spotify": "disc", "youtube": "video", "navidrome": "speaker", "nas": "folder", "jellyfin": "disc",
}

// librarySectionLabel is the label of the pivot id of the library.
func librarySectionLabel(id string) string {
	switch id {
	case "liked":
		return locales.LibraryLiked()
	case "mixes":
		return locales.LibraryMixes()
	case "podcasts":
		return locales.LibraryPodcasts()
	case "artists":
		return locales.LibraryArtists()
	case "downloads":
		return locales.RailDownloads()
	case "computer":
		return onThisDevice()
	case "history":
		return locales.LibraryHistory()
	case "disliked":
		return locales.LibraryDisliked()
	case "spotify":
		return "Spotify"
	case "youtube":
		return "YouTube Music"
	case "navidrome":
		return "Navidrome"
	case "nas":
		return "NAS"
	case "jellyfin":
		return "Jellyfin"
	}
	return id
}

func (s *shell) libraryLabel(id string) string {
	if s.phone.on && id == "computer" {
		return locales.SourcesFiles()
	}
	return librarySectionLabel(id)
}

func libraryPath(id string) string { return "/library/" + url.PathEscape(id) }

// libraryPage shows liked songs, the user's mixes, the history, the songs
// they dislike once there are any, and the libraries of their music sources.
func (s *shell) libraryPage(c *ui.Context, tab string) {
	accounts := s.accounts()
	var nas *app.NASLibrary
	if s.sourceOn(media.SourceNAS) {
		nas = s.nasIndex()
	}
	disliked := s.svc.Collection.Disliked()
	plugins := s.pluginLibraryEntries()
	likedSources, playlistSources := s.pluginLibraryCollections(plugins)
	var ids, labels []string
	for _, sec := range librarySections {
		if sec == "nas" && nas == nil {
			continue
		}
		if (sec == "spotify" && !accounts.Spotify.SignedIn) || (sec == "youtube" && !accounts.YouTube.SignedIn) || (sec == "navidrome" && !accounts.Navidrome.SignedIn) || (sec == "jellyfin" && !accounts.Jellyfin.SignedIn) ||
			(sec == "disliked" && len(disliked) == 0) || !s.librarySectionOn(sec) {
			continue
		}
		ids = append(ids, sec)
		labels = append(labels, s.libraryLabel(sec))
	}
	firstPlugin := len(ids)
	for _, entry := range plugins {
		ids = append(ids, string(entry.Source))
		labels = append(labels, entry.Name)
	}
	at := slices.Index(ids, tab)
	selected := max(at, 0)
	s.pageScroll(c, func() {
		if s.phone.on {
			if at < 0 {
				s.phoneLibraryIndex(c, ids, labels, firstPlugin)
				return
			}
			s.phoneLibraryHeading(c, labels[selected])
		} else {
			before := selected
			counts := make([]int, len(ids))
			for i, id := range ids {
				switch id {
				case "liked":
					counts[i] = len(s.svc.Collection.Liked())
					if len(likedSources) > 0 {
						counts[i] = -1
					}
				case "mixes":
					counts[i] = len(s.svc.Collection.Playlists())
					if len(playlistSources) > 0 {
						counts[i] = -1
					}
				case "podcasts":
					counts[i] = len(s.svc.Collection.Podcasts())
				case "artists":
					counts[i] = len(s.svc.Collection.FollowedArtists())
				case "downloads":
					counts[i] = s.kept.Status().Tracks
				case "computer":
					counts[i] = len(s.svc.LocalFiles.Tracks())
				case "nas":
					counts[i] = len(nas.Tracks)
				case "disliked":
					counts[i] = len(disliked)
				default:
					counts[i] = -1
				}
			}
			s.pageHeaderCounts(c, locales.RailLibrary(), labels, counts, &selected)
			if selected != before {
				s.router.Replace(libraryPath(ids[selected]))
			}
		}
		if selected >= firstPlugin {
			s.pluginLibrary(c, plugins[selected-firstPlugin])
			return
		}
		switch ids[selected] {
		case "liked":
			s.likedSongs(c, likedSources)
		case "mixes":
			s.mixTiles(c, playlistSources)
		case "podcasts":
			s.podcastLibrary(c)
		case "artists":
			s.artistLibrary(c)
		case "downloads":
			s.downloadsLibrary(c)
		case "computer":
			s.computerLibrary(c)
		case "history":
			s.history(c)
		case "disliked":
			s.dislikedSongs(c, disliked)
		case "spotify":
			s.spotifyLibrary(c)
		case "youtube":
			s.youtubeLibrary(c)
		case "navidrome":
			s.navidromeLibrary(c)
		case "nas":
			s.nasLibrary(c, nas)
		case "jellyfin":
			s.jellyfinLibrary(c)
		}
	})
}

// phoneLibraryIndex shows the library's sections as tiles two across, in
// groups: each its icon, bare as the rail's, over its name.
func (s *shell) phoneLibraryIndex(c *ui.Context, ids, labels []string, firstPlugin int) {
	s.pageHeader(c, locales.RailLibrary(), nil, nil)
	k := &s.lk
	for i, group := range phoneLibraryGroups {
		var visible []int
		for _, section := range group {
			if at := slices.Index(ids, section); at >= 0 {
				visible = append(visible, at)
			}
		}
		if i == len(phoneLibraryGroups)-1 {
			for at := firstPlugin; at < len(ids); at++ {
				visible = append(visible, at)
			}
		}
		if len(visible) == 0 {
			continue
		}
		ui.Grid(c).Columns(2).GapX(k.gap/2).GapY(k.gap/2).Margin(0, 0, 2*k.gap).Children(func() {
			for _, at := range visible {
				section, label := ids[at], labels[at]
				glyph := libraryIcons[section]
				if at >= firstPlugin {
					glyph = "disc"
				}
				tile := s.buttonBase(c.Key("library-" + section)).Height(88).Padding(14).Column().AlignItems(ui.Start).Justify(ui.SpaceBetween).
					Radius(k.radiusSm + max(8, 0.75*k.gap)).Background(k.surface).Label(k.words(label)).Cursor(ui.CursorPointer)
				if tile.Pressed() {
					tile.Background(k.press)
				}
				if tile.Clicked() {
					s.navigate(libraryPath(section))
				}
				tile.Children(func() {
					ui.Icon(c, icon(glyph)).FontSize(24).TextColor(k.text)
					k.labelWeight(ui.Text(c, k.words(label)).FontSize(k.bodySize()).SingleLine())
				})
			}
		})
	}
}

func (s *shell) phoneLibraryHeading(c *ui.Context, title string) {
	s.headTitle = title
	if !tabBarNames(s, c) {
		k := &s.lk
		ui.Text(c, k.words(title)).Font(k.display).FontSize(k.titleSize()).FontWeight(k.titleWeight()).Margin(8, 0, 16)
	}
}

// librarySectionOn tells whether the music source of the library's pivot
// sec is on: the pivots of no source always are.
func (s *shell) librarySectionOn(sec string) bool {
	switch sec {
	case "spotify":
		return s.sourceOn(media.SourceSpotify)
	case "youtube":
		return s.sourceOn(media.SourceYouTube)
	case "computer":
		return s.sourceOn(media.SourceFile)
	case "nas":
		return s.sourceOn(media.SourceNAS)
	case "podcasts":
		return s.set.SourceOn(settings.SourcePodcasts)
	case "jellyfin":
		return s.sourceOn(media.SourceJellyfin)
	}
	return true
}

// shortcut: the library's pivots show by source but keep their order; a reorder once users ask for one.

// accounts returns the accounts' state, kept until they change.
func (s *shell) accounts() app.AccountsStatus {
	return fetch(s, "accounts", func(ctx context.Context) (app.AccountsStatus, error) { return s.svc.Accounts.Status(ctx), nil }).value
}

func (s *shell) likedSongs(c *ui.Context, entries []pluginsources.Entry) {
	k := &s.lk
	lists := [][]media.Track{s.svc.Collection.Liked()}
	pending := false
	for _, entry := range entries {
		key, l := s.pluginLiked(entry.Source)
		pending = showLibraryLoad(s, c, key, entry.Name, l) || pending
		if l.err == nil && len(l.value) > 0 {
			lists = append(lists, l.value)
		}
	}
	liked := s.libraryLikes.merge(lists)
	if len(liked) == 0 {
		if pending {
			return
		}
		tok := k.tokens()
		ui.Column(c).Gap(tok.Space2).PaddingY(tok.Space4).Children(func() {
			ui.Text(c, k.words(locales.LibraryNothingLiked())).FontSize(tok.TypeSubtitle).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.text)
			ui.Text(c, locales.LibraryLikedHint()).FontSize(tok.TypeBody).TextColor(k.muted).MaxWidth(640)
		})
		return
	}
	s.likedHead(c, liked)
	view := s.trackTools(c, "liked", "list", liked)
	s.trackList(c, "liked", view.tracks, trackListOptions{art: true, album: true,
		empty: locales.LibraryNoLikedMatch(s.searching("liked")),
		sourceSlot: func(c *ui.Context, _ int, t media.Track, current bool) {
			if _, _, plugin := media.ParsePluginSource(t.Source); plugin && !s.phone.on {
				ink := k.muted
				if current {
					ink = k.selectedSub
				}
				ui.Text(c, sourceName(t.Source)).FontSize(k.smallSize()).TextColor(ink).MaxWidth(96).SingleLine()
				return
			}
			s.sourceMark(c, t.Source, current)
		}})
}

// likedHead plays, shuffles and downloads the liked songs, as a
// collection's head does, and tells the top bar of it (headed).
func (s *shell) likedHead(c *ui.Context, liked []media.Track) {
	d := likedDownload(liked)
	h := barHead{title: locales.RailLikedSongs(), glyph: solidIcons["heart"], download: d,
		play:    func() { s.playAll(liked, false) },
		shuffle: func() { s.shuffled(liked) },
	}
	row := ui.Row(c).Gap(8).Wrap().Margin(0, 0, 16)
	s.headed(row, h)
	row.Children(func() {
		if s.button(c, "liked-play", locales.LibraryPlay(), true).Clicked() {
			h.play()
		}
		if s.button(c, "liked-shuffle", locales.LibraryShuffle(), false).Clicked() {
			h.shuffle()
		}
		s.downloadButton(c, d)
	})
}

// dislikedSongs lists the songs the user dislikes, whose menus take the
// dislike back.
func (s *shell) dislikedSongs(c *ui.Context, disliked []media.Track) {
	view := s.trackTools(c, "disliked", "list", disliked)
	s.trackList(c, "disliked", view.tracks, trackListOptions{art: true, album: true,
		empty: locales.LibraryNoDislikedMatch(s.searching("disliked"))})
}

func (s *shell) mixTiles(c *ui.Context, entries []pluginsources.Entry) {
	lists := [][]media.Playlist{s.svc.Collection.Playlists()}
	for _, entry := range entries {
		key, l := s.pluginPlaylists(entry.Source)
		showLibraryLoad(s, c, key, entry.Name, l)
		if l.err == nil {
			lists = append(lists, l.value)
		}
	}
	s.tileWrap(c, func() {
		if s.newMixTile(c) {
			s.newMix()
		}
		for _, list := range lists {
			for _, p := range list {
				s.playlistTile(c, "mix-"+p.ID, p)
			}
		}
	})
}

// newMixTile makes a new mix when clicked: a flat tile in the Tiles
// layout, and in the layouts of cards a card as the mixes' beside it, a
// plus where their covers are. It returns whether it was clicked.
func (s *shell) newMixTile(c *ui.Context) bool {
	k := &s.lk
	about := k.sentence(locales.LibraryNewMixAbout())
	t := s.buttonBase(c.Key("new-mix-tile")).Width(k.tileWidth()).Shrink(0).Column().AlignItems(ui.Start).Label(locales.RailNewMix()).Cursor(ui.CursorPointer)
	if !k.cards {
		t.Height(k.tileWidth()).Justify(ui.SpaceBetween).Padding(16).Background(k.tile(2)).Radius(k.radius).Children(func() {
			ui.Text(c, k.words(locales.RailNewMix())).FontSize(k.size(1.5)).FontWeight(k.titleWeight()).Font(k.display).TextColor(k.tileText)
			ui.Text(c, about).FontSize(k.smallSize()).TextColor(k.tileText)
		})
		return t.Clicked()
	}
	fill := k.surface
	if t.Hovered() {
		fill = k.surface2
	}
	pad := k.cardPad()
	t.Gap(8).Padding(pad, pad, pad+4).Radius(k.radiusSm + pad).Background(fill).Children(func() {
		ui.Box(c).Size(k.cover, k.cover).Radius(k.radiusSm).Background(k.tile(2)).Center().Children(func() {
			ui.Icon(c, icon("plus")).FontSize(k.cover / 4).TextColor(k.tileText)
		})
		ui.Column(c).Width(k.cover).Gap(2).Children(func() {
			k.labelWeight(ui.Text(c, locales.RailNewMix()).FontSize(k.bodySize()).SingleLine())
			ui.Text(c, about).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
		})
	})
	return t.Clicked()
}

func (s *shell) history(c *ui.Context) {
	k := &s.lk
	plays := s.svc.Collection.History(300)
	if len(plays) == 0 {
		ui.Text(c, k.words(locales.LibraryNoHistory())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
		ui.Text(c, locales.LibraryHistoryHint()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight())
		return
	}
	tracks := make([]media.Track, len(plays))
	for i, p := range plays {
		tracks[i] = p.Track
	}
	ui.Row(c).Margin(0, 0, 16).Children(func() {
		if s.button(c, "clear-history", locales.LibraryClearHistory(), false).Clicked() {
			s.clearingHistory = true
		}
	})
	if s.confirm(c, "clear-history", &s.clearingHistory, locales.LibraryClearHistory(), locales.LibraryClearHistoryQuestion(), locales.LibraryClear()) {
		if err := s.svc.Collection.ClearHistory(); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		}
	}
	s.trackList(c, "history", tracks, trackListOptions{art: true, album: true})
}

// serviceLibrary shows a service's playlists, albums and followed artists,
// then its liked songs. A list that came in part shows what came, and
// says how much, with Try again.
func (s *shell) serviceLibrary(c *ui.Context, key string,
	playlists *loaded[[]media.Playlist], albums *loaded[[]media.Album], artists *loaded[[]media.Artist],
	liked func(c *ui.Context)) {
	for _, l := range []error{playlists.err, albums.err, artists.err} {
		if _, short := media.Short(l); l != nil && !short {
			s.problem(c, l, func() {
				s.forget(key + ":playlists")
				s.forget(key + ":albums")
				s.forget(key + ":artists")
			})
			break
		}
	}
	source := media.Source(key)
	s.shortListLine(c, key+"-playlists", "playlists", source, playlists.err, func() { s.refetch(key + ":playlists") })
	s.shortListLine(c, key+"-albums", "albums", source, albums.err, func() { s.refetch(key + ":albums") })
	s.shortListLine(c, key+"-artists", "artists", source, artists.err, func() { s.refetch(key + ":artists") })
	if !playlists.done || !albums.done || !artists.done {
		s.loading(c)
	}
	// The user makes playlists on YouTube Music: theirs show, if none yet,
	// or those that came of a list that came in part.
	var links func()
	if key == "youtube" && playlists.done && listCame(playlists.err) {
		links = func() {
			if s.link(c, "new-youtube-playlist", locales.LibraryNewPlaylist()) {
				s.promptName(locales.LibraryNewYouTubePlaylist(), locales.RailName(), "", locales.RailCreate(), func(name string) {
					s.createYouTubePlaylist(name, nil, func(p media.Playlist) { s.navigate(playlistPath(p.ID)) })
				})
			}
		}
	}
	// The tiles of YouTube Music's playlists delete those the user made,
	// or take out of the library those they saved: of its shelves, only
	// this one, which shows them gone at once.
	var more func(m *ui.Menu, p media.Playlist)
	if key == "youtube" {
		more = s.youtubeLibraryItems
	}
	s.servicePlaylistShelf(c, key, playlists.value, links, more)
	if len(albums.value) > 0 {
		s.shelf(c, key+"-albums", locales.LibraryAlbums(), func() {
			groups := s.albumGroups(key+"-album", albums.value)
			s.nearShelfTiles(c, key+"-albums", len(groups), func(i int) {
				s.albumTile(c, key+"-album-"+count(i), s.preferredVersion(groups[i]))
			})
		})
	}
	if len(artists.value) > 0 {
		s.shelf(c, key+"-artists", locales.LibraryArtistsFollowed(), func() {
			s.nearShelfTiles(c, key+"-artists", len(artists.value), func(i int) {
				s.artistTile(c, key+"-artist-"+count(i), artists.value[i])
			})
		})
	}
	liked(c)
}

func (s *shell) servicePlaylistShelf(c *ui.Context, key string, playlists []media.Playlist, links func(), more func(*ui.Menu, media.Playlist)) {
	// The playlists of others the user collaborates on have a shelf of
	// their own. Each shelf builds the tiles near the view alone, for a
	// library of hundreds.
	var own []int
	for i, p := range playlists {
		if !collaboration(p) {
			own = append(own, i)
		}
	}
	if len(own) > 0 || links != nil {
		s.shelfWith(c, key+"-playlists", locales.LibraryPlaylists(), links, func() {
			s.nearShelfTiles(c, key+"-playlists", len(own), func(j int) {
				i := own[j]
				s.playlistTileWith(c, key+"-playlist-"+count(i), playlists[i], more)
			})
		})
	}
	s.collaborationsShelf(c, key, playlists, more)
}

func (s *shell) spotifyLibrary(c *ui.Context) {
	col := s.svc.Collection
	s.serviceLibrary(c, "spotify",
		fetch(s, "spotify:playlists", col.SpotifyPlaylists),
		fetch(s, "spotify:albums", col.SpotifyAlbums),
		fetch(s, "spotify:artists", col.SpotifyArtists),
		func(c *ui.Context) {
			s.sectionTitle(c, locales.LibraryLikedOnSpotify())
			first := fetch(s, "spotify:liked", func(ctx context.Context) (app.TrackPage, error) { return col.SpotifyLikedTracks(ctx, 0) })
			switch {
			case !first.done:
				s.loading(c)
				return
			case first.err != nil:
				s.problem(c, first.err, func() { s.forget("spotify:liked") })
				return
			}
			// The pages loaded past the first follow the first page that
			// came last: one of a refresh, a try again or another account
			// starts the list again.
			if s.spotifyLikedOf != first || s.spotifyLikedAt != first.answers {
				s.spotifyLiked, s.spotifyLikedOf, s.spotifyLikedAt = slices.Clip(first.value.Tracks), first, first.answers
			}
			tracks := s.spotifyLiked
			s.trackList(c, "spotify-liked", tracks, trackListOptions{art: true, album: true, empty: locales.LibraryNoSpotifyLiked()})
			if len(tracks) < first.value.Total {
				label := locales.LibraryLoadMore(count(len(tracks)), count(first.value.Total))
				if s.button(c, "spotify-more", label, false).Disabled(s.loadingMore).Clicked() {
					s.loadingMore = true
					go func(at, offset int) {
						page, err := col.SpotifyLikedTracks(context.Background(), offset)
						s.update(func() { s.tookSpotifyLiked(first, at, page, err) })
					}(first.answers, len(tracks))
				}
			}
		})
}

// tookSpotifyLiked adds a page of liked songs on Spotify that load more
// brought, unless the first page it came after is gone: answer at of
// first.
func (s *shell) tookSpotifyLiked(first *loaded[app.TrackPage], at int, page app.TrackPage, err error) {
	s.loadingMore = false
	switch {
	case err != nil:
		s.notes = append(s.notes, noticeOf(err))
	case s.spotifyLikedOf == first && s.spotifyLikedAt == at:
		s.spotifyLiked = append(s.spotifyLiked, page.Tracks...)
	}
}

func (s *shell) youtubeLibrary(c *ui.Context) {
	col := s.svc.Collection
	s.serviceLibrary(c, "youtube",
		s.youtubePlaylists(),
		s.youtubeAlbums(),
		s.youtubeArtists(),
		func(c *ui.Context) {
			s.youtubeSongsList(c)
			s.sectionTitle(c, locales.LibraryLikedOnYouTube())
			liked := fetch(s, "youtube:liked", col.YouTubeLiked)
			switch {
			case !liked.done:
				s.loading(c)
			case liked.err != nil:
				s.problem(c, liked.err, func() { s.forget("youtube:liked") })
			default:
				// The first page shows at once, and the rest as they come.
				r := s.readOn("youtube:liked", liked)
				s.readLine(c, r, "list")
				if len(r.p.Tracks) > 0 || !r.reading {
					s.trackList(c, "youtube-liked", r.p.Tracks, trackListOptions{art: true, album: true, empty: locales.LibraryNoLikedOnYouTube()})
				}
			}
		})
}
