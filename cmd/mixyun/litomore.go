package main

import "github.com/egoist/mygo/ui"

// inkFrame gives raised controls a solid edge without changing their hit area.
func (k *look) inkFrame(c *ui.Context, b ui.Element, depth float32) {
	b.Border(2, k.text)
	if b.IsDisabled() {
		return
	}
	move := !c.Preferences().ReduceMotion
	if b.Pressed() {
		if move {
			b.Translate(depth, depth)
		}
		return
	}
	if move && b.Hovered() {
		b.Translate(0, -1)
	}
	b.Shadow(depth, depth, 0, 0, k.text)
}

func (k *look) inkButton(c *ui.Context, b ui.Element, primary bool) ui.Color {
	fill, ink := k.surface, k.text
	if primary {
		fill, ink = k.selected, k.selectedText
	}
	if b.Hovered() && !b.Pressed() && !b.IsDisabled() {
		fill = fill.Mix(k.surface2, 0.12)
	}
	b.Background(fill).Radius(6)
	k.inkFrame(c, b, 2)
	return ink
}

// Draw horizontal runs on an eleven-unit grid, leaving a glint on the left.
func pixelHeart(p *ui.Painter, r ui.Rect, ink, fill ui.Color) {
	u := r.W / 11
	palette := [...]ui.Color{{}, ink, fill, ui.RGB(255, 255, 255)}
	for y, row := range [...]string{
		"01110001110",
		"12221012221",
		"12322122221",
		"12222222221",
		"12222222221",
		"01222222210",
		"00122222100",
		"00012221000",
		"00001210000",
		"00000100000",
	} {
		for x := 0; x < len(row); {
			end := x + 1
			for end < len(row) && row[end] == row[x] {
				end++
			}
			if row[x] != '0' {
				color := palette[row[x]-'0']
				p.Fill(ui.Rect{X: r.X + float32(x)*u, Y: r.Y + (float32(y)+0.5)*u, W: float32(end-x) * u, H: u}, color, 0)
			}
			x = end
		}
	}
}
