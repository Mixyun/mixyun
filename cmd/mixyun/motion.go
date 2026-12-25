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
	path             string // the path shown last
	from             style.Transform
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
	path := s.router.Path()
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
func (s *shell) movePage(el ui.Element) {
	c := ui.Current()
	m := &s.move
	if !m.posing {
		return
	}
	p := style.Transform{}
	if m.starting {
		// Posed where it starts in its first frame, it shows there at
		// once, and moves to its place from the next.
		p, m.starting = m.from, false
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	el.AnimatePose(p, s.lk.spring(true))
	// TODO(mygo 1.0): .Transitioning() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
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
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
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
func stageHiddenPose(w float32) style.Transform {
	if onPhone || w < phoneWidth {
		// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
		return style.Transform{YPercent: 10, Scale: 0.95}
	}
	// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
	return style.Transform{Y: 20, Scale: 0.96}
}

// stageTransition animates the full-screen lyrics scrim and panel in and out.
// It reports whether the transition is still moving (so the view underneath
// stays visible) and whether a closing transition has finished and should
// unmount.
func (s *shell) stageTransition(scrim, panel ui.Element, w float32) (moving, done bool) {
	c := ui.Current()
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
		p, sp := style.Transform{}, style.Transform{}
		if st.entering == 0 {
			// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
			p, sp = hidden, style.Transform{}
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		scrim.AnimatePose(sp, stageEnterAnim)
		panel.AnimatePose(p, stageEnterAnim)
		// The pose is sampled after the build, then advances in paint-only frames.
		// Check it again after those frames so a paused song stops drawing below.
		// TODO(mygo 1.0): .Transitioning() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
		entering := st.entering < 2 || panel.Transitioning()
		if entering {
			st.entering = min(st.entering+1, 2)
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(80 * time.Millisecond)
		}
		return entering, false
	}
	// Closing: after at least one build with the exit pose committed, unmount
	// once the pose finishes settling.
	// TODO(mygo 1.0): .Transitioning() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
	if st.closing >= 1 && !panel.Transitioning() {
		*st = stageState{}
		c.Invalidate()
		return false, true
	}
	// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
	scrim.AnimatePose(style.Transform{}, stageExitAnim)
	panel.AnimatePose(hidden, stageExitAnim)
	st.closing = min(st.closing+1, 2)
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(60 * time.Millisecond)
	return true, false
}
