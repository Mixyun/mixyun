package main

import (
	"context"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/locales"
)

func (s *shell) phoneHomeShortcut(key string, title, caption, label string, glyph *ui.SVG, art []media.Image, onClick func()) ui.Element {
	k := &s.lk
	row := s.buttonBase().Key(key).Style(style.MinHeight(58), style.Padding(6, 4), style.Radius(k.radii.item), style.Gap(12), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer), style.Pressed(style.Background(k.press))).Label(label)
	if onClick != nil {
		row.OnClick(onClick)
	}
	row.Children(func() {
		const size = 40
		if len(art) > 0 {
			s.cover(key+"-shortcut-cover", art, size, false)
		} else {
			ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(glyph).Style(style.FontSize(24), style.TextColor(k.text))
			})
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			k.labelWeight(ui.Text(k.words(title)).Style(style.FontSize(k.bodySize()), style.SingleLine(true)))
			ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(2))
		})
		ui.Icon(icon("chevronRight")).Style(style.FontSize(16), style.TextColor(k.muted), style.NoShrink(true))
	})
	return row
}

// cardPad is the room a filled card leaves around its artwork, and
// tileWidth the width of an art tile: its artwork's, or its card's.
func (k *look) cardPad() float32 {
	if !k.cards {
		return 0
	}
	return max(8, 0.75*k.gap)
}

func (k *look) tileWidth() float32 { return k.cover + 2*k.cardPad() }

func (s *shell) desktopHome() bool { return !s.phone.on && s.pagePath == "/" }

// Align the artwork with its lazy slot even when the window is resized.
func (s *shell) shelfTileSize() (width, pad float32) {
	k := &s.lk
	if s.phone.on && s.pagePath == "/" {
		// Fit whole cards and reserve more title space at larger text sizes.
		available := s.catalogWidth() + k.gap
		columns := max(2, int(available/(max(72, k.size(4.5))+k.gap)))
		width = max(1, available/float32(columns)-k.gap)
		return width, 0
	}
	if !s.desktopHome() {
		return k.tileWidth(), k.cardPad()
	}
	if k.cards {
		pad = k.tokens().Space2
	}
	width = s.catalogWidth()
	target := max(144, k.size(9.5))
	columns := max(1, math.Round(float64((width+k.gap)/(target+k.gap))))
	return (width+k.gap)/float32(columns) - k.gap, pad
}

// sections is the room between the sections of a page: three gaps, 48px
// at Mix's.
func (k *look) sections() float32 { return 3 * k.gap }

// artTile is a square frame of artwork with its title and a subtitle that
// starts with the source mark; round for artists. Hovering shows a play
// circle. onOpen runs when the tile is opened, onPlay when its play circle
// is clicked. In a theme of filled cards, it is a card, a step lighter
// while hovered.
func (s *shell) artTile(key string, art []media.Image, title, subtitle string, source media.Source, round bool, active func() bool, playable bool, menu func(m *ui.Menu), onOpen, onPlay func()) ui.Element {
	return s.artTileWith(key, art, title, subtitle, source, round, active, playable, "play", locales.TilesPlay(title), menu, onOpen, onPlay)
}

