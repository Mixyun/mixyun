package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// sheetPagerState holds the horizontal pager state of the now playing sheet.
type sheetPagerState struct {
	Page   int
	offset ui.Point
	width  float32
	last   int
}

// The sheet's pages, in their order.
const (
	sheetPlaying = iota
	sheetLyrics
	sheetPages
)

// openNowSheet opens the now playing sheet over the page shown, at its
// first page.
func (s *shell) openNowSheet() {
	s.phone.timingTrack = ""
	s.phone.sheet, s.phone.sheetAt = true, s.router.Location()
	s.phone.pages.Page = sheetPlaying
}

// Only the artwork and lyrics move horizontally. The track and transport
// stay in the same place while paging, seeking or reading lyrics.
func (s *shell) nowSheet(c *ui.Context) {
	loc := s.router.Location()
	if s.phone.sheetAt != loc {
		s.phone.sheet = false
	}
	if s.phone.queueAt != loc {
		s.phone.queue = false
	}
	top, right, bottom, left := c.SafeArea()
	clear := ui.Transparent
	mobile.Sheet(c, &s.phone.sheet, mobile.SheetOptions{Detents: []float32{1}, NoGrabber: true, Background: &clear, Label: locales.NowPlayingTitle()}, func() {
		s.sheetBackground(c)
		ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(bottom).Padding(top, right, 0, left).Children(func() { s.nowSheetContent(c) })
	})
	mobile.Sheet(c, &s.phone.queue, mobile.SheetOptions{NoGrabber: true, Background: &clear, Label: locales.PlayerQueue()}, func() {
		k := &s.lk
		panel := ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(-28).
			Padding(0, right, bottom+28, left).Clip().Radius(28).Background(k.raised)
		if s.set.FrostedGlass && !c.Preferences().ReduceTransparency {
			panel.Material(s.phoneFrost())
		}
		panel.Children(func() {
			ui.Box(c).Size(36, 5).Radius(2.5).Background(k.muted.Alpha(0.45)).AlignSelf(ui.Center).Margin(10, 0, 6).Shrink(0)
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Padding(0, 20, 8).Gap(8).Children(func() {
				k.labelWeight(ui.Text(c, locales.PlayerQueue()).TextColor(k.text).FontSize(k.subtitleSize()).MinWidth(0).SingleLine())
				if n := s.upcoming(); n > 0 {
					ui.Text(c, locales.LibraryTrackCount(n)).FontSize(k.smallSize()).TextColor(k.muted).MinWidth(0).SingleLine()
					ui.Spacer(c)
					s.clearQueueButton(c)
				}
			})
			s.queueEntries(c)
		})
	})
}

func (s *shell) openPhoneQueue() {
	s.tick(feelLight)
	s.phone.queue, s.phone.queueAt = true, s.router.Location()
}

// The opaque ground runs behind both system bars. Drift the cover's colours
// with playback, fading each in place as the artwork worker changes tracks.
func (s *shell) sheetBackground(c *ui.Context) {
	w, h := c.Size()
	base := ui.RGB(23, 22, 31)
	colors := [4]ui.Color{s.lk.accent, s.lk.surface3, s.lk.accent, s.lk.surface2}
	if s.artPaletteOK {
		for i, shade := range s.artPalette.Regions {
			colors[i] = col(toned(nrgba(colRGBA(shade)), 0.36, 0.66, 0.52))
		}
		colors[0] = colors[0].Mix(colRGBA(s.artPalette.Accent), 0.64)
		colors[3] = colors[3].Mix(base, 0.44)
	}
	phase := float64(0)
	move := !c.Preferences().ReduceMotion
	if move {
		phase = s.st.Position.Seconds() * math.Pi / 18
	}
	bg := ui.Box(c.Key("sheet-ground")).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().Background(base)
	bg.Children(func() {
		for i, color := range colors {
			glow := ui.Box(c.Key(i)).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough()
			if move {
				color = glow.AnimateColor("shade", color, ui.Animation{Duration: 900 * time.Millisecond, Ease: ui.EaseInOut})
			}
			x := 0.19 + 0.62*float32(i%2) + 0.24*float32(math.Sin(phase+float64(i)*2))
			y := 0.16 + 0.59*float32(i/2) + 0.19*float32(math.Cos(phase+float64(i)))
			glow.RadialGradient(ui.RadialGradient{
				Center: ui.Point{X: x, Y: y}, Radius: max(w, h*0.68),
				Stops: []ui.GradientStop{{Color: color}, {Color: color.Alpha(0), At: 1}},
			})
		}
		shade := ui.RGB(9, 8, 16)
		veil := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough()
		a := float32(0.29)
		if s.phone.pages.Page == sheetLyrics {
			a = 0.58
		}
		if move {
			a = veil.AnimateTo("veil", a, lyricsFade)
		}
		veil.Gradient(shade.Alpha(a), shade.Alpha(0.65), 180)
	})
}

