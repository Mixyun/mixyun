package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Paint the raised sleeve last, so its vinyl slips over the next cover
// without disturbing that cover's position or hit area.
func (s *shell) paintWall(p *ui.Painter, bounds ui.Rect, g *wallGridView) {
	v := *g.camera
	first, last := v.cell(0, 0), v.cell(bounds.W, bounds.H)
	hover := g.hover
	current, ok := s.playback.Queue.Peek().Current()
	draw := func(cell wallCell, raised bool) {
		i := g.at(cell)
		r := g.records[i]
		box := v.box(cell)
		box.X += bounds.X
		box.Y += bounds.Y
		radius := min(float32(9), s.lk.tokens().RadiusMd)
		bmp := g.covers[i]
		if raised {
			lift := clamp01f(g.lift.Get())
			if !s.lk.moves() || p.Preferences().ReduceMotion {
				lift = 1
			}
			grow := box.W * 0.04 * lift
			box.Y -= grow / 2
			box.X -= grow
			box.W += grow
			box.H += grow
			side := float32(1)
			if box.X+box.W*1.36 > bounds.X+bounds.W {
				side = -1
			}
			wallVinyl(p, box, bmp, side*lift)
			p.Shadow(box, radius, 0, 5, 18, 2, style.RGBA(0, 0, 0, 0.53))
		}
		active := ok && r.current(current)
		p.Clip(box, radius, func() {
			if bmp != nil {
				p.Image(bmp, box, ui.Cover)
			} else {
				k := &s.lk
				p.FillGradient(box, ui.LinearGradient{From: k.tile(i).Mix(k.bg, 0.18), To: k.surface3, Angle: 140}, radius)
				side := box.W * 0.56
				p.Icon(icon("disc"), ui.Rect{X: box.X + box.W*0.22, Y: box.Y + box.H*0.1, W: side, H: side}, style.RGBA(255, 255, 255, 0.38))
			}
			if raised || bmp == nil || active {
				s.wallCaption(p, box, r, raised, active)
			}
		})
		if active {
			p.Border(box, s.lk.accent, 3, radius)
		} else if raised {
			p.Border(box, style.RGBA(255, 255, 255, 0.7), 1.5, radius)
		}
	}
	for row := first.row; row <= last.row; row++ {
		for col := first.col; col <= last.col; col++ {
			cell := wallCell{col, row}
			if !g.over || cell != hover {
				draw(cell, false)
			}
		}
	}
	if g.over {
		draw(hover, true)
	}
}

func wallVinyl(p *ui.Painter, box ui.Rect, bmp *ui.Bitmap, lift float32) {
	d := box.W * 0.94
	x, y := box.X+box.W*(0.5+0.41*lift), box.Y+box.H/2
	circle := func(d float32) ui.Rect { return ui.Rect{X: x - d/2, Y: y - d/2, W: d, H: d} }
	dark, glint := style.RGB(10, 10, 13), style.RGB(84, 84, 92)
	p.Shadow(circle(d), d/2, 2, 4, 12, 1, style.RGBA(0, 0, 0, 0.55))
	p.FillConicGradient(circle(d), ui.ConicGradient{Angle: 28, Stops: []ui.GradientStop{
		{Color: dark}, {Color: glint, At: 0.1}, {Color: dark, At: 0.2}, {Color: dark, At: 0.5}, {Color: glint, At: 0.6}, {Color: dark, At: 0.7}, {Color: dark, At: 1},
	}}, d/2)
	for groove := d - 4; groove > d*0.38; groove -= 4 {
		p.Border(circle(groove), style.RGBA(255, 255, 255, 0.095), 0.75, groove/2)
	}
	label := circle(d * 0.34)
	p.Fill(label, style.RGB(206, 152, 96), label.W/2)
	if bmp != nil {
		p.Clip(label, label.W/2, func() { p.Image(bmp, label, ui.Cover) })
	}
}

func (s *shell) wallCaption(p *ui.Painter, b ui.Rect, r wallRecord, raised, active bool) {
	white := style.RGB(255, 255, 255)
	shadow := style.RGBA(0, 0, 0, 0.86)
	tok := s.lk.tokens()
	pad := tok.Space2
	playable := raised && r.playable()
	width := b.W - 2*pad
	if playable {
		width -= 36
	}
	title := p.ShapeText(r.title, style.Of(style.FontSize(min(tok.TypeBody, b.W*0.12)), style.FontWeight(650), style.SingleLine(true)), width)
	by := p.ShapeText(r.artist, style.Of(style.FontSize(min(tok.TypeSmall, b.W*0.105)), style.SingleLine(true)), width)
	h := min(b.H, title.Height+by.Height+4*pad)
	p.FillGradient(ui.Rect{X: b.X, Y: b.Y + b.H - h, W: b.W, H: h}, ui.LinearGradient{From: shadow.Alpha(0), To: shadow, Angle: 180}, 0)
	p.Clip(ui.Rect{X: b.X + pad, Y: b.Y, W: width, H: b.H}, 0, func() {
		p.Text(title, b.X+pad, b.Y+b.H-pad-by.Height-title.Height, white)
		p.Text(by, b.X+pad, b.Y+b.H-pad-by.Height, white.Alpha(0.86))
	})
	if active {
		mark := ui.Rect{X: b.X + pad, Y: b.Y + pad, W: 26, H: 26}
		p.Fill(mark, style.RGBA(0, 0, 0, 0.72), 7)
		p.Icon(icon("playing"), ui.Rect{X: mark.X + 4, Y: mark.Y + 4, W: 18, H: 18}, s.lk.accent)
	}
	if playable {
		play := ui.Rect{X: b.X + b.W - pad - 30, Y: b.Y + b.H - pad - 30, W: 30, H: 30}
		glyph := "play"
		if active && r.uid != "" && s.playback.Playing.Peek() {
			glyph = "pause"
		}
		p.Fill(play, white, 15)
		p.Icon(icon(glyph), ui.Rect{X: play.X + 6, Y: play.Y + 6, W: 18, H: 18}, style.RGB(14, 14, 16))
	}
}