// artTileWith is artTile with the icon and the label of its circle: the
// label, with the title after it, is what screen readers hear.
func (s *shell) artTileWith(key string, art []media.Image, title, subtitle string, source media.Source, round bool, active func() bool, playable bool, circle, circleLabel string, menu func(m *ui.Menu), onOpen, onPlay func()) ui.Element {
	k := &s.lk
	width, pad := s.shelfTileSize()
	home := s.desktopHome()
	size := width - 2*pad
	attrs := []style.Attr{
		style.Width(width), style.NoShrink(true), style.Direction(style.Vertical),
		style.Align(style.Start), style.Gap(8), style.Cursor(style.CursorPointer),
	}
	if pad > 0 {
		attrs = append(attrs,
			style.Padding(pad, pad, pad+4), style.Radius(k.radiusSm+pad),
			style.Background(k.surface), style.Hover(style.Background(k.surface2)),
		)
	}
	tile := s.buttonBase().Key(key).Style(attrs...).Label(title)
	if home {
		k.homeCardMotion(tile)
	}
	if menu != nil {
		tile.ContextMenu(menu)
	}
	if onOpen != nil {
		tile.OnClick(onOpen)
	}
	hover := ui.NewSignal(false)
	tile.OnHover(hover.Set)
	rise := ui.AnimateTo(func() float32 {
		if onPhone || hover.Get() {
			return 1
		}
		return 0
	}, k.spring(true))
	tile.Children(func() {
		frame := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
		frame.Children(func() {
			cover := s.cover(key+"-cover", art, size, round)
			if home && k.moves() && !k.fx.litomore && !ui.Current().Preferences().ReduceMotion {
				radius := k.radiusSm
				if round {
					radius = size / 2
				}
				frame.Style(style.Overflow(style.Clip), style.Radius(radius))
				cover.Style(style.Origin(0.5, 0.5), ui.LivePose(func() style.Transform {
					return style.Transform{Scale: 1 + 0.035*rise.Get()}
				}))
			}
			if active != nil {
				ui.Show(active, func() {
					ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: k.accent, Inset: true}), style.Radius(k.radiusSm))
				})
			}
			if playable {
				ui.Show(func() bool { return onPhone || rise.Get() > 0.01 }, func() {
					p := s.buttonBase().Key(key+"-play").Style(
						style.Width(42), style.Height(42), style.Radius(21), style.Background(k.accent),
						style.TextColor(k.accentText), style.Position(style.Absolute), style.Right(8), style.Bottom(8),
						style.Cursor(style.CursorPointer), ui.LiveOpacity(func() float32 {
							if onPhone {
								return 1
							}
							return min(1, rise.Get())
						}),
						style.Dynamic(func() style.Attr {
							r := float32(1)
							if !onPhone {
								r = rise.Get()
							}
							return style.Of(style.X(0), style.Y(12*(1-r)))
						}),
					).Label(circleLabel)
					if home {
						p.Style(style.Shadow(style.BoxShadow{Y: 3, Blur: 10, Spread: -2, Color: style.RGBA(0, 0, 0, 0.32)}))
					}
					compactPlay := s.phone.on && s.pagePath == "/" && circle == "play"
					if compactPlay {
						p.Style(style.Background(style.Transparent), style.Width(44), style.Height(44), style.Right(0), style.Bottom(0))
					}
					p.OnClick(func() {
						if onPlay != nil {
							onPlay()
						}
					})
					p.Children(func() {
						if compactPlay {
							ui.Box().Style(
								style.Position(style.Absolute), style.Bottom(4), style.Right(4), style.Width(24), style.Height(24), style.Radius(12),
								style.Background(style.RGBA(0, 0, 0, 0.54)), style.Align(style.Center), style.Justify(style.Center),
							).Children(func() {
								ui.Icon(phoneIcons["play"]).Style(style.FontSize(13), style.TextColor(style.RGB(255, 255, 255)))
							})
						} else {
							ui.Icon(icon(circle)).Style(style.FontSize(18))
						}
					})
				})
			}
		})
		ui.Column().Style(style.Width(size), style.Gap(2)).Children(func() {
			name := ui.Text(title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
			k.labelWeight(name)
			if home {
				name.Tooltip(title)
			}
			ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
				s.sourceMark(source, false)
				ui.Text(subtitle).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			})
		})
	})
	return tile
}

// shelf is a titled row of tiles that scrolls sideways.
func (s *shell) shelf(key, title string, tiles func()) {
	s.shelfWith(key, title, nil, tiles)
}

