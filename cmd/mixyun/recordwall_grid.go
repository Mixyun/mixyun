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
	wallGap         = 4
	wallDefaultStep = 66
	wallMinStep     = 50
	wallMaxStep     = 120
	wallBlockWidth  = 7
	wallBlockHeight = 6
)

// Five sleeves fill a 7 by 6 block. Stagger adjoining blocks vertically
// so the seams between the small pairs don't run across the whole wall.
// Logical columns number records, while x, y and side count grid units.
type wallSquare struct{ x, y, side int }

var wallPattern = [...]wallSquare{
	{0, 0, 3}, {3, 0, 4}, {0, 3, 3}, {3, 4, 2}, {5, 4, 2},
}

type wallCamera struct{ x, y, step float32 }
type wallCell struct{ col, row int }

// Split a coordinate on either side of the origin into block and offset.
func wallDiv(value, size int) (int, int) {
	q, r := value/size, value%size
	if r < 0 {
		return q - 1, r + size
	}
	return q, r
}

func wallStagger(block int) int {
	_, phase := wallDiv(block, 3)
	return 2 * phase
}

func (c wallCell) square() wallSquare {
	block, slot := wallDiv(c.col, len(wallPattern))
	a := wallPattern[slot]
	if block%2 != 0 {
		a.y = wallBlockHeight - a.y - a.side
	}
	a.x += block * wallBlockWidth
	a.y += c.row*wallBlockHeight + wallStagger(block)
	return a
}

func wallCellAt(x, y int) wallCell {
	block, _ := wallDiv(x, wallBlockWidth)
	row, _ := wallDiv(y-wallStagger(block), wallBlockHeight)
	for slot := range wallPattern {
		c := wallCell{block*len(wallPattern) + slot, row}
		a := c.square()
		if x >= a.x && x < a.x+a.side && y >= a.y && y < a.y+a.side {
			return c
		}
	}
	panic("uncovered record wall cell")
}

func (c wallCell) neighbor(dx, dy int) wallCell {
	a := c.square()
	// Step just beyond the midpoint of the requested edge.
	x, y := a.x+a.side/2, a.y+a.side/2
	switch {
	case dx < 0:
		x = a.x - 1
	case dx > 0:
		x = a.x + a.side
	case dy < 0:
		y = a.y - 1
	case dy > 0:
		y = a.y + a.side
	}
	return wallCellAt(x, y)
}

func (v *wallCamera) reset() {
	// Let a partial sleeve cross the edge of the glass on first open.
	v.x, v.y = -v.step*1.1, -v.step*0.7
}

func (v wallCamera) unit(x, y float32) (int, int) {
	return int(math.Floor(float64((v.x + x) / v.step))), int(math.Floor(float64((v.y + y) / v.step)))
}

func (v wallCamera) cell(x, y float32) wallCell { return wallCellAt(v.unit(x, y)) }

func (v wallCamera) box(c wallCell) ui.Rect {
	a := c.square()
	side := float32(a.side)*v.step - wallGap
	return ui.Rect{
		X: float32(a.x)*v.step - v.x + wallGap/2,
		Y: float32(a.y)*v.step - v.y + wallGap/2,
		W: side, H: side,
	}
}

type wallRegion struct{ left, top, right, bottom int }

func (v wallCamera) region(width, height float32) wallRegion {
	left, top := v.unit(0, 0)
	right, bottom := v.unit(width, height)
	return wallRegion{left, top, right, bottom}
}

// Painting and artwork subscriptions visit the same intersecting sleeves,
// including a large sleeve with its top left corner outside the viewport.
func (r wallRegion) cells(yield func(wallCell) bool) {
	first, _ := wallDiv(r.left, wallBlockWidth)
	last, _ := wallDiv(r.right, wallBlockWidth)
	for block := first; block <= last; block++ {
		offset := wallStagger(block)
		top, _ := wallDiv(r.top-offset, wallBlockHeight)
		bottom, _ := wallDiv(r.bottom-offset, wallBlockHeight)
		for row := top; row <= bottom; row++ {
			for slot := range wallPattern {
				c := wallCell{block*len(wallPattern) + slot, row}
				a := c.square()
				if a.x > r.right || a.x+a.side <= r.left || a.y > r.bottom || a.y+a.side <= r.top {
					continue
				}
				if !yield(c) {
					return
				}
			}
		}
	}
}

