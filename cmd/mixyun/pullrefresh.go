package main

// Pull to refresh: the page shown, pulled down past its top by a touchpad,
// a touchscreen or a mouse wheel turned up there, refreshes as Refresh
// this page does once let go past pullFar (refresh.go).
//
// MyGo tells a touchpad's scrolling, which goes by pixels (Precise), from a
// wheel's notches, and on macOS the momentum that goes on once the fingers
// left (Momentum). Windows and Linux send their momentum, where there is
// some, as any other scrolling. So a pull starts only on a page at rest at
// its top: scrolling that came up to the top, a fling's momentum among
// it, goes on to its gesture's end without pulling. A gesture ends once no
// scrolling came for pullRest, which lets go of its pull; or as the
// fingers leave, which macOS and Linux tell with an event that scrolls
// nothing, and macOS with the momentum that starts.

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

const (
	// pullFar is how far a pull goes, in DIPs, for letting go to refresh
	// the page.
	pullFar = 120
	// pullNotch is how far a notch of a mouse wheel pulls, however far it
	// scrolls: three in a row go far enough, one never does.
	pullNotch = 40
	// pullRest is how long scrolling stops for its gesture to end.
	pullRest = 250 * time.Millisecond
	// pullBar is how tall the strip above the page opens at pullFar, and
	// pullStretch how much taller it opens past it, at most.
	pullBar, pullStretch = 56, 16
)

// pullState is a pull of the page shown, and the gesture it's of.
type pullState struct {
	// by is how far the page at is pulled, 0 while it isn't, and was how
	// far it was in the last frame it was, which the strip shows as it
	// closes: 0 for a pull that went back without refreshing.
	by, was float32
	// byS and wasS publish by/was to the retained pull strip.
	byS, wasS *ui.Signal[float32]
	at        string
	// last is when the gesture's last scrolling came, and momentum whether
	// it was momentum.
	last     time.Time
	momentum bool
	// held is set once the gesture can pull no more, until it ends: it
	// scrolled the page, sideways, or what is inside the page, it's
	// momentum, its pull was let go, or the page had nothing to refresh.
	held bool
	// inside is set by a scroller inside the page, as the lyrics, for the
	// scrolling over it, which the page takes next (scrollsInside).
	inside bool
	// touch is a phone's pull, which MyGo draws (touchPull).
	touch *ui.Signal[bool]
	// restCancel cancels the pending rest timer of the current pull.
	restCancel func()
	// shown is how tall the strip opened in the frame before.
	shown float32
}

func (p *pullState) ensure() {
	if p.byS == nil {
		p.byS = ui.NewSignal(p.by)
		p.wasS = ui.NewSignal(p.was)
	}
	if p.touch == nil {
		p.touch = ui.NewSignal(false)
	}
}

func (p *pullState) setBy(v float32) {
	p.by = v
	if v > 0 {
		p.was = v
		if p.wasS != nil {
			p.wasS.Set(v)
		}
	}
	if p.byS != nil {
		p.byS.Set(v)
	}
}

func (p *pullState) setWas(v float32) {
	p.was = v
	if p.wasS != nil {
		p.wasS.Set(v)
	}
}

