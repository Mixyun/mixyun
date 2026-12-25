package main

// The main window as a phone shows it, or any window narrower than
// phoneWidth, as an iPad's Slide Over (#889): the pages across the whole
// width, a player bar of one row under them, and tabs along the foot. The
// window's width decides, not the device: MyGo tells no phone from a
// tablet.

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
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
	phoneGutter = 16
	phoneBar    = 56
	phoneTabH   = 56
	phoneFloat  = 8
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
	dx, dy   float32
	pos      float32
	hover    int
	releaseV float32
}

const (
	phoneTabDragSlop  = 6
	phoneTabFlickRate = 300
	phoneTabMaxSpring = 18
)

// phoneState is what the main window keeps of the phone's layout.
type phoneState struct {
	// on is set while the frame lays the window out as a phone's.
	on bool
	// tab is the tab of the bar shown, which a page reached from any tab,
	// as an album's, keeps.
	tab     int
	tabDrag phoneTabDrag
	// foot is how tall the bars at the foot were as laid out last: the
	// player bar and the tabs, which what floats over the pages, as the
	// bar of the tracks picked, keeps above.
	foot float32
	// sheet is set while the now playing sheet shows (nowsheet.go),
	// opened over the page at sheetAt, and pages is its page.
	sheet           bool
	sheetAt         string
	timingTrack     string
	pages           sheetPagerState
	search          phoneSearchScroll
	searchSubmitted bool
	darkWheelOpen   string
	darkWheels      map[string]*timeWheelState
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
var phoneTabs = []phoneTab{
	{locales.RailHome, "home", "/"},
	{locales.RoamTitle, "shuffle", "/roam"},
	{locales.RailLibrary, "library", "/library"},
	{locales.RailSettings, "settings", "/settings"},
}

// tabOf is the tab of the phone's bar the page at path belongs to, or -1
// for one that any tab reaches, as an album's.
func tabOf(path string) int {
	switch section(path) {
	case "home", "search": // the search box is Home's
		return 0
	case "roam":
		return 1
	case "library":
		return 2
	case "more", "settings", "stats", "explore", "marketplace", "plugin":
		return 3
	}
	return -1
}

// usePhone lays the window out as a phone's while it is narrower than
// phoneWidth, with the phone's measures in the look. The pages aren't the
// system's stack of screens (Router.SystemStack): its navigation bar would
// take a row over every page, a tab's too, which the tabs already name. A
// window that widens takes the computer's layout again, as an iPad does
// from Slide Over. A phone's screen stays upright (`turnScreen`).
func (s *shell) usePhone() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	on := w < phoneWidth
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
		s.phone.sheet = false
	}
	s.turnScreen(w, h)
	if t := tabOf(s.router.Path()); t >= 0 {
		s.phone.tab = t
	}
}

// phoneLook gives the look the phone's measures, on, or the computer's.
func (s *shell) phoneLook(on bool) {
	if s.lk.phone != on {
		s.lk.phone = on
		s.lk.layoutOf(designOf(s.set.Layout))
	}
}

