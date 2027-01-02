package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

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

// MyGo handles the modal, safe areas, dismissal and drag animation.
// The Home surface only recognizes the opening swipe.
func (s *shell) phoneDrawer(routes func()) {
	open := s.phone.drawer
	var start float32
	var active bool
	page := ui.Column().Style(style.Grow(1), style.MinHeight(0))
	page.DragAxis(style.Horizontal).OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			active = e.Button == 0 && s.router.Path() == "/" && !s.router.CanGoBack() && !s.home.editing.Peek()
			start = e.Window.X
		case ui.PointerCancel, ui.PointerRelease:
			if active && e.Kind == ui.PointerRelease && e.Window.X-start >= 56 {
				open.Set(true)
			}
			active = false
		}
	}).Children(routes)
	size := ui.Current().Size()
	ui.DynamicOn(func() float32 { return min(340, size.Get().Width*0.79) }, func(width float32) {
		mobile.Drawer(open, mobile.DrawerOptions{Width: width}, s.drawerContent)
	})
}

func (s *shell) drawerButton(key, label string, svg *ui.SVG) ui.Element {
	k := &s.lk
	b := s.buttonBase().Key(key).Label(k.words(label)).Style(style.MinHeight(56), style.NoShrink(true), style.Padding(8, 4), style.Gap(14), style.Radius(k.radiusSm), style.Pressed(style.Background(k.press)))
	b.Children(func() {
		ui.Icon(svg).Style(style.FontSize(21), style.NoShrink(true), style.TextColor(k.muted))
		ui.Text(k.words(label)).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0), style.MaxLines(2))
		ui.Icon(phoneIcons["right"]).Style(style.FontSize(15), style.NoShrink(true), style.TextColor(k.muted))
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Bottom(0), style.Left(39), style.Right(4), style.Height(1), style.Background(k.border))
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
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Padding(8, phoneGutter)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.MinHeight(56), style.NoShrink(true), style.Padding(0, 0, 0, 4)).Children(func() {
			ui.Text(locales.PhoneDrawerTitle()).Style(style.FontSize(k.size(1.45)), style.FontWeight(700), style.Grow(1), style.MinWidth(0))
			s.buttonBase().Key("drawer-close").Label(locales.RailCollapse()).Style(style.Width(44), style.Height(44), style.Radius(22), style.Pressed(style.Background(k.press))).OnClick(func() { open.Set(false) }).Children(func() { ui.Icon(phoneIcons["close"]).Style(style.FontSize(21), style.TextColor(k.text)) })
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
			s.drawerLink("drawer-settings", locales.RailSettings(), phoneIcons["settings"], "/settings")
		})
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
