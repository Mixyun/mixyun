package main

// The main window as a phone shows it, or any window narrower than
// phoneWidth, as an iPad's Slide Over (#889): the pages across the whole
// width, a player bar of one row under them, and tabs along the foot. The
// window's width decides, not the device: MyGo tells no phone from a
// tablet.

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// phoneWidth is the width of a window below which it takes the phone's
// layout: where Material's compact windows end, and the narrowest iPad
// windows begin.
const phoneWidth = 600

// The phone's measures: the room on each side of the pages, the heights
// of the player bar and of the tabs, which float as pills over the
// window's foot, the room around them, and the side of the artwork in the
// player bar.
const (
	// Outer cards, nested surfaces and their controls.
	phoneCardRadius  = 24
	phoneBlockRadius = 22
	phoneItemRadius  = 16

	phoneGutter = 16
	phoneBar    = 56
	phoneTabH   = 56
	phoneFloat  = 4
	phoneArt    = 40
	phoneFoot   = phoneBar + phoneTabH + 2*phoneFloat
)

// phoneTabDrag tracks a horizontal drag across the phone's bottom tab bar,
// sliding its active pill smoothly between tabs before committing on release.
type phoneTabDrag struct {
	pressing bool
	dragging bool
	origin   int
	startX   float32
	pressX   float32
	pressY   float32
	lastX    float32
	lastT    time.Time
	vx       float32
	dx, dy   float32
	pos      float32
	hover    int
	releaseV float32
	suppress bool
}

const (
	phoneTabDragSlop  = 6
	phoneTabFlickRate = 300
	phoneTabMaxSpring = 18
)

// A tab keeps the scroll position of each location in its own history.
type phoneStack struct {
	router  *ui.Router
	scrolls map[string]*ui.ScrollState
}

// phoneState is what the main window keeps of the phone's layout.
type phoneState struct {
	// on is set while the frame lays the window out as a phone's.
	on bool
	// tab is the tab of the bar shown, which a page reached from any tab,
	// as an album's, keeps.
	tab       int
	selected  *ui.Signal[int]
	indicator *ui.Animated
	ratings   *ui.Signal[uint64]
	tabDrag   phoneTabDrag
	actions   *ui.Signal[*phoneTrackActions]
	// Only inactive stacks live here. The shell owns the active one.
	stacks [len(phoneTabs)]phoneStack

	// foot is how tall the bars at the foot were as laid out last: the
	// player bar and the tabs, which what floats over the pages, as the
	// bar of the tracks picked, keeps above.
	foot float32
	// sheet is set while the now playing sheet shows (nowsheet.go),
	// opened over the page at sheetAt, and pages is its page.
	sheet            bool
	sheetAt          string
	queue            *ui.Signal[bool]
	queueAt          string
	queueScroll      *ui.ScrollState
	timingTrack      string
	pages            sheetPagerState
	search           phoneSearchScroll
	searchSubmitted  bool
	darkWheelOpen    string
	darkWheelOpenSig *ui.Signal[string]
	darkWheels       map[string]*timeWheelState
}

// morePath is the former path of the More tab, kept as a redirect to
// Settings so restored phone sessions land cleanly.
const morePath = "/more"

// phoneTab is a tab of the phone's bar.
type phoneTab struct {
	label func() string
	icon  string
	path  string
}

// phoneTabs are the tabs of the phone's bar, in their order.
var phoneTabs = [...]phoneTab{
	{locales.RailHome, "home", "/"},
	{locales.RoamTitle, "shuffle", "/roam"},
	{locales.RailLibrary, "library", "/library"},
	{locales.RailSettings, "settings", "/settings"},
}