// Scope the contrasting inks to the player, so menus and the queue keep
// the user's theme. The lyrics page uses a dimmer ink for unsung words.
func (s *shell) nowSheetContent(c *ui.Context) {
	k := &s.lk
	saved := *k
	defer func() { *k = saved }()
	white := ui.RGB(255, 255, 255)
	k.text, k.muted, k.accent = white, white.Alpha(0.76), white
	k.hover, k.press = white.Alpha(0.12), white.Alpha(0.2)
	k.bg, k.accentText, k.surface3 = ui.RGB(31, 29, 38), ui.RGB(31, 29, 38), white.Alpha(0.16)
	pg := &s.phone.pages
	w, h := c.Size()
	top, right, bottom, left := c.SafeArea()
	space := min(max((h-top-bottom-480)/17, 5), 22)
	inset := min(28, max(16, (w-left-right-264)/4))
	cur, ok := s.st.Current()
	if !ok {
		ui.Column(c).Fill().Center().Gap(8).Children(func() {
			ui.Text(c, k.words(locales.NowPlayingNothing())).FontSize(k.bigSize()).TextColor(k.text)
			ui.Text(c, locales.NowPlayingEmpty()).FontSize(k.bodySize()).TextColor(k.muted)
		})
		return
	}
	t := cur.Track
	s.sheetPager(c, pg, sheetPages, func(i int, height float32) {
		if i == sheetLyrics {
			k.text = white.Alpha(0.61)
			s.sheetLyricsPage(c)
			k.text = white
			return
		}
		size := min(w-left-right-2*inset, height-2*max(space, 12))
		ui.Box(c).Fill().Center().Children(func() {
			if size <= 0 || s.sheetSleeve(c, t, size) {
				return
			}
			art := s.buttonBase(c.Key("show-lyrics")).Size(size, size).Radius(22).Shadow(0, 12, 26, -6, ui.RGBA(0, 0, 0, 0.32)).Label(s.lyricsTitle())
			if art.Clicked() {
				pg.Page = sheetLyrics
			}
			art.Children(func() { s.cover(c, "sleeve", t.Artwork, size, false).Radius(22) })
		})
	}).Grow(1).MinHeight(0)
	ui.Row(c).Shrink(0).Height(12).Gap(7).Center().Children(func() {
		for i := range sheetPages {
			ink := white.Alpha(0.34)
			if i == pg.Page {
				ink = white
			}
			ui.Box(c).Size(6, 6).Draw(func(p *ui.Painter, r ui.Rect) {
				var dot ui.Path
				p.FillPath(dot.Circle(r.X+3, r.Y+3, 3), ink)
			})
		}
	})
	ui.Column(c.Key("sheet-controls")).Shrink(0).Gap(space).Padding(space*1.5, inset, space*2.4).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Clip().Gap(3).Children(func() {
				k.labelWeight(ui.Text(c, t.Title).FontSize(k.size(1.4)).Font(k.display).TextColor(k.text).MaxLines(2))
				s.artistLinks(c, "sheet-artists", t.Artists, k.muted)
			})
			s.likeButton(c, "sheet-like", t, 20)
			s.dislikeButton(c, "sheet-dislike", t, 20)
			more := s.iconButton(c, "sheet-more", "more", locales.TracksMoreFor(t.Title), false, 22).Size(44, 44).Shrink(0)
			s.trackActionsButton(more, t, cur.UID, nil)
		})
		ui.Column(c).FillWidth().Children(func() { s.progressRow(c, true) })
		s.transport(c)
	})
}

