package main

import (
	"math/rand/v2"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

func (s *shell) emptyWall(notices []wallNotice) {
	k := &s.lk
	ui.Column().Style(style.Position(style.Absolute), style.Insets(0), style.Padding(32), style.Gap(14), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Icon(icon("disc")).Style(style.FontSize(56), style.TextColor(k.muted))
		if len(notices) > 0 {
			for i, n := range notices {
				if n.action == nil {
					s.hintText(n.label)
				} else {
					s.button("wall-notice-"+count(i), n.label, false).OnClick(n.action)
				}
			}
			return
		}
		hint := locales.RecordWallEmpty()
		switch s.wall.source {
		case "artist":
			hint = locales.CollectionNoArtistSongs()
		case "history":
			hint = locales.LibraryHistoryHint()
		case "mixes":
			hint = locales.HomeEditNoPlaylists()
		case "queue":
			hint = locales.PanelQueueStart()
		case "liked":
			hint = locales.LibraryNothingLiked()
		case "computer":
			hint = locales.ComputerEmptyTitle()
		}
		ui.Text(hint).Style(style.FontSize(k.bodySize()), style.MaxWidth(420), style.TextAlign(style.Center))
		switch s.wall.source {
		case "computer":
			s.button("add-folder", locales.ComputerSettingsAddFolder(), true).OnClick(s.addMusicFolder)
		case "mixes":
			s.button("create-mix", locales.RailNewMix(), true).OnClick(s.newMix)
		case "", "artist":
			s.button("wall-choose-artist", locales.RecordWallChooseArtist(), true).Style(style.AlignSelf(style.Center)).OnClick(s.chooseWallArtist)
		default:
			s.button("find-music", locales.RailSearch(), true).OnClick(func() { s.navigate("/search") })
		}
	})
}

func (s *shell) wallTools(g *wallGridView, notices []wallNotice) {
	bar := ui.Current().TitleBar()
	b := s.iconButton("wall-tools", "tune", locales.RecordWallTools(), false, 20).Style(
		style.Position(style.Absolute), style.Right(16), style.Top(func() float32 { return bar.Get().Height + 16 }), style.Width(42), style.Height(42), style.Radius(21),
		style.Background(style.RGBA(14, 15, 19, 0.78)), style.TextColor(style.RGB(255, 255, 255)),
		style.BorderColor(style.RGBA(255, 255, 255, 0.25)), style.BorderWidth(1),
		style.Hover(style.Background(style.RGB(40, 42, 48)), style.TextColor(style.RGB(255, 255, 255))),
	)
	b.PopoverMenuButton(func(m *ui.Menu) {
		if g != nil {
			g.glide.Stop()
		}
		s.wallMenu(m, notices, g != nil)
		if g != nil {
			v := g.camera
			zoom := func(step float32) {
				g.glide.Stop()
				g.choose(wallCell{}, false)
				bounds := g.plot.LayoutBounds()
				v.zoom(step, bounds.W/2, bounds.H/2)
				g.update()
			}
			m.Item(locales.MenuZoomIn()).Disabled(v.step >= wallMaxStep).OnClick(func() { zoom(v.step * 1.2) })
			m.Item(locales.MenuZoomOut()).Disabled(v.step <= wallMinStep).OnClick(func() { zoom(v.step / 1.2) })
			m.Item(locales.RecordWallLocate()).Disabled(s.locateWallRecord(g.records) < 0).OnClick(func() {
				if i := s.locateWallRecord(g.records); i >= 0 {
					g.center(wallCell{i % g.stride, i / g.stride})
				}
			})
		}
		s.wallWindowMenu(m)
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 6}})
}

func (s *shell) resetWall() {
	s.wall.camera.reset()
	s.wall.release = ""
	delete(s.shelfScroll, "wall-shelves")
}

