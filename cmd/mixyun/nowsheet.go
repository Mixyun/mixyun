package main

// The phone player shares controls between the artwork and lyrics pages.
// The queue opens above either page or directly from the floating player.

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// sheetPagerState holds the horizontal pager state of the now playing sheet.
type sheetPagerState struct {
	Page   *ui.Signal[int]
	offset *ui.Signal[ui.Point]
	width  float32
	last   int
	open   *ui.Signal[bool]
}

func (st *sheetPagerState) pageSignal() *ui.Signal[int] {
	if st.Page == nil {
		st.Page = ui.NewSignal(0)
	}
	return st.Page
}

func (st *sheetPagerState) offsetSignal() *ui.Signal[ui.Point] {
	if st.offset == nil {
		st.offset = ui.NewSignal(ui.Point{})
	}
	return st.offset
}

// The sheet's pages, in their order.
const (
	sheetPlaying = iota
	sheetLyrics
	sheetPages
)

func (s *shell) sheetOpenSignal() *ui.Signal[bool] {
	open := s.phone.pages.open
	if open == nil {
		open = ui.NewSignal(s.phone.sheet)
		s.phone.pages.open = open
	}
	return open
}

// openNowSheet opens the now playing sheet over the page shown, at its
// first page.
func (s *shell) openNowSheet() {
	s.phone.timingTrack = ""
	s.phone.sheet, s.phone.sheetAt = true, s.router.Location()
	s.sheetOpenSignal().Set(true)
	s.phone.pages.pageSignal().Set(sheetPlaying)
}

func (s *shell) queueOpenSignal() *ui.Signal[bool] {
	if s.phone.queue == nil {
		s.phone.queue = ui.NewSignal(false)
	}
	return s.phone.queue
}

func (s *shell) openPhoneQueue() {
	s.tick(feelLight)
	s.phone.queueAt = s.router.Location()
	s.phone.queueScroll = ui.NewScrollState()
	s.queueOpenSignal().Set(true)
}

func (s *shell) closePhoneSheets() {
	s.phone.sheet = false
	s.sheetOpenSignal().Set(false)
	s.queueOpenSignal().Set(false)
	if s.phone.actions != nil {
		s.phone.actions.Set(nil)
	}
}

// Only the artwork and lyrics move horizontally. The track and transport
// stay in place while paging, seeking or reading lyrics.
func (s *shell) nowSheet() {
	c := ui.Current()
	open := s.sheetOpenSignal()
	ui.Watch(open.Get, func(on, _ bool) {
		s.phone.sheet = on
		if onPhone {
			setBarStyle(barStyleOf(s.lk.dark || on))
		}
		if on {
			s.followArtwork()
		}
	})
	safe := c.SafeArea()
	mobile.Sheet(open, mobile.SheetOptions{Detents: []float32{1}, NoGrabber: true, Background: style.Transparent, Label: locales.NowPlayingTitle()}, func() {
		// A seek can start and stop buffering between finger-down and
		// finger-up. Keep the lyrics list and its touch target in place.
		ui.DynamicOn(func() windowKey {
			key := s.windowKey()
			key.buffering = false
			return key
		}, func(_ windowKey) {
			s.sheetBackground()
			ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Dynamic(func() style.Attr {
				in := safe.Get()
				return style.Padding(in.Top, in.Right, in.Bottom, in.Left)
			})).Children(s.nowSheetContent)
		})
	})
}

func (s *shell) phoneQueueSheet() {
	c := ui.Current()
	safe := c.SafeArea()
	mobile.Sheet(s.queueOpenSignal(), mobile.SheetOptions{Detents: []float32{0.5}, NoGrabber: true, Background: style.Transparent, Label: locales.PlayerQueue()}, func() {
		k := &s.lk
		panel := ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(-phoneCardRadius),
			style.Overflow(style.Clip), style.Radius(phoneCardRadius), style.Background(k.raised),
			style.Dynamic(func() style.Attr {
				in := safe.Get()
				return style.Padding(0, in.Right, in.Bottom+phoneCardRadius, in.Left)
			}))
		if s.set.FrostedGlass && !ui.Untrack(func() bool { return c.Preferences().ReduceTransparency }) {
			panel.Material(s.phoneFrost())
		}
		panel.Children(func() {
			ui.Box().Style(style.Width(36), style.Height(5), style.Radius(2.5), style.Background(k.muted.Alpha(0.45)), style.AlignSelf(style.Center), style.Margin(10, 0, 6), style.NoShrink(true))
			ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Padding(0, 20, 8), style.Gap(8)).Children(func() {
				k.labelWeight(ui.Text(locales.PlayerQueue()).Style(style.TextColor(k.text), style.FontSize(k.subtitleSize()), style.MinWidth(0), style.SingleLine(true)))
				if n := s.upcoming(); n > 0 {
					ui.Text(locales.LibraryTrackCount(n)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MinWidth(0), style.SingleLine(true))
					ui.Box().Style(style.Grow(1))
					s.clearQueueButton()
				}
			})
			s.queueScroll(false, s.phone.queueScroll)
		})
	})
}

