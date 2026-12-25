package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	bar := ui.Row().Key("phone-search").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(phoneSearchHeight), style.Padding(phoneSearchPadding, phoneGutter)).PassThrough(true)
	focused := s.searchBox.Focused()
	target := float32(0)
	if newSearch || strings.TrimSpace(s.router.Query("q")) == "" {
		state.reveal(s.pageY())
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		bar.Jump("slide", 0)
	} else if s.here.built && s.here.path == s.router.Path() {
		sc := s.pageScrolled()
		state.follow(min(s.pageY(), sc.MaxY), focused)
		if state.hidden {
			target = -phoneSearchHeight
		}
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	offset := bar.AnimateTo("slide", target, ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut})
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	bar.Translate(0, offset).Hidden(offset <= -phoneSearchHeight).Children(func() { s.searchField() })
}
