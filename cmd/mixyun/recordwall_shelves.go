package main

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

func (s *shell) wallArtistInfo() media.Artist {
	page := s.artistDetails(s.wall.artist.ID)
	if !page.done || page.err != nil || !s.searchSourceEnabled(page.value.Source) {
		return media.Artist{}
	}
	a := s.shownArtist(page.value)
	valid := func(releases []media.Album) []media.Album {
		missingID := func(album media.Album) bool { return album.ID == "" }
		if !slices.ContainsFunc(releases, missingID) {
			return releases
		}
		return slices.DeleteFunc(slices.Clone(releases), missingID)
	}
	a.Albums = valid(a.Albums)
	a.Singles = valid(a.Singles)
	return a
}

// Some sources only provide a discography. Keep those releases accessible
// even when the artist has no top songs or the song list is still loading.
func (w *wallView) artistRecords(a media.Artist, songs []wallRecord) []wallRecord {
	var releases []media.Album
	if !w.mosaic {
		switch w.release {
		case "albums":
			releases = a.Albums
		case "singles":
			releases = a.Singles
		}
		if len(releases) == 0 {
			w.release = ""
		}
	}
	if len(releases) == 0 {
		if len(songs) > 0 {
			return songs
		}
		releases = slices.Concat(a.Albums, a.Singles)
	}
	records := make([]wallRecord, len(releases))
	for i, release := range releases {
		records[i] = wallRecord{title: release.Title, artist: w.artist.Name, art: release.Artwork, release: &releases[i]}
	}
	return records
}

const shelfHeaderHeight = 88

func (s *shell) wallShelves(records []wallRecord, notices []wallNotice, artist media.Artist) {
	k := &s.lk
	width := ui.Untrack(s.paneWidth)
	gap := min(k.gutter, width/22)
	// Aim for two complete rows. A raised sleeve, its disc and the action
	// strip all fit inside the row, so hovering never shifts a neighbour.
	window := ui.Current()
	available := window.Size().Peek().Height - window.TitleBar().Peek().Height - shelfHeaderHeight - k.barRoom() - s.playerExtra()
	const scale, strip = 1.44, 74
	limit := min(250, max(148, (available/2-strip-6)/scale))
	cols := max(1, int(math.Round(float64((width-3*gap)/(limit+gap)))))
	side := min(limit, (width-3*gap)/float32(cols)-gap)
	margin := (width - float32(cols)*side - float32(cols-1)*gap) / 2
	height := side*scale + strip
	scroll := s.visitScroll("wall-shelves")
	selected := ui.NewSignal((*wallRecord)(nil))
	ui.DynamicOn(selected.Get, s.wallTracks)
	s.shelfBackdrop(records[0].art)
	s.shelfHeader(records, notices, artist, width, func(i int) { scroll.ScrollTo(0, float32(i/cols)*height) })
	page := ui.ScrollView().Key("wall-shelves").TrackScroll(scroll).Style(style.Grow(1), style.MinHeight(0))
	page.Children(func() {
		pageRows((len(records)+cols-1)/cols, height, nil, func(row int) {
			line := ui.Row().Style(style.Height(height), style.Padding(0, margin), style.Gap(gap), style.NoShrink(true))
			line.Draw(paintRecordLedge)
			line.Children(func() {
				for i := row * cols; i < min(len(records), (row+1)*cols); i++ {
					s.shelfRecord(records[i], i, side, height, selected)
				}
			})
		})
		ui.Box().Style(style.Height(s.playerRoom()+gap), style.NoShrink(true))
	})
}

func (s *shell) shelfBackdrop(fallback []media.Image) {
	k := &s.lk
	bg := ui.Box().Style(style.Position(style.Absolute), style.Insets(0, 0, 0, -s.railWidth()), style.Background(k.bg)).PassThrough(true)
	var bitmap *ui.Bitmap
	ui.Effect(func() {
		bitmap = nil
		if s.set.CoverBackdrop {
			art := fallback
			if t, ok := s.currentTrack(); ok && len(t.Artwork) > 0 {
				art = t.Artwork
			}
			if _, entry := s.art.backdrop(art); entry != nil {
				bitmap = entry.bmp
			}
		}
		bg.Repaint()
	})
	bg.Draw(func(p *ui.Painter, r ui.Rect) {
		if bitmap != nil {
			p.Image(bitmap, r, ui.Cover)
		}
		top := k.bg.Mix(k.accent, .07)
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: top.Alpha(.94)}, {At: .26, Color: top.Alpha(.56)}, {At: 1, Color: k.bg.Alpha(.96)},
		}}, 0)
	})
}

