package main

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

// librarySections are the library's pivots, by their paths' last part.
var librarySections = []string{"liked", "mixes", "podcasts", "artists", "downloads", "computer", "history", "disliked", "spotify", "youtube", "navidrome", "nas", "jellyfin"}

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

// Plugin libraries have their own detail pages, outside the category strip.
func libraryCategory(path string) bool {
	id, ok := strings.CutPrefix(path, "/library/")
	return path == "/library" || ok && slices.Contains(librarySections, id)
}

// libraryPage shows liked songs, the user's mixes, the history, the songs
// they dislike once there are any, and the libraries of their music sources.
func (s *shell) libraryPage(tab string) {
	accounts := s.accounts()
	var nas *app.NASLibrary
	if s.sourceOn(media.SourceNAS) {
		nas = s.nasIndex()
	}
	disliked := s.svc.Collection.Disliked()
	plugins := s.pluginLibraryEntries()
	likedSources, playlistSources := s.librarySources(plugins)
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
	selected := max(slices.Index(ids, tab), 0)
	root := s.phone.on && (tab == "" || !ui.Untrack(s.router.CanGoBack) && selected < firstPlugin)
	if root {
		s.phoneLibraryTabs(ids, labels, selected, firstPlugin)
	}
	s.pageScroll(func() {
		if s.phone.on {
			if !root {
				s.phoneHeading(labels[selected], nil)
			}
		} else {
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
			sel := ui.NewSignal(selected)
			ui.Watch(sel.Get, func(v, prev int) {
				if v != prev && v >= 0 && v < len(ids) {
					s.router.Replace(libraryPath(ids[v]))
				}
			})
			s.pageHeaderCounts(locales.RailLibrary(), labels, counts, sel)
		}
		if selected >= firstPlugin {
			s.pluginLibrary(plugins[selected-firstPlugin])
			return
		}
		switch ids[selected] {
		case "liked":
			s.likedSongs(likedSources)
		case "mixes":
			s.mixTiles(playlistSources, root)
		case "podcasts":
			s.podcastLibrary()
		case "artists":
			s.artistLibrary()
		case "downloads":
			s.downloadsLibrary()
		case "computer":
			s.computerLibrary()
		case "history":
			s.history()
		case "disliked":
			s.dislikedSongs(disliked)
		case "spotify":
			s.spotifyLibrary()
		case "youtube":
			s.youtubeLibrary()
		case "navidrome":
			s.navidromeLibrary()
		case "nas":
			s.nasLibrary(nas)
		case "jellyfin":
			s.jellyfinLibrary()
		}
	})
}

