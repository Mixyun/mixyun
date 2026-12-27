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
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// phoneWidth is the width of a window below which it takes the phone's
// layout: where Material's compact windows end, and the narrowest iPad
// windows begin.
const phoneWidth = 600

const (
	phoneGutter = 16
	phoneBar    = 56
	phoneTabH   = 64
	phoneFloat  = 8
	phoneArt    = 40
	phoneFoot   = phoneBar + phoneTabH + phoneFloat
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
	// Each tab owns its navigation history. The window reuses one scroll
	// handle, so save its position before unmounting the active router.
	stacks        [len(phoneTabs)]*ui.Router
	offsets       [len(phoneTabs)]float32
	restoreScroll bool
	keyboard      bool
	// foot is how tall the bars at the foot were as laid out last: the
	// player bar and the tabs, which what floats over the pages, as the
	// bar of the tracks picked, keeps above.
	foot float32
	// sheet is set while the now playing sheet shows (nowsheet.go),
	// opened over the page at sheetAt, and pages is its page.
	actions         phoneTrackActions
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
func (s *shell) usePhone(c *ui.Context) {
	w, h := c.Size()
	on := w < phoneWidth
	if on && !s.phone.on {
		// Desktop navigation may have moved the shared router to a different tab.
		for i, r := range s.phone.stacks {
			if r == s.router {
				s.phone.stacks[i] = nil
			}
		}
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
		s.phone.stacks[s.phone.tab] = s.router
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
		s.phone.sheet = false
		if s.phone.actions.location != "" {
			s.phone.actions = phoneTrackActions{}
		}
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

// Keep the tab that opened a detail page selected, even across sections.
func (s *shell) phoneShell(c *ui.Context) {
	_, _, inset, _ := c.SafeArea()
	s.phone.keyboard = inset > 120
	search := s.router.Path() == "/search"
	if s.router.CanGoBack() && !search {
		s.phoneTopBar(c)
	}
	if search && !onPhone {
		ui.Row(c.Key("phone-search")).Shrink(0).Padding(phoneSearchPadding, phoneGutter).Children(func() { s.phoneSearchField(c) })
	}
	pane := ui.Row(c.Key(phoneTabs[s.phone.tab].path)).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
	newSearch := false
	if search && onPhone {
		pane.Clip()
		if loc := s.router.Location(); loc != s.phone.search.location {
			newSearch = true
			if s.phone.search.location != "" || s.router.Query("q") != "" {
				s.query = s.router.Query("q")
			}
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
		s.mainPane(c)
		if search && onPhone {
			s.phoneSearchBar(c, newSearch)
		}
	})
	s.phone.foot = s.phoneFootHeight()
	if !s.phone.keyboard {
		foot := ui.Column(c.Key("phone-foot")).Absolute().Left(0).Right(0).Bottom(0).Background(s.lk.bg)
		if s.phoneGlassOverContent(c) {
			foot.Material(s.phoneFrost())
		}
		foot.Children(func() {
			if len(s.st.Queue) > 0 {
				s.phonePlayerBar(c)
			}
			s.phoneTabBar(c)
		})
	} else {
		s.phone.tabDrag = phoneTabDrag{}
	}
	s.nowSheet(c)
	s.phoneTrackSheet(c)
}

func (s *shell) phoneFootHeight() float32 {
	if s.phone.keyboard {
		return 0
	}
	if len(s.st.Queue) > 0 {
		return phoneFoot
	}
	return phoneTabH
}

// phoneGlassOverContent lets the bottom bars sample the page under them.
func (s *shell) phoneGlassOverContent(c *ui.Context) bool {
	_, _, bottom, _ := c.SafeArea()
	return s.phone.on && s.set.FrostedGlass && !c.Preferences().ReduceTransparency && bottom <= 120
}

// phoneTopBar is the bar over a page that the user went to from another:
// the way back, and once the page scrolled its head away, the head, small.
func (s *shell) phoneTopBar(c *ui.Context) {
	ui.Row(c.Key("phone-top")).Height(48).Shrink(0).PaddingX(8).Gap(4).AlignItems(ui.Center).Children(func() {
		if s.iconButton(c, "back", "back", locales.TopbarBack(), false, 20).Size(44, 44).Clicked() {
			s.router.Back()
		}
		if head, _ := s.shownHead(); head != nil {
			s.topBarHead(c)
		} else if s.router.Title() != "" && s.pageY() > 52 {
			ui.Text(c, s.router.Title()).FontSize(s.lk.bodySize()).FontWeight(600).SingleLine().MinWidth(0)
		}
	})
}

// Tap again to return to the tab root, or drag across the labels to switch.
func (s *shell) phoneTabBar(c *ui.Context) {
	k := &s.lk
	d := &s.phone.tabDrag
	bar := ui.Row(c.Key("phone-tabs")).Height(phoneTabH).Padding(4).Role(ui.RoleTabList)
	n := len(phoneTabs)
	const pad = float32(4)
	innerW := bar.Bounds().W - 2*pad
	slotW := innerW / float32(n)

	bar.Children(func() {
		active := s.phone.tab
		if d.dragging {
			active = d.hover
		}
		for i, t := range phoneTabs {
			on := i == s.phone.tab
			ink := k.muted
			if i == active {
				ink = k.accent
			}
			item := s.buttonBase(c.Key("tab-" + t.path)).Grow(1).Basis(0).FillHeight().
				Column().Gap(2).Radius(k.round(phoneTabH - 8)).Role(ui.RoleTab).Label(k.words(t.label())).AccessSelected(on)

			dx, dy, held := item.Dragged()
			lx, _, _ := item.PointerPosition()
			canceled := item.PressCanceled()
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
						s.toTab(phoneTabs[target].path)
					}
				}
			}
			if !wasDragging && item.Clicked() {
				s.tick(feelSelection)
				s.toTab(t.path)
			}
			item.Children(func() {
				ui.Icon(c, icon(t.icon)).FontSize(22).TextColor(ink)
				k.labelWeight(ui.Text(c, k.words(t.label())).FontSize(k.captionSize()).TextColor(ink).SingleLine().MinWidth(0))
			})
		}
	})

	var dragTarget float32
	if d.dragging {
		dragTarget = 1
	}
	dragMix := bar.AnimateTo("tab-pill-drag", dragTarget, ui.Animation{Duration: 140 * time.Millisecond, NonMotion: true})
	var shownPos float32
	if d.dragging {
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
			p.Stroke(pill, k.accent.Alpha(0.18*dragMix), radius, 1)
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
	e.Height(h).Shrink(0).Clip().Radius(k.round(h)).Background(col(over(nrgba(k.surface2), nrgba(k.bg)))).
		Shadow(0, 6, 20, -6, ui.RGBA(0, 0, 0, float32(shade)))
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
				s.home.editing = false
			}
			s.router.Go(-1 << 20)
			if s.router.Location() != path {
				s.router.Replace(path)
			}
			s.here.scroll.Y = 0
			p.offsets[i] = 0
			if path == "/search" {
				s.query = ""
			}
		} else {
			p.offsets[p.tab] = s.pageY()
			p.stacks[p.tab] = s.router
			if p.stacks[i] == nil {
				p.stacks[i] = ui.NewRouter(path)
				p.stacks[i].Transition = ui.TransitionFade
			}
			p.tab = i
			s.router = p.stacks[i]
			s.here.built = false
			p.restoreScroll = true
		}
		if s.router.Location() == "/search" {
			s.searchBox.Focus()
		}
		return
	}
}