// shelfWith is a shelf with links in its title's row, as to make what it
// shows. On desktop Home each step advances a full set of columns.
func (s *shell) shelfWith(key, title string, links, tiles func()) {
	k := &s.lk
	// A shelf of each page keeps its own place: two pages of a kind show
	// at once as one slides in.
	at := s.pagePath + " " + key
	st := s.visitScroll(at)
	width := s.catalogWidth()
	step := 0.8 * width
	bottom, top, padding := k.sections(), float32(0), float32(12)
	home := s.desktopHome()
	if home {
		step = width + k.gap
		bottom, top = k.tokens().Space3, 4
	} else if s.phone.on && s.pagePath == "/" {
		tok := k.tokens()
		bottom, padding = tok.Space4, tok.Space2
	}
	col := ui.Column().Key(key).Style(style.Margin(0, 0, bottom))
	size := col.Size()
	near := col.InView(ui.InViewOptions{Margin: style.Pad(ui.Current().Size().Peek().Height, 0)})
	col.Children(func() {
		ui.Show(func() bool { return size.Get().Height == 0 || near.Get() }, func() {
			if title != "" || links != nil || !s.phone.on {
				s.sectionHead(title, func() {
					if links != nil {
						links()
					}
					if s.phone.on {
						return
					}
					back := s.iconButton(key+"-back", "back", locales.TilesScrollBack(title), false, 18).OnClick(func() {
						st.ScrollTo(max(st.X()-step, 0), 0, ui.Smooth)
					})
					next := s.iconButton(key+"-on", "forward", locales.TilesScrollOn(title), false, 18).OnClick(func() {
						st.ScrollTo(min(st.X()+step, st.MaxX()), 0, ui.Smooth)
					})
					if home {
						dim := style.Disabled(style.Opacity(0.35))
						back.Style(dim).Disabled(func() bool { return st.X() < 0.5 })
						next.Style(dim).Disabled(func() bool { return st.MaxX()-st.X() < 0.5 })
					}
				})
			}
			ui.Row().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Align(style.Start), style.Width(style.Fill), style.Gap(k.gap), style.Padding(top, 0, padding)).TrackScroll(st).Children(tiles)
		}, func() { ui.Box().Style(style.Height(size.Peek().Height)) })
	})
}

// itemTile shows any item of a shelf; tracks are the shelf's, which play
// in order.
func (s *shell) itemTile(key string, it media.Item, tracks []media.Track) {
	switch {
	case it.Album != nil:
		s.albumTile(key, *it.Album)
	case it.Playlist != nil:
		s.playlistTile(key, *it.Playlist)
	case it.Artist != nil:
		s.artistTile(key, *it.Artist)
	case it.Podcast != nil:
		s.podcastTile(key, *it.Podcast)
	case it.Track != nil:
		s.trackTile(key, *it.Track, tracks)
	}
}

func (s *shell) albumTile(key string, a media.Album) {
	var parts []string
	if a.Kind != "" && a.Kind != media.AlbumKindAlbum {
		parts = append(parts, string(a.Kind))
	}
	if a.Year != "" {
		parts = append(parts, a.Year)
	}
	if n := s.versionsLabel(a.ID); n != "" {
		parts = append(parts, n)
	}
	if n := names(a.Artists); n != "" {
		parts = append(parts, n)
	}
	subtitle := strings.Join(parts, " · ")
	if s.phone.on && s.pagePath == "/" && len(a.Artists) > 0 {
		subtitle = names(a.Artists)
	}
	s.artTile(key, a.Artwork, a.Title, subtitle, a.Source, false, nil, true, func(m *ui.Menu) {
		m.Item(locales.TilesOpen()).OnClick(func() {
			s.openAlbum(a.ID)
		})
		m.Item(locales.PlayerPlay()).OnClick(func() {
			s.playAlbum(a.ID)
		})
		if a.Source != media.SourceLocal && a.Source != media.SourceFile {
			m.Item(locales.TilesDownload()).OnClick(func() {
				s.downloadAlbum(a.ID)
			})
		}
		s.editAlbumItem(m, a)
		s.copyLinkItem(m, a.URL)
		s.shareItem(m, albumShare(a))
	}, func() { s.openAlbum(a.ID) }, func() { s.playAlbum(a.ID) })
}

func (s *shell) playlistTile(key string, p media.Playlist) {
	s.playlistTileWith(key, p, nil)
}