// take takes ev, scrolling over the page at at, at rest at its top or
// not, which can't refresh while off, and reports whether it took ev, which
// the page doesn't scroll by, and whether letting go refreshes the page.
func (p *pullState) take(ev ui.ScrollEvent, at time.Time, top, off bool) (taken, refresh bool) {
	inside := p.inside
	p.inside = false
	if p.by > 0 && at.Sub(p.last) >= pullRest {
		// Its gesture ended before the frame after came.
		refresh = p.letGo()
	}
	if ev.DX == 0 && ev.DY == 0 {
		// The fingers left the touchpad.
		if p.by > 0 {
			refresh, taken = p.letGo(), true
		}
		return taken, refresh && !off
	}
	if at.Sub(p.last) >= pullRest || p.momentum && !ev.Momentum {
		// A gesture starts, as the fingers come back on macOS.
		p.held = false
	}
	p.last, p.momentum = at, ev.Momentum
	pulled := p.by > 0
	switch {
	case ev.Momentum && pulled:
		// The fingers left the touchpad, with a fling.
		refresh, taken = p.letGo(), true
	case ev.Momentum, inside, off, ev.Mods != 0, !pulled && abs32(ev.DX) > abs32(ev.DY):
		// No pull, as Shift+wheel scrolls sideways; one before goes back
		// without refreshing.
		p.setBy(0)
		p.setWas(0)
		p.held = true
	case pulled:
		// Scrolled down, a pull goes back first.
		p.setBy(max(0, p.by+pullOf(ev)))
		taken = true
	case ev.DY < 0 && top && !p.held:
		p.setBy(pullOf(ev))
		taken = true
	default:
		// It scrolls the page.
		p.held = true
	}
	return taken, refresh && !off
}

// rest lets go of a pull no scrolling came for since pullRest, by now, and
// reports whether it refreshes the page.
func (p *pullState) rest(now time.Time) bool {
	return p.by > 0 && now.Sub(p.last) >= pullRest && p.letGo()
}

// letGo lets go of the pull, which its gesture pulls no more, and reports
// whether it went far enough to refresh the page.
func (p *pullState) letGo() bool {
	far := p.by >= pullFar
	p.setBy(0)
	p.held = true
	return far
}

// pullOf is how far ev pulls the page, back as it scrolls down: a
// touchpad's or a touchscreen's distance, a wheel's notch pullNotch.
func pullOf(ev ui.ScrollEvent) float32 {
	switch {
	case ev.Precise:
		return -ev.DY
	case ev.DY < 0:
		return pullNotch
	case ev.DY > 0:
		return -pullNotch
	}
	return 0
}

func abs32(v float32) float32 { return max(v, -v) }

// pullHeight is how tall the strip opens for a pull of by: in step with
// it to pullBar at pullFar, then less and less, to pullStretch more.
func pullHeight(by float32) float32 {
	if by <= pullFar {
		return by * pullBar / pullFar
	}
	over := by - pullFar
	return pullBar + pullStretch*over/(over+pullFar)
}

// touchPull lets a finger pull the page shown past its top to refresh it,
// on a phone or a tablet, with the system's own indicator (#891), which
// spins until what the page asked again for came.
func (s *shell) touchPull(page ui.Element) {
	s.pullAt()
	page.OnScroll(s.phoneScroll)
	pull := &s.pull
	pull.ensure()
	r := pull.touch
	sc := s.pageScrolled()
	firstScroll := true
	ui.Watch(func() float32 { return sc.Y() }, func(y, prev float32) {
		if firstScroll {
			firstScroll = false
			if y > 0 {
				pull.held = true
			}
			return
		}
		if y != prev && (y > 0 || prev > 0) {
			pull.held = true
			pull.last = ui.Current().Now()
		}
	})
	if s.refreshRev != nil {
		ui.Watch(s.refreshRev.Get, func(_, _ uint64) {
			if r.Peek() && !s.refreshing() {
				r.Set(false)
			}
		})
	}
	pullToRefresh(page, r, func() {
		if !pull.held && s.pageY() == 0 && !s.nothingToRefresh() && !s.refreshing() {
			s.refreshPage()
		} else {
			r.Set(false)
		}
		pull.last = time.Time{}
		pull.held = false
	})
	if r.Peek() && !s.refreshing() {
		ui.AfterFrame(func() {
			if r.Peek() && !s.refreshing() {
				r.Set(false)
			}
		})
	}
}