// usePhone lays the window out as a phone's while it is narrower than
// phoneWidth, with the phone's measures in the look. The pages aren't the
// system's stack of screens (Router.SystemStack): its navigation bar would
// take a row over every page, a tab's too, which the tabs already name. A
// window that widens takes the computer's layout again, as an iPad does
// from Slide Over. A phone's screen stays upright (`turnScreen`).
func (s *shell) usePhone() {
	c := ui.Current()
	sz := c.Size().Peek()
	s.applyPhoneSize(sz.Width, sz.Height)
	ui.Watch(func() ui.Size { return c.Size().Get() }, func(sz, prev ui.Size) {
		if sz == prev {
			return
		}
		s.applyPhoneSize(sz.Width, sz.Height)
		s.refreshChrome()
	})
	ui.Watch(func() bool { return s.stageOpenSignal().Get() }, func(_, _ bool) {
		sz := c.Size().Peek()
		s.turnScreen(sz.Width, sz.Height)
	})
}

func (s *shell) applyPhoneSize(w, h float32) {
	on := w < phoneWidth
	if on && !s.phone.on {
		if s.router.Path() == "/now-playing" {
			if s.router.CanGoBack() {
				s.router.Back()
			} else {
				s.router.Replace("/")
			}
			s.openNowSheet()
		}
		for i, tab := range phoneTabs {
			if section(tab.path) == section(s.router.Path()) {
				s.phone.tab = i
			}
		}
		root := phoneTabs[s.phone.tab].path
		if !s.router.CanGoBack() && s.router.Location() != root {
			location := s.router.Location()
			s.router.Replace(root)
			s.router.Push(location)
		}
		// A wide window may have navigated to another tab in the meantime.
		s.phone.stacks[s.phone.tab] = phoneStack{}
	}
	s.phone.on = on
	s.phoneLook(on)
	if on {
		// Fit two cover cards across even on the narrowest phones, including
		// their theme's padding and the gap between them.
		k := &s.lk
		available := (w-2*k.gutter-k.gap)/2 - 2*k.cardPad()
		k.cover = min(designOf(s.set.Layout).cover, 148, max(1, available))
	} else {
		// A window that widens shows the computer's now playing.
		s.closePhoneSheets()
	}
	if (w <= narrowWidth) != s.narrow {
		s.narrow, s.narrowFold = w <= narrowWidth, nil
	}
	if s.narrow && !s.canExpandRail() {
		s.narrowFold = nil
	}
	s.turnScreen(w, h)
}

// phoneLook gives the look the phone's measures, on, or the computer's.
func (s *shell) phoneLook(on bool) {
	if s.lk.phone != on {
		s.lk.phone = on
		s.lk.layoutOf(designOf(s.set.Layout))
	}
}

// phoneShell holds the active route, playback dock and navigation.
// Keep the dock outside the route lifetime. Replacing a router must not
// discard the indicator's spring or interrupt a drag on the player.
func (s *shell) phoneShell() {
	tabs := ui.NewSignal(s.phone.tab)
	s.phone.selected = tabs
	ui.OnCleanup(func() {
		if s.phone.selected == tabs {
			s.phone.selected = nil
			s.phone.indicator = nil
		}
	})
	type location struct {
		tab   int
		route string
	}
	ui.DynamicOn(func() location {
		route := s.router.Location()
		// The settings search owns subsequent keystrokes. Change the route key
		// only at the boundary between browsing and searching.
		if section(s.router.Path()) == "settings" && strings.TrimSpace(fold(s.router.Query("q"))) != "" {
			route = s.router.Path() + "?search"
		}
		return location{tabs.Get(), route}
	}, func(location) {
		s.inWindowBuild = true
		defer func() { s.inWindowBuild = false }()
		s.phonePage()
		s.picksBar()
		s.keepShown()
		ui.Watch(s.router.Location, func(loc, _ string) {
			if loc != s.phone.sheetAt {
				s.sheetOpenSignal().Set(false)
			}
			if loc != s.phone.queueAt {
				s.queueOpenSignal().Set(false)
			}
		})
	})
	s.phoneDock()
	// Keep scrolled rows out of the system gesture area below the tabs.
	safe := ui.Current().SafeArea()
	ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Background(s.lk.bg), mygostyle.Dynamic(func() mygostyle.Attr {
		h := safe.Get().Bottom
		if h > 120 {
			h = 0
		}
		return mygostyle.Of(mygostyle.Height(h), mygostyle.Bottom(-h))
	})).PassThrough(true)
}

