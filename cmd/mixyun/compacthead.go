package main

// The head of a playlist, an album, an artist or the liked songs, in the
// top bar once the page scrolled it away, and the rows that stay pinned
// under the top bar, as the search and the sort of the tracks: the page
// tells where they are down it, and the frame where it scrolled.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// shownPage is what the window knows of the page it shows, for the top
// bar, which builds before the page, and for the rows pinned under it.
type shownPage struct {
	// path is the page's path.
	path string
	// scroll is where the page scrolled: its scroll container keeps it,
	// and as the view builds, it holds where the frame shows the page.
	scroll *ui.ScrollState
	// content is the page's content, while the page builds, which what the
	// page measures is down from; view is how tall the page shows, as
	// laid out last.
	content ui.Element
	view    float32
	// bar is what the top bar shows of the page's head once it scrolled
	// away, nil for a page without one, and barAt how far the page
	// scrolls before it does: until the head's buttons are half under
	// the top bar. It's 0 until the head was laid out.
	bar   *barHead
	barAt float32
	// pins are the rows pinned under the top bar once the page scrolled
	// past them, by key; room is how tall the page is at least, for one
	// of them to stay pinned while what its search finds is short.
	pins map[string]*pin
	room float32
	// built is set once the page built its scroll container in the build
	// of the view, and was in the build before; fresh while the page
	// builds in the first build that shows it.
	built, was, fresh bool
}

// startPage starts a build of the view: the page shown builds again.
func (s *shell) startPage() {
	sp := &s.here
	sp.was, sp.built, sp.content = sp.built, false, ui.Element{}
}

// showPage takes the scroll container page of the page shown as it
// builds, and returns where it keeps where it scrolled. A page new to the
// window starts without a head or pins, until it was laid out.
func (s *shell) showPage(page ui.Element) *ui.ScrollState {
	sp := &s.here
	if !sp.was || sp.path != s.pagePath {
		path := s.pagePath
		loc := ui.Untrack(s.router.Location)
		sc := s.pageScrolls[loc]
		fresh := sc == nil
		if sc == nil {
			sc = ui.NewScrollState()
			s.pageScrolls[loc] = sc
		}
		*sp = shownPage{path: path, scroll: sc, pins: map[string]*pin{}, fresh: fresh}
	}
	sp.built, sp.bar, sp.room = true, nil, 0
	if h := page.Size().Peek().Height; h > 0 {
		sp.view = h
	}
	ui.AfterFrame(func() {
		if s.pagePath == sp.path && sp.built {
			if h := page.Bounds().H; h > 0 {
				sp.view = h
			}
		}
	})
	return s.pageScrolled()
}

// takeContent takes col, the content of the page shown, as it builds in
// its scroll container page. The router keeps the pages of the history
// where they scrolled: shown again, a page goes on from where its last
// frame laid it out, and a new one from its top.
func (s *shell) takeContent(page, col ui.Element) {
	sp := &s.here
	sp.content = col
	if !sp.fresh {
		return
	}
	sp.fresh = false
	if s.capScroll != nil {
		return // capture mode scrolls it
	}
	sc := sp.scroll
	if s.phone.on && s.phone.restoreScroll {
		sc.ScrollTo(0, s.phone.offsets[s.phone.tab])
		s.phone.restoreScroll = false
		return
	}
	sc.ScrollTo(0, 0)
	if b, in := page.LayoutBounds(), col.LayoutBounds(); b != (ui.Rect{}) && in != (ui.Rect{}) {
		sc.ScrollTo(0, max(b.Y-in.Y, 0))
	}
}

// pageScrolled is where the page shown scrolled: capture mode scrolls it
// itself.
func (s *shell) pageScrolled() *ui.ScrollState {
	if s.capScroll != nil {
		return s.capScroll
	}
	if s.here.scroll == nil {
		s.here.scroll = ui.NewScrollState()
	}
	return s.here.scroll
}

// pageY is how far the page shown scrolled, as the frame shows it: as far
// as the frame before laid it out for the end, which math.MaxFloat32 asks
// for.
func (s *shell) pageY() float32 {
	sc := s.pageScrolled()
	y, maxY := sc.Y(), sc.MaxY()
	if y >= math.MaxFloat32/2 {
		return maxY
	}
	return max(y, 0)
}