// sheetPager slides between the now playing sheet's pages without reading
// DragOffset each frame, so MyGo translates the track on the compositor
// without rebuilding all pages during the drag or settle spring. It snaps
// across past a 25% threshold and updates Page immediately so rapid swipes
// never stall on the previous page.
func (s *shell) sheetPager(c *ui.Context, st *sheetPagerState, count int, page func(i int, height float32)) ui.Element {
	box := ui.Box(c.Key("sheet-pager")).Clip().Role(ui.RoleGroup)
	bounds := box.LayoutBounds()
	width := bounds.W
	if width <= 0 {
		c.AnimationFrame()
		return box
	}
	if count <= 0 {
		return box
	}
	st.Page = max(0, min(st.Page, count-1))
	box.Children(func() {
		points := make([]ui.Point, count)
		for i := range points {
			points[i] = ui.Point{X: -float32(i) * width}
		}
		track := ui.Row(c.Key("sheet-pager-track")).Absolute().Left(0).Top(0).Bottom(0).Width(width * float32(count))
		if st.width != width {
			st.width = width
			st.offset = points[st.Page]
		}
		if st.last != st.Page {
			st.last = st.Page
			st.offset = points[st.Page]
		}
		track.Draggable(&st.offset, ui.DraggableOptions{
			Axis:      ui.Horizontal,
			Bounds:    &ui.Rect{X: -float32(count-1) * width, W: float32(count-1) * width},
			Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}},
			Snap: func(p ui.Point) ui.Point {
				origin := points[st.Page].X
				delta := p.X - origin
				to := st.Page
				switch {
				case delta <= -0.25*width && st.Page+1 < count:
					to = st.Page + 1
				case delta >= 0.25*width && st.Page > 0:
					to = st.Page - 1
				}
				if to != st.Page {
					s.tick(feelSelection)
				}
				st.Page, st.last = to, to
				return points[to]
			},
		})
		track.Children(func() {
			for i := range count {
				cell := ui.Box(c.Key(i)).Width(width).Shrink(0).FillHeight()
				cell.AccessHidden(i != st.Page).Children(func() { page(i, bounds.H) })
			}
		})
	})
	return box
}

func (s *shell) sheetTransportButton(c *ui.Context, key, name, label string, main, disabled bool) ui.Element {
	size, glyph := float32(48), float32(28)
	if main {
		size, glyph = 64, 40
	}
	button := s.buttonBase(c.Key(key)).Label(label).Size(size, size).Radius(size / 2).Disabled(disabled)
	if disabled {
		button.Opacity(0.45)
	} else if button.Pressed() {
		button.Background(s.lk.press)
	}
	s.pressMotion(button, 0.88)
	if name == "pause" {
		name = "sheetPause"
	}
	button.Children(func() { ui.Icon(c, solidIcons[name]).FontSize(glyph).TextColor(s.lk.text) })
	return button
}

// sheetSleeve shows, size wide, the picture of the music video that plays,
// or the clip of t's album that loops, as the now playing page's sleeve
// does, with the box over it that keeps fingers from the page and opens the
// track's menu: false when it shows neither.
func (s *shell) sheetSleeve(c *ui.Context, t media.Track, size float32) bool {
	if rec, ok := s.videoTrack(); ok {
		s.videoSleeve(c, t, rec, size)
		return true
	}
	return s.clipSleeve(c, t, size)
}

func (s *shell) sheetLyricsPage(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		s.lyricsWith(c, lyricsOptions{large: true, sheet: true})
	})
}

// Keep the track and queue identity across frames. The queue can change
// while the user reads the sheet, including moves of duplicate tracks.
type phoneTrackActions struct {
	open     bool
	track    media.Track
	uid      string
	location string
	menu     func(*ui.Menu)
}

