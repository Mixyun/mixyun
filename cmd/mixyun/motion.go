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
	m := &s.move
	if !m.posing {
		return
	}
	m.posing = false
	from := m.from
	el.Style(style.Pose(from), ui.Animate(&ui.Transition{Animation: s.lk.spring(true), Pose: true}))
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