func (s *shell) sheetBackground() {
	c := ui.Current()
	base := style.RGB(23, 22, 31)
	colors := [4]style.Color{s.lk.accent, s.lk.surface3, s.lk.accent, s.lk.surface2}
	if s.artPaletteOK {
		for i, shade := range s.artPalette.Regions {
			colors[i] = col(toned(nrgba(colRGBA(shade)), 0.36, 0.66, 0.52))
		}
		colors[0] = colors[0].Mix(colRGBA(s.artPalette.Accent), 0.64)
		colors[3] = colors[3].Mix(base, 0.44)
	}
	full := style.Of(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
	ui.Box().Key("sheet-ground").Style(full, style.Background(base)).PassThrough(true).Children(func() {
		for i, color := range colors {
			glow := s.phone.glows[i]
			if glow == nil {
				glow = ui.NewAnimatedColor(color, ui.Animation{Duration: 900 * time.Millisecond, Ease: ui.EaseInOut})
				s.phone.glows[i] = glow
			} else if glow.Target() != color {
				ui.AfterFrame(func() {
					if c.Preferences().ReduceMotion {
						glow.Jump(color)
					} else {
						glow.Set(color)
					}
				})
			}
			ui.Box().Key(i).Style(full, style.Dynamic(func() style.Attr {
				phase := float64(0)
				if !c.Preferences().ReduceMotion {
					phase = s.playbackPosition().Seconds() * math.Pi / 18
				}
				x := 0.19 + 0.62*float32(i%2) + 0.24*float32(math.Sin(phase+float64(i)*2))
				y := 0.16 + 0.59*float32(i/2) + 0.19*float32(math.Cos(phase+float64(i)))
				size := c.Size().Get()
				shade := glow.Get()
				return ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: x, Y: y}, Radius: max(size.Width, size.Height*0.68), Stops: []ui.GradientStop{{Color: shade}, {Color: shade.Alpha(0), At: 1}}})
			})).PassThrough(true)
		}
		shade := style.RGB(9, 8, 16)
		alpha := ui.AnimateTo(func() float32 {
			if s.phone.pages.pageSignal().Get() == sheetLyrics {
				return 0.58
			}
			return 0.29
		}, lyricsFade)
		ui.Box().Style(full, style.Dynamic(func() style.Attr {
			return ui.GradientFill(ui.LinearGradient{From: shade.Alpha(alpha.Get()), To: shade.Alpha(0.65), Angle: 180})
		})).PassThrough(true)
	})
}

func (s *shell) nowSheetContent() {
	c := ui.Current()
	k := &s.lk
	saved := *k
	defer func() { *k = saved }()
	white := style.RGB(255, 255, 255)
	k.text, k.muted, k.accent = white, white.Alpha(0.76), white
	k.hover, k.press = white.Alpha(0.12), white.Alpha(0.2)
	k.bg, k.accentText, k.surface3 = style.RGB(31, 29, 38), style.RGB(31, 29, 38), white.Alpha(0.16)
	pg := &s.phone.pages
	sz, in := c.Size().Peek(), c.SafeArea().Peek()
	space := min(max((sz.Height-in.Top-in.Bottom-480)/17, 5), 22)
	inset := min(28, max(16, (sz.Width-in.Left-in.Right-264)/4))
	cur, ok := s.st.Current()
	if !ok {
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
			ui.Text(k.words(locales.NowPlayingNothing())).Style(style.FontSize(k.bigSize()), style.TextColor(k.text))
			ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		})
		return
	}
	t := cur.Track
	playerLook := *k
	s.sheetPager(pg, sheetPages, func(i int) {
		prev := s.lk
		s.lk = playerLook
		defer func() { s.lk = prev }()
		if i == sheetLyrics {
			s.lk.text, s.lk.muted = white.Alpha(0.62), white.Alpha(0.48)
			s.sheetLyricsPage()
			return
		}
		room := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center))
		room.Children(func() {
			ui.Dynamic(func() {
				size := room.Size().Get()
				side := min(size.Width-2*inset, size.Height-2*max(space, 12))
				if side <= 0 || s.sheetSleeve(t, side) {
					return
				}
				art := s.buttonBase().Key("show-lyrics").Style(style.Width(side), style.Height(side), style.Radius(phoneCardRadius), style.Shadow(style.BoxShadow{Y: 12, Blur: 26, Spread: -6, Color: style.RGBA(0, 0, 0, 0.32)})).Label(s.lyricsTitle())
				art.OnClick(func() { pg.pageSignal().Set(sheetLyrics) })
				art.Children(func() { s.cover("sleeve", t.Artwork, side, false) })
			})
		})
	}).Style(style.Grow(1), style.MinHeight(0))
	ui.Row().Style(style.NoShrink(true), style.Height(12), style.Gap(7), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		for i := range sheetPages {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(func() style.Color {
				if i == pg.pageSignal().Get() {
					return white
				}
				return white.Alpha(0.34)
			}))
		}
	})
	ui.Column().Key("sheet-controls").Style(style.NoShrink(true), style.Gap(space), style.Padding(space*1.5, inset, space*2.4)).Children(func() {
		ui.Row().Style(style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Overflow(style.Clip), style.Gap(3)).Children(func() {
				k.labelWeight(ui.Text(t.Title).Style(style.FontSize(k.size(1.4)), style.Font(k.display), style.TextColor(k.text), style.MaxLines(2)))
				s.artistLinks("sheet-artists", t.Artists, k.muted)
			})
			s.likeButton("sheet-like", t, 20)
			s.dislikeButton("sheet-dislike", t, 20)
			more := s.iconButton("sheet-more", "more", locales.TracksMoreFor(t.Title), false, 22)
			s.trackActionsButton(more, t, cur.UID, nil)
		})
		ui.Column().Style(style.Width(style.Fill)).Children(func() { s.progressRow(true) })
		s.transport()
	})
}