// focusSearch puts the keyboard's focus in the search box: on a phone,
// whose box shows over the search's page alone, on that page.
func (s *shell) focusSearch() {
	if s.phone.on && s.router.Path() != "/search" {
		s.toTab("/search")
		if s.router.Path() != "/search" {
			s.router.Go(-1 << 20)
		}
	}
	s.phone.search.reveal(s.pageY())
	s.searchBox.Focus()
}

// Only the cover and credits take swipes, so dragging off a transport
// button can't change tracks.
func (s *shell) phonePlayerBar(c *ui.Context) {
	k := &s.lk
	bar := ui.Row(c.Key("phone-player")).Height(phoneBar).Margin(phoneFloat, 8, 0).PaddingX(8).Radius(14).
		Background(k.surface2).AlignItems(ui.Center)
	cur, playing := s.st.Current()
	bar.Children(func() {
		if !playing {
			ui.Text(c, k.words(locales.PlayerPickSomething())).FontSize(k.smallSize()).TextColor(k.muted).
				Grow(1).MinWidth(0).PaddingX(8).SingleLine()
		} else {
			t := cur.Track
			open := s.buttonBase(c.Key("phone-now")).Grow(1).MinWidth(0).Gap(10).FillHeight().Clip().Justify(ui.Start).
				Label(locales.PlayerOpenNowPlaying()).Cursor(ui.CursorPointer)
			open.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
			s.phoneBarProgress(c, bar, open)
			dx := s.phoneTrackSwipe(open, cur.UID)
			if open.Clicked() {
				s.tick(feelLight)
				s.openNowSheet()
			}
			open.Children(func() {
				s.cover(c, "phone-cover", t.Artwork, phoneArt, false).Translate(dx, 0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Translate(dx, 0).Children(func() {
					ui.Text(c, t.Title).FontSize(k.bodySize()).SingleLine().MinWidth(0)
					ui.Text(c, s.artistsLine(t)).FontSize(k.smallSize()).TextColor(k.muted).SingleLine().MinWidth(0)
				})
			})
			if w, _ := c.Size(); w >= 360 {
				s.likeButton(c, "phone-like", t, 20)
			}
		}
		name, label := toggleOf(s.st)
		toggle := s.round(c, "toggle", name, label, true, s.st.Loading, 44, 22)
		s.playToggle(c, toggle)
		if s.iconButton(c, "next", "next", locales.PlayerNext(), false, 22).Size(44, 44).Disabled(!playing).Clicked() {
			s.tick(feelLight)
			s.nextTrack()
		}
		if s.iconButton(c, "phone-queue", "queue", locales.PlayerQueue(), false, 22).Size(44, 44).Clicked() {
			s.tick(feelLight)
			s.openNowSheet()
			s.phone.pages.Page = sheetQueue
		}
	})
}

func (s *shell) phoneBarProgress(c *ui.Context, bar, open ui.Element) {
	if s.st.Live {
		open.Value(locales.PlayerLive())
		return
	}
	duration := s.miniDuration()
	if duration <= 0 {
		return
	}
	position := min(max(s.st.Position, 0), duration)
	open.Value(locales.MiniSeekValue(clock(position), clockLength(duration)))
	fraction := float32(position) / float32(duration)
	rtl := c.Direction() == ui.RightToLeft
	ink := s.lk.accent
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		line := ui.Rect{X: r.X + 24, Y: r.Y + r.H - 4, W: max(0, r.W-48), H: 2}
		p.Fill(line, ink.Alpha(0.22), 1)
		if rtl {
			line.X += line.W * (1 - fraction)
		}
		line.W *= fraction
		p.Fill(line, ink, 1)
	})
}