func (s *shell) wallMenu(m *ui.Menu, notices []wallNotice, hasItems bool) {
	w := &s.wall
	m.Item(locales.RecordWallShelves()).Radio(!w.mosaic).OnClick(func() { w.mosaic = false; s.refreshPageView() })
	m.Item(locales.RecordWallMosaic()).Radio(w.mosaic).OnClick(func() { w.mosaic = true; s.refreshPageView() })
	m.Separator()
	for _, source := range []struct{ id, label string }{
		{"", locales.SearchScopeAll()}, {"liked", locales.LibraryLiked()}, {"history", locales.LibraryHistory()},
		{"computer", locales.SourcesFiles()}, {"mixes", locales.RailYourMixes()}, {"queue", locales.PlayerQueue()},
	} {
		if source.id == "computer" && !s.sourceOn(media.SourceFile) {
			continue
		}
		m.Item(source.label).Radio(w.source == source.id).OnClick(func() {
			w.source = source.id
			w.artist = media.Ref{}
			w.artistSearch = wallArtistSearch{}
			s.resetWall()
			s.refreshPageView()
		})
	}
	artist := locales.RecordWallChooseArtist()
	if w.source == "artist" {
		artist = locales.RecordWallArtist(w.artist.Name)
	}
	m.Item(artist).Radio(w.source == "artist").OnClick(s.chooseWallArtist)
	if len(notices) > 0 && hasItems {
		m.Separator()
		for _, n := range notices {
			item := m.Item(n.label).Disabled(n.action == nil)
			if n.action != nil {
				item.OnClick(n.action)
			}
		}
	}
	m.Separator()
	if hasItems && w.source != "queue" {
		m.Submenu(locales.TrackToolsSortBy(), func(sub *ui.Menu) {
			for _, order := range []struct{ id, label string }{{"", locales.RecordWallOrder()}, {"color", locales.RecordWallColor()}, {"shuffle", locales.RecordWallShuffle()}} {
				sub.Item(order.label).Radio(order.id == w.order).OnClick(func() {
					s.visitScroll("wall-shelves").ScrollTo(0, 0)
					w.order = order.id
					w.seed = rand.Uint64()
					s.refreshPageView()
				})
			}
		})
	}
}

func (s *shell) wallWindowMenu(m *ui.Menu) {
	if s.win != nil {
		m.Item(locales.RecordWallFullscreen()).OnClick(s.win.ToggleFullScreen)
	}
	m.Item(locales.TopbarBack()).Disabled(!s.router.CanGoBack()).OnClick(func() { s.router.Back() })
}

func (r wallRecord) open(s *shell, selected *ui.Signal[*wallRecord]) {
	if r.release != nil {
		s.openAlbum(r.release.ID)
		return
	}
	if p := r.playlist; p != nil {
		s.navigate(playlistPath(p.ID))
		return
	}
	if r.uid != "" {
		r.play(s)
		return
	}
	if a := r.tracks[0].Album; a != nil && a.ID != "" && !r.tracks[0].IsEpisode() {
		s.openAlbum(a.ID)
		return
	}
	if len(r.tracks) == 1 {
		s.showTrackInfo(r.tracks[0])
		return
	}
	selected.Set(&r)
}

// Local files and some providers only supply an album name. In that case
// show the collected tracks directly, without a catalogue lookup.
func (s *shell) wallTracks(r *wallRecord) {
	if r == nil {
		return
	}
	open := ui.NewSignal(true)
	s.dialog(open, dialogOptions{key: "wall-album", title: r.title, width: 520}, func() {
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			s.cover("sleeve", r.art, 76, false)
			ui.Column().Style(style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(r.artist).Style(style.FontSize(s.lk.bodySize()))
				s.hintText(locales.LibraryTrackCount(len(r.tracks)))
			})
		})
		pageRows(len(r.tracks), s.lk.row, nil, func(i int) {
			t := r.tracks[i]
			s.buttonBase().Label(t.Title).Style(
				style.Height(s.lk.row), style.Padding(0, 10), style.Justify(style.Center),
				style.Hover(style.Background(s.lk.surface3)),
			).OnClick(func() {
				open.Set(false)
				s.playTracks(r.tracks, i)
			}).Children(func() {
				ui.Text(t.Title).Style(style.SingleLine(true), style.FontSize(s.lk.bodySize()))
			})
		})
	}, func() {
		s.dialogButton("wall-close", locales.TrackInfoClose(), false).OnClick(func() { open.Set(false) })
		s.dialogButton("wall-play", locales.PlayerPlay(), true).OnClick(func() {
			open.Set(false)
			r.play(s)
		})
	})
}