// phoneShell is the phone's layout of the main window: the page across the
// window, under a bar with the way back past a tab's first page, with the
// search box floating over its head, and the player bar and the tabs
// floating over its foot, so that the page shows around them.
func (s *shell) phoneShell() {
	if s.router.CanGoBack() {
		s.phoneTopBar()
	}
	sec := section(s.router.Path())
	search := sec == "home" || sec == "search"
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if search && !onPhone {
		ui.Row().Key("phone-search").Style(mygostyle.NoShrink(true), mygostyle.Padding(phoneSearchPadding, phoneGutter)).Children(func() { s.searchField() })
	}
	pane := ui.Row().Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Align(mygostyle.Stretch))
	newSearch := false
	if search && onPhone {
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		pane.Clip()
		if loc := s.router.Location(); loc != s.phone.search.location {
			newSearch = true
			if s.phone.search.location != "" {
				// The router shares the same scroll container across queries.
				s.here.scroll.Y = 0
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
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	foot := ui.Column().Key("phone-foot").Style(mygostyle.NoShrink(true), mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Gap(phoneFloat)).Padding(0, 12, phoneFloat).PassThrough(true)
	foot.Children(func() {
		s.phonePlayerBar()
		s.phoneTabBar()
	})
	s.phone.foot = foot.Bounds().H
	s.nowSheet()
}

// phoneSearchShown tells whether the search box shows over the page: over
// Home, whose box searches both services, and over the search's page.
func (s *shell) phoneSearchShown() bool {
	switch section(s.router.Path()) {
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
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	_, _, bottom, _ := c.SafeArea()
	return s.phone.on && s.set.FrostedGlass && !c.Preferences().ReduceTransparency && bottom <= 120
}

// phoneTopBar is the bar over a page that the user went to from another:
// the way back, and once the page scrolled its head away, the head, small.
func (s *shell) phoneTopBar() {
	ui.Row().Key("phone-top").Style(mygostyle.Height(48), mygostyle.NoShrink(true), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
		s.iconButton("back", "back", locales.TopbarBack(), false, 18).OnClick(func() {
			s.router.Back()
		})
		s.topBarHead()
	})
}

// phoneTabBar is the bar of the tabs along the window's foot, a pill that
// floats over it: Home, Library and Settings, icons that their labels
// name to a screen reader. A tab shows its page afresh, as the first of the
// history, as a phone's tabs do: there is no way back to another tab. The tab
// shown, tapped again, goes back to its first page. Dragging horizontally
// across the bar slides the active pill across tabs and switches on release.
// The keyboard covers it, as it does the system's bars.
func (s *shell) phoneTabBar() {
	c := ui.Current()
	k := &s.lk
	d := &s.phone.tabDrag
	bar := s.floatingPill(ui.Row().Key("phone-tabs"), phoneTabH).Style(mygostyle.Padding(4)).Role(ui.RoleTabList)
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	if _, _, bottom, _ := c.SafeArea(); bottom > 120 {
		*d = phoneTabDrag{}
		bar.Hidden(true)
		return
	}
	n := len(phoneTabs)
	const pad = float32(4)
	innerW := bar.Bounds().W - 2*pad
	slotW := innerW / float32(n)

	bar.Children(func() {
		active := s.phone.tab
		if d.dragging {
			active = d.hover
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, t := range phoneTabs {
			on := i == s.phone.tab
			ink := k.muted
			if i == active {
				ink = k.accent
			}
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Radius(k.round(phoneTabH - 8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			item := s.buttonBase().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.Height(mygostyle.Fill), mygostyle.Radius(k.round(phoneTabH-8))).Role(ui.RoleTab).Label(k.words(t.label())).Checked(on)

			// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
			dx, dy, held := item.Dragged()
			// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
			lx, _, _ := item.PointerPosition()
			// TODO(mygo 1.0): PressCanceled is gone: .OnPointer's ui.PointerEvent with Kind ui.PointerCancel
			canceled := item.PressCanceled()
			// TODO(mygo 1.0): DragEnded() is gone: use .OnDragging(func(bool) { … })
			vx, _, ended := item.DragEnded()

			wasDragging := d.dragging && d.pressing && d.origin == i
			switch {
			case held:
				if !d.pressing || d.origin != i {
					d.pressing = true
					d.dragging = false
					d.origin = i
					d.dx, d.dy = 0, 0
					d.pos = float32(s.phone.tab)
					d.hover = s.phone.tab
					if slotW > 0 {
						d.startX = float32(i)*slotW + lx - dx
					}
				}
				d.dx += dx
				d.dy += dy
				if !d.dragging && slotW > 0 && abs32(d.dx) >= phoneTabDragSlop && abs32(d.dx) >= abs32(d.dy) {
					d.dragging = true
				}
				if d.dragging && slotW > 0 {
					curX := d.startX + d.dx
					var grabOff float32
					if d.origin == s.phone.tab {
						grabOff = (d.startX - slotW/2) - float32(s.phone.tab)*slotW
					}
					blend := max(float32(0), 1-abs32(d.dx)/40)
					rawX := (curX - slotW/2) - grabOff*blend
					maxX := float32(n-1) * slotW
					bandedX := ui.Rubberband(rawX, 0, maxX, slotW)
					d.pos = bandedX / slotW
					hover := max(0, min(n-1, int(math.Round(float64(d.pos)))))
					if hover != d.hover {
						d.hover = hover
						s.tick(feelSelection)
						// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
						c.AnimationFrame()
					}
					if i == d.hover {
						ink = k.accent
					} else {
						ink = k.muted
					}
				}
			case d.pressing && d.origin == i:
				d.pressing = false
				d.dragging = false
				if wasDragging && !canceled && ended {
					target := d.hover
					if target == s.phone.tab && abs32(vx) > phoneTabFlickRate {
						if vx > 0 && d.dx > 0 && target+1 < n {
							target++
						} else if vx < 0 && d.dx < 0 && target > 0 {
							target--
						}
					}
					if slotW > 0 {
						d.releaseV = max(-phoneTabMaxSpring, min(vx/slotW, phoneTabMaxSpring))
					}
					if target != s.phone.tab {
						if target != d.hover {
							s.tick(feelSelection)
						}
						s.phone.tab = target
						s.toTab(phoneTabs[target].path)
					}
				}
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if !wasDragging && item.Clicked() && (!on || s.router.Path() != t.path) {
				s.tick(feelSelection)
				s.phone.tab = i
				s.toTab(t.path)
			}
			item.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon(t.icon)).Style(mygostyle.FontSize(24), mygostyle.TextColor(ink))
			})
		}
	})

	var dragTarget float32
	if d.dragging {
		dragTarget = 1
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	dragMix := bar.AnimateTo("tab-pill-drag", dragTarget, ui.Animation{Duration: 140 * time.Millisecond, NonMotion: true})
	var shownPos float32
	if d.dragging {
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		shownPos = bar.Jump("tab-pill", d.pos)
	} else {
		shownPos = bar.AnimateTo("tab-pill", float32(s.phone.tab), ui.Animation{
			Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.14, Velocity: d.releaseV},
		})
		d.releaseV = 0
	}
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		innerW := r.W - 2*pad
		pillH := r.H - 2*pad
		if innerW <= 0 || pillH <= 0 {
			return
		}
		slotW := innerW / float32(n)
		grow := 1.5 * dragMix
		pill := ui.Rect{
			X: r.X + pad + shownPos*slotW - grow,
			Y: r.Y + pad - grow,
			W: slotW + 2*grow,
			H: pillH + 2*grow,
		}
		radius := k.round(pill.H)
		alpha := float32(0.16) + 0.08*dragMix
		p.Fill(pill, k.accent.Alpha(alpha), radius)
		if dragMix > 0.01 {
			p.Border(pill, k.accent.Alpha(0.18*dragMix), 1, radius)
		}
	})
}

