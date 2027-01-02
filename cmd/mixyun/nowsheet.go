package main

// The phone player shares controls between the artwork and lyrics pages.
// The queue opens above either page or directly from the floating player.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/screen"
	"github.com/mixyun/mixyun/locales"
)

// sheetPagerState holds the horizontal pager state of the now playing sheet.
type sheetPagerState struct {
	Page                             *ui.Signal[int]
	offset                           *ui.Signal[ui.Point]
	shown                            *ui.Signal[ui.Point]
	width                            float32
	last                             int
	open                             *ui.Signal[bool]
	dock, home                       ui.Element
	dockCover, homeCover, homeToggle ui.Element
	fromHome                         bool
	expand                           *ui.Animated
	covered                          *ui.Signal[bool]
	dockButtons                      map[string]ui.Element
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

// Keep the source mounted beneath the overlay. A replaced or scrolled-away
// Home card falls back to the current dock after a track or layout change.
func (pg *sheetPagerState) source() (ui.Rect, bool) {
	if pg.fromHome {
		if r := pg.home.Bounds(); r.W > 0 && r.Y >= 0 && r.Y+r.H <= pg.dock.Bounds().Y {
			return r, true
		}
	}
	return pg.dock.Bounds(), false
}

func (pg *sheetPagerState) coverOrigin() ui.Rect {
	source, home := pg.source()
	cover := pg.dockCover.Bounds()
	if home {
		cover = pg.homeCover.Bounds()
	}
	cover.X -= source.X
	cover.Y -= source.Y
	return cover
}

// Keep every layer on the same reversible timeline, including while dragging.
func sheetPhase(progress, start, end float32) float32 {
	t := clamp01f((progress - start) / (end - start))
	return t * t * (3 - 2*t)
}

// Finish docking before the overlay hands the image back to its source.
func (pg *sheetPagerState) expansion() float32 {
	progress := clamp01f(pg.expand.Get())
	return progress * sheetPhase(progress, 0.03, 0.15)
}

func (pg *sheetPagerState) reveal(start, end float32) style.Attr {
	return ui.LiveOpacity(func() float32 { return sheetPhase(pg.expand.Get(), start, end) })
}

// Lift the sleeve before opening it out. The extra travel vanishes at both
// ends, so reversing the gesture always lands on the same thumbnail.
func (pg *sheetPagerState) sleevePose(box ui.Rect) style.Transform {
	p := 1 - pg.expansion()
	if p == 0 {
		return style.Transform{}
	}
	origin := pg.coverOrigin()
	if origin.W <= 0 {
		return style.Transform{}
	}
	arc := p * (1 - p)
	pose := coverPose(box, origin, p+0.24*arc)
	pose.Y = (p - 0.16*arc) * (origin.Center().Y - box.Center().Y)
	return pose
}

// Keep secondary controls level with the moving transport as they fade in.
func (pg *sheetPagerState) secondaryControl() style.Attr {
	return style.Of(pg.reveal(0.89, 0.99), ui.LivePose(func() style.Transform {
		p := 1 - pg.expansion()
		if p == 0 {
			return style.Transform{}
		}
		source, _ := pg.source()
		return style.Transform{Y: -source.Y * p}
	}))
}

func (pg *sheetPagerState) moveButton(button ui.Element, key string) ui.Element {
	if key == "previous" || pg.fromHome && key != "toggle" {
		return button.Style(pg.secondaryControl())
	}
	button.Style(ui.LivePose(func() style.Transform {
		p := 1 - pg.expansion()
		if p == 0 {
			return style.Transform{}
		}
		source, home := pg.source()
		target := pg.dockButtons[key].Bounds()
		if home {
			target = pg.homeToggle.Bounds()
		}
		start := button.LayoutBounds()
		target.X -= source.X
		target.Y -= source.Y
		return coverPose(start, target, p+0.18*p*(1-p))
	}))
	return button
}

// Match the glass at full size, then ease each corner into the floating
// panel's radius as the sheet leaves the edges of the window.
func (r phoneRadii) sheetRadii(c screen.Corners, collapse float32, home bool) screen.Corners {
	blend := sheetPhase(collapse, 0, 0.14)
	target := float32(phoneBarRadius)
	if home {
		target = r.block
	}
	floating := r.card + 4 + (target-r.card-4)*collapse
	radius := func(edge float32) float32 { return edge + (floating-edge)*blend }
	return screen.Corners{
		TopLeft: radius(c.TopLeft), TopRight: radius(c.TopRight),
		BottomRight: radius(c.BottomRight), BottomLeft: radius(c.BottomLeft),
	}
}

func (s *shell) nowSheet() {
	c := ui.Current()
	pg := &s.phone.pages
	open := s.sheetOpenSignal()
	shown := ui.NewSignal(false)
	expand := ui.NewAnimated(0, ui.Animation{Spring: ui.SpringOptions{Duration: motionSlow}})
	pg.expand = expand
	ui.Watch(func() bool { return shown.Get() && expand.Get() >= 1 }, func(full, _ bool) { pg.covered.Set(full) })
	ui.OnCleanup(func() { pg.covered.Set(false) })
	ui.Watch(open.Get, func(on, _ bool) {
		s.phone.sheet = on
		if onPhone {
			setBarStyle(barStyleOf(s.lk.dark || on))
		}
		if on {
			// Start after layout so the dock and its buttons have their final bounds.
			if !shown.Peek() && !c.Preferences().ReduceMotion {
				shown.Set(true)
				// AfterFrame runs on every frame. Start only once so later
				// frames cannot retarget the spring while the finger owns it.
				started := false
				ui.AfterFrame(func() {
					if !started && open.Peek() {
						started = true
						expand.Set(1)
					}
				})
				return
			}
			shown.Set(true)
			expand.Set(1)
		} else {
			duration := (motionSlow + motionBase) / 2
			if expand.Velocity() < -1.5 {
				duration = motionBase
			}
			expand.Animate(0, ui.Animation{Spring: ui.SpringOptions{Duration: duration}})
		}
	})
	ui.Watch(func() bool { return !open.Get() && expand.Settled() && expand.Get() == 0 }, func(closed, _ bool) {
		if closed {
			shown.Set(false)
			pg.fromHome = false
		}
	})
	ui.Show(shown, func() {
		ui.Overlay(func() {
			full := style.Of(style.Position(style.Absolute), style.Insets(0))
			back := ui.Box().Style(full).Modal().OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) })
			back.Style(style.Background(func() style.Color {
				if pg.covered.Get() {
					return style.Transparent
				}
				return style.RGBA(0, 0, 0, 0.32*sheetPhase(expand.Get(), 0, 0.72))
			}))
			back.Children(func() {
				panel := ui.Column().Key("sheet-surface").Role(ui.RoleDialog).Label(locales.NowPlayingTitle()).Style(style.Position(style.Absolute), style.Overflow(style.Clip), style.Dynamic(func() style.Attr {
					sz := c.Size().Get()
					p := 1 - pg.expansion()
					r, home := pg.source()
					if r.W == 0 {
						r = ui.Rect{Y: sz.Height, W: sz.Width}
					}
					// Initially track the finger even when returning to a card near the top.
					q := 1 - p
					y := r.Y*p + (sz.Height*0.8-r.Y)*p*q*q*q
					inset := 32 * p * q
					radii := s.lk.radii.sheetRadii(s.phone.corners.Get(), p, home)
					return style.Of(
						style.Left(0), style.Top(0), style.X(r.X*p+inset), style.Y(y),
						style.Width(sz.Width+(r.W-sz.Width)*p-2*inset),
						style.Height(sz.Height+(r.H-sz.Height)*p),
						style.Radius(radii.TopLeft, radii.TopRight, radii.BottomRight, radii.BottomLeft),
						style.Opacity(sheetPhase(expand.Get(), 0, 0.03)),
					)
				}))
				controls := newSheetControls(s, panel)
				controls.expand = expand
				controls.lyricsStill = ui.NewMemo(func() bool {
					return pg.covered.Get() && !controls.paging.Get() && pg.pageSignal().Get() == sheetLyrics
				})
				s.dragPlayer(panel, controls)
				panel.Children(func() {
					view := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Dynamic(func() style.Attr {
						sz := c.Size().Get()
						return style.Of(style.Width(sz.Width), style.Height(sz.Height))
					}))
					view.Children(func() {
						s.sheetBackground(full)
						safe := c.SafeArea()
						body := ui.Column().Style(full, style.Dynamic(func() style.Attr {
							in := safe.Get()
							return style.Padding(in.Top, in.Right, in.Bottom, in.Left)
						}))
						body.Children(func() { ui.DynamicOn(s.phoneTrackKey, func(_ phoneTrackKey) { s.nowSheetContent(controls) }) })
					})
				})
			})
		})
	})
}

