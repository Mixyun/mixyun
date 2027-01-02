package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

// Keep the filter and first song in reach even with the player dock open.
func (s *shell) phonePlaylistHead(h headProps, owner, info string, cover func(float32)) {
	k := &s.lk
	s.headTitle = h.title
	size := min(128, max(88, s.catalogWidth()*0.35))
	gap := float32(12)
	if ui.Current().Size().Peek().Height < 620 {
		size = min(size, 88)
		gap = 6
	}
	head := ui.Column().Style(style.Gap(gap), style.Margin(6, 0, gap))
	s.headed(head, barHead{title: h.title, art: h.art, play: h.play, shuffle: h.shuffle, download: h.download, menu: h.menu})
	head.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(18)).Children(func() {
			if cover != nil {
				cover(size)
			} else if len(h.art) == 0 {
				s.phonePlaylistPlaceholder(size)
			} else if h.moving {
				s.movingCover("head-cover", h.art, size, true, locales.CollectionMovingCover(h.title))
			} else {
				s.cover("head-cover", h.art, size, false)
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
				if owner != "" {
					ui.Text(owner).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
				}
				ui.Text(h.title).Style(style.Font(k.display), style.FontSize(k.size(1.42)), style.FontWeight(700), style.MaxLines(2))
				ui.Text(info).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			})
		})
		if h.description != "" {
			d := []rune(h.description)
			ui.Text(string(d[:min(320, len(d))])).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(2))
		}
		s.collectionActions(h)
	})
}

func (s *shell) phonePlaylistPlaceholder(size float32) {
	k := &s.lk
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(k.radiusSm), style.Align(style.Center), style.Justify(style.Center), ui.GradientFill(ui.LinearGradient{From: k.surface.Mix(k.accent, 0.2), To: k.surface, Angle: 130})).Children(func() { ui.Icon(icon("queue")).Style(style.FontSize(size*.43), style.TextColor(k.accent)) })
}

func (s *shell) phoneMixList(lists [][]media.Playlist, create bool) {
	k := &s.lk
	if create {
		s.button("mix-create", locales.RailNewMix(), true).Style(style.AlignSelf(style.Stretch), style.Radius(k.radii.item), style.Margin(0, 0, 10)).OnClick(s.newMix)
	}
	for _, list := range lists {
		for _, p := range list {
			key := "mix-" + p.ID
			ui.Row().Key(key).Style(style.Align(style.Center), style.Gap(6), style.Padding(6, 0)).Children(func() {
				b := s.buttonBase().Style(style.Grow(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center), style.Justify(style.Start), style.Radius(k.radiusSm), style.Pressed(style.Background(k.press))).Label(p.Title)
				b.OnClick(func() { s.navigate(playlistPath(p.ID)) })
				b.ContextMenu(s.playlistMenu(p, nil))
				b.Children(func() {
					if len(p.Artwork) > 0 {
						s.cover(key+"-cover", p.Artwork, 56, false)
					} else {
						s.phonePlaylistPlaceholder(56)
					}
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
						k.labelWeight(ui.Text(p.Title).Style(style.FontSize(k.bodySize()), style.MaxLines(2)))
						info := locales.TilesTracks(p.TrackCount)
						if p.Source != media.SourceLocal {
							info = sourceName(p.Source)
							if p.Owner != "" {
								info += " · " + p.Owner
							}
							if p.TrackCount > 0 {
								info += " · " + locales.TilesTracks(p.TrackCount)
							}
						}
						ui.Text(info).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
					})
				})
				if !tracksHidden(p) && (p.Source != media.SourceLocal || p.TrackCount > 0) {
					s.iconButton(key+"-play", "play", locales.TilesPlay(p.Title), false, 22).Style(style.Width(44), style.Height(44), style.NoShrink(true)).OnClick(func() { s.playPlaylist(p.ID) })
				}
			})
		}
	}
}
