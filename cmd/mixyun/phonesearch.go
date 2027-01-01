package main

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/mixyun/mixyun/locales"
)

const (
	phoneSearchFieldHeight = 44
	phoneSearchPadding     = 8
	phoneSearchHeight      = phoneSearchFieldHeight + 2*phoneSearchPadding
	phoneSearchThreshold   = 16
	phoneSearchHeading     = 52
)

type phoneSearchScroll struct {
	location string
	anchor   float32 // Furthest point in the direction of the last toggle.
	hidden   bool
}

func (s *phoneSearchScroll) reveal(y float32) {
	s.anchor, s.hidden = y, false
}

func (s *phoneSearchScroll) follow(y float32, focused bool, height float32) {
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
		if y >= height && y-s.anchor >= phoneSearchThreshold {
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
	height := s.phoneSearchBarHeight()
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
		state.follow(min(s.pageY(), sc.MaxY()), focused, height)
		if state.hidden {
			target = -height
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
		state.follow(min(s.pageY(), v.max), v.focused, height)
		next := float32(0)
		if state.hidden {
			next = -height
		}
		offset.Set(next)
	})
	safe := ui.Current().SafeArea()
	ui.Column().Key("phone-search").Style(
		style.Position(style.Absolute), style.Top(func() float32 { return safe.Get().Top }), style.Left(0), style.Right(0),
		style.Height(height), style.Padding(phoneSearchPadding, phoneGutter),
	).PassThrough(true).Style(ui.LivePose(ui.AnimatedPose{Y: offset})).Hidden(func() bool {
		return offset.Get() <= -height
	}).Children(s.phoneSearchContent)
}

// On the search tab the title and service selector travel with the field.
// Home keeps its single row. Returning to a query restores the same scroll.
func (s *shell) phoneSearchBarHeight() float32 {
	if ui.Untrack(s.router.Path) == "/search" {
		return phoneSearchHeight + phoneSearchHeading
	}
	return phoneSearchHeight
}

func (s *shell) phoneSearchContent() {
	if ui.Untrack(s.router.Path) == "/search" {
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(phoneSearchHeading+phoneSearchPadding), style.Background(s.lk.bg)).PassThrough(true)
		ui.Row().Style(style.Align(style.Center), style.Height(phoneSearchHeading), style.Padding(0, 0, 8), style.Gap(10)).Children(func() {
			if ui.Untrack(s.router.CanGoBack) && phoneTabs[s.phone.tab].path != "/search" {
				s.phoneHeaderButton("search-back", "back", locales.TopbarBack()).OnClick(s.router.Back)
			} else {
				s.phoneMenuTrigger()
			}
			ui.Text(locales.SearchTitle()).Style(style.FontSize(s.lk.size(1.5)), style.FontWeight(650), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
			rev := ui.NewSignal(0)
			ui.DynamicOn(func() uint64 {
				n := uint64(rev.Get())
				if s.pluginsRev != nil {
					n += s.pluginsRev.Get()
				}
				return n
			}, func(uint64) {
				s.captureSearchSources()
				scopes := s.searchScopes()
				if len(scopes) < 2 {
					return
				}
				all := s.searchScopeLabels()
				all[allScope] = locales.SearchAllServices()
				selected := s.searchScope
				if !slices.Contains(scopes, selected) {
					selected = scopes[0]
				}
				label := all[selected]
				s.phoneMenuButton("search-source", label, locales.SearchServices()+" · "+label, func(m *ui.Menu) {
					for _, scope := range scopes {
						m.Item(all[scope]).Checked(scope == selected).OnClick(func() {
							if s.searchScope != scope {
								s.searchScope = scope
								rev.Set(rev.Peek() + 1)
								s.refreshPageView()
							}
						})
					}
				}).Style(style.MaxWidth(148))
			})
		})
	}
	ui.Row().Style(style.Height(phoneSearchFieldHeight), style.Gap(10)).Children(s.phoneSearchField)
}

func (s *shell) phoneSearchField() {
	if ui.Untrack(s.router.Path) == "/" {
		s.phoneMenuTrigger()
		b := s.buttonBase().Key("home-search").Style(style.Grow(1), style.Justify(style.Start), style.Padding(0, 16)).Label(locales.TopbarSearch()).OnClick(s.focusSearch)
		s.floatingPill(b, phoneSearchFieldHeight).Children(func() {
			ui.Icon(icon("search")).Style(style.FontSize(18), style.TextColor(s.lk.muted))
			ui.Text(s.lk.words(locales.TopbarSearch())).Style(style.TextColor(s.lk.muted), style.FontSize(s.lk.smallSize()), style.PaddingLeft(8), style.SingleLine(true))
		})
		return
	}
	s.searchField()
}
