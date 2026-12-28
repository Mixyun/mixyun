package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	phoneSearchFieldHeight = 44
	phoneSearchPadding     = 8
	phoneSearchHeight      = phoneSearchFieldHeight + 2*phoneSearchPadding
	phoneSearchThreshold   = 16
)

type phoneSearchScroll struct {
	location string
	anchor   float32 // Furthest point in the direction of the last toggle.
	hidden   bool
}

func (s *phoneSearchScroll) reveal(y float32) {
	s.anchor, s.hidden = y, false
}

func (s *phoneSearchScroll) follow(y float32, focused bool) {
	switch {
	case focused || y <= 1:
		s.reveal(y)
	case s.hidden:
		s.anchor = max(s.anchor, y)
		if s.anchor-y >= phoneSearchThreshold {
			s.reveal(y)
		}
	default:
		s.anchor = min(s.anchor, y)
		// The space above the results must have scrolled out first.
		if y >= phoneSearchHeight && y-s.anchor >= phoneSearchThreshold {
			s.anchor, s.hidden = y, true
		}
	}
}

// phoneSearchBar floats the search box over the head of the page, as the
// bars float over its foot: its field is frosted glass over the page under
// it, and the page shows in the room around it. It slides away as the page
// scrolls through results, and comes back as it scrolls up, unless the
// user edits the query.
func (s *shell) phoneSearchBar(newSearch bool) {
	state := &s.phone.search
	focus := s.searchFocused
	if focus == nil {
		focus = ui.NewSignal(false)
	}
	focused := focus.Peek()
	sc := s.pageScrolled()
	target := float32(0)
	if newSearch || strings.TrimSpace(ui.Untrack(func() string { return s.router.Query("q") })) == "" {
		state.reveal(s.pageY())
	} else if s.here.built && s.here.path == ui.Untrack(s.router.Path) {
		state.follow(min(s.pageY(), sc.MaxY()), focused)
		if state.hidden {
			target = -phoneSearchHeight
		}
	}
	slide := ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	offset := ui.NewAnimated(target, slide)
	type followKey struct {
		y, max  float32
		focused bool
	}
	ui.Watch(func() followKey {
		return followKey{sc.Y(), sc.MaxY(), focus.Get()}
	}, func(v, _ followKey) {
		state.follow(min(s.pageY(), v.max), v.focused)
		next := float32(0)
		if state.hidden {
			next = -phoneSearchHeight
		}
		offset.Set(next)
	})
	bar := ui.Row().Key("phone-search").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
		style.Height(phoneSearchHeight), style.Padding(phoneSearchPadding, phoneGutter),
	).PassThrough(true).Style(ui.LivePose(ui.AnimatedPose{Y: offset})).Hidden(func() bool {
		return offset.Get() <= -phoneSearchHeight
	}).Children(s.phoneSearchField)
	_ = bar
}

func (s *shell) phoneSearchField() {
	if ui.Untrack(s.router.Path) == "/" {
		b := s.buttonBase().Key("home-search").Style(style.Grow(1), style.Justify(style.Start), style.Padding(0, 16)).Label(locales.TopbarSearch()).OnClick(s.focusSearch)
		s.floatingPill(b, phoneSearchFieldHeight).Children(func() {
			ui.Icon(icon("search")).Style(style.FontSize(18), style.TextColor(s.lk.muted))
			ui.Text(s.lk.words(locales.TopbarSearch())).Style(style.TextColor(s.lk.muted), style.FontSize(s.lk.smallSize()), style.PaddingLeft(8), style.SingleLine(true))
		})
		return
	}
	if ui.Untrack(s.router.CanGoBack) {
		s.iconButton("search-back", "back", locales.TopbarBack(), false, 20).Style(style.Width(44), style.Height(44), style.NoShrink(true)).OnClick(s.router.Back)
	}
	s.searchField()
}