func (s *shell) phonePage() {
	if ui.Untrack(s.router.CanGoBack) && !s.phoneSearchShown() {
		s.phoneTopBar()
	}
	sec := section(ui.Untrack(s.router.Path))
	search := sec == "home" || sec == "search"
	if search && !onPhone {
		ui.Row().Key("phone-search").Style(mygostyle.NoShrink(true), mygostyle.Padding(phoneSearchPadding, phoneGutter)).Children(s.phoneSearchField)
	}
	pane := ui.Row().Key(phoneTabs[s.phone.tab].path).Style(mygostyle.Overflow(mygostyle.Clip), mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Align(mygostyle.Stretch))
	newSearch := false
	if search && onPhone {
		if loc := ui.Untrack(s.router.Location); loc != s.phone.search.location {
			newSearch = true
			if sec == "search" {
				q := ui.Untrack(func() string { return s.router.Query("q") })
				if q != s.query {
					s.setSearchQuery(q)
				}
			}
			if s.phone.search.location != "" {
				// The router shares the same scroll container across queries.
				if s.here.scroll != nil {
					s.here.scroll.ScrollTo(0, 0)
				}
			}
			s.phone.search = phoneSearchScroll{location: loc}
		}
	} else {
		s.phone.search = phoneSearchScroll{}
	}
	pane.Children(func() {
		s.mainPane()
		if search && onPhone {
			s.phoneSearchBar(newSearch)
		}
	})
}

func (s *shell) phoneDock() {
	foot := ui.Column().Key("phone-foot").Style(mygostyle.NoShrink(true), mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Gap(phoneFloat), mygostyle.Padding(0, 10, phoneFloat), mygostyle.Background(s.lk.bg))
	safe := ui.Current().SafeArea()
	foot.Hidden(func() bool { return safe.Get().Bottom > 120 })
	foot.Children(func() {
		ui.DynamicOn(s.phoneTrackKey, func(key phoneTrackKey) {
			if key.present || key.queued {
				s.phonePlayerBar()
			}
		})
		s.phoneTabBar()
	})
	ui.Watch(func() float32 {
		if safe.Get().Bottom > 120 {
			return 0
		}
		return s.phoneBottom()
	}, func(v, _ float32) {
		s.phone.foot = v
		if len(s.picks.ids) > 0 {
			rev := s.picksSignal()
			rev.Set(rev.Peek() + 1)
		}
	})
	s.phoneQueueSheet()
	ui.DynamicOn(s.phoneQueueKey, func(phoneQueueKey) { s.phoneTrackSheet() })
}

// phoneSearchShown tells whether the search box shows over the page: over
// Home, whose box searches both services, and over the search's page.
func (s *shell) phoneSearchShown() bool {
	switch section(ui.Untrack(s.router.Path)) {
	case "home", "search":
		return true
	}
	return false
}

// phonePageTop is the room the page keeps at its head for the search box
// floating over it, which it scrolls away under.
func (s *shell) phonePageTop() float32 {
	if s.phone.on && onPhone && s.phoneSearchShown() {
		return phoneSearchHeight
	}
	return 0
}

// phoneGlassOverContent lets the bottom bars sample the page under them.
func (s *shell) phoneGlassOverContent() bool {
	c := ui.Current()
	bottom := c.SafeArea().Peek().Bottom
	return s.phone.on && s.set.FrostedGlass && !ui.Untrack(func() bool { return c.Preferences().ReduceTransparency }) && bottom <= 120
}

// phoneTopBar is the bar over a page that the user went to from another:
// the way back, and once the page scrolled its head away, the head, small.
func (s *shell) phoneTopBar() {
	fade := s.barHeadFade(s.lk.spring(false))
	ui.Row().Key("phone-top").Style(mygostyle.Height(48), mygostyle.NoShrink(true), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
		s.iconButton("back", "back", locales.TopbarBack(), false, 18).OnClick(func() {
			s.router.Back()
		})
		s.topBarHead(fade)
	})
}

