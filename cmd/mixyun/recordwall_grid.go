package main

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/locales"
)

const (
	wallGap     = 6
	wallMinStep = 104
	wallMaxStep = 360
)

type wallCamera struct{ x, y, step float32 }
type wallCell struct{ col, row int }

func (v wallCamera) cell(x, y float32) wallCell {
	return wallCell{int(math.Floor(float64((v.x + x) / v.step))), int(math.Floor(float64((v.y + y) / v.step)))}
}

func (v wallCamera) box(c wallCell) ui.Rect {
	return ui.Rect{
		X: float32(c.col)*v.step - v.x + wallGap/2,
		Y: float32(c.row)*v.step - v.y + wallGap/2,
		W: v.step - wallGap, H: v.step - wallGap,
	}
}

func (v *wallCamera) zoom(step, x, y float32) {
	step = min(max(step, wallMinStep), wallMaxStep)
	ratio := step / v.step
	v.x, v.y, v.step = (v.x+x)*ratio-x, (v.y+y)*ratio-y, step
}

// The same integer lattice maps clicks and artwork, including to the left
// and above the origin. A short collection should not repeat in columns.
func (c wallCell) index(stride, n int) int {
	i := (c.col + c.row*stride) % n
	if i < 0 {
		i += n
	}
	return i
}

type wallGridView struct {
	camera   *wallCamera
	view     *ui.Signal[wallCamera]
	glide    *ui.FrameLoop
	records  []wallRecord
	stride   int
	plot     ui.Element
	covers   map[int]*ui.Bitmap
	hover    wallCell
	over     bool
	selected *ui.Signal[*wallRecord]
	lift     *ui.Animated
}

func (g *wallGridView) at(c wallCell) int { return c.index(g.stride, len(g.records)) }

func (g *wallGridView) choose(c wallCell, over bool) {
	if g.over == over && g.hover == c {
		return
	}
	g.hover, g.over = c, over
	g.lift.Jump(0)
	if over {
		g.lift.Set(1)
	}
	g.plot.Repaint()
}

func (g *wallGridView) update() {
	g.view.Set(*g.camera)
	g.plot.Repaint()
}

func (g *wallGridView) center(c wallCell) {
	g.glide.Stop()
	r := g.plot.LayoutBounds()
	v := g.camera
	v.x = (float32(c.col)+0.5)*v.step - r.W/2
	v.y = (float32(c.row)+0.5)*v.step - r.H/2
	g.choose(c, true)
	g.update()
}

// A vertical swipe should eventually reach every record even if the
// viewport is just one tile wide. Choose a stride coprime to the count.
func wallStride(n int) int {
	stride := min(max(8, int(math.Ceil(math.Sqrt(float64(n))))), n/2)
	for ; stride > 1; stride-- {
		a, b := n, stride
		for b != 0 {
			a, b = b, a%b
		}
		if a == 1 {
			return stride
		}
	}
	return 1
}

func (s *shell) wallGrid(records []wallRecord, notices []wallNotice) {
	v := &s.wall.camera
	stride := wallStride(len(records))
	plot := ui.Box().Style(style.Position(style.Absolute), style.Insets(0), style.Cursor(style.CursorPointer)).Focusable().Label(locales.RailRecordWall())
	g := &wallGridView{
		camera: v, view: ui.NewSignal(*v), plot: plot, records: records, stride: stride,
		covers: make(map[int]*ui.Bitmap), lift: ui.NewAnimated(0, s.lk.spring(true)),
		selected: ui.NewSignal((*wallRecord)(nil)),
	}
	ui.DynamicOn(g.selected.Get, s.wallTracks)
	// Retain subscriptions for visible covers across pans. Each distinct
	// record owns one reference even when the wall repeats in the viewport.
	type request struct{ index, px int }
	type region struct {
		first, last wallCell
		px          int
	}
	area := ui.NewMemo(func() region {
		cam, size := g.view.Get(), plot.Size().Get()
		if size.Width == 0 || size.Height == 0 {
			return region{}
		}
		return region{cam.cell(0, 0), cam.cell(size.Width, size.Height), bucket(s.artPixels(cam.step - wallGap))}
	})
	visible := func() []request {
		a := area.Get()
		if a.px == 0 {
			return nil
		}
		first, last := a.first, a.last
		seen := make(map[int]bool)
		var requests []request
		px := a.px
		for y := first.row; y <= last.row; y++ {
			for x := first.col; x <= last.col; x++ {
				i := g.at(wallCell{x, y})
				if !seen[i] && len(records[i].art) > 0 {
					seen[i] = true
					requests = append(requests, request{i, px})
				}
			}
		}
		return requests
	}
	ui.For(visible, func(r request) int { return r.index }, func(r request) {
		url := artworkURL(records[r.index].art, r.px)
		ui.Effect(func() {
			g.covers[r.index] = s.art.watch(url, r.px)
			plot.Repaint()
			ui.OnCleanup(func() { delete(g.covers, r.index) })
		})
	})
	ui.Effect(func() {
		g.lift.Get()
		s.playback.Current.Get()
		s.playback.Playing.Get()
		s.playback.Track.Get()
		plot.Repaint()
	})
	plot.Draw(func(p *ui.Painter, r ui.Rect) { s.paintWall(p, r, g) })
	g.bind(s)
	s.wallTools(g, notices)
}