// floatingPill gives e, a bar of height h over the window's foot, the look
// of what floats: the raised surface, rounded as the layout design rounds
// a control so tall, a pill in most, its shadow, and frosted glass where
// it's on.
func (s *shell) floatingPill(e ui.Element, h float32) ui.Element {
	k := &s.lk
	shade := 0.16
	if k.dark {
		shade = 0.4
	}
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	e.Height(h).Shrink(0).Clip().Radius(k.round(h)).Background(col(over(nrgba(k.surface2), nrgba(k.bg)))).
		Shadow(0, 6, 20, -6, mygostyle.RGBA(0, 0, 0, float32(shade)))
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

// toTab shows the page at path as the first of the history: back to its
// start, which the router keeps 100 entries of, and that entry replaced.
func (s *shell) toTab(path string) {
	s.router.Go(-1 << 20)
	s.router.Replace(path)
}

// focusSearch puts the keyboard's focus in the search box: on a phone,
// whose box shows over the search's page alone, on that page.
func (s *shell) focusSearch() {
	if s.phone.on && section(s.router.Path()) != "search" {
		s.toTab("/search")
	}
	s.phone.search.reveal(s.pageY())
	s.searchBox.Focus()
}

// phonePlayerBar is the phone's player bar: the artwork, the title and
// the artists of what plays, which open the now playing sheet, then like,
// play or pause, and next, in a pill that floats over the tabs.
func (s *shell) phonePlayerBar() {
	k := &s.lk
	bar := s.floatingPill(ui.Row().Key("phone-player"), phoneBar).Style(mygostyle.PaddingStart(8), mygostyle.PaddingEnd(4), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center))
	cur, playing := s.st.Current()
	bar.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !playing {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.PlayerPickSomething())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(0, 8, 0, 8), mygostyle.SingleLine(true))
		} else {
			t := cur.Track
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			open := s.buttonBase().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(10), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).Label(locales.PlayerOpenNowPlaying())
			open.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
			open.OnClick(func() {
				s.tick(feelLight)
				s.openNowSheet()
			})
			open.Children(func() {
				s.cover("phone-cover", t.Artwork, phoneArt, false)
				ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Title).Style(mygostyle.FontSize(k.bodySize()), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s.artistsLine(t)).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				})
			})
			s.likeButton("phone-like", t, 20)
		}
		name, label := toggleOf(s.st)
		toggle := s.round("toggle", name, label, false, s.st.Loading || !playing && len(s.st.Queue) == 0, 44, 22)
		if pulses(s.st) {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
			toggle.Style(ui.LiveOpacity(0.55 + 0.45*toggle.Loop("busy", 900*time.Millisecond, ui.EaseInOut)))
		}
		toggle.OnClick(func() {
			s.tick(feelLight)
			s.p.Toggle()
		})
		s.round("next", "next", locales.PlayerNext(), false, !playing, 44, 20).OnClick(func() {
			s.tick(feelLight)
			s.nextTrack()
		})
	})
}

