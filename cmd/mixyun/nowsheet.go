package main

// The phone player shares controls between the artwork and lyrics pages.
// The queue opens above either page or directly from the floating player.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

// sheetPagerState holds the horizontal pager state of the now playing sheet.
type sheetPagerState struct {
	Page    *ui.Signal[int]
	offset  *ui.Signal[ui.Point]
	shown   *ui.Signal[ui.Point]
	width   float32
	last    int
	open    *ui.Signal[bool]
	fromBar string
	origin  ui.Rect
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
	s.phone.pages.offsetSignal().Set(ui.Point{})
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

// Match the floating player itself, including its rounded outline, to the
// sheet root. Keep the match outside playback updates so a seek or a new
// track cannot start another entrance.
type phonePlayerID string

func (s *shell) phoneFlight(part string, entering bool) style.Attr {
	cur, ok := s.st.Current()
	if !ok || entering && s.phone.pages.fromBar != cur.UID {
		return style.Attr{}
	}
	return ui.Animate(&ui.Transition{Match: playerPart{track: cur.UID, part: part}, Fly: entering, ScaleContent: true, Pose: true, Animation: ui.Smooth})
}

func (s *shell) nowSheet() {
	c := ui.Current()
	open := s.sheetOpenSignal()
	ui.Watch(open.Get, func(on, _ bool) {
		s.phone.sheet = on
		if onPhone {
			setBarStyle(barStyleOf(s.lk.dark || on))
		}
		if !on {
			s.phone.pages.fromBar = ""
		}
	})
	safe := c.SafeArea()
	mobile.Sheet(open, mobile.SheetOptions{Detents: []float32{1}, NoGrabber: true, Background: style.Transparent, Label: locales.NowPlayingTitle()}, func() {
		full := style.Of(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
		panel := ui.Column().Key("sheet-surface").Style(full, style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center))
		controls := newSheetControls(s, panel)
		uid := s.phone.pages.fromBar
		expand := uid != "" && !c.Preferences().ReduceMotion
		if expand {
			controls.expand = ui.NewAnimated(0, ui.Smooth)
			ui.AfterFrame(func() {
				controls.expand.Set(1)
				s.phone.pages.fromBar = ""
			})
			panel.Style(ui.Animate(&ui.Transition{Match: phonePlayerID(uid), Fly: true, Radius: true, Animation: ui.Smooth}))
		}
		panel.Children(func() {
			// Only the clipping outline changes size. Keep the player at its final
			// dimensions throughout, including the square sleeve and the pager.
			view := ui.Box().Style(style.NoShrink(true), style.Dynamic(func() style.Attr {
				sz := c.Size().Get()
				return style.Of(style.Width(sz.Width), style.Height(sz.Height))
			}))
			view.Children(func() {
				s.sheetBackground(full)
				body := ui.Column().Style(full, style.Dynamic(func() style.Attr {
					in := safe.Get()
					return style.Padding(in.Top, in.Right, in.Bottom, in.Left)
				}))

				body.Children(func() {
					// Keep the list and its touch target in place across buffering.
					ui.DynamicOn(s.phoneTrackKey, func(_ phoneTrackKey) { s.nowSheetContent(controls) })
				})
			})
		})
	})
}

func (s *shell) phoneQueueSheet() {
	c := ui.Current()
	safe := c.SafeArea()
	mobile.Sheet(s.queueOpenSignal(), mobile.SheetOptions{Detents: []float32{0.71}, NoGrabber: true, Background: style.Transparent, Label: locales.PlayerQueue()}, func() {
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
			ui.DynamicOn(s.queueViewKey, func(queueViewKey) {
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
	})
}

func (s *shell) sheetBackground(full style.Attr) ui.Element {
	base := style.RGB(21, 24, 26)
	ground := ui.Box().Key("sheet-ground").Style(full, ui.GradientFill(ui.LinearGradient{
		From: base.Mix(s.lk.themeAccent, 0.24), To: base, Angle: 155,
	})).PassThrough(true)
	ground.Children(func() {
		ui.Dynamic(func() {
			if track, ok := s.currentTrack(); ok {
				s.flowBackdrop(track.Artwork, sheetBackdrop, 0)
			}
		})
	})
	return ground
}

const sheetLyricsIdle = 5 * time.Second

type sheetControls struct {
	expand   *ui.Animated
	hidden   *ui.Signal[bool]
	ready    *ui.Signal[bool]
	reading  *ui.Signal[bool]
	paging   *ui.Signal[bool]
	activity func()
}

func (ch *sheetControls) hiddenOnSheet() bool {
	return ch != nil && ch.hidden.Get()
}

func newSheetControls(s *shell, panel ui.Element) *sheetControls {
	c := ui.Current()
	ch := &sheetControls{hidden: ui.NewSignal(false), ready: ui.NewSignal(false), reading: ui.NewSignal(false), paging: ui.NewSignal(false)}
	idle := ui.NewMemo(func() bool {
		return ch.ready.Get() && s.sheetOpenSignal().Get() && s.phone.pages.pageSignal().Get() == sheetLyrics &&
			!ch.reading.Get() && !s.lyricPick.on() && !c.PopoverMenuOpen() && !s.queueOpenSignal().Get() && s.actionSheetSignal().Get() == nil
	})
	cancel := func() {}
	ch.activity = func() {
		cancel()
		ch.hidden.Set(false)
		if idle.Peek() && s.phone.timingTrack == "" {
			cancel = c.After(sheetLyricsIdle, func() {
				if idle.Peek() && !s.seeking && s.phone.timingTrack == "" {
					ch.hidden.Set(true)
				}
			})
		}
	}
	ui.Watch(idle.Get, func(_, _ bool) { ch.activity() })
	panel.ObserveInput(func(e ui.InputEvent) {
		// A tap on hidden controls is consumed by the lyrics on release.
		if e.Kind == ui.InputPointerDown {
			cancel()
		} else if !ch.hidden.Peek() {
			ch.activity()
		}
	})
	ui.OnCleanup(func() { cancel() })
	return ch
}

// coverPose moves the square sleeve inside its expanding parent, then
// between the two cells of the pager as the finger moves.
func coverPose(a, b ui.Rect, p float32) style.Transform {
	if a.W <= 0 || b.W <= 0 || p <= 0 {
		return style.Transform{}
	}
	return style.Transform{
		X:     p * (b.Center().X - a.Center().X),
		Y:     p * (b.Center().Y - a.Center().Y),
		Scale: 1 - p*(1-b.W/a.W),
	}
}

func (s *shell) nowSheetContent(controls *sheetControls) {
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
	inset := min(30, max(16, (sz.Width-in.Left-in.Right-264)/4))
	cur, ok := s.st.Current()
	if !ok {
		ui.AfterFrame(func() { controls.ready.Set(false) })
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
			ui.Text(k.words(locales.NowPlayingNothing())).Style(style.FontSize(k.bigSize()), style.TextColor(k.text))
			ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		})
		return
	}
	t := cur.Track
	playerLook := *k
	pg.shown = ui.NewSignal(pg.offsetSignal().Peek())
	var thumb ui.Element
	shown := pg.shown
	progress := func() float32 { return clamp01f(-shown.Get().X / max(1, pg.width)) }
	glide := ui.NewSignal(false)
	s.sheetPager(pg, sheetPages, controls, func(i int) {
		prev := s.lk
		s.lk = playerLook
		defer func() { s.lk = prev }()
		if i == sheetLyrics {
			ui.Row().Key("lyrics-header").Hidden(controls.hidden).Style(style.Height(60), style.NoShrink(true), style.Align(style.Center), style.Padding(0, 8)).Children(func() {
				s.iconButton("lyrics-back", "back", locales.TopbarBack(), false, 22).Style(style.Width(44), style.Height(44), style.NoShrink(true)).OnClick(func() { pg.pageSignal().Set(sheetPlaying) })
				thumb = s.cover("lyrics-thumb", t.Artwork, phoneArt, false)
				thumb.Style(ui.LiveOpacity(func() float32 {
					if !glide.Get() {
						return 1
					}
					return clamp01f((progress() - 0.92) / 0.08)
				}))
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Basis(0), style.Overflow(style.Clip), style.Padding(0, 10), style.Gap(2)).Children(func() {
					k.labelWeight(ui.Text(t.Title).Style(style.FontSize(k.size(1.15)), style.TextColor(k.text), style.SingleLine(true)))
					s.artistLinks("lyrics-artists", t.Artists, k.muted)
				})
				s.likeButton("lyrics-like", t, 20)
				more := s.iconButton("lyrics-track-more", "more", locales.TracksMoreFor(t.Title), false, 22)
				s.trackActionsButton(more, t, cur.UID, nil)
			})
			// Lyrics and translations can finish after the pager mounts.
			ui.Dynamic(func() {
				saved := s.lk
				defer func() { s.lk = saved }()
				s.lk = playerLook
				s.lk.text, s.lk.muted = white.Alpha(0.78), white.Alpha(0.64)
				s.lyricsWith(lyricsOptions{large: true, sheet: controls})
			})
			return
		}
		header := ui.Row().Style(style.Height(44), style.Padding(0, 8), style.Align(style.Center))
		if controls.expand != nil {
			header.Style(ui.LiveOpacity(func() float32 { return clamp01f(2*controls.expand.Get() - 1) }))
		}
		header.Children(func() {
			s.iconButton("sheet-collapse", "chevronDown", locales.NotchPanelClosePlayer(), false, 24).Style(style.Width(44), style.Height(44)).OnClick(func() { s.sheetOpenSignal().Set(false) })
			ui.Box().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text(k.words(locales.NowPlayingTitle())).Style(style.SingleLine(true), style.FontWeight(600), style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			s.iconButton("lyrics-open", "lyrics", s.lyricsTitle(), false, 22).Style(style.Width(44), style.Height(44)).OnClick(func() { pg.pageSignal().Set(sheetLyrics) })
		})
		room := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center))
		room.Children(func() {
			ui.Dynamic(func() {
				size := room.Size().Get()
				side := min(size.Width-2*inset, size.Height-2*max(space, 12))
				if side <= 0 || s.sheetSleeve(t, side) {
					return
				}
				art := s.buttonBase().Key("show-lyrics").Style(style.Width(side), style.Height(side), style.Radius(phoneCardRadius), style.Shadow(style.BoxShadow{Y: 12, Blur: 26, Spread: -6, Color: style.RGBA(0, 0, 0, 0.32)})).Label(s.lyricsTitle())

				if !c.Preferences().ReduceMotion {
					glide.Set(true)
					ui.OnCleanup(func() { glide.Set(false) })
					// Both boxes ride the pager. Interpolate between their unposed centers.
					art.Style(ui.LivePose(func() style.Transform {
						p := progress()
						box := art.LayoutBounds()
						if controls.expand != nil && p == 0 {
							return coverPose(box, pg.origin, 1-controls.expand.Get())
						}
						if p >= 1 {
							return style.Transform{}
						}
						return coverPose(box, thumb.LayoutBounds(), p)
					}), ui.LiveOpacity(func() float32 { return clamp01f((1 - progress()) / 0.08) }))
				}
				art.OnClick(func() { pg.pageSignal().Set(sheetLyrics) })
				art.Children(func() {
					s.cover("sleeve", t.Artwork, side, false)
				})
			})
		})
		ui.Row().Style(style.Align(style.Center), style.NoShrink(true), style.Padding(space, inset, 0)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Overflow(style.Clip), style.Gap(3)).Children(func() {
				k.labelWeight(ui.Text(t.Title).Style(style.FontSize(k.size(1.55)), style.Font(k.display), style.TextColor(k.text), style.MaxLines(2)))
				s.artistLinks("sheet-artists", t.Artists, k.muted)
			})
			s.likeButton("sheet-like", t, 20)
			if sz.Width-in.Left-in.Right >= 480 {
				s.dislikeButton("sheet-dislike", t, 20)
			}
			more := s.iconButton("sheet-more", "more", locales.TracksMoreFor(t.Title), false, 22)
			s.trackActionsButton(more, t, cur.UID, nil)
		})
		if sz.Height-in.Top-in.Bottom >= 640 && !t.IsEpisode() {
			s.sheetLyricPreview(t, inset)
		}
	}).Style(style.Grow(1), style.MinHeight(0))
	// Keep the indicator stationary while the two pages slide behind it.
	indicator := ui.Box().Key("sheet-indicator").Hidden(controls.hidden).Style(style.Height(10), style.NoShrink(true), style.Width(38), style.AlignSelf(style.Center)).PassThrough(true)

	ui.Effect(func() { shown.Get(); indicator.Repaint() })
	indicator.Draw(func(p *ui.Painter, r ui.Rect) {
		progress := clamp01f(-shown.Peek().X / max(1, pg.width))
		x, y := r.X+(r.W-30)/2, r.Y+(r.H-5)/2
		p.Fill(ui.Rect{X: x, Y: y, W: 30, H: 5}, white.Alpha(0.22), 2.5)
		p.Fill(ui.Rect{X: x + 15*progress, Y: y, W: 15, H: 5}, white.Alpha(0.94), 2.5)
	})
	ui.Column().Key("sheet-controls").Hidden(controls.hidden).Style(style.NoShrink(true), style.Gap(min(space, 12)), style.Padding(min(space, 5), inset, min(space, 20))).Children(func() {
		withLook := func(build func()) { old := s.lk; s.lk = playerLook; defer func() { s.lk = old }(); build() }
		ui.DynamicOn(s.playback.Loading.Get, func(bool) {
			withLook(func() { ui.Column().Style(style.Width(style.Fill)).Children(func() { s.progressRow(true) }) })
		})
		type transportState struct {
			toggle phoneToggleKey
			mode   string
		}
		ui.DynamicOn(func() transportState {
			q := s.playback.Queue.Get()
			mode, _ := repeatOf(q.Repeat)
			if q.Shuffle {
				mode = "shuffle"
			}
			return transportState{s.phoneToggleKey(), mode}
		}, func(transportState) { withLook(s.transport) })
	})
}

