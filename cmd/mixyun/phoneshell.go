package main

// The main window as a phone shows it, or any window narrower than
// phoneWidth, as an iPad's Slide Over (#889): the pages across the whole
// width, a player bar of one row under them, and tabs along the foot. The
// window's width decides, not the device: MyGo tells no phone from a
// tablet.

import (
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/screen"
	"github.com/mixyun/mixyun/locales"
)

// phoneWidth is the width of a window below which it takes the phone's
// layout: where Material's compact windows end, and the narrowest iPad
// windows begin.
const phoneWidth = 600

// The phone's measures: the room on each side of the pages, the heights
// of the floating player and tabs, their spacing and the artwork size.
const (
	phoneGutter    = 16
	phoneBar       = 57
	phoneGap       = 9
	phoneTabH      = 63
	phoneShortTabH = 47
	phoneFloat     = 8
	phoneArt       = 40
	phoneFoot      = phoneBar + phoneGap + phoneTabH + phoneFloat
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

// Each tab owns its history, including the page currently on top.
type phoneStack struct {
	router  *ui.Router
	scrolls map[string]*ui.ScrollState
	history pageHistory
	visit   *pageVisit
}

// phoneState is what the main window keeps of the phone's layout.
type phoneState struct {
	// on is set while the frame lays the window out as a phone's.
	on      bool
	corners *ui.Memo[screen.Corners]
	// tab is the tab of the bar shown, which a page reached from any tab,
	// as an album's, keeps.
	tab       int
	drawer    *ui.Signal[bool]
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
	libraryStrip     *ui.ScrollState
	libraryShown     string
	libraryWidth     float32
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
	{locales.RailSearch, "search", "/search"},
}

// usePhone lays the window out as a phone's while it is narrower than
// phoneWidth, with the phone's measures in the look. The pages aren't the
// system's stack of screens (Router.SystemStack): its navigation bar would
// take a row over every page, a tab's too, which the tabs already name. A
// window that widens takes the computer's layout again, as an iPad does
// from Slide Over. A phone's screen stays upright (`turnScreen`).
func (s *shell) usePhone() {
	c := ui.Current()
	var window screen.Window
	if runtime.GOOS == "android" {
		window, _ = screen.NewWindow()
	}
	// Share one native read across the window. Keyboard insets can change
	// without changing the glass, so only rebuild for a new set of radii.
	s.phone.corners = ui.NewMemo(func() screen.Corners {
		c.Size().Get()
		c.SafeArea().Get()
		c.WindowHidden().Get()
		if window == nil {
			return screen.Corners{}
		}
		corners, _ := window.RoundedCorners()
		if z := c.Zoom(); z > 0 && z != 1 {
			corners.TopLeft /= z
			corners.TopRight /= z
			corners.BottomLeft /= z
			corners.BottomRight /= z
		}
		return corners
	})
	type geometry struct {
		size    ui.Size
		corners screen.Corners
	}
	visibleSize := func() geometry {
		if c.WindowHidden().Get() {
			return geometry{}
		}
		return geometry{c.Size().Get(), s.phone.corners.Get()}
	}
	// Some window managers report a 1x1 surface while minimizing.
	// Changing layout at that size would pop the player from history.
	ui.Watch(visibleSize, func(g, _ geometry) {
		sz := g.size
		if sz.Width <= 1 || sz.Height <= 1 {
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
	wasPhone := s.phone.on
	if on && !wasPhone {
		if s.router.Path() == "/now-playing" {
			queue := s.nowQueue
			scroll := s.shelfScroll[playerQueueScroll]
			if s.router.CanGoBack() {
				s.router.Back()
			} else {
				s.router.Replace("/")
			}
			s.openNowSheet()
			// A video needs its picture and controls on the first sheet page.
			// Ordinary songs keep the lyrics visible when the columns collapse.
			if tr, ok := s.currentTrackPeek(); ok && !tr.IsEpisode() && !tr.MusicVideo() {
				s.phone.pages.pageSignal().Set(sheetLyrics)
			}
			if queue {
				s.phone.queueAt, s.phone.queueScroll = s.router.Location(), scroll
				s.queueOpenSignal().Set(true)
			}
		}
		for i, tab := range phoneTabs {
			if section(tab.path) == section(s.router.Path()) {
				s.phone.tab = i
			}
		}
		root := phoneTabs[s.phone.tab].path
		libraryTab := root == "/library" && libraryCategory(s.router.Path())
		if !s.router.CanGoBack() && s.router.Location() != root && !libraryTab {
			// Inserting a tab root under a deep link must preserve the
			// page being resumed, including any pending scroll restoration.
			location := s.router.Location()
			visit := s.leavePage(location)
			s.router.Replace(root)
			s.router.Push(location)
			s.enterPage(location, visit)
		}
		// A wide window may have navigated to another tab in the meantime.
		s.phone.stacks[s.phone.tab] = phoneStack{}
	}
	s.phone.on = on
	if on && s.stage.open != nil && s.stage.open.Peek() {
		s.stage.open.Set(false)
	}
	s.phoneLook(on)
	if on {
		// Fit two cover cards across even on the narrowest phones, including
		// their theme's padding and the gap between them.
		k := &s.lk
		available := (w-2*k.gutter-k.gap)/2 - 2*k.cardPad()
		k.cover = min(designOf(s.set.Layout).cover, 148, max(1, available))
	} else if wasPhone {
		// A still-open sheet becomes the desktop player. Reuse the entry
		// popped when narrowing so Forward and Back keep their destinations.
		player := s.sheetOpenSignal().Peek() && s.phone.sheetAt == s.router.Location()
		queue := s.queueOpenSignal().Peek() && s.phone.queueAt == s.router.Location()
		s.closePhoneSheets()
		if player {
			if s.forwardLocation() == "/now-playing" {
				s.router.Forward()
			} else {
				s.navigate("/now-playing")
			}
			s.nowQueue = queue
			if queue {
				s.shelfScroll[playerQueueScroll] = s.phone.queueScroll
			}
		}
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
	var radii phoneRadii
	if on {
		var corners screen.Corners
		if s.phone.corners != nil {
			corners = s.phone.corners.Peek()
		}
		radii = phoneRadiiFor(corners)
	}
	if s.lk.phone != on || s.lk.radii != radii {
		s.lk.radii = radii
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
	s.phone.drawer = ui.NewSignal(false)
	ui.OnCleanup(func() {
		if s.phone.selected == tabs {
			s.phone.selected = nil
			s.phone.drawer = nil
			s.phone.indicator = nil
		}
	})
	s.phoneDrawer(s.phoneRoutes)
	s.phoneDock()
}

func (s *shell) phoneRoutes() {
	tabs := s.phone.selected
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
}

func (s *shell) phonePage() {
	path := ui.Untrack(s.router.Path)
	sec := section(path)
	search := sec == "home" || sec == "search"
	if ui.Untrack(s.router.CanGoBack) && !search && sec != "settings" {
		s.phoneTopBar()
	}
	if search && !onPhone {
		ui.Column().Key("phone-search").Style(mygostyle.NoShrink(true), mygostyle.Padding(phoneSearchPadding, phoneGutter)).Children(s.phoneSearchContent)
	}
	pane := ui.Row().Key(phoneTabs[s.phone.tab].path).Style(mygostyle.Overflow(mygostyle.Clip), mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Align(mygostyle.Stretch))
	safe := ui.Current().SafeArea()
	underStatus := onPhone && s.phoneScrollUnderStatus()
	if onPhone {
		// Expand the clip to the gesture bar. MyGo extends scroll views
		// through bottom padding, while fixed controls stay above it.
		pane.Style(mygostyle.Dynamic(func() mygostyle.Attr {
			in := safe.Get()
			bottom := in.Bottom
			if bottom > 120 {
				bottom = 0
			}
			top := float32(0)
			if underStatus {
				top = in.Top
			}
			return mygostyle.Of(mygostyle.Margin(-top, 0, -bottom, 0), mygostyle.PaddingBottom(bottom))
		}))
	}
	newSearch := false
	if search && onPhone {
		if loc := ui.Untrack(s.router.Location); loc != s.phone.search.location {
			newSearch = true
			s.phone.search = phoneSearchScroll{location: loc}
		}
	} else {
		s.phone.search = phoneSearchScroll{}
	}
	pane.Children(func() {
		s.mainPane()
		if underStatus {
			// Fade text and artwork behind the system icons as the page scrolls.
			bg := s.lk.bg
			ui.Box().PassThrough(true).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0),
				mygostyle.Height(func() float32 { return safe.Get().Top * 1.5 }),
				ui.GradientFill(ui.LinearGradient{From: bg, To: bg.Alpha(0), Angle: 180}))
		}
		if search && onPhone {
			s.phoneSearchBar(newSearch)
		}
	})
}

func (s *shell) phoneDock() {
	safe := ui.Current().SafeArea()
	foot := ui.Column().Key("phone-foot").Style(
		mygostyle.Position(mygostyle.Absolute), mygostyle.Left(phoneGutter), mygostyle.Right(phoneGutter), mygostyle.Bottom(phoneFloat),
	)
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
	ui.DynamicOn(s.queueViewKey, func(queueViewKey) { s.phoneTrackSheet() })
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

// Only pages without a fixed header scroll behind the status bar.
func (s *shell) phoneScrollUnderStatus() bool {
	return s.phoneSearchShown() || ui.Untrack(s.router.Path) == "/roam" && !ui.Untrack(s.router.CanGoBack)
}

// phonePageTop is the room the page keeps at its head for the search box
// floating over it, which it scrolls away under.
func (s *shell) phonePageTop() float32 {
	if s.phone.on && onPhone && s.phoneSearchShown() {
		return s.phoneSearchBarHeight()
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
	ui.Row().Key("phone-top").Style(mygostyle.Height(62), mygostyle.NoShrink(true), mygostyle.Padding(0, phoneGutter), mygostyle.Gap(10), mygostyle.Align(mygostyle.Center)).Children(func() {
		s.phoneHeaderButton("back", "back", locales.TopbarBack()).OnClick(func() {
			s.router.Back()
		})
		if section(ui.Untrack(s.router.Path)) == "playlist" {
			ui.Text(locales.CollectionKindPlaylist()).Style(mygostyle.FontSize(s.lk.size(1.5)), mygostyle.FontWeight(650), mygostyle.Grow(1))
		} else {
			s.topBarHead(fade)
		}
	})
}

// Leave the second track visible on short screens, including landscape.
func phoneTabHeight() float32 {
	if ui.Current().Size().Get().Height < 600 {
		return phoneShortTabH
	}
	return phoneTabH
}

func (s *shell) phoneDockSurface(bar ui.Element) {
	bar.Style(mygostyle.Overflow(mygostyle.Clip),
		mygostyle.Background(s.lk.raised),
		mygostyle.Shadow(mygostyle.BoxShadow{Y: 5, Blur: 20, Spread: -4, Color: mygostyle.RGBA(0, 0, 0, 0.18)}))
	if s.set.FrostedGlass {
		bar.Material(glass.Glass{Interactive: true, Tint: s.lk.raised.Alpha(0.72)})
	}
}

// The indicator follows a drag and settles on release. Each tab keeps
// its own history; tapping the selected tab again returns to its root.
func (s *shell) phoneTabBar() {
	c := ui.Current()
	k := &s.lk
	d := &s.phone.tabDrag
	safe := c.SafeArea()
	tabSig := s.phone.selected
	tabs := ui.TabsBase(tabSig)
	bar := tabs.List.Key("phone-tabs").Style(mygostyle.Padding(0, 4), mygostyle.Align(mygostyle.Center))
	bar.OnChange(func() { s.toTab(phoneTabs[tabSig.Peek()].path) })
	shape := mygostyle.Dynamic(func() mygostyle.Attr {
		in := safe.Get()
		corners := s.phone.corners.Get()
		height := phoneTabHeight()
		top := height / 2
		left := k.radii.dockCorner(corners.BottomLeft, in.Left, in.Bottom, height)
		right := k.radii.dockCorner(corners.BottomRight, in.Right, in.Bottom, height)
		return mygostyle.Radius(top, top, right, left)
	})
	s.phoneDockSurface(bar)
	bar.Style(mygostyle.Height(phoneTabHeight), shape)
	selected := mygostyle.Hex("#0064a1")
	if k.dark {
		selected = mygostyle.Hex("#68c9ff")
	}
	n := len(phoneTabs)
	const pad = float32(4)
	slot := func() float32 {
		w := bar.Bounds().W - 2*pad
		if w <= 0 {
			return 0
		}
		return w / float32(n)
	}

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
			ink := func() mygostyle.Color {
				active := tabSig.Get()
				if draggingSig.Get() {
					active = hoverSig.Get()
				}
				if active == i {
					return selected
				}
				return k.text.Alpha(0.76)
			}
			label := k.words(t.label())
			item := s.pointerKeys(tabs.Tab()).Key("phone-tab-"+t.icon).Label(label).Style(
				mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.Height(mygostyle.Fill), mygostyle.MinWidth(0),
				mygostyle.Direction(mygostyle.Vertical), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(2),
			)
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
			// A second tap resets this stack, while a drag already chose its destination.
			item.OnClick(func() {
				if d.suppress {
					d.suppress = false
					return
				}
				s.tick(feelSelection)
				s.toTab(t.path)
			})
			item.Children(func() {
				ui.Icon(phoneIcons[t.icon]).Style(mygostyle.FontSize(23), mygostyle.TextColor(ink))
				ui.Text(label).Style(mygostyle.FontSize(k.size(0.6875)), mygostyle.FontWeight(600), mygostyle.TextColor(ink), mygostyle.SingleLine(true))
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
		if innerW <= 0 {
			return
		}
		slotW := innerW / float32(n)
		pos, drag := pillPos.Peek(), dragMix.Peek()
		width := min(slotW-4, 84) + 3*drag
		if width <= 0 {
			return
		}
		pill := ui.Rect{X: r.X + pad + (pos+0.5)*slotW - width/2, Y: r.Y + 4, W: width, H: r.H - 8}
		p.Fill(pill, k.text.Alpha(0.085+0.045*drag), pill.H/2)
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
	if s.phone.drawer != nil {
		s.phone.drawer.Set(false)
	}
	for i, t := range phoneTabs {
		if t.path != path {
			continue
		}
		p := &s.phone
		if i == p.tab {
			if path == "/library" && libraryCategory(s.router.Path()) && !s.router.CanGoBack() {
				s.pageScrolled().ScrollTo(0, 0)
				return
			}
			if path == "/" {
				s.home.editing.Set(false)
			}
			if path == "/" || path == "/search" {
				s.setSearchQuery("")
			}
			s.resetNavigation(path)
			if root := s.pageScrolls[path]; root != nil {
				root.ScrollTo(0, 0)
			}
			return
		}
		p.stacks[p.tab] = phoneStack{
			router: s.router, scrolls: s.pageScrolls,
			history: s.visits, visit: s.leavePage(s.router.Location()),
		}
		next := p.stacks[i]
		if next.router == nil {
			next.router = ui.NewRouter(path)
			next.router.Transition = ui.PageFade
			next.router.BeforeNavigate = s.beforeNavigate
			next.scrolls = make(map[string]*ui.ScrollState)
		}
		p.stacks[i] = phoneStack{}
		p.tab = i
		s.router, s.pageScrolls = next.router, next.scrolls
		s.visits = next.history
		s.enterPage(s.router.Location(), next.visit)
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

func (s *shell) phoneDockButton(key, name, label string, disabled bool) ui.Element {
	return s.transportButton(key, phoneIcons[name], label, 44, 23, false, disabled)
}

// The upper half of the dock moves with the cover when opening the player.
func (s *shell) phonePlayerBar() {
	k := &s.lk
	bar := ui.Row().Key("phone-player").Style(
		mygostyle.Height(phoneBar), mygostyle.Radius(phoneBar/2.0), mygostyle.MarginBottom(phoneGap),
		mygostyle.Padding(0, 8, 0, 10), mygostyle.Gap(2), mygostyle.Align(mygostyle.Center),
	)
	cur, playing := s.st.Current()
	pg := &s.phone.pages
	pg.dock = bar
	s.phoneDockSurface(bar)
	pg.dockButtons = make(map[string]ui.Element)
	bar.Children(func() {
		if !playing {
			s.buttonBase().Key("phone-pick").Label(locales.PlayerPickSomething()).Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(mygostyle.Fill)).OnClick(s.focusSearch).Children(func() {
				ui.Text(k.words(locales.PlayerPickSomething())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(0, 8, 0, 8), mygostyle.SingleLine(true))
			})
		} else {
			t := cur.Track
			open := s.buttonBase().Key("phone-now").Style(mygostyle.Height(mygostyle.Fill), mygostyle.Overflow(mygostyle.Clip), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(10), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).Label(locales.PlayerOpenNowPlaying())
			open.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })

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
				pg.fromHome = false
				s.openNowSheet()
			})
			open.Children(func() {
				ring := ui.Box().Style(mygostyle.Width(phoneArt), mygostyle.Height(phoneArt), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.NoShrink(true))
				s.phoneBarProgress(ring, open)
				ring.Children(func() { pg.dockCover = s.cover("phone-cover", t.Artwork, phoneArt-6, true) })
				ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
					ui.Text(t.Title).Style(mygostyle.FontWeight(600), mygostyle.FontSize(k.size(0.93)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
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
		}
		ui.DynamicOn(s.phoneToggleKey, func(phoneToggleKey) {
			name, label := toggleOf(s.st)
			toggle := s.phoneDockButton("toggle", name, label, s.st.Loading || !playing && len(s.st.Queue) == 0)
			pg.dockButtons["toggle"] = toggle
			if pulses(s.st) {
				pulse := playbackPulse(func() bool { return !pg.covered.Get() })
				toggle.Style(ui.LiveOpacity(pulse))
			}
			toggle.OnClick(func() {
				s.tick(feelLight)
				s.p.Toggle()
			})
		})
		pg.dockButtons["next"] = s.phoneDockButton("next", "next", locales.PlayerNext(), !playing).OnClick(func() {
			s.tick(feelLight)
			s.nextTrack()
		})
		if len(s.st.Queue) > 0 {
			pg.dockButtons["queue"] = s.phoneDockButton("phone-queue", "queue", locales.PlayerQueue(), false).Tooltip(locales.PlayerQueue()).OnClick(func() {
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
	ink, track := s.lk.phonePlayingInk(), s.lk.text.Alpha(0.14)
	ui.Effect(func() {
		if s.phone.pages.covered.Get() {
			return
		}
		m.Position.Get()
		playbackDuration(m)
		bar.Repaint()
	})
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		d := ui.Untrack(func() time.Duration { return playbackDuration(m) })
		if d <= 0 {
			return
		}
		p.Border(r, track, 1.5, r.W/2)
		fraction := float64(min(max(m.Position.Peek(), 0), d)) / float64(d)
		var arc [65][2]float32
		count := int(math.Ceil(64 * fraction))
		for i := 0; i <= count; i++ {
			a := 2 * math.Pi * min(float64(i)/64, fraction)
			x, y := math.Sincos(a)
			radius := (r.W - 1.5) / 2
			arc[i] = [2]float32{r.X + r.W/2 + float32(x)*radius, r.Y + r.H/2 - float32(y)*radius}
		}
		if count > 0 {
			p.StrokePolyline(arc[:count+1], 1.5, ink)
		}
	})
}

func (k *look) phonePlayingInk() mygostyle.Color {
	ink := mygostyle.RGB(181, 63, 15)
	if k.dark {
		ink = mygostyle.RGB(255, 155, 104)
	}
	return col(readableAt(nrgba(ink), nrgba(k.bg), 4.5))
}

// morePages lists additional destinations in the phone drawer.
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
	s.drawerGroup(func() {
		for _, n := range pages {
			label, path := n.label(), n.path
			if n.id == "marketplace" {
				label, path = locales.PhoneDrawerMarketplace(), "/marketplace/plugins"
			}
			s.drawerLink("more-"+n.id, label, icon(n.icon), path)
		}
		for _, it := range plugins {
			s.drawerLink("more-plugin-"+it.ID, it.Label, s.svgOf(it.Icon), it.Path)
		}
	})
}

// phoneMenuButton shows the current choice and opens a labeled menu styled
// to match the phone's cards and floating controls.
func (s *shell) phoneMenuButton(key, text, label string, build func(m *ui.Menu)) ui.Element {
	k := &s.lk
	button := s.buttonBase().Key(key).Style(mygostyle.Height(44), mygostyle.MinWidth(0), mygostyle.Padding(0, 12, 0, 12), mygostyle.Gap(8), mygostyle.Radius(22), mygostyle.Background(k.selected), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label)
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
			mygostyle.Padding(6), mygostyle.Gap(2), mygostyle.Overflow(mygostyle.Clip), mygostyle.Radius(k.radius),
			mygostyle.Background(col(over(nrgba(k.surface2), nrgba(k.bg)))),
			mygostyle.BorderWidth(1), mygostyle.BorderColor(k.border),
			mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -6, Color: mygostyle.RGBA(0, 0, 0, shade)}),
		),
		Item: mygostyle.Of(mygostyle.MinHeight(44), mygostyle.Padding(10, 14), mygostyle.Radius(k.radii.item)),
	}
}

// listGroup sets rows of a phone's list together in a card, a line
// between each, as the settings' groups.
func (s *shell) listGroup(rows func()) {
	k := &s.lk
	ui.Column().Style(mygostyle.Background(k.surface), mygostyle.Radius(k.radius), mygostyle.Padding(0, 12), mygostyle.Overflow(mygostyle.Clip), mygostyle.Margin(0, 0, 2*k.gap)).
		Dividers(mygostyle.Rule{Width: 1, Color: k.border.Alpha(0.55)}).Children(rows)
}

// listRow is a row of a phone's list, which opens the page at path: its
// icon, bare as the rail's, its label, and a chevron.
func (s *shell) listRow(key, label string, svg *ui.SVG, path string) {
	s.phoneListAction(key, label, svg, func() {
		if open := s.phone.drawer; open != nil && open.Peek() {
			open.Set(false)
		}
		s.navigate(path)
	})
}

func (s *shell) phoneListAction(key, label string, svg *ui.SVG, action func()) {
	k := &s.lk
	row := s.buttonBase().Key(key).Style(mygostyle.Height(max(54, k.size(3.4))), mygostyle.Padding(0, 8), mygostyle.Gap(14), mygostyle.Radius(k.radii.item), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.Pressed(mygostyle.Background(k.press))).Label(k.words(label)).OnClick(action)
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
