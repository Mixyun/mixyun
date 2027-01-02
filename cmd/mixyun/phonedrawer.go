package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/locales"
)

func (s *shell) phoneHeaderButton(key, name, label string) ui.Element {
	return s.iconButton(key, name, label, false, 22).Style(style.Width(44), style.Height(44), style.NoShrink(true), style.Radius(22), style.Background(s.lk.text.Alpha(0.055)), style.TextColor(s.lk.text))
}

func (s *shell) phoneMenuTrigger() {
	b := s.buttonBase().Key("phone-menu").Label(locales.RailExpand()).Style(
		style.Width(44), style.Height(44), style.NoShrink(true), style.Radius(22),
		style.Background(s.lk.text.Alpha(0.055)), style.Pressed(style.Background(s.lk.press)))
	b.OnClick(func() { s.phone.drawer.Set(true) }).Children(func() {
		ui.Icon(phoneIcons["menu"]).Style(style.FontSize(22), style.TextColor(s.lk.text))
	})
}

// The menu and the current route share one translation. Keep the route
// at full width so opening the menu never reflows or resets a list.
func (s *shell) phoneDrawer(routes func()) {
	open := s.phone.drawer
	c := ui.Current()
	width := func() float32 { return c.Size().Get().Width / 2 }
	// A spring inherits the last drag velocity even at the stop. Use the
	// velocity only to choose the destination, then ease to it without overshoot.
	shift := ui.NewAnimated(0, ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut})
	target := func() float32 {
		if open.Get() {
			return width()
		}
		return 0
	}
	ui.Watch(target, func(x, _ float32) { shift.Set(x) })
	plane := ui.Column().Style(style.Grow(1), style.MinHeight(0), ui.LivePose(ui.AnimatedPose{X: shift}))
	var start, origin float32
	var active bool
	var lastMove time.Time
	plane.DragAxis(style.Horizontal).OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			active = e.Button == 0 && (open.Peek() || s.router.Path() == "/" && !s.router.CanGoBack() && !s.home.editing.Peek())
			start, origin = e.Window.X, shift.Peek()
			lastMove = time.Time{}
		case ui.PointerMove:
			if active {
				x := max(0, min(width(), origin+e.Window.X-start))
				if x != shift.Peek() {
					lastMove = c.Now()
					shift.Jump(x)
				}
			}
		case ui.PointerRelease, ui.PointerCancel:
			if !active {
				return
			}
			active = false
			if e.Kind == ui.PointerRelease {
				dx := e.Window.X - start
				v := shift.Velocity()
				flick := abs32(dx) >= 24 && c.Now().Sub(lastMove) < 80*time.Millisecond && abs32(v) > 500 && v*dx > 0
				if abs32(dx) >= min(56, width()*0.32) || flick {
					if want := dx > 0; want != open.Peek() {
						open.Set(want)
						return
					}
				}
			}
			shift.Set(target())
		}
	})
	plane.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinHeight(0)).IgnoreInput(open).AccessHidden(open).Children(routes)
		ui.Show(func() bool { return open.Get() || shift.Get() > 0 }, func() {
			closeMenu := func() { open.Set(false) }
			bottom := func() float32 { return s.phoneBottom() + phoneFloat }
			closed := func() bool { return !open.Get() }
			drawer := ui.Column().Key("phone-drawer").Style(
				style.Position(style.Absolute), style.Top(0), style.Bottom(bottom),
				style.Width(width), style.Left(func() float32 { return -width() }),
				style.PaddingTop(8),
			)
			drawer.IgnoreInput(closed).AccessHidden(closed).OverlayShortcut(0, ui.KeyEscape, closeMenu).Children(s.drawerContent)
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(bottom)).IgnoreInput(closed).AccessHidden(closed).Label(locales.RailCollapse()).OnClick(closeMenu)
		})
	})
}