// DragAxis leaves horizontal paging and vertically scrolling lyrics to
// the inner views. Use window coordinates as the panel follows the drag.
func (s *shell) dragPlayer(panel ui.Element, ch *sheetControls) {
	c := ui.Current()
	open := s.sheetOpenSignal()
	var start ui.Point
	var last time.Time
	var lastY, velocity float32
	var travel, startProgress float32
	var pressed, dragging bool
	panel.DragAxis(style.Vertical).OnPointer(func(e ui.PointerEvent) {
		if !open.Peek() {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			pressed = e.Button == 0 && !s.seeking
			start = e.Window
			dragging = false
			lastY, velocity = start.Y, 0
			travel = max(1, c.Size().Peek().Height*0.8)
			last = c.Now()
		case ui.PointerMove:
			if !pressed || s.seeking || ch.paging.Peek() {
				return
			}
			dy := e.Window.Y - start.Y
			if !dragging {
				if dy < 8 {
					return
				}
				dragging = true
				startProgress = clamp01f(ch.expand.Peek())
			}
			now := c.Now()
			if dt := float32(now.Sub(last).Seconds()); dt > 0 && e.Window.Y != lastY {
				velocity = (e.Window.Y - lastY) / dt
				last, lastY = now, e.Window.Y
			}
			if !c.Preferences().ReduceMotion {
				ch.expand.Jump(clamp01f(startProgress - dy/travel))
			}
		case ui.PointerRelease, ui.PointerCancel:
			if !pressed {
				return
			}
			pressed = false
			dy := e.Window.Y - start.Y
			fast := dy >= 24 && c.Now().Sub(last) < 80*time.Millisecond && velocity > 500
			down := dy > abs32(e.Window.X-start.X)
			dismiss := down && (dy >= min(80, travel*0.13) || fast)
			if e.Kind == ui.PointerRelease && !s.seeking && !ch.paging.Peek() && dismiss {
				open.Set(false)
			} else if dragging {
				ch.expand.Animate(1, ui.Animation{Spring: ui.SpringOptions{Duration: motionBase}})
			}
		}
	})
}

