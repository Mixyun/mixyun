package main

import (
	"runtime"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// refreshKeys are the keys of Refresh this page: F5, but ⇧⌘R on macOS,
// where F5 takes Fn on most keyboards. Mod+R stays Repeat's.
var refreshKeys = refreshKeysOn(runtime.GOOS)

// refreshKeysOn are refreshKeys on goos.
func refreshKeysOn(goos string) string {
	if goos == "darwin" {
		return "Mod+Shift+R"
	}
	return "F5"
}

// refresher is a loaded of any type, as a refresh sees it.
type refresher interface {
	refresh() bool
	isRefreshing() bool
}

// refresh has fetch ask again for what a refresh refreshes, unless the
// first answer or a refresh's is still to come: it tells whether fetch
// will.
func (l *loaded[T]) refresh() bool {
	if !l.done || l.refreshing || l.start == nil {
		return false
	}
	l.refreshing = true
	l.pending = true
	l.start()
	return true
}

func (l *loaded[T]) isRefreshing() bool { return l.refreshing }

// refreshPage asks again for what the page shown and the side panel
// fetched in the frame before, which they go on showing until the answers
// come, and renders again the views of plugins the window shows. While a
// refresh is out, it does nothing.
func (s *shell) refreshPage() {
	if s.refreshing() {
		return
	}
	asked := false
	for key := range s.shown {
		if l, ok := s.loads[key].(refresher); ok && l.refresh() {
			asked = true
		}
	}
	for v := range s.mountedViews {
		v.Remount()
		asked = true
	}
	if asked {
		s.likedAction = nil
		s.pruneLikedRequests(false)
		s.refreshAt, s.refreshTold = s.router.Location(), false
		s.syncRefreshState()
	}
}

func (s *shell) syncRefreshState() {
	off, busy := s.nothingToRefresh(), s.refreshing()
	if off == s.refreshOff && busy == s.refreshBusy {
		return
	}
	s.refreshOff, s.refreshBusy = off, busy
	if s.refreshRev != nil {
		s.refreshRev.Set(s.refreshRev.Peek() + 1)
	}
}

// refreshing tells whether a refresh asks again for what the page shows.
func (s *shell) refreshing() bool {
	for key := range s.shown {
		if s.refreshingKey(key) {
			return true
		}
	}
	return false
}

// refreshingKey tells whether a refresh asks again for key.
func (s *shell) refreshingKey(key string) bool {
	l, ok := s.loads[key].(refresher)
	return ok && l.isRefreshing()
}

// refreshFailed tells why what the page showed couldn't be refreshed, by
// the first answer of a refresh that failed: one toast a refresh.
func (s *shell) refreshFailed(err error) {
	if s.refreshTold {
		return
	}
	s.refreshTold = true
	s.pushNote(player.Notice{Message: locales.RefreshFailed(err.Error()), Error: true})
}

// nothingToRefresh tells whether the page shows only what is always
// current: it fetched nothing, and shows no plugin's view.
func (s *shell) nothingToRefresh() bool { return len(s.shown) == 0 && len(s.mountedViews) == 0 }

// keepShown keeps what the page shown and the side panel fetched in the
// frame, which a refresh asks again for, and tells screen readers that a
// refresh ended: not one whose toast told it failed, which they hear, nor
// one of a page the user left meanwhile. The refresh button, built before
// the page, shows what this frame found in the next, which it asks for.
func (s *shell) keepShown() {
	c := ui.Current()
	if s.collectGen != s.shownGen {
		s.shown, s.showing = s.showing, s.shown
		clear(s.showing)
		s.shownGen = s.collectGen
	}
	s.pruneLikedRequests(false)
	s.playbackMemory(c)
	s.syncRefreshState()
	if s.refreshAt == "" || s.refreshing() {
		return
	}
	if s.refreshAt == ui.Untrack(s.router.Location) && !s.refreshTold {
		c.Announce(locales.RefreshPageRefreshed())
	}
	s.refreshAt = ""
}

// refreshButton refreshes the page, after the history arrows. It turns to
// a spinner while the answers come, which leaves the clicks be, and is
// dimmed on a page that shows only what is always current, as the liked
// songs: there, it keeps its place.
func (s *shell) refreshButton() {
	ui.DynamicOn(func() uint64 {
		if s.refreshRev != nil {
			return s.refreshRev.Get()
		}
		return 0
	}, func(_ uint64) { s.refreshButtonContent() })
}

func (s *shell) refreshButtonContent() {
	k := &s.lk
	busy, off := s.refreshing(), s.nothingToRefresh()
	s.refreshBusy, s.refreshOff = busy, off
	// The tooltip names the keys, and is written again once they or the language changed.
	keys := s.shortcutOf(command{id: "view.refresh", shortcut: refreshKeys})
	if at := keys + " " + i18n.Locale(); at != s.refreshTipOf || s.refreshTip == "" {
		s.refreshTip, s.refreshTipOf = locales.RefreshThisPage(), at
		if label := shortcutLabel(keys); label != "" {
			s.refreshTip = locales.RefreshTipShortcut(label)
		}
	}
	b := s.buttonBase().Style(
		style.Width(32), style.Height(32), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
		style.TextColor(k.muted),
		style.Hover(style.Background(k.hover), style.TextColor(k.text)),
		style.Pressed(style.Background(k.press)),
	).Label(locales.RefreshThisPage()).Tooltip(s.refreshTip).
		Disabled(off)
	b.OnClick(func() {
		if !s.refreshing() {
			s.refreshPage()
		}
	})
	// The same button, either way: the keyboard's focus stays on it.
	b.Children(func() {
		if busy {
			ui.Spinner().Style(style.Width(16), style.Height(16)).Label(locales.RefreshRefreshing())
			return
		}
		ui.Icon(icon("refresh")).Style(style.FontSize(18))
	})
}