func (s *shell) drawerButton(key, label string, svg *ui.SVG) ui.Element {
	k := &s.lk
	b := s.buttonBase().Key(key).Label(k.words(label)).Style(style.MinHeight(48), style.NoShrink(true), style.Padding(8, 4), style.Gap(9), style.Radius(k.radiusSm), style.Pressed(style.Background(k.press)))
	b.Children(func() {
		ui.Icon(svg).Style(style.FontSize(19), style.NoShrink(true), style.TextColor(k.muted))
		ui.Text(k.words(label)).Style(style.FontSize(k.size(0.875)), style.Grow(1), style.MinWidth(0), style.MaxLines(3))
		ui.Icon(phoneIcons["right"]).Style(style.FontSize(15), style.NoShrink(true), style.TextColor(k.muted))
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Bottom(0), style.Left(32), style.Right(4), style.Height(1), style.Background(k.border))
	})
	return b
}

func (s *shell) drawerLink(key, label string, svg *ui.SVG, path string) {
	s.drawerButton(key, label, svg).OnClick(func() {
		s.phone.drawer.Set(false)
		s.navigate(path)
	})
}

func (s *shell) drawerContent() {
	open := s.phone.drawer
	k := &s.lk
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 4, 0, 12)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.MinHeight(48), style.NoShrink(true), style.Padding(0, 0, 0, 4)).Children(func() {
			ui.Text(locales.PhoneDrawerTitle()).Style(style.FontSize(k.size(1.125)), style.FontWeight(700), style.Grow(1), style.MinWidth(0))
			s.buttonBase().Key("drawer-close").Label(locales.RailCollapse()).Style(style.Width(44), style.Height(44), style.Radius(22), style.Pressed(style.Background(k.press))).OnClick(func() { open.Set(false) }).Children(func() { ui.Icon(phoneIcons["close"]).Style(style.FontSize(19), style.TextColor(k.text)) })
		})
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			s.drawerLink("drawer-accounts", locales.SettingsTabAccounts(), phoneIcons["user"], "/settings/accounts")
			s.drawerLink("drawer-downloads", locales.RailDownloads(), phoneIcons["download"], libraryPath("downloads"))
			s.drawerButton("drawer-equalizer", locales.EqualizerTitle(), phoneIcons["equalizer"]).OnClick(func() {
				open.Set(false)
				s.find.reveal = locales.EqualizerTitle()
				s.find.revealSignal().Set(s.find.reveal)
				s.navigate("/settings/audio")
			})
			s.phoneMoreGroup()
			s.drawerLink("drawer-plugins", locales.PhoneDrawerPlugins(), phoneIcons["puzzle"], "/settings/plugins")
			s.drawerButton("drawer-edit", locales.HomeEditButton(), phoneIcons["edit"]).OnClick(func() {
				open.Set(false)
				s.toTab("/")
				if s.router.Path() != "/" {
					s.resetNavigation("/")
				}
				s.home.editing.Set(true)
			})
			s.phoneModeMenu(open)
		})
		s.drawerLink("drawer-settings", locales.RailSettings(), phoneIcons["settings"], "/settings")
	})
}

// Offer explicit manual modes and a way back to automatic switching. Keep
// the user's light/dark theme choices and schedule intact.
func (s *shell) phoneModeMenu(open *ui.Signal[bool]) {
	b := s.drawerButton("drawer-appearance", locales.SettingsTabAppearance(), phoneIcons["moon"])
	b.PopoverMenuButton(func(m *ui.Menu) {
		manual := !s.set.FollowSystem && !s.set.ScheduleDarkMode
		for _, mode := range []struct {
			name   string
			active bool
			theme  string
		}{
			{locales.AppearanceInLightMode(), manual && !s.lk.dark, s.set.LightTheme},
			{locales.AppearanceInDarkMode(), manual && s.lk.dark, s.set.DarkTheme},
			{locales.AppearanceFollowSystem(), s.set.FollowSystem, ""},
		} {
			m.Item(mode.name).Checked(mode.active).OnClick(func() {
				open.Set(false)
				if mode.active {
					return
				}
				s.set.FollowSystem = mode.theme == ""
				s.set.ScheduleDarkMode = false
				if mode.theme != "" {
					s.set.Theme = mode.theme
				}
				s.save()
				s.restyle()
			})
		}
		m.Item(locales.AppearanceScheduledDarkMode()).Checked(s.set.ScheduleDarkMode).OnClick(func() { open.Set(false); s.navigate("/settings/appearance") })
	}, s.phoneMenuOptions(b))
}