// The indicator follows a drag and settles on release. Each tab keeps
// its own history; tapping the selected tab again returns to its root.
func (s *shell) phoneTabBar() {
	c := ui.Current()
	k := &s.lk
	d := &s.phone.tabDrag
	safe := c.SafeArea()
	bar := ui.Row().Key("phone-tabs").Style(mygostyle.Height(phoneTabH), mygostyle.Padding(4), mygostyle.Align(mygostyle.Center)).Role(ui.RoleTabList)
	bar.Hidden(func() bool { return safe.Get().Bottom > 120 })
	n := len(phoneTabs)
	const pad = float32(4)
	slot := func() float32 {
		w := bar.Bounds().W - 2*pad
		if w <= 0 {
			return 0
		}
		return w / float32(n)
	}

	tabSig := s.phone.selected
	draggingSig := ui.NewSignal(d.dragging)
	hoverSig := ui.NewSignal(d.hover)
	settle := ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.14}}
	initialPos := float32(s.phone.tab)
	if d.dragging {
		initialPos = d.pos
	}
	pillPos := ui.NewAnimated(initialPos, settle)
	s.phone.indicator = pillPos
	ui.Watch(func() bool { return safe.Get().Bottom > 120 }, func(hidden, _ bool) {
		if hidden {
			*d = phoneTabDrag{}
			draggingSig.Set(false)
			hoverSig.Set(tabSig.Peek())
			pillPos.Jump(float32(tabSig.Peek()))
		}
	})
	ui.Watch(tabSig.Get, func(i, prev int) {
		if i != prev && !d.dragging && !d.suppress {
			pillPos.Set(float32(i))
		}
	})
	dragMix := ui.AnimateTo(func() float32 {
		if draggingSig.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 140 * time.Millisecond, NonMotion: true})

	bar.Children(func() {
		for i, t := range phoneTabs {
			i, t := i, t
			on := func() bool { return tabSig.Get() == i }
			ink := func() mygostyle.Color {
				active := tabSig.Get()
				if draggingSig.Get() {
					active = hoverSig.Get()
				}
				if active == i {
					return k.accent
				}
				return k.muted
			}
			item := s.buttonBase().Key("phone-tab-"+t.icon).Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.Height(mygostyle.Fill), mygostyle.Direction(mygostyle.Vertical), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(2), mygostyle.MinWidth(0)).Role(ui.RoleTab).Label(k.words(t.label())).Checked(on)
			item.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 {
						return
					}
					d.pressing = true
					d.dragging = false
					d.suppress = false
					d.origin = i
					d.dx, d.dy = 0, 0
					d.pos = float32(tabSig.Peek())
					d.hover = tabSig.Peek()
					hoverSig.Set(d.hover)
					if width := slot(); width > 0 {
						d.startX = float32(i)*width + ev.X
					}
					d.pressX, d.pressY = ev.X, ev.Y
					d.lastX, d.lastT = ev.X, ui.Current().Now()
					d.vx = 0
					draggingSig.Set(false)
				case ui.PointerMove:
					if !d.pressing || d.origin != i {
						return
					}
					d.dx = ev.X - d.pressX
					d.dy = ev.Y - d.pressY
					now := ui.Current().Now()
					if dt := float32(now.Sub(d.lastT).Seconds()); dt > 0 {
						d.vx = (ev.X - d.lastX) / dt
						d.lastX, d.lastT = ev.X, now
					}
					width := slot()
					if !d.dragging && width > 0 && abs32(d.dx) >= phoneTabDragSlop && abs32(d.dx) >= abs32(d.dy) {
						d.dragging = true
						draggingSig.Set(true)
					}
					if d.dragging && width > 0 {
						curX := d.startX + d.dx
						var grabOff float32
						if d.origin == tabSig.Peek() {
							grabOff = (d.startX - width/2) - float32(tabSig.Peek())*width
						}
						blend := max(float32(0), 1-abs32(d.dx)/40)
						rawX := (curX - width/2) - grabOff*blend
						maxX := float32(n-1) * width
						bandedX := ui.Rubberband(rawX, 0, maxX, width)
						d.pos = bandedX / width
						hover := max(0, min(n-1, int(math.Round(float64(d.pos)))))
						if hover != d.hover {
							d.hover = hover
							hoverSig.Set(hover)
							s.tick(feelSelection)
						}
						pillPos.Jump(d.pos)
					}
				case ui.PointerRelease, ui.PointerCancel:
					if !d.pressing || d.origin != i {
						return
					}
					wasDragging := d.dragging
					canceled := ev.Kind == ui.PointerCancel
					d.pressing = false
					d.dragging = false
					d.suppress = wasDragging
					draggingSig.Set(false)
					if wasDragging {
						vx := d.vx
						// A finger resting before release no longer has its last move's velocity.
						if c.Now().Sub(d.lastT) > 80*time.Millisecond {
							vx = 0
						}
						target := d.hover
						if canceled {
							vx = 0
							target = tabSig.Peek()
						}
						if target == tabSig.Peek() && !canceled && abs32(vx) > phoneTabFlickRate {
							if vx > 0 && d.dx > 0 && target+1 < n {
								target++
							} else if vx < 0 && d.dx < 0 && target > 0 {
								target--
							}
						}
						if width := slot(); width > 0 && !canceled {
							d.releaseV = max(-phoneTabMaxSpring, min(vx/width, phoneTabMaxSpring))
						} else {
							d.releaseV = 0
						}
						if target != tabSig.Peek() {
							if target != d.hover {
								s.tick(feelSelection)
							}

							s.toTab(phoneTabs[target].path)
						}
						move := ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.14, Velocity: d.releaseV}}
						pillPos.Animate(float32(tabSig.Peek()), move)
						d.releaseV = 0
					}
				}
			})
			item.OnClick(func() {
				if d.suppress {
					d.suppress = false
					return
				}
				s.tick(feelSelection)
				s.toTab(t.path)
			})
			item.Children(func() {
				ui.Icon(icon(t.icon)).Style(mygostyle.FontSize(21), mygostyle.TextColor(ink))
				ui.Text(k.words(t.label())).Style(mygostyle.FontSize(min(12, k.smallSize())), mygostyle.FontWeight(550), mygostyle.SingleLine(true), mygostyle.MinWidth(0), mygostyle.TextColor(ink))
			})
		}
	})

	// The pill is drawn by the bar: repaint whenever either animated value
	// changes, while they run on the window's frame clock.
	ui.Effect(func() {
		pillPos.Get()
		dragMix.Get()
		bar.Repaint()
	})
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		innerW := r.W - 2*pad
		pillH := float32(3)
		if innerW <= 0 || pillH <= 0 {
			return
		}
		slotW := innerW / float32(n)
		shownPos := pillPos.Peek()
		drag := dragMix.Peek()
		grow := 1.5 * drag
		pill := ui.Rect{
			X: r.X + pad + (shownPos+0.5)*slotW - 11 - grow,
			Y: r.Y - grow,
			W: 22 + 2*grow,
			H: pillH + 2*grow,
		}
		radius := k.round(pill.H)
		alpha := float32(0.88) + 0.08*drag
		p.Fill(pill, k.accent.Alpha(alpha), radius)
		if drag > 0.01 {
			p.Border(pill, k.accent.Alpha(0.18*drag), 1, radius)
		}
	})
}

