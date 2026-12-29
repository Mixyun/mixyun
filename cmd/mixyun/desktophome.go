package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) desktopHomeHeader(pivots []homeFilter, pick *ui.Signal[int]) {
	k := &s.lk
	tok := k.tokens()
	edit := func() {
		s.button("home-edit", locales.HomeEditButton(), false).OnClick(func() { s.home.editing.Set(true) })
	}
	labels := make([]string, len(pivots))
	for i, f := range pivots {
		labels[i] = k.words(f.label())
	}
	if len(labels) <= 1 || s.discoveryWidth() < k.size(42) {
		s.discoveryHeader(locales.HomeTitle(), edit)
		if len(labels) > 1 {
			ui.Column().Style(style.Margin(0, 0, tok.Space4)).Children(func() { s.chips(labels, nil, pick) })
		}
		return
	}
	s.headTitle = locales.HomeTitle()
	ui.Row().Style(style.Align(style.Center), style.Gap(tok.Space5), style.Padding(tok.Space4, 0)).Children(func() {
		if !tabBarNames(s) {
			ui.Text(k.words(s.headTitle)).Style(
				style.Font(k.display), style.FontWeight(style.Weight(k.displayWeight())),
				style.FontSize(tok.TypeTitle), style.TextColor(k.text), style.NoShrink(true),
			)
		}
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { s.chips(labels, nil, pick) })
		ui.Row().Style(style.NoShrink(true)).Children(edit)
	})
}

// Give the last track two cells when possible. With a fourth shortcut,
// use four equal cells or a pair of two-cell rows.
func (s *shell) desktopHomeShortcuts(liked, mixes string, offerSpotify bool) {
	k := &s.lk
	tok := k.tokens()
	available := s.discoveryWidth()
	columns := 4
	if available < 4*k.size(12)+3*tok.Space3 {
		columns = 2
	}
	if available < 2*k.size(11)+tok.Space3 {
		columns = 1
	}
	span := min(columns, 2)
	if offerSpotify {
		span = 1
	}
	ui.Box().Style(
		style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(tok.Space3), style.GapY(tok.Space3),
		style.Margin(0, 0, tok.Space5),
	).Children(func() {
		ui.Dynamic(func() {
			last := s.lastHomeTrack()
			if last == nil {
				s.homeShortcut(homeShortcut{
					key: "tile-last", span: span, title: locales.HomeStartHere(), caption: k.words(locales.HomeStartCaption()),
					label: locales.HomeSearchMusic(), glyph: icon("search"), open: func() { s.navigate("/search") },
				})
				return
			}
			s.homeShortcut(homeShortcut{
				key: "tile-last", span: span, title: locales.HomeJumpBack(), caption: trackLine(*last),
				label: locales.HomePlayAgain(last.Title), glyph: icon("play"), art: last.Artwork,
				open: func() { s.playTracks([]media.Track{*last}, 0) },
			})
		})
		s.homeShortcut(homeShortcut{
			key: "tile-liked", tone: 1, title: locales.RailLikedSongs(), caption: liked,
			glyph: solidIcons["heart"], open: func() { s.navigate("/library/liked") },
		})
		s.homeShortcut(homeShortcut{
			key: "tile-mixes", tone: 2, title: locales.RailYourMixes(), caption: mixes,
			glyph: icon("queue"), open: func() { s.navigate("/library/mixes") },
		})
		if offerSpotify {
			s.homeShortcut(homeShortcut{
				key: "tile-spotify", tone: 3, title: locales.HomeAddSpotify(), caption: k.words(locales.HomeAddSpotifyCaption()),
				glyph: icon("plus"), open: func() { s.navigate("/settings/accounts") },
			})
		}
	})
}

type homeShortcut struct {
	key, title, caption, label string
	tone, span                 int
	glyph                      *ui.SVG
	art                        []media.Image
	open                       func()
}

