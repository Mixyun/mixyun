package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

// Only merge the leading recommendation shelf into the heading. An
// explicit arrangement may put another shelf first or hide it entirely.
func (s *shell) phoneHomeLead(places []homePlace) []media.Track {
	if len(places) == 0 {
		return nil
	}
	sh := places[0].shelf
	if sh == nil || sh.pending || sh.key != homeFeatured {
		return nil
	}
	visible, _ := s.shownShelf(sh.shelf)
	return shelfTracks(visible)
}

func (s *shell) phoneHomeHeader(pivots []homeFilter, selected int, pick *ui.Signal[int], tracks []media.Track) {
	k := &s.lk
	ui.Row().Key("home-toolbar").Style(style.Gap(4), style.Align(style.Center), style.Padding(8, 0, 12)).Children(func() {
		s.phoneMenuTrigger()
		ui.Text(locales.HomePhoneForYou()).Style(style.FontSize(k.size(1.25)), style.FontWeight(700), style.Grow(1), style.MinWidth(0), style.MaxLines(2))
		if len(tracks) > 0 {
			b := s.buttonBase().Key("home-play-options").Label(locales.TracksMoreFor(locales.HomePhoneForYou())).Style(style.Width(44), style.Height(44), style.NoShrink(true), style.Radius(22), style.Pressed(style.Background(k.press)))
			b.Children(func() { ui.Icon(phoneIcons["more"]).Style(style.FontSize(20), style.TextColor(k.muted)) })
			b.PopoverMenuButton(func(m *ui.Menu) {
				m.Item(locales.TilesPlay(locales.HomePhoneForYou())).OnClick(func() { s.playAll(tracks, false) })
				m.Item(locales.TilesShuffle(locales.HomePhoneForYou())).OnClick(func() { s.shuffled(tracks) })
			}, s.phoneMenuOptions(b))
		}
		if len(pivots) < 2 {
			return
		}
		label := func(f homeFilter) string {
			if f.source == "" {
				return locales.HomePhoneAllSources()
			}
			return f.label()
		}
		current := label(pivots[selected])
		s.phoneMenuButton("home-source", current, current, func(m *ui.Menu) {
			for i, f := range pivots {
				m.Item(label(f)).Checked(i == pick.Peek()).OnClick(func() { pick.Set(i) })
			}
		}).Style(style.MaxWidth(s.catalogWidth() * 0.42))
	})
}

func phoneHomePlaylist(sh *homeShelf) bool {
	return sh != nil && (sh.key == homeRecommendations || sh.key == homeRecent)
}

func (s *shell) phoneHomePlaylists(lists []*homeShelf) int {
	k := &s.lk
	type playlist struct {
		shelf  *homeShelf
		tracks []media.Track
	}
	var cards []playlist
	for _, sh := range lists {
		visible, _ := s.shownShelf(sh.shelf)
		if tracks := shelfTracks(visible); len(tracks) > 0 {
			cards = append(cards, playlist{sh, tracks})
		}
	}
	if len(cards) == 0 {
		return 0
	}
	ui.Row().Style(style.Gap(12), style.Align(style.Start), style.MarginBottom(16)).Children(func() {
		for _, card := range cards {
			sh, tracks := card.shelf, card.tracks
			openButton := func() ui.Element {
				open := s.buttonBase().Label(sh.title).Style(style.Radius(k.radii.item), style.Pressed(style.Background(k.press)))
				open.OnClick(func() { s.navigate("/home/" + sh.shelf.Key) })
				open.ContextMenu(s.collectionMenu(sh.title, tracks, "", media.SourceLocal, ""))
				return open
			}
			labels := func() {
				ui.Text(sh.title).Style(style.FontSize(k.bodySize()), style.FontWeight(650), style.MaxLines(2))
				ui.Text(locales.LibraryTrackCount(len(tracks))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
			}
			play := func() { s.playAll(tracks, false) }
			if len(cards) == 1 {
				openButton().Key(sh.key).Style(style.Grow(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
					s.homePlaylistArt(tracks, 56)
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(labels)
				})
				s.iconButton(sh.key+"-play", "play", locales.TilesPlay(sh.title), false, 22).Style(style.Width(44), style.Height(44), style.AlignSelf(style.Center), style.NoShrink(true)).OnClick(play)
				continue
			}
			size := (s.catalogWidth() - 12) / 2
			ui.Column().Key(sh.key).Style(style.Width(size), style.MinWidth(0)).Children(func() {
				openButton().Style(style.Direction(style.Vertical), style.Align(style.Start), style.Gap(6)).Children(func() {
					s.homePlaylistArt(tracks, size)
					labels()
				})
				s.buttonBase().Label(locales.TilesPlay(sh.title)).Style(
					style.Position(style.Absolute), style.Top(size-48), style.Left(size-48), style.Width(44), style.Height(44), style.Radius(22),
					style.Background(style.RGBA(0, 0, 0, 0.60)), style.Pressed(style.Background(style.RGBA(0, 0, 0, 0.8))),
				).OnClick(play).Children(func() {
					ui.Icon(phoneIcons["play"]).Style(style.FontSize(19), style.TextColor(style.RGB(255, 255, 255)))
				})
			})
		}
	})
	return len(cards)
}

func (s *shell) homePlaylistArt(tracks []media.Track, size float32) {
	covers := songCovers(tracks)
	switch {
	case len(covers) == 0:
		s.phonePlaylistPlaceholder(size)
	case len(covers) < 4:
		s.cover("home-cover", covers[0].Artwork, size, false)
	default:
		ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(s.lk.radii.item), style.Overflow(style.Clip), style.Columns(style.Repeat(2, style.Fr(1)))).Children(func() {
			for i, t := range covers[:4] {
				s.coverWithRadius("home-cover-"+count(i), t.Artwork, size/2, style.Radius(0))
			}
		})
	}
}

