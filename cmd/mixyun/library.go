package main

import (
	"context"
	"net/url"
	"slices"

	"github.com/egoist/mygo/style"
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
func (s *shell) libraryPage(tab string) {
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
	s.pageScroll(func() {
		if s.phone.on {
			if at < 0 {
				s.phoneLibraryIndex(ids, labels, firstPlugin)
				return
			}
			s.phoneLibraryHeading(labels[selected])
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
			s.pageHeaderCounts(locales.RailLibrary(), labels, counts, &selected)
			if selected != before {
				s.router.Replace(libraryPath(ids[selected]))
			}
		}
		if selected >= firstPlugin {
			s.pluginLibrary(plugins[selected-firstPlugin])
			return
		}
		switch ids[selected] {
		case "liked":
			s.likedSongs(likedSources)
		case "mixes":
			s.mixTiles(playlistSources)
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

// phoneLibraryIndex shows the library's sections as tiles two across, in
// groups: each its icon, bare as the rail's, over its name.
func (s *shell) phoneLibraryIndex(ids, labels []string, firstPlugin int) {
	s.pageHeader(locales.RailLibrary(), nil, nil)
	k := &s.lk
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): .GapX(k.gap / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapX(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .GapY(k.gap / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapY(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(k.gap/2), style.GapY(k.gap/2)).Margin(0, 0, 2*k.gap).Children(func() {
			for _, at := range visible {
				section, label := ids[at], labels[at]
				glyph := libraryIcons[section]
				if at >= firstPlugin {
					glyph = "disc"
				}
				// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): .Radius(k.radiusSm + max(8, 0.75*k.gap)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				tile := s.buttonBase().Style(style.Height(88), style.Padding(14), style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Radius(k.radiusSm+max(8, 0.75*k.gap)), style.Background(k.surface), style.Cursor(style.CursorPointer)).Label(k.words(label))
				// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
				if tile.Pressed() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					tile.Background(k.press)
				}
				tile.OnClick(func() {
					s.navigate(libraryPath(section))
				})
				tile.Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon(glyph)).Style(style.FontSize(24), style.TextColor(k.text))
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					k.labelWeight(ui.Text(k.words(label)).Style(style.FontSize(k.bodySize()), style.SingleLine(true)))
				})
			}
		})
	}
}

func (s *shell) phoneLibraryHeading(title string) {
	s.headTitle = title
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !tabBarNames(s) {
		k := &s.lk
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(k.titleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(k.words(title)).Style(style.Font(k.display), style.FontSize(k.titleSize()), style.FontWeight(style.Weight(k.titleWeight()))).Margin(8, 0, 16)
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

func (s *shell) likedSongs(entries []pluginsources.Entry) {
	k := &s.lk
	lists := [][]media.Track{s.svc.Collection.Liked()}
	pending := false
	for _, entry := range entries {
		key, l := s.pluginLiked(entry.Source)
		pending = showLibraryLoad(s, key, entry.Name, l) || pending
		if l.err == nil && len(l.value) > 0 {
			lists = append(lists, l.value)
		}
	}
	liked := s.libraryLikes.merge(lists)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(liked) == 0 {
		if pending {
			return
		}
		tok := k.tokens()
		// TODO(mygo 1.0): .Gap(tok.Space2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingY(tok.Space4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Gap(tok.Space2), style.Padding(tok.Space4, 0, tok.Space4, 0)).Children(func() {
			// TODO(mygo 1.0): .FontSize(tok.TypeSubtitle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.LibraryNothingLiked())).Style(style.FontSize(tok.TypeSubtitle), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.text))
			// TODO(mygo 1.0): .FontSize(tok.TypeBody) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.LibraryLikedHint()).Style(style.FontSize(tok.TypeBody), style.TextColor(k.muted), style.MaxWidth(640))
		})
		return
	}
	s.likedHead(liked)
	view := s.trackTools("liked", "list", liked)
	s.trackList("liked", view.tracks, trackListOptions{art: true, album: true,
		empty: locales.LibraryNoLikedMatch(s.searching("liked")),
		sourceSlot: func(_ int, t media.Track, current bool) {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if _, _, plugin := media.ParsePluginSource(t.Source); plugin && !s.phone.on {
				ink := k.muted
				if current {
					ink = k.selectedSub
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sourceName(t.Source)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.MaxWidth(96), style.SingleLine(true))
				return
			}
			s.sourceMark(t.Source, current)
		}})
}

// likedHead plays, shuffles and downloads the liked songs, as a
// collection's head does, and tells the top bar of it (headed).
func (s *shell) likedHead(liked []media.Track) {
	d := likedDownload(liked)
	h := barHead{title: locales.RailLikedSongs(), glyph: solidIcons["heart"], download: d,
		play:    func() { s.playAll(liked, false) },
		shuffle: func() { s.shuffled(liked) },
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	row := ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(0, 0, 16)
	s.headed(row, h)
	row.Children(func() {
		s.button("liked-play", locales.LibraryPlay(), true).OnClick(func() {
			h.play()
		})
		s.button("liked-shuffle", locales.LibraryShuffle(), false).OnClick(func() {
			h.shuffle()
		})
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

func (s *shell) mixTiles(entries []pluginsources.Entry) {
	lists := [][]media.Playlist{s.svc.Collection.Playlists()}
	for _, entry := range entries {
		key, l := s.pluginPlaylists(entry.Source)
		showLibraryLoad(s, key, entry.Name, l)
		if l.err == nil {
			lists = append(lists, l.value)
		}
	}
	s.tileWrap(func() {
		if s.newMixTile() {
			s.newMix()
		}
		for _, list := range lists {
			for _, p := range list {
				s.playlistTile("mix-"+p.ID, p)
			}
		}
	})
}

// newMixTile makes a new mix when clicked: a flat tile in the Tiles
// layout, and in the layouts of cards a card as the mixes' beside it, a
// plus where their covers are. It returns whether it was clicked.
func (s *shell) newMixTile() bool {
	k := &s.lk
	about := k.sentence(locales.LibraryNewMixAbout())
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Width(k.tileWidth()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	t := s.buttonBase().Style(style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start), style.Cursor(style.CursorPointer)).Label(locales.RailNewMix())
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !k.cards {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		t.Height(k.tileWidth()).Justify(style.SpaceBetween).Padding(16).Background(k.tile(2)).Radius(k.radius).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.size(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.RailNewMix())).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		return t.Clicked()
	}
	fill := k.surface
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if t.Hovered() {
		fill = k.surface2
	}
	pad := k.cardPad()
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	t.Gap(8).Padding(pad, pad, pad+4).Radius(k.radiusSm + pad).Background(fill).Children(func() {
		// TODO(mygo 1.0): .Size(k.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.tile(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(k.cover), style.Height(k.cover), style.Radius(k.radiusSm), style.Background(k.tile(2)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.cover / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("plus")).Style(style.FontSize(k.cover/4), style.TextColor(k.tileText))
		})
		// TODO(mygo 1.0): .Width(k.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(k.cover), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			k.labelWeight(ui.Text(locales.RailNewMix()).Style(style.FontSize(k.bodySize()), style.SingleLine(true)))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return t.Clicked()
}

func (s *shell) history() {
	k := &s.lk
	plays := s.svc.Collection.History(300)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(plays) == 0 {
		// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.LibraryNoHistory())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.LibraryHistoryHint()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		return
	}
	tracks := make([]media.Track, len(plays))
	for i, p := range plays {
		tracks[i] = p.Track
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Margin(0, 0, 16).Children(func() {
		// TODO(mygo 1.0): this handler changes s.clearingHistory, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("clear-history", locales.LibraryClearHistory(), false).OnClick(func() {
			s.clearingHistory = true
		})
	})
	if s.confirm("clear-history", &s.clearingHistory, locales.LibraryClearHistory(), locales.LibraryClearHistoryQuestion(), locales.LibraryClear()) {
		if err := s.svc.Collection.ClearHistory(); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		}
	}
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
			if s.link("new-youtube-playlist", locales.LibraryNewPlaylist()) {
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
	s.servicePlaylistShelf(key, playlists.value, links, more)
	if len(albums.value) > 0 {
		s.shelf(key+"-albums", locales.LibraryAlbums(), func() {
			groups := s.albumGroups(key+"-album", albums.value)
			s.nearShelfTiles(key+"-albums", len(groups), func(i int) {
				s.albumTile(key+"-album-"+count(i), s.preferredVersion(groups[i]))
			})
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
				// TODO(mygo 1.0): this handler changes s.loadingMore, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("spotify-more", label, false).Disabled(s.loadingMore).OnClick(func() {
					s.loadingMore = true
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
		s.notes = append(s.notes, noticeOf(err))
	case s.spotifyLikedOf == first && s.spotifyLikedAt == at:
		s.spotifyLiked = append(s.spotifyLiked, page.Tracks...)
	}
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