type phoneSwipe struct {
	uid  string
	x, y float32
}

// Commit on release only if the same queue entry is still playing.
func (s *shell) phoneTrackSwipe(open ui.Element, uid string) float32 {
	// Pin the hit target while the cover and title follow the finger.
	open.Draggable(nil, ui.DraggableOptions{Axis: ui.Horizontal, Bounds: &ui.Rect{}, Rigid: true})
	drag := ui.Local(open, "swipe", func() phoneSwipe { return phoneSwipe{} })
	if dx, dy, held := open.Dragged(); held {
		if drag.uid == "" {
			drag.uid = uid
		}
		drag.x += dx
		drag.y += dy
		if abs32(drag.x) > abs32(drag.y) {
			return ui.Rubberband(drag.x, 0, 0, 48)
		}
		return 0
	}
	_, _, ended := open.DragEnded()
	swipe := *drag
	*drag = phoneSwipe{}
	if ended && swipe.uid == uid && abs32(swipe.x) >= 40 && abs32(swipe.x) > abs32(swipe.y) {
		s.tick(feelLight)
		if swipe.x < 0 {
			s.nextTrack()
		} else {
			s.prevTrack()
		}
	}
	return 0
}

// Keep library destinations and plugin pages alongside the user's music.
func (s *shell) phoneMoreGroup(c *ui.Context) {
	s.listGroup(c, func() {
		for _, n := range s.railPages() {
			if n.id == "stats" || n.id == "marketplace" {
				s.listRow(c, "more-"+n.id, n.label(), icon(n.icon), n.path)
			}
		}
		for _, it := range s.plugins.SidebarItems() {
			s.listRow(c, "more-plugin-"+it.ID, it.Label, s.svgOf(it.Icon), it.Path)
		}
	})
}

