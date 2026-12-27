package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// inkFrame gives raised controls a solid edge without changing their hit area.
func (k *look) inkFrame(depth float32, disabled bool) style.Attr {
	edge := style.Of(style.BorderWidth(2), style.BorderColor(k.text))
	if disabled {
		return edge
	}
	shadow := style.Shadow(style.BoxShadow{X: depth, Y: depth, Color: k.text})
	press := style.Shadow(style.BoxShadow{})
	if ui.Current().Preferences().ReduceMotion {
		return style.Of(edge, shadow, style.Pressed(press))
	}
	return style.Of(edge, shadow, style.Hover(style.Translate(0, -1)),
		style.Pressed(press, style.Translate(depth, depth)))
}

func (k *look) inkButton(primary, disabled bool) style.Attr {
	fill, ink := k.surface, k.text
	if primary {
		fill, ink = k.selected, k.selectedText
	}
	return style.Of(k.inkFrame(2, disabled), style.Background(fill), style.Radius(6), style.TextColor(ink),
		style.Hover(style.Background(fill.Mix(k.surface2, 0.12))), style.Pressed(style.Background(fill)))
}

// Draw horizontal runs on an eleven-unit grid, leaving a glint on the left.
func pixelHeart(p *ui.Painter, r ui.Rect, ink, fill style.Color) {
	u := r.W / 11
	palette := [...]style.Color{{}, ink, fill, style.RGB(255, 255, 255)}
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