func (s *shell) shelfHeader(records []wallRecord, notices []wallNotice, a media.Artist, width float32, locate func(int)) {
	k, w := &s.lk, &s.wall
	compact := width < 32*k.bodySize()
	bar := ui.Current().TitleBar()
	pad := min(k.gutter*1.65, width/28)
	ui.Row().Style(style.MarginTop(func() float32 { return bar.Get().Height }), style.Height(shelfHeaderHeight), style.Padding(0, pad), style.Align(style.Center), style.Gap(k.gap), style.NoShrink(true)).Children(func() {
		name := w.artist.Name
		if name == "" {
			name = locales.RecordWallChooseArtist()
		}
		ui.Row().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.buttonBase().Key("shelf-artist").Label(name).OnClick(s.chooseWallArtist).Style(
				style.Gap(10), style.MinWidth(0), style.Height(54), style.Padding(0, 6),
				style.Radius(k.radiusSm), style.Hover(style.Background(k.hover)),
			).Children(func() {
				if !compact && len(a.Artwork) > 0 {
					s.cover("wall-avatar", a.Artwork, 44, true)
				} else if !compact {
					ui.Icon(icon("search")).Style(style.FontSize(20))
				}
				ui.Text(name).Style(style.FontSize(k.subtitleSize()), style.FontWeight(650), style.MinWidth(0), style.SingleLine(true))
				ui.Icon(icon("chevronDown")).Style(style.FontSize(18), style.NoShrink(true))
			})
		})
		type tab struct{ id, label string }
		var tabs []tab
		if len(a.Albums)+len(a.Singles) > 0 {
			tabs = append(tabs, tab{"", locales.SearchScopeAll()})
			if len(a.Albums) > 0 {
				tabs = append(tabs, tab{"albums", locales.CollectionPivotAlbums()})
			}
			if len(a.Singles) > 0 {
				tabs = append(tabs, tab{"singles", locales.CollectionPivotSingles()})
			}
		}
		selectTab := func(id string) {
			w.release = id
			s.visitScroll("wall-shelves").ScrollTo(0, 0)
			s.refreshPageView()
		}
		if !compact {
			for _, t := range tabs {
				color := k.text.Alpha(.72)
				border := k.accent.Alpha(0)
				if w.release == t.id {
					color = k.text
					border = k.accent
				}
				s.buttonBase().Key("shelf-tab-"+t.id).Label(t.label).Style(
					style.Height(38), style.Padding(0, 5), style.TextColor(color), style.BorderWidth(0, 0, 2, 0),
					style.BorderColor(border), style.Hover(style.TextColor(k.accent)),
				).OnClick(func() { selectTab(t.id) }).Children(func() {
					ui.Text(t.label).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
				})
			}
		}
		if w.source != "queue" && w.source != "mixes" && records[0].release == nil {
			s.iconButton("shelf-shuffle", "shuffle", locales.LibraryShuffle(), false, 20).Style(style.TextColor(k.text)).OnClick(func() {
				var tracks []media.Track
				for _, r := range records {
					tracks = append(tracks, r.tracks...)
				}
				s.shuffled(tracks)
			})
		}
		s.iconButton("wall-tools", "tune", locales.RecordWallTools(), false, 20).Style(style.TextColor(k.text)).PopoverMenuButton(func(m *ui.Menu) {
			if compact && len(tabs) > 0 {
				for _, t := range tabs {
					m.Item(t.label).Radio(w.release == t.id).OnClick(func() { selectTab(t.id) })
				}
				m.Separator()
			}
			s.wallMenu(m, notices, true)
			m.Item(locales.RecordWallLocate()).Disabled(s.locateWallRecord(records) < 0).OnClick(func() {
				if i := s.locateWallRecord(records); i >= 0 {
					locate(i)
				}
			})
			s.wallWindowMenu(m)
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 6}})
	})
}