// playlistTileWith is a playlist's tile whose menu more ends, if set.
func (s *shell) playlistTileWith(key string, p media.Playlist, more func(m *ui.Menu, p media.Playlist)) {
	s.playlistCard(key, p, true, more)
}

// The source can be named once in the section heading or on each card.
func (s *shell) playlistCard(key string, p media.Playlist, showSource bool, more func(m *ui.Menu, p media.Playlist)) {
	var parts []string
	if _, _, plugin := media.ParsePluginSource(p.Source); showSource && plugin {
		parts = append(parts, sourceName(p.Source))
	}
	if p.Owner != "" && !(s.phone.on && p.Source == media.SourceLocal) {
		parts = append(parts, p.Owner)
	}
	if p.TrackCount > 0 {
		parts = append(parts, locales.TilesTracks(p.TrackCount))
	}
	hidden := tracksHidden(p)
	s.artTile(key, p.Artwork, p.Title, strings.Join(parts, " · "), p.Source, false, nil, !hidden, s.playlistMenu(p, more), func() { s.navigate(playlistPath(p.ID)) }, func() { s.playPlaylist(p.ID) })
}

func (s *shell) playlistMenu(p media.Playlist, more func(*ui.Menu, media.Playlist)) func(*ui.Menu) {
	return func(m *ui.Menu) {
		m.Item(locales.TilesOpen()).OnClick(func() {
			s.navigate(playlistPath(p.ID))
		})
		if !tracksHidden(p) {
			m.Item(locales.PlayerPlay()).OnClick(func() {
				s.playPlaylist(p.ID)
			})
			m.Item(locales.TilesDownload()).OnClick(func() {
				s.downloadPlaylist(p.ID)
			})
		}
		s.copyLinkItem(m, p.URL)
		s.shareItem(m, playlistShare(p))
		s.changeCoverItem(m, p)
		if more != nil {
			more(m, p)
		}
	}
}

func (s *shell) artistTile(key string, a media.Artist) {
	sub := a.Subtitle
	if sub == "" {
		sub = locales.TopbarKindArtist()
	}
	// The circle shuffles all the artist's songs, as their page's does.
	s.artTileWith(key, a.Artwork, a.Name, sub, a.Source, true, nil, true, "shuffle", locales.TilesShuffle(a.Name), func(m *ui.Menu) {
		m.Item(locales.TilesOpen()).OnClick(func() {
			s.navigate(artistPath(a.ID))
		})
		m.Item(locales.PlayerPlay()).OnClick(func() {
			playArtistID(s, a.ID, false)
		})
		m.Item(locales.PlayerShuffle()).OnClick(func() {
			playArtistID(s, a.ID, true)
		})
		s.followItem(m, a)
		s.copyLinkItem(m, a.URL)
	}, func() { s.navigate(artistPath(a.ID)) }, func() { playArtistID(s, a.ID, true) })
}

func (s *shell) trackTile(key string, t media.Track, queue []media.Track) {
	active := func() bool { cur, ok := s.currentTrack(); return ok && cur.ID == t.ID }
	s.artTile(key, t.Artwork, t.Title, names(t.Artists), t.Source, false, active, true, func(m *ui.Menu) { s.trackMenu(m, t) }, func() { s.openShelfTrack(t, queue) }, func() { s.playFrom(queue, t) })
}

func (s *shell) openShelfTrack(t media.Track, queue []media.Track) {
	if t.Album != nil && t.Album.ID != "" {
		s.navigate(albumPath(t.Album.ID))
		return
	}
	s.playFrom(queue, t)
}

// playFrom plays tracks from t.
func (s *shell) playFrom(tracks []media.Track, t media.Track) {
	for i, tr := range tracks {
		if tr.ID == t.ID {
			s.playTracks(tracks, i)
			return
		}
	}
	s.playTracks([]media.Track{t}, 0)
}

// playAlbum and playPlaylist fetch what a collection holds, and play it.
func (s *shell) playAlbum(id string) {
	album := s.albumToPlay(id)
	s.playCollection(func(ctx context.Context) ([]media.Track, error) {
		a, err := album(ctx)
		return a.Tracks, err
	})
}