// downPage returns how far down the page shown e's top and bottom were, as
// the frame before laid them out, false for an element of a page that
// isn't shown, or not laid out yet.
func (s *shell) downPage(e ui.Element) (top, bottom float32, ok bool) {
	sp := &s.here
	if !sp.built || s.pagePath != sp.path {
		return 0, 0, false
	}
	b, in := e.LayoutBounds(), sp.content.LayoutBounds()
	if b == (ui.Rect{}) || in == (ui.Rect{}) {
		return 0, 0, false
	}
	return b.Y - in.Y, b.Y + b.H - in.Y, true
}

// barHead is what the top bar shows of a page's head once the page
// scrolled it away: the collection's artwork, round for an artist, or a
// glyph for what has none, its title, and the head's actions.
type barHead struct {
	title    string
	art      []media.Image
	round    bool
	glyph    *ui.SVG
	play     func()
	shuffle  func()
	download *downloadHead
	menu     func(m *ui.Menu)
}

// headed tells the top bar of the head of the page shown: row, whose
// foot holds its buttons, and what the top bar shows of it once they're
// half under the top bar. A page that isn't shown tells nothing.
func (s *shell) headed(row ui.Element, bar barHead) {
	sp := &s.here
	if !sp.built || s.pagePath != sp.path {
		return
	}
	sp.bar = &bar
	if _, bottom, ok := s.downPage(row); ok {
		sp.barAt = max(bottom-20, 1)
	}
	ui.AfterFrame(func() {
		if sp.bar != &bar {
			return
		}
		_, bottom, ok := s.downPage(row)
		if !ok {
			return
		}
		at := max(bottom-20, 1)
		diff := at - sp.barAt
		if diff < 0 {
			diff = -diff
		}
		if sp.barAt <= 0 || diff > 0.5 {
			sp.barAt = at
			if s.pageHeadRev != nil {
				s.pageHeadRev.Set(s.pageHeadRev.Peek() + 1)
			}
		}
	})
}

// shownHead is the head the top bar shows, if the page shown has one, and
// whether the page scrolled it away.
func (s *shell) shownHead() (*barHead, bool) {
	sp := &s.here
	if !sp.was || sp.path != s.router.Path() || sp.bar == nil || sp.barAt <= 0 {
		return nil, false
	}
	return sp.bar, s.pageY() >= sp.barAt
}

// barRoom is how wide the top bar's head is at least for its download
// button: narrower, the download is in its menu.
const barRoom = 300

// topBarHead takes the room of the top bar between the refresh button and the
// command palette's button. Once the page shown scrolled its head away, it
// shows the head there, small: the artwork, the title, which an ellipsis
// ends where it's long, and the head's play, shuffle and download, which
// fade in, and out as the head comes back, at once while the computer
// asks for less motion. It builds nothing while it shows nothing.
func (s *shell) barHeadFade(anim ui.Animation) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if s.pageHeadRev != nil {
			s.pageHeadRev.Get()
		}
		if s.scrollRev != nil {
			s.scrollRev.Get()
		}
		if _, away := s.shownHead(); away {
			return 1
		}
		return 0
	}, anim)
}