func (g *wallGridView) bind(s *shell) {
	plot, v := g.plot, g.camera
	c := ui.Current()
	var down, last, velocity ui.Point
	var moved time.Time
	var held, dragging, double bool
	var cancelClick func()
	stopClick := func() {
		if cancelClick != nil {
			cancelClick()
			cancelClick = nil
		}
	}
	ui.OnCleanup(stopClick)
	g.glide = ui.OnFrame(func(f ui.Frame) bool {
		if !s.lk.moves() || c.Preferences().ReduceMotion || s.router.Path() != "/wall" {
			return false
		}
		dt := min(0.05, f.Delta.Seconds())
		decay := float32(math.Exp(-6 * dt))
		v.x -= velocity.X * (1 - decay) / 6
		v.y -= velocity.Y * (1 - decay) / 6
		velocity.X *= decay
		velocity.Y *= decay
		g.update()
		return velocity.X*velocity.X+velocity.Y*velocity.Y > 64
	})
	g.glide.Stop()
	plot.OnScroll(func(ev ui.ScrollEvent) bool {
		g.glide.Stop()
		stopClick()
		dx, dy := ev.Distance()
		if ev.Mods&(ui.Ctrl|ui.Super) != 0 {
			v.zoom(v.step*float32(math.Exp(float64(-dy)/360)), ev.X, ev.Y)
		} else {
			if ev.Mods&ui.Shift != 0 && dx == 0 {
				dx, dy = dy, 0
			}
			v.x += dx
			v.y += dy
		}
		g.choose(wallCell{}, false)
		g.update()
		return true
	})
	plot.OnHover(func(over bool) {
		if !over && !plot.FocusVisible() {
			g.choose(wallCell{}, false)
		}
	})
	plot.OnPointerMove(func(x, y float32) {
		if !held && !g.glide.Running() {
			cell := v.cell(x, y)
			g.choose(cell, v.box(cell).Contains(ui.Point{X: x, Y: y}))
		}
	})
	var pressed wallCell
	plot.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		pos := ui.Point{X: ev.X, Y: ev.Y}
		switch ev.Kind {
		case ui.PointerPress:
			g.glide.Stop()
			down, last, moved = pos, pos, c.Now()
			cell := v.cell(ev.X, ev.Y)
			double = cancelClick != nil && cell == pressed && ev.Clicks >= 2
			stopClick()
			pressed = cell
			g.choose(cell, v.box(cell).Contains(pos))
			held, dragging = true, false
			velocity = ui.Point{}
		case ui.PointerMove:
			if !held {
				return
			}
			if !dragging && math.Hypot(float64(pos.X-down.X), float64(pos.Y-down.Y)) < 5 {
				return
			}
			dragging = true
			stopClick()
			g.choose(wallCell{}, false)
			dx, dy := pos.X-last.X, pos.Y-last.Y
			dt := max(float32(c.Now().Sub(moved).Seconds()), 1.0/120)
			velocity = ui.Point{X: max(-3000, min(3000, dx/dt)), Y: max(-3000, min(3000, dy/dt))}
			last, moved = pos, c.Now()
			v.x -= dx
			v.y -= dy
			g.update()
		case ui.PointerCancel:
			held = false
			stopClick()
		case ui.PointerRelease:
			if !held {
				return
			}
			held = false
			if dragging {
				if c.Now().Sub(moved) < 80*time.Millisecond {
					g.glide.Start()
				}
				return
			}
			box := v.box(pressed)
			if !box.Contains(pos) || !box.Contains(down) {
				return
			}
			r := g.records[g.at(pressed)]
			onPlay := ev.X > box.X+box.W-44 && ev.Y > box.Y+box.H-44 && r.playable()
			if double || onPlay {
				r.play(s)
			} else {
				cancelClick = c.After(300*time.Millisecond, func() {
					cancelClick = nil
					g.open(s, r)
				})
			}
		}
	})
	plot.OnMenuPress(func(p ui.Point) {
		g.glide.Stop()
		stopClick()
		x, y, ok := plot.WindowToLocal(p.X, p.Y)
		cell := v.cell(x, y)
		g.choose(cell, ok && v.box(cell).Contains(ui.Point{X: x, Y: y}))
	})
	plot.ContextMenu(func(m *ui.Menu) {
		if g.over {
			g.records[g.at(g.hover)].menu(s, m)
		}
	})
	plot.OnFocus(func(on bool) {
		if on && plot.FocusVisible() {
			r := plot.LayoutBounds()
			g.choose(v.cell(r.W/2, r.H/2), true)
		}
	})
	for _, dir := range []struct {
		key    ui.Key
		dx, dy int
	}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
		plot.OnShortcut(0, dir.key, func() {
			stopClick()
			cell := g.hover
			if !g.over {
				r := plot.LayoutBounds()
				cell = v.cell(r.W/2, r.H/2)
			}
			cell.col += dir.dx
			cell.row += dir.dy
			g.center(cell)
			c.Announce(g.records[g.at(cell)].title)
		})
	}
	plot.OnKey(func(e ui.KeyEvent) bool {
		if e.Key != ui.KeyEnter || !g.over {
			return false
		}
		g.open(s, g.records[g.at(g.hover)])
		return true
	})
}

func (g *wallGridView) locate(s *shell) int {
	it, ok := s.p.State().Current()
	if !ok {
		return -1
	}
	return slices.IndexFunc(g.records, func(r wallRecord) bool { return r.current(it) })
}
