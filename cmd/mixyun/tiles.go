package main

import (
	"context"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// tileSpan is how many columns and rows of the tile grid a tile takes.
type tileSpan struct{ cols, rows int }

var (
	tileSmall = tileSpan{1, 1}
	tileWide  = tileSpan{2, 1}
	tileTall  = tileSpan{1, 2}
	tileLarge = tileSpan{2, 2}
)

// Reserve enough room for each shortcut's label at the chosen text size.
func (s *shell) tileGrid(tiles func(columns int)) {
	if s.phone.on {
		s.listGroup(func() { tiles(1) })
		return
	}
	k := &s.lk
	tok := k.tokens()
	width := min(s.discoveryWidth(), tileGridMax)
	columns := 4
	if width < 4*k.size(11)+3*tok.Space3 {
		columns = 2
	}
	if width < 2*k.size(9)+tok.Space3 {
		columns = 1
	}
	// TODO(mygo 1.0): .GapX(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapX(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .GapY(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapY(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Box().Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(tok.Space3), style.GapY(tok.Space3), style.MaxWidth(tileGridMax), style.Margin(0, 0, tok.Space6)).Children(func() { tiles(columns) })
}

// tileGridMax is the widest the tile grid grows.
const tileGridMax = 1600

// tileRow is the height of a row of tiles: 150px in a grid 1040px wide or
// narrower, and as much taller as the grid is wider, so tiles keep their
// shape in a big window.
func (s *shell) tileRow() float32 {
	w := min(s.paneWidth()-2*s.lk.gutter, tileGridMax)
	return max(150, w*150/1040)
}

// flatTile is a tile of the user's own, as "Liked songs". In the Tiles
// layout it is a flat field of one tile colour with a lowercase light
// title at its top left and a small caption at its foot; art, when given,
// prints faintly under the words. In the layouts of cards it is a card
// (cardTile).
func (s *shell) flatTile(key string, tone int, span tileSpan, columns int, title, caption, label string, glyph *ui.SVG, art []media.Image, onClick func()) ui.Element {
	if s.phone.on {
		return s.phoneHomeShortcut(key, title, caption, label, glyph, art, onClick)
	}
	k := &s.lk
	if columns < 4 {
		span.cols, span.rows = min(span.cols, columns), 1
	}
	attrs := []style.Attr{
		style.ColumnSpan(int16(span.cols)), style.RowSpan(int16(span.rows)),
		style.Radius(k.radius), style.Cursor(style.CursorPointer), style.Overflow(style.Clip),
	}
	if k.moves() {
		attrs = append(attrs, style.Pressed(style.Scale(0.97)), ui.Animate(&ui.Transition{Animation: k.spring(true), Pose: true}))
	} else {
		attrs = append(attrs, style.Pressed(style.Scale(0.97)))
	}
	if columns < 4 && k.cards {
		tok := k.tokens()
		attrs = append(attrs,
			style.MinHeight(88), style.Padding(tok.Space4), style.Gap(tok.Space3),
			style.Align(style.Center), style.Justify(style.Start),
			style.Background(k.surface), style.Hover(style.Background(k.surface2)),
		)
		t := s.buttonBase().Key(key).Style(attrs...).Label(label)
		if onClick != nil {
			t.OnClick(onClick)
		}
		t.Children(func() {
			if len(art) > 0 {
				s.cover(key+"-cover", art, 56, false)
			} else {
				ui.Box().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Radius(k.round(40)), style.Background(k.tile(tone)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(glyph).Style(style.FontSize(20), style.TextColor(k.tileText))
				})
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(tok.Space1)).Children(func() {
				ui.Text(k.words(title)).Style(style.FontSize(tok.TypeBody), style.FontWeight(600), style.TextColor(k.text))
				if caption != "" {
					ui.Text(caption).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted), style.MaxLines(2)).Tooltip(caption)
				}
			})
		})
		return t
	}
	attrs = append(attrs, style.MinHeight(s.tileRow()), style.Justify(style.SpaceBetween))
	large := span.cols > 1 && span.rows > 1
	pane := s.paneWidth()
	size := min(max(24, 0.034*pane), 38) * k.scale
	if large {
		size = min(max(32, 0.056*pane), 60) * k.scale
	}
	leading := float32(0.95)
	if k.headings != headingsLight {
		size, leading = min(max(20, 0.022*pane), 28)*k.scale, 1.1
		if large {
			size = min(max(28, 0.036*pane), 44) * k.scale
		}
	}
	if k.cards {
		t := s.buttonBase().Key(key).Style(append(attrs, style.Align(style.Start))...).Label(label)
		if onClick != nil {
			t.OnClick(onClick)
		}
		s.cardTile(t, tone, large, k.words(title), caption, glyph, art, size)
		return t
	}
	attrs = append(attrs,
		style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween),
		style.Padding(16), style.Background(k.tile(tone)),
	)
	t := s.buttonBase().Key(key).Style(attrs...).Label(label)
	if onClick != nil {
		t.OnClick(onClick)
	}
	shows := len(art) > 0 && s.inView(t)
	t.Children(func() {
		if shows {
			if b := s.art.get(artworkURL(art, 600), 600); b != nil {
				ui.Image(b).Fit(ui.Cover).Grayscale(true).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Opacity(0.22))
			}
		}
		if texture, ink := k.fx.texture, k.tileText; texture != "" {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true).
				Draw(func(p *ui.Painter, r ui.Rect) { paintTexture(p, r, texture, ink) })
		}
		ui.Text(k.words(title)).Style(style.FontSize(size), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LineHeight(leading), style.LetterSpacing(k.tracking(-0.02, size)), style.TextColor(k.tileText))
		if caption != "" {
			ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText), style.MaxWidth(style.Percent(66)), style.MaxLines(4))
		}
	})
	return t
}