// sheetPager slides between the now playing sheet's pages without reading
// DragOffset each frame, so MyGo translates the track on the compositor
// without rebuilding all pages during the drag or settle spring. It snaps
// across past a 25% threshold and updates Page immediately so rapid swipes
// never stall on the previous page.
func (s *shell) sheetPager(st *sheetPagerState, count int, page func(i int)) ui.Element {
	box := ui.Box().Key("sheet-pager").Style(style.Overflow(style.Clip)).Role(ui.RoleGroup)
	size := box.Size()
	ui.DynamicOn(func() float32 { return size.Get().Width }, func(width float32) {
		if width <= 0 || count <= 0 {
			return
		}
		pg := st.pageSignal()
		st.width = width
		points := make([]ui.Point, count)
		for i := range points {
			points[i] = ui.Point{X: -float32(i) * width}
		}
		offset := st.offsetSignal()
		ui.Watch(pg.Get, func(p, _ int) {
			p = max(0, min(p, count-1))
			if offset.Peek() != points[p] {
				offset.Set(points[p])
			}
		})
		box.Children(func() {
			track := ui.Row().Key("sheet-pager-track").Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0),
				style.Width(width*float32(count)),
			)
			track.Draggable(offset, ui.DraggableOptions{
				Axis:      style.Horizontal,
				Bounds:    &ui.Rect{X: -float32(count-1) * width, W: float32(count-1) * width},
				Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}},
				Snap: func(p ui.Point) ui.Point {
					cur := pg.Peek()
					origin := points[cur].X
					delta := p.X - origin
					to := cur
					switch {
					case delta <= -0.25*width && cur+1 < count:
						to = cur + 1
					case delta >= 0.25*width && cur > 0:
						to = cur - 1
					}
					if to != cur {
						s.tick(feelSelection)
						pg.Set(to)
					}
					st.last = to
					return points[to]
				},
			})
			track.Children(func() {
				for i := range count {
					cell := ui.Box().Key(i).Style(style.Width(width), style.NoShrink(true), style.Height(style.Fill))
					cell.AccessHidden(func() bool { return pg.Get() != i }).Children(func() { page(i) })
				}
			})
		})
	})
	return box
}

// sheetSleeve shows, size wide, the picture of the music video that plays,
// or the clip of t's album that loops, as the now playing page's sleeve
// does, with the box over it that keeps fingers from the page and opens the
// track's menu: false when it shows neither.
func (s *shell) sheetSleeve(t media.Track, size float32) bool {
	// Video and animated covers pause while the stream buffers.
	s.playback.Buffering.Get()
	if rec, ok := s.videoTrack(); ok {
		s.videoSleeve(t, rec, size)
		return true
	}
	return s.clipSleeve(t, size)
}

func (s *shell) sheetLyricsPage() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		s.lyricsWith(lyricsOptions{large: true, sheet: true})
	})
}

func (s *shell) sheetTransportButton(key, name, label string, main, disabled bool) ui.Element {
	size, glyph := float32(48), float32(28)
	if main {
		size, glyph = 64, 40
	}
	b := s.buttonBase().Key(key).Label(label).Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Pressed(style.Background(s.lk.press))).Disabled(disabled)
	if disabled {
		b.Style(style.Opacity(0.45))
	}
	s.pressMotion(b, 0.88)
	if name == "pause" {
		name = "sheetPause"
	}
	b.Children(func() { ui.Icon(solidIcons[name]).Style(style.FontSize(glyph), style.TextColor(s.lk.text)) })
	return b
}