// morePages are the rail's pages that the phone's bar has no room for,
// shown under Settings on a phone, with the podcasts the library keeps.
func (s *shell) morePages() []navItem {
	var pages []navItem
	for _, n := range s.railPages() {
		switch n.id {
		case "home", "search", "roam", "library", "settings":
			continue
		case "stats":
			if !s.set.SourceOn(settings.SourcePodcasts) {
				break
			}
			pages = append(pages, navItem{"podcasts", locales.LibraryPodcasts, "mic", "/library/podcasts"})
		}
		pages = append(pages, n)
	}
	return pages
}

// phoneMoreGroup lists under Settings the rail's pages that the phone's
// tab bar has no room for, and the plugins' pages.
func (s *shell) phoneMoreGroup() {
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
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(44)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.selected) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := s.buttonBase().Style(mygostyle.Height(44), mygostyle.MinWidth(0), mygostyle.Padding(0, 12, 0, 12), mygostyle.Gap(8), mygostyle.Radius(k.round(44)), mygostyle.Background(k.selected), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label)
	button.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.selectedText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		k.labelWeight(ui.Text(k.sentence(text)).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.selectedText), mygostyle.MinWidth(0), mygostyle.SingleLine(true)))
		// TODO(mygo 1.0): .TextColor(k.selectedText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	panelRadius := k.radiusSm + max(8, 0.75*k.gap)
	itemRadius := max(k.radiusSm, panelRadius-6)
	return ui.PopoverMenuButtonOptions{
		Panel: func(panel ui.Element) {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .NoShadow is an attribute now: put s.Shadow(s.BoxShadow{}), no shadow, in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			panel.MinWidth(max(anchor.Bounds().W, 180)).Padding(6).Gap(2).Clip().Radius(panelRadius).
				Background(col(over(nrgba(k.surface2), nrgba(k.bg)))).
				Border(1, k.border).
				NoShadow().Shadow(0, 6, 20, -6, mygostyle.RGBA(0, 0, 0, shade))
			if s.set.FrostedGlass {
				panel.Material(s.phoneFrost())
			}
		},
		Item: func(item ui.Element) {
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
			item.MinHeight(44).Padding(10, 14).Radius(itemRadius)
		},
	}
}

// listGroup sets rows of a phone's list together in a card, a line
// between each, as the settings' groups.
func (s *shell) listGroup(rows func()) {
	k := &s.lk
	// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm + max(8, 0.75*k.gap)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(0, 0, 2*k.gap).Style(mygostyle.Background(k.surface), mygostyle.Radius(k.radiusSm+max(8, 0.75*k.gap)), mygostyle.Overflow(mygostyle.Clip)).
		Dividers(mygostyle.Rule{Width: 1, Color: k.border}).Children(rows)
}

// listRow is a row of a phone's list, which opens the page at path: its
// icon, bare as the rail's, its label, and a chevron.
func (s *shell) listRow(key, label string, svg *ui.SVG, path string) {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Height(max(k.row, 52)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := s.buttonBase().Style(mygostyle.Height(max(k.row, 52)), mygostyle.Padding(0, 12, 0, 12), mygostyle.Gap(14), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).Label(k.words(label))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if row.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.press)
	}
	row.OnClick(func() {
		s.navigate(path)
	})
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(svg).Style(mygostyle.FontSize(20), mygostyle.TextColor(k.text), mygostyle.NoShrink(true))
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(label)).Style(mygostyle.FontSize(k.bodySize()), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true))
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
