package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pageMove is how the page coming in moves, as the router fades it in:
// from where it starts (from), in the first frame of it (starting), until
// it stops (posing).
type pageMove struct {
	leaving          bool
	fromBar          bool
	path             string // the path shown last
	phoneTab         int
	from             style.Transform
	posing, starting bool
	frames           int
	// coverAnim reveals the playback surface and lyrics on entry to
	// Now Playing from the player bar; moveRev wakes bindings that follow
	// fromBar and leaving.
	coverAnim   *ui.Animated
	bar         ui.Element
	origin      ui.Rect
	flight      uint64
	library     string // location the bar expanded from, until the user leaves the player
	coverScale  *ui.Animated
	coverArmed  bool
	moveRev     *ui.Signal[int]
	leaveCancel func()
}

// Playback changes rebuild the window content. Keep the spring above that
// subtree so a remounted sleeve picks up its current scale and velocity.
func (s *shell) followCoverScale() {
	c := ui.Current()
	m := s.playback
	ui.Watch(func() string {
		if s.router.Path() != "/now-playing" || len(m.Track.Get().Track.Artwork) == 0 {
			return ""
		}
		return m.Current.Get().UID
	}, func(uid, _ string) {
		s.move.coverScale = nil
		if uid == "" {
			return
		}
		s.move.coverScale = ui.Spring(func() float32 {
			if c.Preferences().ReduceMotion {
				return 1
			}
			if m.Playing.Get() && !m.Loading.Get() && !m.Buffering.Get() && !m.Waiting.Get() {
				return 1
			}
			return 0.94
		}, ui.SpringOptions{Duration: motionSlow})
	})
}

// markMove wakes the bindings that follow the page's move to or from Now Playing.
func (s *shell) markMove() {
	if s.move.moveRev != nil {
		s.move.moveRev.Set(s.move.moveRev.Peek() + 1)
	}
}

func (s *shell) setFromBar(on bool) {
	if s.move.fromBar != on {
		s.move.fromBar = on
		s.markMove()
	}
}

func (s *shell) setLeaving(on bool) {
	if s.move.leaving != on {
		s.move.leaving = on
		s.markMove()
	}
}

// detailPages are the first parts of the paths of pages one level deeper
// than those the sidebar chooses: they slide in, the others rise.
var detailPages = map[string]bool{"album": true, "artist": true, "playlist": true, "podcast": true, "mood": true, "remote": true}

// pageEntry is where the page at path to starts, coming from the page at
// from: across from the side it sits on going deeper, and back from the
// other, or up a few DIPs from below, between pages of the sidebar. Pages
// of the same part of the app, as the tabs of the library, don't move.
//
// shortcut: back is read from the history having pages ahead, so Forward
// to a page with more ahead slides as back does, until the router says
// which way it went.
func pageEntry(from, to string, back, rtl bool) (style.Transform, bool) {
	first := func(p string) string { s, _, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/"); return s }
	a, b := first(from), first(to)
	deep := detailPages[b]
	switch {
	case !deep && a == b:
		return style.Transform{}, false
	case deep && !back || detailPages[a] && back:
		x := float32(24)
		if back {
			x = -x
		}
		if rtl {
			x = -x
		}
		return style.Transform{X: x}, true
	}
	return style.Transform{Y: 10}, true
}

// followPage starts the page's move as the router shows another path,
// but on the window's first frame and in the themes that move nothing.
func (s *shell) followPage() {
	c := ui.Current()
	m := &s.move
	path := ui.Untrack(s.router.Path)

	if !s.desktopPlaying() || ui.Untrack(func() bool { return c.Preferences().ReduceMotion }) || s.phone.on {
		s.setFromBar(false)
	}
	if m.fromBar {
		if m.leaveCancel != nil {
			m.leaveCancel()
			m.leaveCancel = nil
		}
		// The player owns this transition; skip the ordinary page slide.
		s.setLeaving(false)
		m.path, m.posing = path, false
		return
	}
	if s.phone.on {
		m.library = ""
		m.coverArmed = false
		// A restored tab may already be several levels deep. Enter from the
		// tab's direction, independent of the history saved inside that tab.
		old, tab := m.path, m.phoneTab
		m.path, m.phoneTab, m.posing = path, s.phone.tab, false
		switchedCategory := libraryCategory(old) && libraryCategory(path) && !ui.Untrack(s.router.CanGoBack)
		if old == "" || ui.Untrack(func() bool { return c.Preferences().ReduceMotion }) ||
			tab == m.phoneTab && (old == path || switchedCategory) {
			return
		}
		dx := float32(22)
		if tab != m.phoneTab {
			dx = 12
			if tab > m.phoneTab {
				dx = -dx
			}
		} else if ui.Untrack(s.router.CanGoForward) {
			dx = -dx
		}
		if ui.Untrack(c.Direction) == ui.RightToLeft {
			dx = -dx
		}
		m.from, m.posing = style.Transform{X: dx}, true
		return
	}
	if path == m.path {
		return
	}
	old := m.path
	m.path = path
	if path == "/now-playing" {
		s.setLeaving(false)
		if m.leaveCancel != nil {
			m.leaveCancel()
			m.leaveCancel = nil
		}
	}
	if old == "/now-playing" && path != "/now-playing" && !s.phone.on && !ui.Untrack(func() bool { return c.Preferences().ReduceMotion }) {
		s.setLeaving(true)
		if m.leaveCancel != nil {
			m.leaveCancel()
		}
		m.leaveCancel = c.After(stageExitAnim.Spring.SettleTime(), func() {
			m.leaveCancel = nil
			s.setLeaving(false)
		})
	}
	if old == "/now-playing" && m.library != "" {
		return
	}
	if old == "" || !s.lk.moves() {
		return
	}
	m.from, m.posing = pageEntry(old, path, ui.Untrack(s.router.CanGoForward), ui.Untrack(c.Direction) == ui.RightToLeft)
	m.starting, m.frames = m.posing, 0
}

// movePage poses el, the page shown, as its move has it.
func (s *shell) movePage(el ui.Element) {
	m := &s.move
	if !m.posing {
		return
	}
	m.posing = false
	from := m.from
	anim := s.lk.spring(true)
	if s.phone.on {
		anim = ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond}}
	}
	el.Style(style.Pose(from), ui.Animate(&ui.Transition{Animation: anim, Pose: true}))
	ui.AfterFrame(func() { el.Style(style.Pose(style.Transform{})) })
}