func (s *shell) phoneScroll(event ui.ScrollEvent) bool {
	now := ui.Current().Now()
	pull := &s.pull
	if pull.last.IsZero() || now.Sub(pull.last) >= pullRest || pull.momentum && !event.Momentum {
		pull.held = false
	}
	pull.last, pull.momentum = now, event.Momentum
	pull.held = pull.held || pull.inside || event.Momentum || s.pageY() > 0 || s.pageScrolled().Scrolling()
	pull.inside = false
	return false
}

// pullToRefresh is MyGo's pull to refresh of page. Tests may replace it to
// drive pulls without platform overscroll.
var pullToRefresh = func(page ui.Element, refreshing *ui.Signal[bool], fn func()) {
	page.PullToRefresh(refreshing, fn)
}

// pullInput is the input handler of the page shown: the scrolling over it
// may pull it. What a pull takes, the page doesn't scroll by, which it
// couldn't anyway, at its top.
func (s *shell) pullInput(ev ui.ScrollEvent) bool {
	p := &s.pull
	s.pullAt()
	sc := s.pageScrolled()
	inside := p.inside
	taken, refresh := p.take(ev, ui.Current().Now(), sc.Y() <= 0 && !sc.Scrolling(), s.nothingToRefresh() || s.refreshing())
	if refresh {
		s.refreshPage()
	}
	if taken || inside || ev.Mods != 0 || ev.DY == 0 || abs32(ev.DX) >= abs32(ev.DY) {
		return taken
	}
	if s.pagePath == "/library/liked" || strings.HasPrefix(s.pagePath, "/playlist/") {
		return scrollPlaylist(sc, ev)
	}
	return false
}

// Accumulate notches that arrive before the previous glide finishes. A
// reversal starts at the displayed position so it takes effect immediately.
func scrollPlaylist(sc *ui.ScrollState, ev ui.ScrollEvent) bool {
	y := sc.Y()
	dy := 2 * ev.DY
	if ev.Precise {
		dy = 1.5 * ev.DY
	}
	if _, target, ok := sc.Target(); ok && (target-y)*dy > 0 && target <= sc.MaxY() {
		y = target
	}
	to := min(max(y+dy, 0), sc.MaxY())
	if to == y && y == sc.Y() {
		return false
	}
	if ev.Precise || ui.Current().Preferences().ReduceMotion {
		sc.ScrollTo(sc.X(), to)
	} else {
		sc.ScrollTo(sc.X(), to, ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut})
	}
	return true
}

// scrollsInside is the input handler of a scroller inside a page, as the
// lyrics of the now playing page: the scrolling over it goes on to the
// page's handler, and never pulls the page.
func (s *shell) scrollsInside(ev ui.ScrollEvent) bool {
	s.pull.inside = true
	return false
}

// pullAt drops a pull of a page the window no longer shows.
func (s *shell) pullAt() {
	p := &s.pull
	if loc := s.router.Location(); p.at != loc {
		p.setBy(0)
		p.setWas(0)
		p.shown, p.at = 0, loc
		p.held, p.inside, p.momentum, p.last = false, false, false, time.Time{}
	}
}