// Library categories share one history entry. Links from Home and the
// drawer still open standalone pages with a way back to their origin.
func (s *shell) phoneLibraryTabs(ids, labels []string, selected, firstPlugin int) {
	k := &s.lk
	active := ids[selected]
	var order []int
	for _, id := range []string{"liked", "history", "mixes", "artists", "downloads"} {
		if i := slices.Index(ids, id); i >= 0 {
			order = append(order, i)
		}
	}
	for i := range firstPlugin {
		if !slices.Contains(order, i) {
			order = append(order, i)
		}
	}
	selectTab := func(id string) {
		if id == active {
			return
		}
		s.tick(feelSelection)
		path := libraryPath(id)
		if id == "liked" {
			path = "/library"
		}
		s.router.Replace(path)
	}
	ui.Column().Key("library-header").Style(style.NoShrink(true), style.Padding(0, k.gutter, 8)).Children(func() {
		s.phoneHeading(locales.RailLibrary(), func() {
			s.phoneHeaderButton("library-new", "plus", locales.RailNewMix()).OnClick(s.newMix)
		})
		ui.Row().Style(style.Align(style.Center)).Children(func() {
			if s.phone.libraryStrip == nil {
				s.phone.libraryStrip = ui.NewScrollState()
			}
			row := ui.Row().TrackScroll(s.phone.libraryStrip).Role(ui.RoleTabList).Style(style.Grow(1), style.MinWidth(0), style.Gap(10), style.Overflow(style.ScrollX), style.Height(44), style.Padding(0, 14, 0, 0))
			row.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: style.RGB(0, 0, 0)}, {Color: style.RGB(0, 0, 0), At: 0.94}, {Color: style.Transparent, At: 1},
			}}})
			row.Children(func() {
				for _, i := range order {
					id, label := ids[i], k.words(labels[i])
					b := s.buttonBase().Key("library-"+id).Role(ui.RoleTab).Label(label).AccessSelected(id == active).
						Style(style.Height(44), style.MinWidth(44), style.NoShrink(true), style.Padding(0, 4), style.TextColor(k.muted), style.Pressed(style.Background(k.press)))
					if id == active {
						b.Style(style.TextColor(k.text))
						// A refresh (for example, plugin data arriving) must not
						// undo a manual pan of the strip.
						ui.AfterFrame(func() {
							clip := row.Bounds()
							if clip.W == 0 || s.phone.libraryShown == id && s.phone.libraryWidth == clip.W {
								return
							}
							s.phone.libraryShown, s.phone.libraryWidth = id, clip.W
							tab := b.Bounds()
							if tab.X < clip.X || tab.X+tab.W > clip.X+clip.W-12 {
								b.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
							}
						})
					}
					b.OnClick(func() { selectTab(id) }).Children(func() {
						ui.Text(label).Style(style.FontSize(k.bodySize()), style.FontWeight(600), style.SingleLine(true))
						if id == active {
							ui.Box().Style(style.Position(style.Absolute), style.Bottom(0), style.Left(0), style.Right(0), style.Align(style.Center)).PassThrough(true).Children(func() {
								ui.Box().Style(style.Width(22), style.Height(3), style.Radius(2), style.Background(k.text)).PassThrough(true)
							})
						}
					})
				}
			})
			more := s.iconButton("library-sections", "chevronDown", locales.CompactHeadMore(locales.RailLibrary()), false, 20).Style(style.Width(44), style.Height(44), style.NoShrink(true))
			opts := s.phoneMenuOptions(more)
			// A short screen may have more plugin sources than fit below the strip.
			opts.Panel = style.Of(opts.Panel, style.Overflow(style.Scroll))
			more.PopoverMenuButton(func(m *ui.Menu) {
				for _, i := range order {
					m.Item(labels[i]).Checked(i == selected).OnClick(func() { selectTab(ids[i]) })
				}
				if firstPlugin < len(ids) {
					m.Separator()
				}
				for i, id := range ids[firstPlugin:] {
					m.Item(labels[firstPlugin+i]).OnClick(func() { s.navigate(libraryPath(id)) })
				}
			}, opts)
		})
	})
}