// floatingPill gives e, a bar of height h over the window's foot, the look
// of what floats: the raised surface, rounded as the layout design rounds
// a control so tall, a pill in most, its shadow, and frosted glass where
// it's on.
func (s *shell) floatingPill(e ui.Element, h float32) ui.Element {
	k := &s.lk
	shade := 0.12
	if k.dark {
		shade = 0.28
	}
	e.Style(
		mygostyle.Height(h), mygostyle.NoShrink(true), mygostyle.Overflow(mygostyle.Clip), mygostyle.Radius(k.round(h)),
		mygostyle.Background(col(over(nrgba(k.surface2), nrgba(k.bg)))),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: -5, Color: mygostyle.RGBA(0, 0, 0, float32(shade))}),
	)
	if s.set.FrostedGlass {
		e.Material(s.phoneFrost())
	}
	return e
}

// phoneFrost is the frosted glass of the phone's floating controls: the
// page under them blurred, under their raised surface, translucent. A
// plain Gaussian blur, which costs a phone far less than Liquid Glass's
// refraction and light, and reads as well.
func (s *shell) phoneFrost() ui.Material {
	k := &s.lk
	return frost{glass.Blur{Radius: 20}, col(over(nrgba(k.surface2), nrgba(k.bg))).Alpha(0.72)}
}

