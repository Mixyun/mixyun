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
				style.Padding(8, 0, 0, phoneGutter),
			)
			drawer.IgnoreInput(closed).AccessHidden(closed).OverlayShortcut(0, ui.KeyEscape, closeMenu).Children(func() { s.drawerContent(width()) })
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(bottom)).IgnoreInput(closed).AccessHidden(closed).Label(locales.RailCollapse()).OnClick(closeMenu)
		})
	})
}

func (s *shell) drawerGroup(rows func()) {
	ui.Column().Style(style.Background(s.lk.surface), style.Radius(s.lk.radius), style.Padding(4, 6), style.MarginBottom(14), style.NoShrink(true)).Children(rows)
}

func (s *shell) drawerButton(key, label string, svg *ui.SVG) ui.Element {
	k := &s.lk
	tint := k.accent
	switch key {
	case "drawer-accounts", "drawer-settings":
		tint = k.success
	case "drawer-plugins", "drawer-appearance":
		tint = k.tile(2)
	case "drawer-downloads", "drawer-edit":
		tint = k.tile(3)
	case "more-stats":
		tint = k.danger
	case "more-marketplace", "drawer-equalizer":
		tint = k.tile(0)
	}
	b := s.buttonBase().Key(key).Label(k.words(label)).Style(style.MinHeight(48), style.Padding(6, 6), style.Gap(9), style.Radius(k.radii.item), style.Justify(style.Start), style.Pressed(style.Background(k.press)))
	b.Children(func() {
		ui.Icon(svg).Style(style.FontSize(20), style.NoShrink(true), style.TextColor(col(readableOn(nrgba(tint), nrgba(k.surface)))))
		ui.Text(k.words(label)).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0), style.MaxLines(2))
	})
	return b
}

func (s *shell) drawerLink(key, label string, svg *ui.SVG, path string) {
	s.drawerButton(key, label, svg).OnClick(func() {
		s.phone.drawer.Set(false)
		s.navigate(path)
	})
}

func (s *shell) drawerContent(width float32) {
	open := s.phone.drawer
	ui.Row().Style(style.Align(style.Center), style.Height(44), style.Gap(6), style.NoShrink(true), style.MarginBottom(12)).Children(func() {
		s.logo(width - phoneGutter - 82)
		s.phoneHeaderButton("drawer-close", "close", locales.RailCollapse()).OnClick(func() { open.Set(false) })
	})
	ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		s.drawerGroup(func() {
			s.drawerLink("drawer-accounts", locales.SettingsTabAccounts(), icon("user"), "/settings/accounts")
			s.drawerLink("drawer-plugins", locales.PhoneDrawerPlugins(), icon("puzzle"), "/settings/plugins")
			s.drawerLink("drawer-downloads", locales.RailDownloads(), icon("download"), libraryPath("downloads"))
		})
		s.phoneMoreGroup()
		s.drawerGroup(func() {
			s.drawerButton("drawer-equalizer", locales.EqualizerTitle(), icon("equalizer")).OnClick(func() {
				open.Set(false)
				s.find.reveal = locales.EqualizerTitle()
				s.find.revealSignal().Set(s.find.reveal)
				s.navigate("/settings/audio")
			})
			s.phoneModeMenu(open)
			s.drawerButton("drawer-edit", locales.HomeEditButton(), icon("edit")).OnClick(func() {
				open.Set(false)
				s.toTab("/")
				if s.router.Path() != "/" {
					s.resetNavigation("/")
				}
				s.home.editing.Set(true)
			})
		})
	})
	s.drawerLink("drawer-settings", locales.RailSettings(), icon("settings"), "/settings")
}

// Offer explicit manual modes and a way back to automatic switching. Keep
// the user's light/dark theme choices and schedule intact.
func (s *shell) phoneModeMenu(open *ui.Signal[bool]) {
	b := s.drawerButton("drawer-appearance", locales.AppearanceInDarkMode(), icon("moon"))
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