func (s *shell) topBarHead(fade *ui.Animated) {
	k := &s.lk
	h, _ := s.shownHead()
	if h == nil {
		// Another page's head never fades out over this one.
		return
	}
	ui.Show(func() bool {
		v := fade.Get()
		return fade.Target() > 0 || v > 0
	}, func() {
		row := ui.Row().Key("bar-head").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.AlignSelf(style.Stretch), style.Gap(4), style.Padding(0, 4, 0, 4), style.Align(style.Center), style.Overflow(style.Clip))
		row.Style(ui.LiveOpacity(fade))
		download := h.download != nil && s.anyDownloadable(h.download.tracks)
		menu := h.menu
		row.Children(func() {
			switch {
			case h.glyph != nil:
				ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true), style.Radius(k.radiusSm), style.Background(k.tile(1)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(h.glyph).Style(style.FontSize(16), style.TextColor(k.tileText))
				})
			default:
				s.cover("bar-cover", h.art, 32, h.round)
			}
			name := ui.Text(k.words(h.title)).Style(style.FontSize(k.bodySize()), style.Font(k.display), style.SingleLine(true), style.MinWidth(0), style.Margin(0, 8, 0, 6))
			k.labelWeight(name)
			if h.play != nil {
				playHead := h.play
				s.round("bar-play", "play", locales.CompactHeadPlay(h.title), true, false, 32, 16).Style(style.NoShrink(true)).OnClick(func() {
					playHead()
				})
			}
			if h.shuffle != nil {
				shuffleHead := h.shuffle
				s.iconButton("bar-shuffle", "shuffle", locales.CompactHeadShuffle(h.title), false, 18).Style(style.NoShrink(true)).OnClick(func() {
					shuffleHead()
				})
			}
			if download {
				ui.DynamicOn(func() bool { return row.Size().Get().Width >= barRoom }, func(wide bool) {
					a := s.downloadOf(h.download)
					if wide {
						s.iconButton("bar-download", "download", k.sentence(a.label), a.done, 18).Style(style.NoShrink(true)).OnClick(func() {
							a.run()
						})
					} else if menu == nil {
						m := func(m *ui.Menu) { m.Item(a.item).OnClick(func() { a.run() }) }
						s.iconButton("bar-more", "more", locales.CompactHeadMore(h.title), false, 18).Style(style.NoShrink(true)).Menu(m)
					}
				})
			}
			if menu != nil {
				s.iconButton("bar-more", "more", locales.CompactHeadMore(h.title), false, 18).Style(style.NoShrink(true)).Menu(menu)
			}
		})
	})
}

// pin is where a row that pins under the top bar sits down its page, as
// laid out last: its top and its height, and whether it was pinned.
type pin struct {
	top, h float32
	pinned bool
	rev    *ui.Signal[uint64]
}

// pinPad is the room above and below a row pinned under the top bar.
const pinPad = 12

// pinRow is a row of the page, keyed key, that stays under the top bar once
// the page scrolls past it, on the ground, over what scrolls under it, as
// the search and the sort of a playlist's tracks do. Pinned and in its
// place, it's the same element, so that the box typed in keeps the focus,
// and its room stays where it was. It returns the row, and its pin, or nil
// on a page that isn't shown, where it never pins.
func (s *shell) pinRow(key string) (ui.Element, *pin) {
	k := &s.lk
	sp := &s.here
	if !sp.built || s.pagePath != sp.path {
		return ui.Row().Key(key).Style(style.Margin(0, 0, 16)), nil
	}
	p := sp.pins[key]
	if p == nil {
		p = &pin{}
		sp.pins[key] = p
	}
	if p.rev == nil {
		p.rev = ui.NewSignal(uint64(0))
	}
	picker := func() bool {
		y := s.pageY()
		return p.h > 0 && y >= p.at()-0.5
	}
	p.pinned = picker()
	room := ui.Box().Key(key + "-room")
	room.Style(style.NoShrink(true), style.Dynamic(func() style.Attr {
		if p.rev.Get(); picker() {
			return style.Of(style.Height(p.h), style.Margin(0, 0, 16))
		}
		return style.Of(style.Height(0))
	}))
	row := ui.Row().Key(key)
	row.Style(style.Dynamic(func() style.Attr {
		if p.rev.Get(); picker() {
			return style.Of(style.Position(style.Absolute), style.Top(s.pageY()), style.Left(0), style.Right(0), style.Padding(pinPad, k.gutter), style.BorderColor(k.border), style.BorderWidth(0, 0, 1, 0))
		}
		return style.Of(style.Margin(0, 0, 16))
	}))
	s.groundOn(row)
	ui.AfterFrame(func() {
		if s.pagePath != sp.path || sp.pins[key] != p {
			return
		}
		switch {
		case picker():
			if top, _, ok := s.downPage(room); ok {
				p.top = top
			}
		default:
			if top, bottom, ok := s.downPage(row); ok && bottom-top > 0 {
				if top != p.top || bottom-top != p.h {
					p.top, p.h = top, bottom-top
					p.rev.Set(p.rev.Peek() + 1)
				}
			}
		}
		p.pinned = picker()
	})
	return row, p
}

// at is how far the page scrolls for p's row to pin under the top bar,
// where it shows as in its place.
func (p *pin) at() float32 { return max(p.top-pinPad, 0) }