func (s *shell) phoneHomeShortcut(key string, title, caption, label string, glyph *ui.SVG, art []media.Image, onClick func()) ui.Element {
	k := &s.lk
	row := s.buttonBase().Key(key).Style(style.MinHeight(58), style.Padding(8, 12), style.Gap(12), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer), style.Pressed(style.Background(k.press))).Label(label)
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

// cardTile fills t, a tile of the user's own, as the layouts of cards
// show one: a card as the covers' are, a step lighter while hovered. Art
// fills its right side as it is, beside the title and a play button over
// the caption; without art, glyph shows in a shape of tile colour tone,
// over the title of size and the caption.
func (s *shell) cardTile(t ui.Element, tone int, large bool, title, caption string, glyph *ui.SVG, art []media.Image, size float32) {
	k := &s.lk
	tok := k.tokens()
	pad := tok.Space4
	t.Style(
		style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween),
		style.Padding(pad), style.Gap(tok.Space3),
		style.Background(k.surface), style.Hover(style.Background(k.surface2)),
	)
	heading := func() {
		ui.Text(title).Style(style.FontSize(size), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LineHeight(1.1), style.LetterSpacing(k.tracking(-0.02, size)), style.TextColor(k.text))
	}
	if len(art) > 0 {
		shows := s.inView(t)
		t.Children(func() {
			heading()
			ui.Row().Style(style.Gap(tok.Space4), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				side := min(float32(136), s.discoveryWidth()*0.23)
				frame := ui.Box().Style(style.Width(side), style.Height(side), style.NoShrink(true), style.Radius(k.radiusSm), style.Background(k.surface3), style.Overflow(style.Clip))
				frame.Children(func() {
					if shows {
						if b := s.art.get(artworkURL(art, 300), 300); b != nil {
							ui.Image(b).Fit(ui.Cover).Style(style.Width(side), style.Height(side))
						}
					}
				})
				ui.Column().Style(style.Gap(tok.Space3), style.MinWidth(0), style.Align(style.Start)).Children(func() {
					k.labelWeight(ui.Text(caption).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.MaxLines(3)))
					ui.Box().Style(style.Width(44), style.Height(44), style.Radius(k.round(44)), style.Background(k.accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(icon("play")).Style(style.FontSize(18), style.TextColor(k.accentText))
					})
				})
			})
		})
		return
	}
	badge := float32(40)
	if large {
		badge = 56
	}
	t.Children(func() {
		ui.Box().Style(style.Width(badge), style.Height(badge), style.Radius(k.round(badge)), style.Background(k.tile(tone)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(glyph).Style(style.FontSize(badge/2), style.TextColor(k.tileText))
		})
		ui.Column().Style(style.Gap(tok.Space1)).Children(func() {
			heading()
			if caption != "" {
				ui.Text(caption).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted), style.MaxLines(2)).Tooltip(caption)
			}
		})
	})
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