func (s *shell) trackActionsButton(button ui.Element, t media.Track, uid string, menu func(*ui.Menu)) {
	if !s.phone.on {
		button.Menu(menu)
		return
	}
	if button.Size(44, 44).Shrink(0).Clicked() {
		s.phone.actions = phoneTrackActions{open: true, track: t, uid: uid, location: s.router.Location(), menu: menu}
	}
}

func (s *shell) phoneTrackSheet(c *ui.Context) {
	a := &s.phone.actions
	if a.location == "" {
		return
	}
	t, k := a.track, &s.lk
	index := -1
	if a.uid != "" {
		for i, it := range s.st.Queue {
			if it.UID == a.uid {
				index = i
				break
			}
		}
		if index < 0 {
			a.open = false
		}
	}
	if s.router.Location() != a.location {
		a.open = false
	}
	_, h := c.Size()
	_, _, bottom, _ := c.SafeArea()
	upcoming := a.uid != "" && index > s.st.Index
	album := t.Album != nil && t.Album.ID != ""
	artist := media.Ref{}
	for _, ref := range t.Artists {
		if ref.ID != "" {
			artist = ref
			break
		}
	}
	rows := 2
	if upcoming || a.uid == "" {
		rows += 2
	}
	if album {
		rows++
	}
	if artist.ID != "" {
		rows++
	}
	height := min(0.9, (float32(rows*52+110)+bottom)/max(h, 1))
	drawn := false
	mobile.Sheet(c, &a.open, mobile.SheetOptions{Detents: []float32{height}, Label: t.Title, Background: &k.bg}, func() {
		drawn = true
		ui.Row(c).Height(76).Shrink(0).AlignItems(ui.Center).PaddingX(16).Gap(12).Children(func() {
			s.cover(c, "actions-cover", t.Artwork, 52, false)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				k.labelWeight(ui.Text(c, t.Title).FontSize(k.bodySize()).TextColor(k.text).SingleLine())
				ui.Text(c, s.artistsLine(t)).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
			})
			s.likeButton(c, "actions-like", t, 22)
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(0, 12, 12).Children(func() {
			action := func(key, glyph, label string) ui.Element {
				b := s.buttonBase(c.Key(key)).Height(52).PaddingX(12).Justify(ui.Start).Gap(16).Label(label)
				if b.Pressed() {
					b.Background(k.press)
				}
				b.Children(func() {
					ui.Icon(c, icon(glyph)).FontSize(21).TextColor(k.accent).Shrink(0)
					ui.Text(c, k.sentence(label)).FontSize(k.bodySize()).TextColor(k.text).SingleLine().MinWidth(0)
				})
				return b
			}
			if upcoming || a.uid == "" {
				if action("next", "next", locales.PanelPlayNext()).Clicked() {
					a.open = false
					if upcoming {
						s.p.PlayNextEntry(a.uid)
					} else {
						s.playNextTrack(t)
					}
				}
				if a.uid == "" && action("queue", "queue", locales.PanelAddToQueue()).Clicked() {
					a.open = false
					s.queueTrack(t)
				}
				if upcoming && action("remove", "close", locales.PanelRemoveFromQueue()).Clicked() {
					a.open = false
					s.p.RemoveEntry(a.uid)
				}
			}
			mix := action("mix", "plus", locales.ExploreAddToMix())
			mix.PopoverMenuButton(func(m *ui.Menu) { s.mixItems(m, []media.Track{t}) }, s.phoneMenuOptions(mix))
			if album && action("album", "disc", locales.PanelGoToAlbum()).Clicked() {
				a.open = false
				s.navigate(albumPath(t.Album.ID))
			}
			if artist.ID != "" && action("artist", "user", locales.PanelGoToArtist(artist.Name)).Clicked() {
				a.open = false
				s.navigate(artistPath(artist.ID))
			}
			more := action("more", "more", locales.CollectionMore())
			menu := a.menu
			if menu == nil {
				menu = func(m *ui.Menu) { s.trackMenuAt(m, t, index) }
			}
			more.PopoverMenuButton(menu, s.phoneMenuOptions(more))
		})
	})
	if !drawn {
		*a = phoneTrackActions{}
	}
}