func (s *shell) phoneHomeLinks() {
	k := &s.lk
	ui.Row().Style(style.BorderWidth(1, 0, 0), style.BorderColor(k.border), style.Padding(5, 0), style.MarginBottom(10), style.Wrap(true)).Children(func() {
		stacked := s.catalogWidth() < k.size(21)
		link := func(name, title, label, path string) {
			b := s.buttonBase().Key("home-link-"+name).Label(label).Style(style.Grow(1), style.MinHeight(44), style.Gap(4), style.NoShrink(true), style.Radius(k.radii.item), style.Pressed(style.Background(k.press)))
			if stacked {
				b.Style(style.Direction(style.Vertical), style.Gap(2))
			}
			b.OnClick(func() { s.tick(feelSelection); s.navigate(path) }).Children(func() {
				ink := k.muted
				if name == "liked" {
					ink = style.Hex("#fc5077")
				}
				ui.Icon(phoneIcons[name]).Style(style.FontSize(17), style.TextColor(ink))
				ui.Text(title).Style(style.FontSize(k.captionSize()), style.FontWeight(600), style.SingleLine(true))
			})
		}
		link("liked", locales.LibraryLiked(), locales.RailLikedSongs(), "/library/liked")
		link("mixes", locales.LibraryMixes(), locales.RailYourMixes(), "/library/mixes")
		link("download", locales.RailDownloads(), locales.RailDownloads(), "/library/downloads")
		if s.sourceOn(media.SourceFile) {
			link("folder", locales.HomePhoneLocal(), locales.SourcesFiles(), "/library/computer")
		}
	})
}

// Each horizontal page keeps the queue's reading order across rows.
func (s *shell) phoneHomeTracks(key, title string, tracks []media.Track, links func()) {
	k := &s.lk
	width := s.catalogWidth()
	columns := 2
	if width < k.size(17) || len(tracks) == 1 {
		columns = 1
	}
	rows := min(3, (len(tracks)+columns-1)/columns)
	perPage := columns * rows
	s.shelfWith(key, title, links, func() {
		for start := 0; start < len(tracks); start += perPage {
			ui.Box().Key(key+"-page-"+count(start)).Style(style.Width(width), style.NoShrink(true), style.Columns(style.Repeat(columns, style.Fr(1))), style.Gap(10)).Children(func() {
				for i := start; i < min(start+perPage, len(tracks)); i++ {
					s.phoneHomeTrack(key+"-"+count(i), tracks[i], tracks)
				}
			})
		}
	})
}

func (s *shell) phoneHomeTrack(key string, t media.Track, queue []media.Track) {
	k := &s.lk
	row := s.buttonBase().Key(key).Label(t.Title).Style(style.MinWidth(0), style.MinHeight(46), style.Gap(8), style.Radius(k.radiusSm), style.Pressed(style.Background(k.press)))
	row.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
	var cover ui.Element
	row.OnClick(func() {
		if cur, ok := s.st.Current(); ok && cur.Track.ID == t.ID {
			if !s.st.Playing && !s.st.Loading {
				s.p.Toggle()
			}
			pg := &s.phone.pages
			pg.home = row
			pg.homeCover = cover
			pg.homeToggle = cover
			pg.fromHome = true
			s.openNowSheet()
			return
		}
		s.playFrom(queue, t)
	})
	row.Children(func() {
		ui.Box().Style(style.Width(46), style.Height(46), style.NoShrink(true)).Children(func() {
			cover = s.cover(key+"-cover", t.Artwork, 46, false)
			ui.Show(func() bool {
				cur, ok := s.currentTrack()
				return ok && cur.ID == t.ID
			}, func() {
				ui.Box().Style(
					style.Position(style.Absolute), style.Width(46), style.Height(46), style.Radius(k.radiusSm),
					style.Background(style.RGBA(0, 0, 0, 0.42)), style.Align(style.Center), style.Justify(style.Center),
				).PassThrough(true).Children(func() {
					ui.Icon(phoneIcons["playing"]).Style(style.FontSize(20), style.TextColor(style.RGB(255, 255, 255)))
				})
			})
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.FontWeight(600), style.SingleLine(true))
			line := sourceName(t.Source)
			if artists := names(t.Artists); artists != "" {
				line = artists + " · " + line
			}
			ui.Text(line).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
	})
}

func (s *shell) phoneStartMusic(showPlugins bool) {
	s.sectionTitle(locales.HomeStartHere())
	s.listGroup(func() {
		s.listRow("home-accounts", locales.SettingsTabAccounts(), icon("user"), "/settings/accounts")
		if showPlugins {
			s.listRow("home-plugins", locales.PluginSettingsGetPlugins(), icon("disc"), "/marketplace/plugins")
		}
	})
}
