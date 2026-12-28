package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// Keep on top keeps the main window above the other windows, while the
// settings say so (#350): from Settings › Desktop, the command palette,
// macOS's Window menu or settings.json. The mini player stays on top
// whatever they say, as its window's options have it.

func init() { addSettings(desktopRows, 15, (*shell).keepOnTopRow) }

// keepOnTopTitle and keepOnTopDescription tell of the setting, in Settings
// › On the desktop.
func keepOnTopTitle() string { return locales.KeepOnTopTitle() }

func keepOnTopDescription() string { return locales.KeepOnTopDescription() }

// keepOnTopRow turns keeping the main window on top on and off.
func (s *shell) keepOnTopRow() {
	s.helpRow(keepOnTopTitle(), keepOnTopDescription(), func() {
		on := ui.NewSignal(s.set.KeepOnTop)
		ui.Watch(func() bool {
			if s.chromeRev != nil {
				_ = s.chromeRev.Get()
			}
			return s.set.KeepOnTop
		}, func(v, _ bool) { on.Set(v) })
		s.pointerKeys(ui.Switch(on, "").Label(keepOnTopTitle())).OnChange(func() {
			s.set.KeepOnTop = on.Peek()
			s.save()
		})
	}, "always on top float pin above other windows")
}

// onTop is what the main window was last told of staying on top, and
// macOS's Window › Keep on Top, which shows it.
type onTop struct {
	kept     bool
	item     *mygo.MenuItem
	followed bool
}

// keepAbove keeps a window above the other windows, or lets them cover it
// again, and reports whether it could: not before the shell has its
// window. Tests, which have none, replace it.
var keepAbove = func(win *mygo.Window, on bool) bool {
	if win == nil {
		return false
	}
	win.SetAlwaysOnTop(on)
	return true
}

// startOnTop is whether the main window opens on top, which it then is.
func (s *shell) startOnTop() bool {
	s.onTop.kept = s.set.KeepOnTop
	return s.onTop.kept
}

// followOnTop keeps the main window on top, or lets it go, once the
// setting changed, wherever it changed, and checks the Window menu's item
// with it. It follows the settings through the shell's chrome revision and
// the app's notifications.
func (s *shell) followOnTop() {
	if s.onTop.followed {
		return
	}
	s.onTop.followed = true
	apply := func(want bool) {
		if !s.main || want == s.onTop.kept || !keepAbove(s.win, want) {
			return
		}
		s.onTop.kept = want
		if s.onTop.item != nil {
			s.onTop.item.SetChecked(want)
		}
	}
	ui.Watch(func() bool {
		if s.chromeRev != nil {
			_ = s.chromeRev.Get()
		}
		return s.set.KeepOnTop
	}, func(want, _ bool) { apply(want) })
	stop := s.a.Watch(func() {
		want := s.svc.Preferences.Get().KeepOnTop
		if s.win != nil {
			s.update(func() { apply(want) })
			return
		}
		apply(want)
	})
	ui.OnCleanup(stop)
}

// toggleOnTop keeps the main window on top, or stops, from the command
// palette, and tells which: nothing else shows it.
func (s *shell) toggleOnTop() {
	s.set.KeepOnTop = !s.set.KeepOnTop
	s.save()
	msg := locales.OnTopStays()
	if !s.set.KeepOnTop {
		msg = locales.OnTopNoLonger()
	}
	s.pushNote(notice(msg))
}

// windowMenu is macOS's Window menu: the system's, which lists the windows
// too, with Keep on Top, a checkbox. MyGo builds a menu as it opens, so
// the item's label is known before, and its check follows the setting
// (followOnTop).
func (s *shell) windowMenu() *mygo.MenuItem {
	s.onTop.item = &mygo.MenuItem{Label: locales.KeepOnTopMenu(), Type: mygo.MenuItemCheckbox, Checked: s.set.KeepOnTop,
		// MyGo checks it, or not, before it calls Click.
		Click: func(item *mygo.MenuItem, _ *mygo.Window) {
			on := item.IsChecked()
			s.update(func() {
				s.set.KeepOnTop = on
				s.save()
			})
		}}
	return &mygo.MenuItem{Role: mygo.RoleWindowMenu, Submenu: []*mygo.MenuItem{
		{Role: mygo.RoleMinimize},
		{Role: mygo.RoleZoom},
		mygo.Separator(),
		s.onTop.item,
		mygo.Separator(),
		{Role: mygo.RoleFront},
	}}
}