func (v *wallCamera) zoom(step, x, y float32) {
	step = min(max(step, wallMinStep), wallMaxStep)
	ratio := step / v.step
	v.x, v.y, v.step = (v.x+x)*ratio-x, (v.y+y)*ratio-y, step
}

// Each block advances by five records horizontally and by stride vertically.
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
	canvas   ui.Element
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
	g.canvas.Repaint()
}

func (g *wallGridView) update() {
	g.view.Set(*g.camera)
	g.canvas.Repaint()
}

func (g *wallGridView) center(c wallCell) {
	g.glide.Stop()
	r := g.plot.LayoutBounds()
	v := g.camera
	center := v.box(c).Center()
	v.x += center.X - r.W/2
	v.y += center.Y - r.H/2
	g.choose(c, true)
	g.update()
}

// A vertical swipe should eventually reach every record even if the
// viewport is just one tile wide. Choose a stride coprime to the count.
func wallStride(n int) int {
	stride := min(max(15, int(math.Ceil(2*math.Sqrt(float64(n))))), n/2)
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
	// Only the painted surface extends under the rail. Keep pointer input,
	// keyboard focus and centering in the unobscured part of the wall.
	left := s.railWidth()
	canvas := ui.Box().Style(style.Position(style.Absolute), style.Insets(0, 0, 0, -left),
		style.Overflow(style.Clip), style.Background(s.lk.bg)).PassThrough(true)
	plot := ui.Box().Style(style.Position(style.Absolute), style.Insets(0), style.Cursor(style.CursorPointer)).Focusable().Label(locales.RailRecordWall())
	g := &wallGridView{
		camera: v, view: ui.NewSignal(*v), canvas: canvas, plot: plot, records: records, stride: stride,
		covers: make(map[int]*ui.Bitmap), lift: ui.NewAnimated(0, s.lk.spring(true)),
		selected: ui.NewSignal((*wallRecord)(nil)),
	}
	ui.DynamicOn(g.selected.Get, s.wallTracks)
	// Retain subscriptions for visible covers across pans. Each distinct
	// record owns one reference even when the wall repeats in the viewport.
	type request struct{ index, px int }
	type region struct {
		wallRegion
		px [5]int
	}
	area := ui.NewMemo(func() region {
		cam, size := g.view.Get(), canvas.Size().Get()
		cam.x -= left
		if size.Width == 0 || size.Height == 0 {
			return region{}
		}
		a := region{wallRegion: cam.region(size.Width, size.Height)}
		for side := 2; side <= 4; side++ {
			a.px[side] = bucket(s.artPixels(float32(side)*cam.step - wallGap))
		}
		return a
	})
	visible := func() []request {
		a := area.Get()
		if a.px[2] == 0 {
			return nil
		}
		var requests []request
		// A repeated record may appear at several sizes. Share its largest bitmap.
		byIndex := make(map[int]int)
		for cell := range a.cells {
			i := g.at(cell)
			if len(records[i].art) == 0 {
				continue
			}
			px := a.px[cell.square().side]
			if at, ok := byIndex[i]; ok {
				requests[at].px = max(requests[at].px, px)
			} else {
				byIndex[i] = len(requests)
				requests = append(requests, request{i, px})
			}
		}
		return requests
	}
	ui.For(visible, func(r request) int { return r.index }, func(r request) {
		url := artworkURL(records[r.index].art, r.px)
		ui.Effect(func() {
			g.covers[r.index] = s.art.watch(url, r.px)
			canvas.Repaint()
			ui.OnCleanup(func() { delete(g.covers, r.index) })
		})
	})
	ui.Effect(func() {
		g.lift.Get()
		s.playback.Current.Get()
		s.playback.Playing.Get()
		s.playback.Track.Get()
		canvas.Repaint()
	})
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		cam := *v
		cam.x -= left
		s.paintWall(p, r, g, cam)
	})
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
					r.open(s, g.selected)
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
			cell = cell.neighbor(dir.dx, dir.dy)
			g.center(cell)
			c.Announce(g.records[g.at(cell)].title)
		})
	}
	plot.OnKey(func(e ui.KeyEvent) bool {
		if e.Key != ui.KeyEnter || !g.over {
			return false
		}
		g.records[g.at(g.hover)].open(s, g.selected)
		return true
	})
}

func (s *shell) locateWallRecord(records []wallRecord) int {
	it, ok := s.p.State().Current()
	if !ok {
		return -1
	}
	return slices.IndexFunc(records, func(r wallRecord) bool { return r.current(it) })
}