// librarySectionOn tells whether the music source of the library's pivot
// sec is on: the pivots of no source always are.
func (s *shell) librarySectionOn(sec string) bool {
	switch sec {
	case "spotify":
		return s.sourceOn(media.SourceSpotify)
	case "youtube":
		return s.sourceOn(media.SourceYouTube)
	case "navidrome":
		return s.sourceOn(media.SourceNavidrome)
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

func (s *shell) likedSongs(entries []librarySource) {
	k := &s.lk
	lists := [][]media.Track{s.svc.Collection.Liked()}
	var pages []likedPageSource
	var failure error
	// Keep the controls and the working sources in place while a source
	// signs in, loads its first page or offers a retry below the tracks.
	var notices []func()
	for _, entry := range entries {
		if entry.account != nil {
			if entry.account.err != nil {
				failure = entry.account.err
			}
			notices = append(notices, func() { entry.waiting(s) })
			continue
		}
		key, l := s.pluginLiked(entry.Source)
		if !l.done || l.err != nil {
			if l.err != nil {
				failure = l.err
			}
			notices = append(notices, func() { showLibraryLoad(s, key, entry.Name, l) })
			continue
		}
		if l.value.Next != nil || l.pending {
			pages = append(pages, likedPageSource{key, entry.Name, entry.Source, l})
			if l.value.failure != nil {
				failure = l.value.failure
			}
		}
		if len(l.value.Tracks) > 0 {
			lists = append(lists, l.value.Tracks)
		}
	}
	defer func() {
		for _, show := range notices {
			show()
		}
		s.likedFooter("liked", pages)
	}()
	incomplete := len(notices)+len(pages) > 0
	liked := s.libraryLikes.merge(lists)
	s.finishLiked(liked, incomplete, failure)
	if len(liked) == 0 {
		if incomplete {
			return
		}
		tok := k.tokens()
		ui.Column().Style(style.Gap(tok.Space2), style.Padding(tok.Space4, 0, tok.Space4, 0)).Children(func() {
			ui.Text(k.words(locales.LibraryNothingLiked())).Style(style.FontSize(tok.TypeSubtitle), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.text))
			ui.Text(locales.LibraryLikedHint()).Style(style.FontSize(tok.TypeBody), style.TextColor(k.muted), style.MaxWidth(640))
		})
		return
	}
	s.likedHead(liked, incomplete)
	view := s.trackTools("liked", "list", liked)
	if len(view.tracks) == 0 && incomplete {
		return
	}
	s.trackList("liked", view.tracks, trackListOptions{art: true, album: true,
		empty: locales.LibraryNoLikedMatch(s.searching("liked")),
		sourceSlot: func(_ int, t media.Track, current bool) {
			if s.phone.on {
				return
			}
			if _, _, plugin := media.ParsePluginSource(t.Source); plugin {
				ink := k.muted
				if current {
					ink = k.selectedSub
				}
				ui.Text(sourceName(t.Source)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.MaxWidth(96), style.SingleLine(true))
				return
			}
			s.sourceMark(t.Source, current)
		}})
}

// likedHead plays, shuffles and downloads the liked songs, as a
// collection's head does, and tells the top bar of it (headed).
func (s *shell) likedHead(liked []media.Track, incomplete bool) {
	d := likedDownload(liked)
	h := barHead{title: locales.RailLikedSongs(), glyph: solidIcons["heart"], download: d,
		play:    func() { s.playAll(liked, false) },
		shuffle: func() { s.shuffled(liked) },
	}
	if incomplete {
		h.play = func() { s.whenLiked(playLikes) }
		h.shuffle = func() { s.whenLiked(shuffleLikes) }
		d.loadAll = func() { s.whenLiked(downloadLikes) }
	}
	row := ui.Row().Style(style.Gap(8), style.Wrap(true), style.Margin(0, 0, 16))
	if s.phone.on {
		row.Style(style.Margin(0))
	}
	s.headed(row, h)
	row.Children(func() {
		play := s.button("liked-play", locales.LibraryPlay(), true).OnClick(h.play)
		if s.phone.on {
			play.Style(style.Grow(1), style.Height(48))
			s.round("liked-shuffle", "shuffle", locales.LibraryShuffle(), false, false, 48, 22).OnClick(h.shuffle)
		} else {
			s.button("liked-shuffle", locales.LibraryShuffle(), false).OnClick(h.shuffle)
		}
		s.downloadButton(d)
	})
}

// dislikedSongs lists the songs the user dislikes, whose menus take the
// dislike back.
func (s *shell) dislikedSongs(disliked []media.Track) {
	view := s.trackTools("disliked", "list", disliked)
	s.trackList("disliked", view.tracks, trackListOptions{art: true, album: true,
		empty: locales.LibraryNoDislikedMatch(s.searching("disliked"))})
}

func (s *shell) mixTiles(entries []librarySource, phoneRoot bool) {
	lists := [][]media.Playlist{s.svc.Collection.Playlists()}
	var groups []bilibiliGroup
	incomplete := false
	for _, entry := range entries {
		if entry.waiting(s) {
			incomplete = true
			continue
		}
		key, l := s.pluginPlaylists(entry.Source)
		if showLibraryLoad(s, key, entry.Name, l) {
			incomplete = true
			continue
		}
		if entry.Source == bilibiliSource {
			groups = bilibiliGroups(l.value)
		} else {
			lists = append(lists, l.value)
		}
	}
	if s.phone.on {
		if phoneRoot && !incomplete && len(groups) == 0 && !slices.ContainsFunc(lists, func(list []media.Playlist) bool { return len(list) > 0 }) {
			s.emptyLine(locales.HomeEditNoPlaylists())
		}
		s.phoneMixList(lists, !phoneRoot)
	} else {
		s.tileWrap(func() {
			s.newMixTile()
			for _, list := range lists {
				for _, p := range list {
					s.playlistTile("mix-"+p.ID, p)
				}
			}
		})
	}
	for _, group := range groups {
		s.bilibiliSection(group)
	}
}

// newMixTile makes a new mix when clicked: a flat tile in the Tiles
// layout, and in the layouts of cards a card as the mixes' beside it, a
// plus where their covers are.
func (s *shell) newMixTile() {
	k := &s.lk
	about := k.sentence(locales.LibraryNewMixAbout())
	attrs := []style.Attr{style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start), style.Cursor(style.CursorPointer)}
	if !k.cards {
		attrs = append(attrs, style.Height(k.tileWidth()), style.Justify(style.SpaceBetween), style.Padding(16), style.Background(k.tile(2)), style.Radius(k.radius))
	} else {
		pad := k.cardPad()
		attrs = append(attrs, style.Gap(8), style.Padding(pad, pad, pad+4), style.Radius(k.radiusSm+pad), style.Background(k.surface), style.Hover(style.Background(k.surface2)))
	}
	t := s.buttonBase().Style(attrs...).Label(locales.RailNewMix())
	t.OnClick(func() { s.newMix() })
	t.Children(func() {
		if !k.cards {
			ui.Text(k.words(locales.RailNewMix())).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText))
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText))
			return
		}
		ui.Box().Style(style.Width(k.cover), style.Height(k.cover), style.Radius(k.radiusSm), style.Background(k.tile(2)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icon("plus")).Style(style.FontSize(k.cover/4), style.TextColor(k.tileText))
		})
		ui.Column().Style(style.Width(k.cover), style.Gap(2)).Children(func() {
			k.labelWeight(ui.Text(locales.RailNewMix()).Style(style.FontSize(k.bodySize()), style.SingleLine(true)))
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
	})
}