type phoneTrackActions struct {
	track    media.Track
	uid      string
	location string
	menu     func(*ui.Menu)
}

func (s *shell) actionSheetSignal() *ui.Signal[*phoneTrackActions] {
	if s.phone.actions == nil {
		s.phone.actions = ui.NewSignal[*phoneTrackActions](nil)
	}
	return s.phone.actions
}

func (s *shell) trackActionsButton(button ui.Element, t media.Track, uid string, menu func(*ui.Menu)) {
	if !s.phone.on {
		button.Menu(menu)
		return
	}
	button.Style(style.Width(44), style.Height(44), style.NoShrink(true)).OnClick(func() {
		s.actionSheetSignal().Set(&phoneTrackActions{track: t, uid: uid, location: s.router.Location(), menu: menu})
	})
}

func (s *shell) phoneTrackSheet() {
	actions := s.actionSheetSignal()
	c := ui.Current()
	ui.DynamicOn(actions.Get, func(a *phoneTrackActions) {
		if a == nil {
			return
		}
		ui.Watch(s.router.Location, func(loc, _ string) {
			if loc != a.location && actions.Peek() == a {
				actions.Set(nil)
			}
		})
		if a.location != ui.Untrack(s.router.Location) {
			return
		}
		t, k := a.track, &s.lk
		index := -1
		if a.uid != "" {
			index = queueIndexOf(s.st.Queue, a.uid)
			if index < 0 {
				ui.AfterFrame(func() {
					if actions.Peek() == a {
						actions.Set(nil)
					}
				})
				return
			}
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(on, _ bool) {
			if !on && actions.Peek() == a {
				actions.Set(nil)
			}
		})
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

		mobile.Sheet(open, mobile.SheetOptions{Label: t.Title, Background: k.bg, DetentsFunc: func() []float32 {
			return []float32{min(0.9, (float32(rows*52+110)+c.SafeArea().Get().Bottom)/max(c.Size().Get().Height, 1))}
		}}, func() {
			ui.Row().Style(style.Height(76), style.NoShrink(true), style.Align(style.Center), style.Padding(0, 16), style.Gap(12)).Children(func() {
				s.cover("actions-cover", t.Artwork, 52, false)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					k.labelWeight(ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.SingleLine(true)))
					ui.Text(names(t.Artists)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
				})
				s.likeButton("actions-like", t, 22)
			})
			ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 12, 12)).Children(func() {
				action := func(key, glyph, label string) ui.Element {
					b := s.buttonBase().Key(key).Style(style.Height(52), style.Padding(0, 12), style.Justify(style.Start), style.Gap(16), style.Pressed(style.Background(k.press))).Label(label)
					b.Children(func() {
						ui.Icon(icon(glyph)).Style(style.FontSize(21), style.TextColor(k.accent), style.NoShrink(true))
						ui.Text(k.sentence(label)).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.SingleLine(true), style.MinWidth(0))
					})
					return b
				}
				if upcoming || a.uid == "" {
					action("next", "next", locales.PanelPlayNext()).OnClick(func() {
						open.Set(false)
						if upcoming {
							s.p.PlayNextEntry(a.uid)
						} else {
							s.playNextTrack(t)
						}
					})
					if upcoming {
						action("remove", "close", locales.PanelRemoveFromQueue()).OnClick(func() { open.Set(false); s.p.RemoveEntry(a.uid) })
					} else {
						action("queue", "queue", locales.PanelAddToQueue()).OnClick(func() { open.Set(false); s.queueTrack(t) })
					}
				}
				mix := action("mix", "plus", locales.ExploreAddToMix())
				mix.PopoverMenuButton(func(m *ui.Menu) { s.mixItems(m, []media.Track{t}) }, s.phoneMenuOptions(mix))
				if album {
					action("album", "disc", locales.PanelGoToAlbum()).OnClick(func() { open.Set(false); s.navigate(albumPath(t.Album.ID)) })
				}
				if artist.ID != "" {
					action("artist", "user", locales.PanelGoToArtist(artist.Name)).OnClick(func() { open.Set(false); s.navigate(artistPath(artist.ID)) })
				}
				more := action("more", "more", locales.CollectionMore())
				menu := a.menu
				if menu == nil {
					menu = func(m *ui.Menu) { s.trackMenuForEntry(m, t, a.uid) }
				}
				more.PopoverMenuButton(menu, s.phoneMenuOptions(more))
			})
		})
	})
}
