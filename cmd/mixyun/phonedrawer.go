package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) phoneHeaderButton(key, name, label string) ui.Element {
	return s.iconButton(key, name, label, false, 22).Style(style.Width(44), style.Height(44), style.NoShrink(true), style.Radius(22), style.Background(s.lk.text.Alpha(0.055)), style.TextColor(s.lk.text))
}

func (s *shell) phoneMenuTrigger() {
	s.phoneHeaderButton("phone-menu", "menu", locales.RailExpand()).OnClick(func() { s.phone.drawer.Set(true) })
}

// Keep settings reachable even when plugin shortcuts fill the drawer.
func (s *shell) phoneDrawer() {
	open := s.phone.drawer
	width := min(float32(344), ui.Current().Size().Peek().Width*0.86)
	mobile.Drawer(open, mobile.DrawerOptions{Width: width}, func() {
		k := &s.lk
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Background(k.bg), style.Padding(8, 14)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Padding(0, 6, 12), style.Gap(10), style.NoShrink(true)).Children(func() {
				s.logo(width - 130)
				s.phoneHeaderButton("drawer-close", "close", locales.RailCollapse()).OnClick(func() { open.Set(false) })
			})
			ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
				s.listGroup(func() {
					s.listRow("drawer-accounts", locales.SettingsTabAccounts(), icon("user"), "/settings/accounts")
					s.listRow("drawer-plugins", locales.PhoneDrawerPlugins(), icon("puzzle"), "/settings/plugins")
					s.listRow("drawer-downloads", locales.RailDownloads(), icon("download"), libraryPath("downloads"))
				})
				s.phoneMoreGroup()
				s.listGroup(func() {
					s.phoneListAction("drawer-equalizer", locales.EqualizerTitle(), icon("equalizer"), func() {
						open.Set(false)
						s.find.reveal = locales.EqualizerTitle()
						s.find.revealSignal().Set(s.find.reveal)
						s.navigate("/settings/audio")
					})
					s.phoneModeMenu(open)
					s.phoneListAction("drawer-edit", locales.HomeEditButton(), icon("edit"), func() {
						open.Set(false)
						s.toTab("/")
						if s.router.Path() != "/" {
							s.resetNavigation("/")
						}
						s.home.editing.Set(true)
					})
				})
			})
			s.listRow("drawer-settings", locales.RailSettings(), icon("settings"), "/settings")
		})
	})
}

// Offer explicit manual modes and a way back to automatic switching. Keep
// the user's light/dark theme choices and schedule intact.
func (s *shell) phoneModeMenu(open *ui.Signal[bool]) {
	k := &s.lk
	label := locales.AppearanceInDarkMode()
	b := s.buttonBase().Key("drawer-appearance").Label(k.words(label)).Style(style.Height(max(54, k.size(3.4))), style.Padding(0, 8), style.Gap(14), style.Radius(phoneItemRadius), style.Pressed(style.Background(k.press)))
	b.Children(func() {
		ui.Icon(icon("moon")).Style(style.FontSize(20))
		ui.Text(k.words(label)).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
		ui.Icon(icon("chevronDown")).Style(style.FontSize(16), style.TextColor(k.muted))
	})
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