// Missing or untimed lyrics leave the available space to the cover.
func (s *shell) sheetLyricPreview(t media.Track, inset float32) {
	size := s.lk.bodySize()
	ui.Dynamic(func() {
		l := s.trackLyrics(t)
		if !l.ready() || l.err != nil || !l.value.Synced || l.value.Instrumental || s.set.LyricsPlain || len(l.value.Lines) == 0 {
			return
		}
		ly := l.value
		line := func() string {
			if s.phone.pages.pageSignal().Get() != sheetPlaying {
				return ""
			}
			i := activeLyric(ly.Lines, playbackLyricsAt(s, s.playback, t, ly))
			if i < 0 {
				return ""
			}
			return ly.Lines[i].Text
		}
		s.buttonBase().Key("sheet-line").Label(s.lyricsTitle()).Style(style.Justify(style.Start), style.Padding(0, inset), style.Height(44), style.NoShrink(true)).OnClick(func() { s.phone.pages.pageSignal().Set(sheetLyrics) }).Children(func() {
			ui.Text(line).Style(style.FontSize(size), style.TextColor(style.RGBA(255, 255, 255, 0.85)), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// sheetPager slides between the now playing sheet's pages without reading
// DragOffset each frame, so MyGo translates the track on the compositor
// without rebuilding all pages during the drag or settle spring. It snaps
// across past a 25% threshold and updates Page immediately so rapid swipes
// never stall on the previous page.
func (s *shell) sheetPager(st *sheetPagerState, count int, controls *sheetControls, page func(i int)) ui.Element {
	box := ui.Box().Key("sheet-pager").Role(ui.RoleGroup)
	// Let the sleeve travel from the dock across the bottom of the pager.
	paging := controls.paging
	box.Style(style.Dynamic(func() style.Attr {
		if controls.expand != nil && !controls.expand.Settled() {
			return style.Attr{}
		}
		return style.Overflow(style.Clip)
	}))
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
		dragging := ui.NewSignal(false)
		ui.Watch(dragging.Get, func(on, _ bool) {
			if on {
				paging.Set(true)
			}
		})
		// Initial placement happens before layout and has no settle callback.
		first := true
		ui.Watch(pg.Get, func(p, _ int) {
			if first {
				paging.Set(false)
			}
			p = max(0, min(p, count-1))
			if offset.Peek() != points[p] {
				paging.Set(!first)
				offset.Set(points[p])
			}
			first = false
		})
		box.Children(func() {
			track := ui.Row().Key("sheet-pager-track").Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0),
				style.Width(width*float32(count)),
			)
			track.Draggable(offset, ui.DraggableOptions{
				Axis:      style.Horizontal,
				Dragging:  dragging,
				Shown:     st.shown,
				OnSettle:  func(ui.Point) { paging.Set(false) },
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
					cell := ui.Column().Key(i).Style(style.Width(width), style.NoShrink(true), style.Height(style.Fill))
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

func (s *shell) sheetTransportButton(key, name, label string, main, disabled bool) ui.Element {
	size, glyph := float32(48), float32(28)
	if main {
		size, glyph = 68, 36
	}
	b := s.buttonBase().Key(key).Label(label).Style(style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true), style.Pressed(style.Background(s.lk.press))).Disabled(disabled)
	if disabled {
		b.Style(style.Opacity(0.45))
	}
	s.pressMotion(b, 0.88)
	if name == "pause" {
		name = "sheetPause"
	}
	ink := s.lk.text
	if main {
		b.Style(style.Background(ink), style.Pressed(style.Background(ink.Alpha(0.8))))
		ink = s.lk.bg
	}
	b.Children(func() { ui.Icon(solidIcons[name]).Style(style.FontSize(glyph), style.TextColor(ink)) })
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