// pullStrip is the strip above the page shown that a pull opens, as far as
// pullHeight says, and lets go of a pull no scrolling came for since
// pullRest, which refreshes the page past pullFar. It shows a ring that
// fills as the pull goes and an arrow that turns with it, and past pullFar
// the ring filled with the accent. Let go, it closes on a spring, saying
// the page refreshes when it does. While the computer asks for less
// motion, it opens whole and closes at once, and its arrow stays still.
// It builds nothing while it's closed.
func (s *shell) pullStrip() {
	c := ui.Current()
	p := &s.pull
	p.ensure()
	s.pullAt()
	p.inside = false
	if p.rest(c.Now()) && !s.nothingToRefresh() && !s.refreshing() {
		s.refreshPage()
	}
	if p.by > 0 {
		p.setWas(p.by)
	}
	ui.Watch(p.byS.Get, func(by, _ float32) {
		if p.restCancel != nil {
			p.restCancel()
			p.restCancel = nil
		}
		if by <= 0 {
			return
		}
		p.restCancel = c.After(pullRest, func() {
			p.restCancel = nil
			if p.rest(ui.Current().Now()) && !s.nothingToRefresh() && !s.refreshing() {
				s.refreshPage()
			}
		})
	})
	ui.OnCleanup(func() {
		if p.restCancel != nil {
			p.restCancel()
			p.restCancel = nil
		}
	})
	k := &s.lk
	still := ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
	open := ui.NewAnimated(0, k.spring(true))
	ui.Watch(p.byS.Get, func(by, _ float32) {
		if by > 0 {
			if ui.Current().Preferences().ReduceMotion {
				open.Jump(pullBar)
			} else {
				open.Jump(pullHeight(by))
			}
		} else {
			open.Set(0)
		}
	})
	height := ui.NewMemo(func() float32 {
		h := open.Get()
		if h < 0.5 {
			return 0
		}
		return h
	})
	ui.Watch(height.Get, func(h, _ float32) { p.shown = h })
	by := p.byS
	was := p.wasS
	far := ui.NewMemo(func() bool { return was.Get() >= pullFar })
	gone := ui.NewMemo(func() float32 { return min(was.Get()/pullFar, 1) })
	ui.Show(func() bool { return by.Get() > 0 || height.Get() > 0 }, func() {
		strip := ui.Column().Key("pull-strip").Style(
			style.NoShrink(true), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center),
			style.Height(height), ui.LiveOpacity(func() float32 { return min(1, height.Get()/(pullBar*0.75)) }),
		)
		strip.Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				var badge ui.Element
				badge = ui.Box().Style(
					style.Width(28), style.Height(28), style.NoShrink(true), style.Radius(14), style.Align(style.Center), style.Justify(style.Center),
					style.Dynamic(func() style.Attr {
						if far.Get() {
							return style.Background(k.accent)
						}
						return style.Attr{}
					}),
				).Draw(func(pt *ui.Painter, r ui.Rect) {
					if far.Peek() {
						return
					}
					pullRing(pt, r, gone.Peek(), k.border, k.accent)
				})
				ui.Watch(gone.Get, func(_, _ float32) { badge.Repaint() })
				badge.Children(func() {
					ui.Icon(icon("refresh")).Style(
						style.FontSize(16),
						style.Dynamic(func() style.Attr {
							if far.Get() {
								return style.Of(style.TextColor(k.accentText), style.Rotate(gone.Get()*270))
							}
							if !still {
								return style.Rotate(gone.Get() * 270)
							}
							return style.Attr{}
						}),
					)
				})
				ui.Text(func() string {
					switch {
					case far.Get() && by.Get() > 0:
						return k.sentence(locales.PullRefreshRelease())
					case far.Get():
						return k.sentence(locales.PullRefreshRefreshing())
					}
					return k.sentence(locales.PullRefreshPull())
				}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		})
	})
}

// pullRing paints the ring of a pull in r: its track, and from the top
// round to gone of it, the part filled.
func pullRing(p *ui.Painter, r ui.Rect, gone float32, track, fill style.Color) {
	const width = 2
	cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, min(r.W, r.H)/2-width/2
	var ring ui.Path
	p.StrokePath(ring.Circle(cx, cy, rad), width, track)
	if gone <= 0 {
		return
	}
	// Round from the top, as a clock's hand.
	const k = 0.5522847498
	ring.Reset().MoveTo(cx, cy-rad).
		CubeTo(cx+rad*k, cy-rad, cx+rad, cy-rad*k, cx+rad, cy).
		CubeTo(cx+rad, cy+rad*k, cx+rad*k, cy+rad, cx, cy+rad).
		CubeTo(cx-rad*k, cy+rad, cx-rad, cy+rad*k, cx-rad, cy).
		CubeTo(cx-rad, cy-rad*k, cx-rad*k, cy-rad, cx, cy-rad).
		Trim(0, gone)
	p.StrokePath(&ring, width, fill)
}