// phoneMenuButton shows the current choice and opens a labeled menu styled
// to match the phone's cards and floating controls.
func (s *shell) phoneMenuButton(c *ui.Context, key, text, label string, build func(m *ui.Menu)) ui.Element {
	k := &s.lk
	button := s.buttonBase(c.Key(key)).Height(44).MinWidth(0).PaddingX(12).Gap(8).
		Radius(k.round(44)).Background(k.selected).Label(label).Cursor(ui.CursorPointer)
	button.Children(func() {
		k.labelWeight(ui.Text(c, k.sentence(text)).FontSize(k.smallSize()).TextColor(k.selectedText).MinWidth(0).SingleLine())
		ui.Icon(c, icon("chevronDown")).FontSize(16).TextColor(k.selectedText).Shrink(0)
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
			panel.MinWidth(max(anchor.Bounds().W, 180)).Padding(6).Gap(2).Clip().Radius(panelRadius).
				Background(col(over(nrgba(k.surface2), nrgba(k.bg)))).
				Border(1, k.border).
				NoShadow().Shadow(0, 6, 20, -6, ui.RGBA(0, 0, 0, shade))
			if s.set.FrostedGlass {
				panel.Material(s.phoneFrost())
			}
		},
		Item: func(item ui.Element) {
			item.MinHeight(44).Padding(10, 14).Radius(itemRadius)
		},
	}
}

// listGroup sets rows of a phone's list together in a card, a line
// between each, as the settings' groups.
func (s *shell) listGroup(c *ui.Context, rows func()) {
	k := &s.lk
	ui.Column(c).Margin(0, 0, 2*k.gap).Background(k.surface).Radius(k.radiusSm+max(8, 0.75*k.gap)).Clip().
		Dividers(1, k.border).Children(rows)
}

// listRow is a row of a phone's list, which opens the page at path: its
// icon, bare as the rail's, its label, and a chevron.
func (s *shell) listRow(c *ui.Context, key, label string, svg *ui.SVG, path string) {
	k := &s.lk
	row := s.buttonBase(c.Key(key)).Height(max(k.row, 52)).PaddingX(12).Gap(14).Justify(ui.Start).
		Label(k.words(label)).Cursor(ui.CursorPointer)
	if row.Pressed() {
		row.Background(k.press)
	}
	if row.Clicked() {
		s.navigate(path)
	}
	row.Children(func() {
		ui.Icon(c, svg).FontSize(20).TextColor(k.text).Shrink(0)
		ui.Text(c, k.words(label)).FontSize(k.bodySize()).Grow(1).MinWidth(0).SingleLine()
		ui.Icon(c, icon("chevronRight")).FontSize(16).TextColor(k.muted).Shrink(0)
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