func (s *shell) shelfRecord(r wallRecord, index int, side, height float32, selected *ui.Signal[*wallRecord]) {
	k := &s.lk
	key := "shelf-record-" + count(index)
	hover := ui.NewSignal(false)
	menuOpen := ui.NewSignal(false)
	active := ui.NewMemo(func() bool {
		it, ok := s.playback.Queue.Get().Current()
		return ok && r.current(it)
	})
	card := ui.Box().Key(key).Style(style.Width(side), style.Height(height), style.NoShrink(true))
	menu := func(m *ui.Menu) { r.menu(s, m) }
	raised := func() bool { return hover.Get() || active.Get() || card.FocusWithin() || menuOpen.Get() }
	target := func() float32 {
		if raised() {
			return 1
		}
		return 0
	}
	lift := target
	if k.moves() {
		lift = ui.AnimateTo(target, k.spring(true)).Get
	}
	var bitmap *ui.Bitmap
	visible := card.InView(ui.InViewOptions{})
	ui.Effect(func() {
		bitmap = nil
		if visible.Get() {
			bitmap = s.art.watch(s.artAt(r.art, side*1.1), s.artPixels(side*1.1))
		}
		card.Repaint()
	})
	ui.Effect(func() {
		lift()
		active.Get()
		card.Repaint()
	})
	card.Draw(func(p *ui.Painter, b ui.Rect) {
		s.paintShelfRecord(p, b, r, index, bitmap, clamp01f(lift()), active.Get())
	})
	card.Children(func() {
		hit := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(16), style.Height(func() float32 {
			if raised() {
				return height - 16
			}
			return side + 4
		})).OnHover(hover.Set).ContextMenu(menu)
		hit.Children(func() {
			s.shelfOpenButton(key, r, selected)
			ui.Show(raised, func() {
				s.shelfActions(key, r, side, active.Get, menu, menuOpen)
			})
		})
	})
}

func (s *shell) shelfOpenButton(key string, r wallRecord, selected *ui.Signal[*wallRecord]) {
	button := s.buttonBase().Key(key+"-open").Label(r.title).Style(style.Position(style.Absolute), style.Insets(0, 0, 0, 0), style.Cursor(style.CursorPointer))
	var pending func()
	cancel := func() {
		if pending != nil {
			pending()
			pending = nil
		}
	}
	ui.OnCleanup(cancel)
	var double bool
	button.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			double = ev.Clicks >= 2 && pending != nil
			cancel()
		}
	})
	c := ui.Current()
	button.OnClick(func() {
		if double {
			double = false
			r.play(s)
			return
		}
		if button.FocusVisible() {
			r.open(s, selected)
			return
		}
		pending = c.After(300*time.Millisecond, func() {
			pending = nil
			r.open(s, selected)
		})
	})
}

func (s *shell) shelfActions(key string, r wallRecord, side float32, active func() bool, menu func(*ui.Menu), menuOpen *ui.Signal[bool]) {
	k := &s.lk
	ui.Row().Style(style.Position(style.Absolute), style.Bottom(2), style.Left(0), style.Right(0), style.Align(style.Center), style.Gap(2), style.Height(34)).Children(func() {
		if r.playable() {
			ui.Dynamic(func() {
				if active() && s.playback.Playing.Get() {
					s.iconButton(key+"-pause", "playing", locales.PlayerPause(), true, 19).OnClick(s.p.Toggle)
				} else {
					s.iconButton(key+"-play", "play", locales.TilesPlay(r.title), true, 19).OnClick(func() {
						if active() {
							s.p.Toggle()
						} else {
							r.play(s)
						}
					})
				}
			})
		}
		ui.Text(r.title).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.FontSize(min(k.bodySize()+1, side/8)), style.FontWeight(600)).PassThrough(true)
		if side >= 148 && len(r.tracks) > 0 && r.uid == "" {
			s.iconButton(key+"-add", "queueAdd", locales.LibraryAddToQueue(), false, 18).Style(style.TextColor(k.text)).OnClick(func() {
				if len(r.tracks) == 1 {
					s.queueTrack(r.tracks[0])
				} else {
					s.p.Enqueue(r.tracks)
				}
			})
		}
		s.iconButton(key+"-more", "more", locales.CompactHeadMore(r.title), false, 18).Style(style.TextColor(k.text)).PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{Open: menuOpen})
	})
}