func (s *shell) toTab(path string) {
	for i, t := range phoneTabs {
		if t.path != path {
			continue
		}
		p := &s.phone
		if i == p.tab {
			if path == "/" {
				s.home.editing.Set(false)
				s.setSearchQuery("")
			}
			s.router.Reset(path)
			if root := s.pageScrolls[path]; root != nil {
				root.ScrollTo(0, 0)
			}
			return
		}
		p.stacks[p.tab] = phoneStack{router: s.router, scrolls: s.pageScrolls}
		next := p.stacks[i]
		if next.router == nil {
			next.router = ui.NewRouter(path)
			next.router.Transition = ui.PageFade
			next.scrolls = make(map[string]*ui.ScrollState)
		}
		p.stacks[i] = phoneStack{}
		p.tab = i
		s.router, s.pageScrolls = next.router, next.scrolls
		s.here = shownPage{}
		if p.selected != nil {
			p.selected.Set(i)
		}
		return
	}
}

// focusSearch puts the keyboard's focus in the search box: on a phone,
// whose box shows over the search's page alone, on that page.
func (s *shell) focusSearch() {
	if s.phone.on && section(s.router.Path()) != "search" {
		s.navigate("/search")
	}
	s.phone.search.reveal(s.pageY())
	// The idle playback rail must become visible before its input can
	// accept focus. FocusBind carries the request across that frame.
	s.searchFocused.Set(true)
}