func (s *shell) panelOpenSignal() *ui.Signal[bool] {
	if s.panelOpenSig == nil {
		s.panelOpenSig = ui.NewSignal(s.panel != "")
	}
	return s.panelOpenSig
}

var (
	// stageEnterAnim brings the full-screen lyrics in with a smooth,
	// critically damped spring (no edge-clipping overshoot).
	stageEnterAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond}}
	// stageExitAnim dismisses the full-screen lyrics slightly faster than they
	// enter, preserving momentum if interrupted mid-flight.
	stageExitAnim = ui.Animation{Spring: ui.SpringOptions{Duration: motionBase}}
)

// stageHiddenPose is where the full-screen lyrics start as they enter and
// return as they close.
func stageHiddenPose(w float32) style.Transform {
	if onPhone || w < phoneWidth {
		return style.Transform{YPercent: 10, Scale: 0.95}
	}
	return style.Transform{Y: 20, Scale: 0.96}
}

// Match individual controls across the route change. The deck has a
// different control order, so scaling the entire bar would stretch its
// text and icons and put the seek bar on the wrong side of the buttons.
type playerPart struct {
	track, part string
	flight      uint64
}

func (s *shell) playerFlight(part string, deck bool) style.Attr {
	if s.phone.on || s.playback == nil {
		return style.Attr{}
	}
	item := s.playback.Current.Peek()
	if !item.Present {
		return style.Attr{}
	}
	anim := stageExitAnim
	if deck {
		anim = stageEnterAnim
	}
	match := ui.Animate(&ui.Transition{Match: playerPart{item.UID, part, s.move.flight},
		Fly: true, ScaleContent: part != "credits", Animation: anim, Pose: true})
	// The seek line crosses the transport as their order swaps. Fade it
	// through the crossing and keep the title clear of the growing cover.
	progress := s.move.coverAnim
	if progress != nil && (s.move.library != "" || s.move.leaving) {
		switch part {
		case "seek":
			return style.Of(match, ui.LiveOpacity(func() float32 {
				p := progress.Get()
				return clamp01f(max(1-6*p, (p-0.78)/0.19))
			}))
		case "credits":
			return style.Of(match, ui.LiveOpacity(func() float32 {
				p := progress.Get()
				if !deck {
					return clamp01f(1 - 12*p)
				}
				return clamp01f((p - 0.45) / 0.28)
			}), ui.LivePose(func() style.Transform {
				p := progress.Get()
				return style.Transform{Y: 78 * p * (1 - p)}
			}))
		}
	}
	return match
}

// Times and deck-only controls appear once the shared buttons clear them.
func (s *shell) deckFade() style.Attr {
	if s.move.library == "" {
		return style.Attr{}
	}
	progress := s.move.coverAnim
	return ui.LiveOpacity(func() float32 { return clamp01f((progress.Get() - 0.82) / 0.18) })
}

// Reveal the final-size backdrop from the player rectangle. Clipping at
// paint time keeps the lyrics measure and artwork resolution constant.
func playerInset(r ui.Rect, size ui.Size, radius, remaining float32) style.Inset {
	return style.Inset{Top: r.Y * remaining, Left: r.X * remaining,
		Right: max(0, size.Width-r.X-r.W) * remaining, Bottom: max(0, size.Height-r.Y-r.H) * remaining,
		Radius: radius * remaining}
}
