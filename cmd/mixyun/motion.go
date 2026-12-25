package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// pageMove is how the page coming in moves, as the router fades it in:
// from where it starts (from), in the first frame of it (starting), until
// it stops (posing).
type pageMove struct {
	leaving          bool
	fromBar          bool
	path             string // the path shown last
	from             ui.Pose
	posing, starting bool
	frames           int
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
func pageEntry(from, to string, back, rtl bool) (ui.Pose, bool) {
	first := func(p string) string { s, _, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/"); return s }
	a, b := first(from), first(to)
	deep := detailPages[b]
	switch {
	case !deep && a == b:
		return ui.Pose{}, false
	case deep && !back || detailPages[a] && back:
		x := float32(24)
		if back {
			x = -x
		}
		if rtl {
			x = -x
		}
		return ui.Pose{X: x}, true
	}
	return ui.Pose{Y: 10}, true
}

// followPage starts the page's move as the router shows another path,
// but on the window's first frame and in the themes that move nothing.
func (s *shell) followPage(c *ui.Context) {
	m := &s.move
	path := s.router.Path()

	if !s.desktopPlaying() || c.Preferences().ReduceMotion {
		m.fromBar = false
	}
	if m.fromBar {
		m.path, m.posing = path, false
		return
	}
	if path == m.path {
		return
	}
	old := m.path
	m.path = path
	if old == "" || !s.lk.moves() {
		return
	}
	m.from, m.posing = pageEntry(old, path, s.router.CanGoForward(), c.Direction() == ui.RightToLeft)
	m.starting, m.frames = m.posing, 0
}

// movePage poses el, the page shown, as its move has it.
func (s *shell) movePage(c *ui.Context, el ui.Element) {
	m := &s.move
	if !m.posing {
		return
	}
	p := ui.Pose{}
	if m.starting {
		// Posed where it starts in its first frame, it shows there at
		// once, and moves to its place from the next.
		p, m.starting = m.from, false
		c.Invalidate()
	}
	el.AnimatePose(p, s.lk.spring(true))
	if m.frames++; m.frames > 2 && !el.Transitioning() {
		m.posing = false
	}
}

// panelOpen is how far the side panel is open, from 0 to 1, row being
// the row that holds it: it opens on the theme's spring, and closes on a
// quicker curve, a press on the way turning it around. A panel there from
// the window's first frame shows open at once, as one does in the themes
// that move nothing; as a fraction of its width, it follows the window
// resizing at once.
func (s *shell) panelOpen(row ui.Element) float32 {
	target := float32(0)
	if s.panel != "" {
		target = 1
	}
	k := &s.lk
	if !k.moves() {
		return target
	}
	a := k.spring(true)
	if target == 0 {
		a = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
	}
	return row.AnimateTo("panel", target, a)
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
func stageHiddenPose(w float32) ui.Pose {
	if onPhone || w < phoneWidth {
		return ui.Pose{YPercent: 10, Scale: 0.95, Fade: 1}
	}
	return ui.Pose{Y: 20, Scale: 0.96, Fade: 1}
}

// stageTransition animates the full-screen lyrics scrim and panel in and out.
// It reports whether the transition is still moving (so the view underneath
// stays visible) and whether a closing transition has finished and should
// unmount.
func (s *shell) stageTransition(c *ui.Context, scrim, panel ui.Element, w float32) (moving, done bool) {
	hidden := stageHiddenPose(w)
	st := &s.stage
	if c.Preferences().ReduceMotion {
		if !st.open {
			*st = stageState{}
			return false, true
		}
		st.entering = 2
		return false, false
	}
	if st.open {
		p, sp := ui.Pose{}, ui.Pose{}
		if st.entering == 0 {
			p, sp = hidden, ui.Pose{Fade: 1}
			c.Invalidate()
		}
		scrim.AnimatePose(sp, stageEnterAnim)
		panel.AnimatePose(p, stageEnterAnim)
		// The pose is sampled after the build, then advances in paint-only frames.
		// Check it again after those frames so a paused song stops drawing below.
		entering := st.entering < 2 || panel.Transitioning()
		if entering {
			st.entering = min(st.entering+1, 2)
			c.After(80 * time.Millisecond)
		}
		return entering, false
	}
	// Closing: after at least one build with the exit pose committed, unmount
	// once the pose finishes settling.
	if st.closing >= 1 && !panel.Transitioning() {
		*st = stageState{}
		c.Invalidate()
		return false, true
	}
	scrim.AnimatePose(ui.Pose{Fade: 1}, stageExitAnim)
	panel.AnimatePose(hidden, stageExitAnim)
	st.closing = min(st.closing+1, 2)
	c.After(60 * time.Millisecond)
	return true, false
}

// Match only the same track so that a skip cannot carry the previous sleeve back.
type playingCoverID string

func coverFlight(id string, anim *ui.Animation) ui.ElementTransition {
	return ui.ElementTransition{Match: playingCoverID(id), Fly: true, ScaleContent: true, Animation: anim, Colors: true}
}