func paintRecordLedge(p *ui.Painter, row ui.Rect) {
	ledge := ui.Rect{X: row.X + 8, Y: row.Y + row.H - 12, W: row.W - 16, H: 9}
	p.Shadow(ledge, 1, 0, 10, 21, 0, style.RGBA(0, 0, 0, .46))
	top := ui.Rect{X: ledge.X, Y: ledge.Y - 11, W: ledge.W, H: 11}
	var lip ui.Path
	lip.MoveTo(top.X, ledge.Y)
	lip.LineTo(top.X+17, top.Y)
	lip.LineTo(top.X+top.W-17, top.Y)
	lip.LineTo(top.X+top.W, ledge.Y)
	lip.Close()
	p.FillPathGradient(&lip, ui.LinearGradient{Angle: 180, From: style.RGBA(131, 152, 168, .32), To: style.RGBA(210, 226, 235, .66)})
	p.FillGradient(ledge, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: style.RGB(222, 236, 242)}, {At: .23, Color: style.RGB(121, 142, 156)}, {At: 1, Color: style.RGB(44, 60, 73)},
	}}, 1)
}

func (s *shell) paintShelfRecord(p *ui.Painter, b ui.Rect, r wallRecord, index int, bmp *ui.Bitmap, lift float32, active bool) {
	w := b.W
	base := b.Y + b.H - 20
	grow := w * .065 * lift
	side := w + grow
	box := ui.Rect{X: b.X - grow/2, Y: base - side - 40*lift, W: side, H: side}
	center := box.Center()
	sn, cs := math.Sincos(-.073 * float64(lift))
	sin, cos := float32(sn), float32(cs)
	transform := ui.Matrix{
		A: cos, B: sin, C: -sin, D: cos,
		X: center.X*(1-cos) + center.Y*sin, Y: center.Y*(1-cos) - center.X*sin,
	}
	p.Transform(transform, func() {
		if lift > 0 {
			wallVinyl(p, box, bmp, 0, -lift*.93)
		}
		p.Shadow(box, 1, 1, 5, 12, 0, style.RGBA(0, 0, 0, .48))
		if bmp != nil {
			p.Image(bmp, box, ui.Cover)
		} else {
			k := &s.lk
			p.FillGradient(box, ui.LinearGradient{From: k.tile(index).Mix(k.surface3, .6), To: k.bg, Angle: 145}, 0)
			p.Icon(icon("disc"), ui.Rect{X: box.X + side*.29, Y: box.Y + side*.15, W: side * .42, H: side * .42}, k.text.Alpha(.4))
			if lift < .5 {
				s.wallCaption(p, box, r, false, false)
			}
		}
		p.FillGradient(ui.Rect{X: box.X, Y: box.Y, W: 7, H: box.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: style.RGBA(5, 9, 13, .44)}, {At: .25, Color: style.RGBA(255, 255, 255, .38)}, {At: .55, Color: style.RGBA(0, 0, 0, .2)}, {At: 1, Color: style.RGBA(255, 255, 255, 0)},
		}}, 0)
		p.Border(box, style.RGBA(255, 255, 255, .34), 1, 1)
	})
	if active {
		led := ui.Rect{X: b.X, Y: base + 8, W: b.W, H: 2}
		accent := s.lk.accent
		p.Shadow(led, 1, 0, 0, 9, 2, accent.Alpha(.9))
		p.FillGradient(led, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: accent.Alpha(0)}, {At: .18, Color: accent}, {At: .5, Color: accent.Mix(style.RGB(255, 255, 255), .48)}, {At: .82, Color: accent}, {At: 1, Color: accent.Alpha(0)},
		}}, 1)
	}
}