// phonePlayerBar is the phone's player bar: the artwork, the title and
// the artists of what plays, which open the now playing sheet, then like,
// play or pause, and next, in a pill that floats over the tabs.
func (s *shell) phonePlayerBar() {
	k := &s.lk
	bar := s.floatingPill(ui.Row().Key("phone-player"), phoneBar).Style(mygostyle.Radius(17), mygostyle.PaddingStart(8), mygostyle.PaddingEnd(4), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center))
	cur, playing := s.st.Current()
	if playing {
		bar.Style(ui.Animate(&ui.Transition{Match: phonePlayerID(cur.UID)}))
	}
	bar.Children(func() {
		if !playing {
			s.buttonBase().Key("phone-pick").Label(locales.PlayerPickSomething()).Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(mygostyle.Fill)).OnClick(s.focusSearch).Children(func() {
				ui.Text(k.words(locales.PlayerPickSomething())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(0, 8, 0, 8), mygostyle.SingleLine(true))
			})
		} else {
			t := cur.Track
			open := s.buttonBase().Key("phone-now").Style(mygostyle.Height(mygostyle.Fill), mygostyle.Overflow(mygostyle.Clip), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(10), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).Label(locales.PlayerOpenNowPlaying())
			open.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
			s.phoneBarProgress(bar, open)
			offset := ui.NewSignal(ui.Point{})
			open.Draggable(offset, ui.DraggableOptions{Axis: mygostyle.Horizontal, Snap: func(_ ui.Point) ui.Point {
				at := offset.Peek()
				if current, ok := s.st.Current(); ok && current.UID == cur.UID && abs32(at.X) >= 40 {
					s.tick(feelLight)
					if at.X < 0 {
						s.nextTrack()
					} else {
						s.prevTrack()
					}
				}
				return ui.Point{}
			}})
			open.OnClick(func() {
				s.tick(feelLight)
				s.phone.pages.fromBar = cur.UID
				s.openNowSheet()
			})
			open.Children(func() {
				s.cover("phone-cover", t.Artwork, phoneArt, false)
				ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
					ui.Text(t.Title).Style(mygostyle.FontSize(k.bodySize()), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
					line := func() string {
						if s.playback != nil {
							return s.artistsLineFrom(t, s.playback.Source.Get())
						}
						return names(t.Artists)
					}
					artists := ui.Text(line).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
					artists.Tooltip(line)
				})
			})
			if ui.Current().Size().Peek().Width >= 380 {
				s.likeButton("phone-like", t, 20)
			}
		}
		ui.DynamicOn(s.phoneToggleKey, func(phoneToggleKey) {
			name, label := toggleOf(s.st)
			toggle := s.round("toggle", name, label, true, s.st.Loading || !playing && len(s.st.Queue) == 0, 44, 22)
			if pulses(s.st) {
				pulse := ui.Loop(900*time.Millisecond, ui.EaseInOut)
				toggle.Style(ui.LiveOpacity(func() float32 { return 0.55 + 0.45*pulse.Get() }))
			}
			toggle.OnClick(func() {
				s.tick(feelLight)
				s.p.Toggle()
			})
		})
		s.round("next", "next", locales.PlayerNext(), false, !playing, 44, 20).OnClick(func() {
			s.tick(feelLight)
			s.nextTrack()
		})
		if len(s.st.Queue) > 0 {
			s.iconButton("phone-queue", "queue", locales.PlayerQueue(), false, 22).Style(mygostyle.Width(44), mygostyle.Height(44)).OnClick(func() {
				s.openPhoneQueue()
			})
		}
	})
}

func (s *shell) phoneBarProgress(bar, open ui.Element) {
	if s.st.Live {
		open.Value(locales.PlayerLive())
		return
	}
	m := s.playback
	if m == nil {
		return
	}
	ink := s.lk.accent
	ui.Watch(m.Position.Get, func(_, _ time.Duration) { bar.Repaint() })
	rtl := ui.Untrack(ui.Current().Direction) == ui.RightToLeft
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		duration := ui.Untrack(func() time.Duration { return playbackDuration(m) })
		if duration <= 0 {
			return
		}
		fraction := float32(min(max(m.Position.Peek(), 0), duration)) / float32(duration)
		line := ui.Rect{X: r.X + 24, Y: r.Y + r.H - 4, W: max(0, r.W-48), H: 2}
		p.Fill(line, ink.Alpha(0.22), 1)
		if rtl {
			line.X += line.W * (1 - fraction)
		}
		line.W *= fraction
		p.Fill(line, ink, 1)
	})
}

// morePages lists additional destinations below the library groups.
func (s *shell) morePages() []navItem {
	var pages []navItem
	for _, n := range s.railPages() {
		if n.id == "stats" || n.id == "marketplace" {
			pages = append(pages, n)
		}
	}
	return pages
}

func (s *shell) phoneMoreGroup() {
	ui.DynamicOn(func() uint64 {
		if s.pluginsRev != nil {
			return s.pluginsRev.Get()
		}
		return 0
	}, func(_ uint64) {
		s.phoneMoreGroupContent()
	})
}

func (s *shell) phoneMoreGroupContent() {
	pages := s.morePages()
	plugins := s.plugins.SidebarItems()
	if len(pages)+len(plugins) == 0 {
		return
	}
	s.listGroup(func() {
		for _, n := range pages {
			s.listRow("more-"+n.id, n.label(), icon(n.icon), n.path)
		}
		for _, it := range plugins {
			s.listRow("more-plugin-"+it.ID, it.Label, s.svgOf(it.Icon), it.Path)
		}
	})
}