// sections is the room between the sections of a page: three gaps, 48px
// at Mix's.
func (k *look) sections() float32 { return 3 * k.gap }

// artTile is a square frame of artwork with its title and a subtitle that
// starts with the source mark; round for artists. Hovering shows a play
// circle. onOpen runs when the tile is opened, onPlay when its play circle
// is clicked. In a theme of filled cards, it is a card, a step lighter
// while hovered.
func (s *shell) artTile(key string, art []media.Image, title, subtitle string, source media.Source, round, active, playable bool, menu func(m *ui.Menu), onOpen, onPlay func()) ui.Element {
	return s.artTileWith(key, art, title, subtitle, source, round, active, playable, "play", locales.TilesPlay(title), menu, onOpen, onPlay)
}

// artTileWith is artTile with the icon and the label of its circle: the
// label, with the title after it, is what screen readers hear.
func (s *shell) artTileWith(key string, art []media.Image, title, subtitle string, source media.Source, round, active, playable bool, circle, circleLabel string, menu func(m *ui.Menu), onOpen, onPlay func()) ui.Element {
	k := &s.lk
	size := k.cover
	attrs := []style.Attr{
		style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical),
		style.Align(style.Start), style.Gap(8), style.Cursor(style.CursorPointer),
	}
	if pad := k.cardPad(); pad > 0 {
		attrs = append(attrs,
			style.Padding(pad, pad, pad+4), style.Radius(k.radiusSm+pad),
			style.Background(k.surface), style.Hover(style.Background(k.surface2)),
		)
	}
	tile := s.buttonBase().Key(key).Style(attrs...).Label(title)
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
			s.cover(key+"-cover", art, size, round)
			if active {
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: k.accent, Inset: true}), style.Radius(k.radiusSm))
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
					p.OnClick(func() {
						if onPlay != nil {
							onPlay()
						}
					})
					p.Children(func() {
						ui.Icon(icon(circle)).Style(style.FontSize(18))
					})
				})
			}
		})
		ui.Column().Style(style.Width(size), style.Gap(2)).Children(func() {
			k.labelWeight(ui.Text(title).Style(style.FontSize(k.bodySize()), style.SingleLine(true)))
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
// shows. Its arrows scroll it by most of its width.
func (s *shell) shelfWith(key, title string, links, tiles func()) {
	k := &s.lk
	// A shelf of each page keeps its own place: two pages of a kind show
	// at once as one slides in.
	at := s.pagePath + " " + key
	st := s.shelfScroll[at]
	if st == nil {
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		st = ui.NewScrollState()
		s.shelfScroll[at] = st
	}
	step := 0.8 * (s.paneWidth() - 2*k.gutter)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	col := ui.Column().Key(key).Style(style.Margin(0, 0, k.sections()))
	if h, far := s.farFromView("shelf "+at, col); far {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		col.Style(style.Height(h)) // its tiles build once it nears the view
		return
	}
	col.Children(func() {
		s.sectionHead(title, func() {
			if links != nil {
				links()
			}
			s.iconButton(key+"-back", "back", locales.TilesScrollBack(title), false, 18).OnClick(func() {
				st.ScrollTo(max(st.X()-step, 0), 0, ui.Smooth)
			})
			s.iconButton(key+"-on", "forward", locales.TilesScrollOn(title), false, 18).OnClick(func() {
				st.ScrollTo(min(st.X()+step, st.MaxX()), 0, ui.Smooth)
			})
		})
		// TODO(mygo 1.0): .Gap(k.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Gap(k.gap), style.Padding(0, 0, 12)).TrackScroll(st).Children(tiles)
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
	s.artTile(key, a.Artwork, a.Title, strings.Join(parts, " · "), a.Source, false, false, true, func(m *ui.Menu) {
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
	var parts []string
	if _, _, plugin := media.ParsePluginSource(p.Source); plugin {
		parts = append(parts, sourceName(p.Source))
	}
	if p.Owner != "" {
		parts = append(parts, p.Owner)
	}
	if p.TrackCount > 0 {
		parts = append(parts, locales.TilesTracks(p.TrackCount))
	}
	hidden := tracksHidden(p)
	s.artTile(key, p.Artwork, p.Title, strings.Join(parts, " · "), p.Source, false, false, !hidden, func(m *ui.Menu) {
		m.Item(locales.TilesOpen()).OnClick(func() {
			s.navigate(playlistPath(p.ID))
		})
		if !hidden {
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
	}, func() { s.navigate(playlistPath(p.ID)) }, func() { s.playPlaylist(p.ID) })
}

func (s *shell) artistTile(key string, a media.Artist) {
	sub := a.Subtitle
	if sub == "" {
		sub = locales.TopbarKindArtist()
	}
	// The circle shuffles all the artist's songs, as their page's does.
	s.artTileWith(key, a.Artwork, a.Name, sub, a.Source, true, false, true, "shuffle", locales.TilesShuffle(a.Name), func(m *ui.Menu) {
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
	active := false
	if s.playback != nil {
		if cur, ok := s.playback.CurrentTrack(); ok && cur.ID == t.ID {
			active = true
		}
	} else if cur, ok := s.st.Current(); ok && cur.Track.ID == t.ID {
		active = true
	}
	s.artTile(key, t.Artwork, t.Title, names(t.Artists), t.Source, false, active, true, func(m *ui.Menu) { s.trackMenu(m, t) }, func() {
		if t.Album != nil && t.Album.ID != "" {
			s.navigate(albumPath(t.Album.ID))
		} else {
			s.playFrom(queue, t)
		}
	}, func() { s.playFrom(queue, t) })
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
				s.notes = append(s.notes, noticeOf(err))
			case len(tracks) == 0:
				s.notes = append(s.notes, player.Notice{Message: locales.TilesNothingToPlay()})
			default:
				s.playAll(tracks, false)
			}
		})
	}()
}

// shelves shows shelves, each a row of tiles; a shelf's tracks play as one
// queue.
func (s *shell) shelves(key string, shelves []media.Shelf) {
	for i, sh := range shelves {
		s.itemShelf(key+"-"+count(i), sh)
	}
}

// itemShelf shows the shelf sh, keyed key: a row of its tiles, whose
// tracks play as one queue.
func (s *shell) itemShelf(key string, sh media.Shelf) {
	// What the settings hide doesn't show (explicit.go).
	sh, shows := s.shownShelf(sh)
	if !shows {
		return
	}
	var tracks []media.Track
	for _, it := range sh.Items {
		if it.Track != nil {
			tracks = append(tracks, *it.Track)
		}
	}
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
	s.shelfWith(key, sh.Title, links, func() {
		// The tiles far to either side take their room, and build nothing.
		n := len(sh.Items)
		from, to := s.nearTiles(key, n)
		step := s.lk.tileWidth() + s.lk.gap
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from > 0 {
			// TODO(mygo 1.0): .Width(float32(from)*step - s.lk.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(from)*step-s.lk.gap), style.NoShrink(true))
		}
		for j := from; j < to; j++ {
			s.itemTile(key+"-"+count(j), sh.Items[j], tracks)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if to < n {
			// TODO(mygo 1.0): .Width(float32(n-to)*step - s.lk.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(n-to)*step-s.lk.gap), style.NoShrink(true))
		}
	})
}

// nearTiles returns the tiles, of the n art tiles of the shelf keyed key,
// that showed in the frame before, or within the pane's width of them. A
// shelf that scrolled since asks for another frame, as followMoves does.
func (s *shell) nearTiles(key string, n int) (from, to int) {
	at := s.pagePath + " " + key
	x := float32(0)
	if st := s.shelfScroll[at]; st != nil {
		x = st.X()
	}
	s.moved("tiles "+at, x)
	w, step := s.paneWidth(), s.lk.tileWidth()+s.lk.gap
	from = min(max(int((x-w)/step), 0), n)
	to = min(max(int(math.Ceil(float64((x+2*w)/step))), from), n)
	return from, to
}

// nearShelfTiles builds, of the n art tiles of the shelf keyed key, those
// near the view (nearTiles) with tile, which is given each one's place:
// those far to either side take their room, and build nothing.
func (s *shell) nearShelfTiles(key string, n int, tile func(i int)) {
	from, to := s.nearTiles(key, n)
	step := s.lk.tileWidth() + s.lk.gap
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if from > 0 {
		// TODO(mygo 1.0): .Width(float32(from)*step - s.lk.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(float32(from)*step-s.lk.gap), style.NoShrink(true))
	}
	for i := from; i < to; i++ {
		tile(i)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if to < n {
		// TODO(mygo 1.0): .Width(float32(n-to)*step - s.lk.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(float32(n-to)*step-s.lk.gap), style.NoShrink(true))
	}
}