// Both bottom sheets use the same top corners and extend the surface
// below the gesture area during a pull past the highest detent.
func (s *shell) phoneSheetPanel(bg style.Color) ui.Element {
	safe := ui.Current().SafeArea()
	r := s.lk.radii.card
	return ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(-r),
		style.Overflow(style.Clip), style.Radius(r, r, 0, 0), style.Background(bg),
		style.Dynamic(func() style.Attr {
			in := safe.Get()
			return style.Padding(0, in.Right, in.Bottom+r, in.Left)
		}))
}

func (s *shell) phoneQueueSheet() {
	c := ui.Current()
	mobile.Sheet(s.queueOpenSignal(), mobile.SheetOptions{Detents: []float32{0.71}, NoGrabber: true, Background: style.Transparent, Label: locales.PlayerQueue()}, func() {
		k := &s.lk
		panel := s.phoneSheetPanel(k.raised)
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

const (
	sheetLyricsIdle    = 5 * time.Second
	sheetImmersionTime = 400 * time.Millisecond
	sheetFadeEnd       = 0.45
)

type sheetControls struct {
	expand      *ui.Animated
	lyricsStill *ui.Memo[bool]
	hidden      *ui.Signal[bool]
	immersion   *ui.Animated
	synced      *ui.Signal[bool]
	ready       *ui.Signal[bool]
	reading     *ui.Signal[bool]
	paging      *ui.Signal[bool]
	activity    func()
}

// Synced lyrics extend under the controls. Keep the controls in layout
// so fading them never resizes the pager or its cover.
func (ch *sheetControls) fadingControl(el ui.Element, top bool) ui.Element {
	if ch == nil {
		return el
	}
	size := el.Size()
	margin := func() float32 {
		if ch.synced.Get() {
			return 0
		}
		return -size.Get().Height * sheetPhase(ch.immersion.Get(), 0.25, 1)
	}
	if top {
		el.Style(style.MarginTop(margin))
	} else {
		el.Style(style.MarginBottom(margin))
	}
	inactive := func() bool { return ch.hidden.Get() || ch.immersion.Get() >= sheetFadeEnd }
	return el.IgnoreInput(inactive).AccessHidden(inactive).Hidden(func() bool {
		return !ch.synced.Get() && ch.hidden.Get() && ch.immersion.Get() == 1
	}).Style(style.Invisible(func() bool { return ch.immersion.Get() >= sheetFadeEnd }), ui.LiveOpacity(func() float32 {
		return 1 - sheetPhase(ch.immersion.Get(), 0, sheetFadeEnd)
	}))
}

// Lay out the list once across the safe area. Its center moves between
// the controls' midpoint and the screen's, with equal clipping at both
// ends. The mask uses the same inset as hit testing.
func (ch *sheetControls) placeLyrics(viewport, list ui.Element) *ui.Memo[float32] {
	c := ui.Current()
	room := ui.NewSignal(style.Inset{})
	ui.AfterFrame(func() {
		box := viewport.LayoutBounds()
		safe := c.SafeArea().Peek()
		room.Set(style.Inset{
			Top:    max(0, box.Y-safe.Top),
			Bottom: max(0, c.Size().Peek().Height-safe.Bottom-box.Y-box.H),
		})
	})
	remaining := ui.NewMemo(func() float32 { return 1 - sheetPhase(ch.immersion.Get(), 0.25, 1) })
	clip := ui.NewMemo(func() float32 {
		in := room.Get()
		return (in.Top + in.Bottom) * 0.5 * remaining.Get()
	})
	list.Style(style.Position(style.Absolute), style.Left(0), style.Right(0),
		style.Top(func() float32 { return -room.Get().Top }),
		style.Bottom(func() float32 { return -room.Get().Bottom }),
		ui.LivePose(func() style.Transform {
			in := room.Get()
			return style.Transform{Y: (in.Top - in.Bottom) * 0.5 * remaining.Get()}
		}),
		style.ClipInset(func() style.Inset { return style.Inset{Top: clip.Get(), Bottom: clip.Get()} }))
	size := list.Size()
	return ui.NewMemo(func() float32 { return min(0.5, clip.Get()/max(1, size.Get().Height)) })
}

func newSheetControls(s *shell, panel ui.Element) *sheetControls {
	c := ui.Current()
	ch := &sheetControls{
		hidden: ui.NewSignal(false), synced: ui.NewSignal(false), ready: ui.NewSignal(false),
		reading: ui.NewSignal(false), paging: ui.NewSignal(false),
	}
	ch.immersion = ui.AnimateTo(func() float32 {
		if ch.hidden.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: sheetImmersionTime, Ease: ui.Linear})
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
	// Clear the lyrics before the returning transport crosses their lines.
	details := pg.reveal(0.72, 0.94)
	s.sheetPager(pg, sheetPages, controls, func(i int) {
		prev := s.lk
		s.lk = playerLook
		defer func() { s.lk = prev }()
		if i == sheetLyrics {
			controls.fadingControl(ui.Row().Key("lyrics-header"), true).Style(style.Height(60), style.NoShrink(true), style.Align(style.Center), style.Padding(0, 8)).Children(func() {
				s.iconButton("lyrics-back", "back", locales.TopbarBack(), false, 22).Style(details, style.Width(44), style.Height(44), style.NoShrink(true)).OnClick(func() { pg.pageSignal().Set(sheetPlaying) })
				thumb = s.cover("lyrics-thumb", t.Artwork, phoneArt, false)
				thumb.Style(ui.LivePose(func() style.Transform {
					if progress() < 1 || c.Preferences().ReduceMotion {
						return style.Transform{}
					}
					box := thumb.LayoutBounds()
					box.X -= pg.width
					return pg.sleevePose(box)
				}), ui.LiveOpacity(func() float32 {
					if !glide.Get() {
						return 1
					}
					return clamp01f((progress() - 0.92) / 0.08)
				}))
				ui.Column().Style(details, style.Grow(1), style.MinWidth(0), style.Basis(0), style.Overflow(style.Clip), style.Padding(0, 10), style.Gap(2)).Children(func() {
					k.labelWeight(ui.Text(t.Title).Style(style.FontSize(k.size(1.15)), style.TextColor(k.text), style.SingleLine(true)))
					s.artistLinks("lyrics-artists", t.Artists, k.muted)
				})
				ui.Row().Style(details, style.Align(style.Center), style.NoShrink(true)).Children(func() {
					s.likeButton("lyrics-like", t, 20)
					more := s.iconButton("lyrics-track-more", "more", locales.TracksMoreFor(t.Title), false, 22)
					s.trackActionsButton(more, t, cur.UID, nil)
				})
			})
			// Keep text shaping off the first cover frame. Mount once, including
			// for an early swipe, and retain the list on the return trip.
			mounted := ui.NewSignal(false)
			ui.Watch(func() bool {
				return mounted.Get() || pg.pageSignal().Get() == sheetLyrics || controls.paging.Get() || controls.expand.Get() >= 0.3
			}, func(needed, _ bool) {
				if needed {
					mounted.Set(true)
				}
			})
			ui.Column().Style(style.Grow(1), style.MinHeight(0), details).Children(func() {
				ui.Dynamic(func() {
					if !mounted.Get() {
						return
					}
					saved := s.lk
					defer func() { s.lk = saved }()
					s.lk = playerLook
					s.lk.text, s.lk.muted = white.Alpha(0.78), white.Alpha(0.64)
					s.lyricsWith(lyricsOptions{large: true, sheet: controls})
				})
			})
			return
		}
		header := ui.Row().Style(style.Height(44), style.Padding(0, 8), style.Align(style.Center))
		header.Style(pg.reveal(0.8, 0.98))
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
				smallRadius := k.radiusSm
				radius := style.Radius(func() float32 {
					q := controls.expand.Get()
					if q >= 1 {
						return k.radii.card
					}
					start := side / 2
					if _, home := pg.source(); home {
						start = smallRadius * side / max(1, pg.homeCover.Bounds().W)
					}
					return k.radii.card + (start-k.radii.card)*(1-sheetPhase(q, 0, 0.66))
				})
				art := s.buttonBase().Key("show-lyrics").Style(style.Width(side), style.Height(side), radius, style.Shadow(style.BoxShadow{Y: 12, Blur: 26, Spread: -6, Color: style.RGBA(0, 0, 0, 0.32)})).Label(s.lyricsTitle())

				if !c.Preferences().ReduceMotion {
					glide.Set(true)
					ui.OnCleanup(func() { glide.Set(false) })
					// Both boxes ride the pager. Interpolate between their unposed centers.
					art.Style(ui.LivePose(func() style.Transform {
						p := progress()
						box := art.LayoutBounds()
						if p == 0 {
							return pg.sleevePose(box)
						}
						if p >= 1 {
							return style.Transform{}
						}
						return coverPose(box, thumb.LayoutBounds(), p)
					}), ui.LiveOpacity(func() float32 { return clamp01f((1 - progress()) / 0.08) }))
				}
				art.OnClick(func() { pg.pageSignal().Set(sheetLyrics) })
				art.Children(func() {
					s.coverWithRadius("sleeve", t.Artwork, side, radius)
				})
			})
		})
		ui.Row().Style(details, style.Align(style.Center), style.NoShrink(true), style.Padding(space, inset, 0)).Children(func() {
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
	indicator := controls.fadingControl(ui.Box().Key("sheet-indicator"), false)
	indicator.Style(style.Height(10), style.NoShrink(true), style.AlignSelf(style.Center), style.Justify(style.Center)).PassThrough(true).Children(func() {
		ui.Box().Style(pg.reveal(0.9, 1), style.Width(30), style.Height(5), style.Radius(2.5), style.Background(white.Alpha(0.22))).Children(func() {
			ui.Box().Style(style.Width(15), style.Height(5), style.Radius(2.5), style.Background(white.Alpha(0.94)), ui.LivePose(func() style.Transform {
				return style.Transform{X: 15 * progress()}
			}))
		})
	})
	controls.fadingControl(ui.Column().Key("sheet-controls"), false).Style(style.NoShrink(true), style.Gap(min(space, 12)), style.Padding(min(space, 5), inset, min(space, 20))).Children(func() {
		withLook := func(build func()) { old := s.lk; s.lk = playerLook; defer func() { s.lk = old }(); build() }
		ui.DynamicOn(s.playback.Loading.Get, func(bool) {
			withLook(func() {
				ui.Column().Style(pg.reveal(0.95, 1), style.Width(style.Fill)).Children(func() { s.progressRow(true) })
			})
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
		s.buttonBase().Key("sheet-line").Label(s.lyricsTitle()).Style(s.phone.pages.reveal(0.82, 0.97), style.Justify(style.Start), style.Padding(0, inset), style.Height(44), style.NoShrink(true)).OnClick(func() { s.phone.pages.pageSignal().Set(sheetLyrics) }).Children(func() {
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
		if !st.covered.Get() {
			return style.Attr{}
		}
		if controls.synced.Get() {
			return style.Overflow(style.ClipX)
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
				Axis:     style.Horizontal,
				Dragging: dragging,
				Shown:    st.shown,
				OnSettle: func(ui.Point) { paging.Set(false) },
				Bounds:   &ui.Rect{X: -float32(count-1) * width, W: float32(count-1) * width},
				// End paging once the remaining travel is a fraction of a DIP.
				Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Precision: 0.2}},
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
	if name == "pause" {
		name = "sheetPause"
	}
	return s.transportButton(key, solidIcons[name], label, size, glyph, main, disabled)
}

func (s *shell) transportButton(key string, icon *ui.SVG, label string, size, glyph float32, main, disabled bool) ui.Element {
	b := s.buttonBase().Key(key).Label(label).Style(style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true), style.Pressed(style.Background(s.lk.press))).Disabled(disabled)
	if disabled {
		b.Style(style.Opacity(0.45))
	}
	s.pressMotion(b, 0.88)
	ink := s.lk.text
	if main {
		b.Style(style.Background(ink), style.Pressed(style.Background(ink.Alpha(0.8))))
		ink = s.lk.bg
	}
	b.Children(func() { ui.Icon(icon).Style(style.FontSize(glyph), style.TextColor(ink)) })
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

		mobile.Sheet(open, mobile.SheetOptions{Label: t.Title, NoGrabber: true, Background: style.Transparent, DetentsFunc: func() []float32 {
			return []float32{min(0.9, (float32(rows*52+110)+c.SafeArea().Get().Bottom)/max(c.Size().Get().Height, 1))}
		}}, func() {
			s.phoneSheetPanel(k.bg).Style(style.Shadow(style.BoxShadow{Y: -2, Blur: 16, Color: style.RGBA(0, 0, 0, 0.18)})).Children(func() {
				ui.Box().Style(style.Width(36), style.Height(5), style.Radius(2.5), style.Background(k.muted.Alpha(0.35)), style.AlignSelf(style.Center), style.Margin(8, 0, 4), style.NoShrink(true))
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
						b := s.buttonBase().Key(key).Style(style.Height(52), style.Radius(k.radii.item), style.Padding(0, 12), style.Justify(style.Start), style.Gap(16), style.Pressed(style.Background(k.press))).Label(label)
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
	})
}