func (s *shell) playPlaylist(id string) {
	s.playCollection(func(ctx context.Context) ([]media.Track, error) {
		p, err := s.svc.Catalog.Playlist(ctx, id)
		return p.Tracks, err
	})
}

func (s *shell) playCollection(load func(ctx context.Context) ([]media.Track, error)) {
	go func() {
		tracks, err := load(context.Background())
		s.update(func() {
			switch {
			case err != nil:
				s.pushNote(noticeOf(err))
			case len(tracks) == 0:
				s.pushNote(player.Notice{Message: locales.TilesNothingToPlay()})
			default:
				s.playAll(tracks, false)
			}
		})
	}()
}

func shelfTracks(sh media.Shelf) []media.Track {
	var tracks []media.Track
	for _, it := range sh.Items {
		if it.Track != nil {
			tracks = append(tracks, *it.Track)
		}
	}
	return tracks
}

// itemShelf shows the shelf sh, keyed key: a row of its tiles, whose
// tracks play as one queue.
func (s *shell) itemShelf(key string, sh media.Shelf) {
	// What the settings hide doesn't show (explicit.go).
	sh, shows := s.shownShelf(sh)
	if !shows {
		return
	}
	tracks := shelfTracks(sh)
	var links func()
	if len(tracks) > 0 {
		// The buttons play what the page's buttons do: PlayAll, in order.
		links = func() {
			s.iconButton(key+"-play", "play", locales.TilesPlay(sh.Title), false, 18).OnClick(func() {
				s.playAll(tracks, false)
			})
			if len(tracks) > 1 {
				s.iconButton(key+"-shuffle", "shuffle", locales.TilesShuffle(sh.Title), false, 18).OnClick(func() {
					s.shuffled(tracks)
				})
			}
		}
	}
	if s.phone.on && s.pagePath == "/" && len(tracks) > 0 && len(tracks) == len(sh.Items) {
		rows := 3
		if sh.Key == "recent" && sh.Source == media.SourceLocal {
			rows = 2
		}
		s.phoneHomeTracks(key, sh.Title, tracks, links, rows)
		return
	}
	if s.desktopHome() && sh.Source == media.SourceLocal && sh.Key == "recent" && len(tracks) == len(sh.Items) && len(tracks) > 0 {
		s.homeRecentTracks(key, sh.Title, tracks, links)
		return
	}
	s.shelfWith(key, sh.Title, links, func() {
		s.nearShelfTiles(key, len(sh.Items), func(j int) { s.itemTile(key+"-"+count(j), sh.Items[j], tracks) })
	})
}

// nearShelfTiles keeps each card's width in the horizontal scroller and
// mounts its artwork and controls as it comes within one pane of the view.
func (s *shell) nearShelfTiles(key string, n int, tile func(i int)) {
	w, pad := s.shelfTileSize()
	pane := s.paneWidth()
	margin := ui.InViewOptions{Margin: style.Pad(ui.Current().Size().Peek().Height, pane)}
	// InView reports after layout. Seed only the visible span from the
	// saved offset so a restyle paints cached covers on its first frame.
	var x float32
	if st := s.shelfScroll[s.pagePath+" "+key]; st != nil {
		x = ui.Untrack(st.X)
	}
	step := w + s.lk.gap
	x = min(x, max(0, float32(n)*step-s.lk.gap-s.catalogWidth()))
	for i := range n {
		slot := ui.Column().Key(key+"-tile-"+count(i)).Style(style.Width(w), style.NoShrink(true))
		near := slot.InView(margin)
		shown := near.Get
		left := float32(i) * step
		if left+w >= x-step && left <= x+pane {
			size := slot.Size()
			shown = func() bool { return near.Get() || size.Get().Width == 0 }
		}
		slot.Children(func() {
			ui.Show(shown, func() { tile(i) }, func() { ui.Box().Style(style.Height(w - 2*pad)) })
		})
	}
}