// phoneMenuButton shows the current choice and opens a labeled menu styled
// to match the phone's cards and floating controls.
func (s *shell) phoneMenuButton(key, text, label string, build func(m *ui.Menu)) ui.Element {
	k := &s.lk
	button := s.buttonBase().Style(mygostyle.Height(44), mygostyle.MinWidth(0), mygostyle.Padding(0, 12, 0, 12), mygostyle.Gap(8), mygostyle.Radius(k.round(44)), mygostyle.Background(k.selected), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label)
	button.Children(func() {
		k.labelWeight(ui.Text(k.sentence(text)).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.selectedText), mygostyle.MinWidth(0), mygostyle.SingleLine(true)))
		ui.Icon(icon("chevronDown")).Style(mygostyle.FontSize(16), mygostyle.TextColor(k.selectedText), mygostyle.NoShrink(true))
	})
	return button.PopoverMenuButton(build, s.phoneMenuOptions(button))
}

// phoneMenuOptions styles a phone's popover menu to match the app's rounded
// cards and floating frosted surfaces.
func (s *shell) phoneMenuOptions(anchor ui.Element) ui.PopoverMenuButtonOptions {
	k := &s.lk
	shade := float32(0.16)
	if k.dark {
		shade = 0.4
	}
	return ui.PopoverMenuButtonOptions{
		Panel: mygostyle.Of(
			mygostyle.MinWidth(max(anchor.Size().Peek().Width, 180)),
			mygostyle.Padding(6), mygostyle.Gap(2), mygostyle.Overflow(mygostyle.Clip), mygostyle.Radius(phoneBlockRadius),
			mygostyle.Background(col(over(nrgba(k.surface2), nrgba(k.bg)))),
			mygostyle.BorderWidth(1), mygostyle.BorderColor(k.border),
			mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -6, Color: mygostyle.RGBA(0, 0, 0, shade)}),
		),
		Item: mygostyle.Of(mygostyle.MinHeight(44), mygostyle.Padding(10, 14), mygostyle.Radius(phoneItemRadius)),
	}
}

// listGroup sets rows of a phone's list together in a card, a line
// between each, as the settings' groups.
func (s *shell) listGroup(rows func()) {
	k := &s.lk
	ui.Column().Style(mygostyle.Background(k.surface), mygostyle.Radius(18), mygostyle.Padding(0, 12), mygostyle.Overflow(mygostyle.Clip), mygostyle.Margin(0, 0, 2*k.gap)).
		Dividers(mygostyle.Rule{Width: 1, Color: k.border.Alpha(0.55)}).Children(rows)
}

// listRow is a row of a phone's list, which opens the page at path: its
// icon, bare as the rail's, its label, and a chevron.
func (s *shell) listRow(key, label string, svg *ui.SVG, path string) {
	k := &s.lk
	row := s.buttonBase().Key(key).Style(mygostyle.Height(max(k.row, 52)), mygostyle.Padding(0, 8), mygostyle.Gap(14), mygostyle.Radius(phoneItemRadius), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.Pressed(mygostyle.Background(k.press))).Label(k.words(label))
	row.OnClick(func() {
		s.navigate(path)
	})
	row.Children(func() {
		ui.Icon(svg).Style(mygostyle.FontSize(20), mygostyle.TextColor(k.text), mygostyle.NoShrink(true))
		ui.Text(k.words(label)).Style(mygostyle.FontSize(k.bodySize()), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true))
		ui.Icon(icon("chevronRight")).Style(mygostyle.FontSize(16), mygostyle.TextColor(k.muted), mygostyle.NoShrink(true))
	})
}

// setBarStyle sets the icons of a phone's status bar light or dark;
// tests see what it sets.
var setBarStyle = func(style mygo.BarStyle) { mygo.SystemBars.SetStyle(style) }

// barStyleOf is the style of a phone's status bar over a theme of dark
// ground or not: light icons over a dark ground.
func barStyleOf(dark bool) mygo.BarStyle {
	if dark {
		return mygo.BarStyleLight
	}
	return mygo.BarStyleDark
}