var clearingHistorySignals = map[*shell]*ui.Signal[bool]{}

func (s *shell) clearingHistorySignal() *ui.Signal[bool] {
	sig := clearingHistorySignals[s]
	if sig == nil {
		sig = ui.NewSignal(false)
		clearingHistorySignals[s] = sig
	}
	return sig
}

func (s *shell) history() {
	k := &s.lk
	plays := s.svc.Collection.History(300)
	if len(plays) == 0 {
		ui.Text(k.words(locales.LibraryNoHistory())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		ui.Text(locales.LibraryHistoryHint()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		return
	}
	if s.phone.on {
		s.phonePlaylistRow(homeRecent, "/library/history/recent", 56)
	}
	tracks := make([]media.Track, len(plays))
	for i, p := range plays {
		tracks[i] = p.Track
	}
	ui.Row().Style(style.Margin(0, 0, 16)).Children(func() {
		s.button("clear-history", locales.LibraryClearHistory(), false).OnClick(func() {
			s.clearingHistorySignal().Set(true)
		})
	})
	s.confirm("clear-history", s.clearingHistorySignal(), locales.LibraryClearHistory(), locales.LibraryClearHistoryQuestion(), locales.LibraryClear(), func() {
		if err := s.svc.Collection.ClearHistory(); err != nil {
			s.pushNote(noticeOf(err))
		}
		s.refreshPageView()
	})
	s.trackList("history", tracks, trackListOptions{art: true, album: true})
}

// serviceLibrary shows a service's playlists, albums and followed artists,
// then its liked songs. A list that came in part shows what came, and
// says how much, with Try again.
func (s *shell) serviceLibrary(key string,
	playlists *loaded[[]media.Playlist], albums *loaded[[]media.Album], artists *loaded[[]media.Artist],
	liked func()) {
	for _, l := range []error{playlists.err, albums.err, artists.err} {
		if _, short := media.Short(l); l != nil && !short {
			s.problem(l, func() {
				s.forget(key + ":playlists")
				s.forget(key + ":albums")
				s.forget(key + ":artists")
			})
			break
		}
	}
	source := media.Source(key)
	s.shortListLine(key+"-playlists", "playlists", source, playlists.err, func() { s.refetch(key + ":playlists") })
	s.shortListLine(key+"-albums", "albums", source, albums.err, func() { s.refetch(key + ":albums") })
	s.shortListLine(key+"-artists", "artists", source, artists.err, func() { s.refetch(key + ":artists") })
	if !playlists.done || !albums.done || !artists.done {
		s.loading()
	}
	// The user makes playlists on YouTube Music: theirs show, if none yet,
	// or those that came of a list that came in part.
	var links func()
	if key == "youtube" && playlists.done && listCame(playlists.err) {
		links = func() {
			link := s.linkOf(s.lk.sentence(locales.LibraryNewPlaylist()), "").Style(style.FontSize(s.lk.smallSize()))
			link.OnClick(func() {
				s.promptName(locales.LibraryNewYouTubePlaylist(), locales.RailName(), "", locales.RailCreate(), func(name string) {
					s.createYouTubePlaylist(name, nil, func(p media.Playlist) { s.navigate(playlistPath(p.ID)) })
				})
			})
		}
	}
	// The tiles of YouTube Music's playlists delete those the user made,
	// or take out of the library those they saved: of its shelves, only
	// this one, which shows them gone at once.
	var more func(m *ui.Menu, p media.Playlist)
	if key == "youtube" {
		more = s.youtubeLibraryItems
	}
	s.servicePlaylistShelf(key, playlists.value, links, more)
	if len(albums.value) > 0 {
		s.shelf(key+"-albums", locales.LibraryAlbums(), func() {
			s.albumShelfTiles(key+"-albums", albums.value)
		})
	}
	if len(artists.value) > 0 {
		s.shelf(key+"-artists", locales.LibraryArtistsFollowed(), func() {
			s.nearShelfTiles(key+"-artists", len(artists.value), func(i int) {
				s.artistTile(key+"-artist-"+count(i), artists.value[i])
			})
		})
	}
	liked()
}

func (s *shell) servicePlaylistShelf(key string, playlists []media.Playlist, links func(), more func(*ui.Menu, media.Playlist)) {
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
		s.shelfWith(key+"-playlists", locales.LibraryPlaylists(), links, func() {
			s.nearShelfTiles(key+"-playlists", len(own), func(j int) {
				i := own[j]
				s.playlistTileWith(key+"-playlist-"+count(i), playlists[i], more)
			})
		})
	}
	s.collaborationsShelf(key, playlists, more)
}

func (s *shell) spotifyLibrary() {
	col := s.svc.Collection
	s.serviceLibrary("spotify",
		fetch(s, "spotify:playlists", col.SpotifyPlaylists),
		fetch(s, "spotify:albums", col.SpotifyAlbums),
		fetch(s, "spotify:artists", col.SpotifyArtists),
		func() {
			s.sectionTitle(locales.LibraryLikedOnSpotify())
			first := fetch(s, "spotify:liked", func(ctx context.Context) (app.TrackPage, error) { return col.SpotifyLikedTracks(ctx, 0) })
			switch {
			case !first.done:
				s.loading()
				return
			case first.err != nil:
				s.problem(first.err, func() { s.forget("spotify:liked") })
				return
			}
			// The pages loaded past the first follow the first page that
			// came last: one of a refresh, a try again or another account
			// starts the list again.
			if s.spotifyLikedOf != first || s.spotifyLikedAt != first.answers {
				s.spotifyLiked, s.spotifyLikedOf, s.spotifyLikedAt = slices.Clip(first.value.Tracks), first, first.answers
			}
			tracks := s.spotifyLiked
			s.trackList("spotify-liked", tracks, trackListOptions{art: true, album: true, empty: locales.LibraryNoSpotifyLiked()})
			if len(tracks) < first.value.Total {
				label := locales.LibraryLoadMore(count(len(tracks)), count(first.value.Total))
				s.button("spotify-more", label, false).Disabled(s.loadingMore).OnClick(func() {
					s.loadingMore = true
					s.refreshPageView()
					go func(at, offset int) {
						page, err := col.SpotifyLikedTracks(context.Background(), offset)
						s.update(func() { s.tookSpotifyLiked(first, at, page, err) })
					}(first.answers, len(tracks))
				})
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
		s.pushNote(noticeOf(err))
	case s.spotifyLikedOf == first && s.spotifyLikedAt == at:
		s.spotifyLiked = append(s.spotifyLiked, page.Tracks...)
	}
	s.refreshPageView()
}

func (s *shell) youtubeLibrary() {
	col := s.svc.Collection
	s.serviceLibrary("youtube",
		s.youtubePlaylists(),
		s.youtubeAlbums(),
		s.youtubeArtists(),
		func() {
			s.youtubeSongsList()
			s.sectionTitle(locales.LibraryLikedOnYouTube())
			liked := fetch(s, "youtube:liked", col.YouTubeLiked)
			switch {
			case !liked.done:
				s.loading()
			case liked.err != nil:
				s.problem(liked.err, func() { s.forget("youtube:liked") })
			default:
				// The first page shows at once, and the rest as they come.
				r := s.readOn("youtube:liked", liked)
				s.readLine(r, "list")
				if len(r.p.Tracks) > 0 || !r.reading {
					s.trackList("youtube-liked", r.p.Tracks, trackListOptions{art: true, album: true, empty: locales.LibraryNoLikedOnYouTube()})
				}
			}
		})
}