func (s *shell) homeShortcut(item homeShortcut) {
	k := &s.lk
	tok := k.tokens()
	if item.label == "" {
		item.label = item.title
	}
	card := s.buttonBase().Key(item.key).Label(item.label).OnClick(item.open).Style(
		style.ColumnSpan(int16(max(1, item.span))), style.MinWidth(0), style.MinHeight(56+2*tok.Space3),
		style.Padding(tok.Space3), style.Gap(tok.Space3), style.Align(style.Center), style.Justify(style.Start),
		style.Radius(k.radius), style.Cursor(style.CursorPointer), style.Overflow(style.Clip),
	)
	ink, sub, color := k.text, k.muted, k.tile(item.tone)
	if k.cards {
		card.Style(style.Background(k.surface))
		if len(item.art) > 0 && !k.fx.litomore {
			card.Style(ui.GradientFill(ui.LinearGradient{From: k.surface.Mix(k.accent, 0.11), To: k.surface, Angle: 110}))
		}
	} else {
		ink, sub = k.tileText, k.tileText
		card.Style(style.Background(color))
	}
	k.homeCardMotion(card)
	card.Children(func() {
		if !k.cards && k.fx.texture != "" {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true).
				Draw(func(p *ui.Painter, r ui.Rect) { paintTexture(p, r, k.fx.texture, ink) })
		}
		if len(item.art) > 0 {
			s.cover(item.key+"-cover", item.art, 56, false)
		} else {
			badge := ui.Box().Style(style.Width(42), style.Height(42), style.NoShrink(true), style.Radius(k.round(42)), style.Align(style.Center), style.Justify(style.Center))
			if k.cards {
				badge.Style(
					ui.GradientFill(ui.LinearGradient{From: color.Mix(k.tileText, 0.14), To: color, Angle: 145}),
					style.Shadow(style.BoxShadow{Y: 3, Blur: 7, Spread: -4, Color: color.Alpha(0.32)}),
				)
			}
			badge.Children(func() { ui.Icon(item.glyph).Style(style.FontSize(21), style.TextColor(k.tileText)) })
		}
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(tok.Space1)).Children(func() {
			ui.Text(k.words(item.title)).Style(style.FontSize(tok.TypeBody), style.FontWeight(600), style.TextColor(ink), style.MaxLines(2)).Tooltip(item.title)
			if item.caption != "" {
				ui.Text(item.caption).Style(style.FontSize(tok.TypeSmall), style.TextColor(sub), style.MaxLines(2)).Tooltip(item.caption)
			}
		})
		if len(item.art) > 0 && item.span > 1 {
			ui.Box().Style(style.Width(36), style.Height(36), style.Radius(k.round(36)), style.NoShrink(true), style.Background(k.accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(icon("play")).Style(style.TextColor(k.accentText), style.FontSize(16))
			})
		}
	})
}

func (k *look) homeCardMotion(card ui.Element) {
	if k.fx.litomore {
		card.Style(k.inkFrame(3, false))
		return
	}
	if k.cards {
		edge := style.BoxShadow{Spread: 1, Inset: true, Color: k.text.Alpha(0.055)}
		shadow := style.BoxShadow{Y: 4, Blur: 12, Spread: -4, Color: style.RGBA(0, 0, 0, 0.20)}
		card.Style(style.Shadow(edge), style.Hover(style.Background(k.surface2), style.Shadow(shadow)), style.Pressed(style.Background(k.surface3)))
	}
	if k.moves() && !ui.Current().Preferences().ReduceMotion {
		card.Style(style.Hover(style.Translate(0, -2)), style.Pressed(style.Translate(0, 0), style.Scale(0.98)),
			ui.Animate(&ui.Transition{Animation: k.spring(true), Pose: true, Colors: true, Shadow: true}))
	}
}

// History is bounded to 16 tracks. Fill each column from the top so
// scrolling to later columns follows the queue order.
func (s *shell) homeRecentTracks(key, title string, tracks []media.Track, links func()) {
	k := &s.lk
	width := s.catalogWidth()
	columns := max(1, int((width+k.gap)/(k.size(17)+k.gap)))
	rows := min(3, (len(tracks)+columns-1)/columns)
	// Don't leave an empty column when the last few tracks fit one fewer.
	if rows > 1 {
		columns = min(columns, (len(tracks)+rows-1)/rows)
	}
	stride := (width + k.gap) / float32(columns)
	s.shelfWith(key, title, links, func() {
		for start := 0; start < len(tracks); start += rows {
			ui.Column().Style(style.Width(stride-k.gap), style.NoShrink(true), style.Gap(k.tokens().Space2)).Children(func() {
				for i := start; i < min(start+rows, len(tracks)); i++ {
					s.homeRecentTrack(key+"-"+count(i), tracks[i], tracks)
				}
			})
		}
	})
}

func (s *shell) homeRecentTrack(key string, t media.Track, queue []media.Track) {
	k := &s.lk
	tok := k.tokens()
	row := s.buttonBase().Key(key).Label(t.Title).Style(
		style.MinWidth(0), style.Padding(tok.Space2), style.Gap(tok.Space3), style.Align(style.Center),
		style.Justify(style.Start), style.Radius(k.radiusSm+tok.Space2), style.Cursor(style.CursorPointer),
		style.Background(k.surface), style.Hover(style.Background(k.surface2)),
	)
	k.homeCardMotion(row)
	row.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
	row.OnClick(func() { s.openShelfTrack(t, queue) })
	row.Children(func() {
		s.cover(key+"-cover", t.Artwork, 46, false)
		ui.Column().Style(style.MinWidth(0), style.Grow(1), style.Basis(0), style.Gap(2)).Children(func() {
			ink := func() style.Color {
				if current, ok := s.currentTrack(); ok && current.ID == t.ID {
					return k.accent
				}
				return k.text
			}
			k.labelWeight(ui.Text(t.Title).Style(style.TextColor(ink), style.FontSize(tok.TypeBody), style.SingleLine(true)).Tooltip(t.Title))
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				s.sourceMark(t.Source, false)
				artist := names(t.Artists)
				ui.Text(artist).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted), style.MinWidth(0), style.SingleLine(true)).Tooltip(artist)
			})
		})
		s.iconButton(key+"-play", "play", locales.TilesPlay(t.Title), false, 17).Style(style.NoShrink(true)).OnClick(func() { s.playFrom(queue, t) })
	})
}
