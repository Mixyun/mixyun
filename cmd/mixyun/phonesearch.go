package main

import (
	"strings"
	"time"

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
func (s *shell) phoneSearchBar(c *ui.Context, newSearch bool) {
	state := &s.phone.search
	bar := ui.Row(c.Key("phone-search")).Absolute().Top(0).Left(0).Right(0).
		Height(phoneSearchHeight).Padding(phoneSearchPadding, phoneGutter).PassThrough()
	focused := s.searchBox.Focused(c)
	target := float32(0)
	if newSearch || strings.TrimSpace(s.router.Query("q")) == "" {
		state.reveal(s.pageY())
		bar.Jump("slide", 0)
	} else if s.here.built && s.here.path == s.router.Path() {
		sc := s.pageScrolled()
		state.follow(min(s.pageY(), sc.MaxY), focused)
		if state.hidden {
			target = -phoneSearchHeight
		}
	}
	offset := bar.AnimateTo("slide", target, ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut})
	bar.Translate(0, offset).Hidden(offset <= -phoneSearchHeight).Children(func() { s.phoneSearchField(c) })
}

func (s *shell) phoneSearchField(c *ui.Context) {
	// Home opens the search page on tap. Only that page owns the input,
	// so going back also dismisses the keyboard.
	if s.router.Path() == "/" {
		button := s.buttonBase(c.Key("home-search")).Grow(1).Justify(ui.Start).PaddingX(16).Label(locales.TopbarSearch())
		s.floatingPill(button, phoneSearchFieldHeight).Children(func() {
			ui.Icon(c, icon("search")).FontSize(18).TextColor(s.lk.muted)
		})
		if button.Clicked() {
			s.focusSearch()
		}
		return
	}
	if s.router.CanGoBack() && s.iconButton(c, "search-back", "back", locales.TopbarBack(), false, 20).Size(44, 44).Shrink(0).Clicked() {
		s.router.Back()
	}
	s.searchField(c)
}
