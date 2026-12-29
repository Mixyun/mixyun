package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Keep the transport wide enough for seven buttons even when the cover
	// shrinks in a short window. On narrow panes put the credits beside the art.
)

func deckLayout(w, h, scale float32, roaming bool) nowLayout {
	reserve := 170 + 68*scale
	if roaming {
		reserve += 40 * scale
	}
	if w < 570 || h < reserve+136 {
		return nowLayout{Stack: true, Sleeve: min(110, h*0.2, w*0.24), PadX: 18, PadTop: 32, Gap: 8, CreditGap: 14}
	}
	sleeve := min(max(244, w*0.32), h-reserve, 480)
	pad := min(w*0.07, max(16, (w-600)/4), 128)
	gap := min(120, max(22, w*0.08-10))
	return nowLayout{Sleeve: sleeve, PadX: pad, CreditGap: 18, Gap: gap,
		LyricsMax: min(lyricsMeasure, w-2*pad-max(sleeve, 244)-gap)}
}

func (s *shell) deckButton(key, name, label string, main, disabled bool) ui.Element {
	k := &s.lk
	size, glyph := float32(32), float32(21)
	if main {
		size, glyph = 44, 22
	}
	ink := k.text
	attrs := []style.Attr{
		style.Width(size), style.Height(size), style.Radius(size / 2), style.NoShrink(true),
		style.Cursor(style.CursorPointer),
	}
	if main {
		attrs = append(attrs, style.Background(k.text))
		ink = k.bg
	} else {
		attrs = append(attrs, style.Hover(style.Background(k.hover)))
	}
	if disabled {
		attrs = append(attrs, style.Disabled(style.Opacity(0.55)))
	}
	b := s.buttonBase().Key(key).Style(attrs...).Label(label).Tooltip(label).Disabled(disabled)
	s.pressMotion(b, 0.92)
	b.Children(func() {
		ui.Icon(icon(name)).Style(style.FontSize(glyph), style.TextColor(ink))
	})
	return b
}

// Give the fine progress line a full-height hit target. Keep the custom
// waveform and chapter markers when the user has enabled them.
func (s *shell) deckSeek(at *ui.Signal[float64], most float64) ui.Element {
	sl := fineSlider(at, most, s.lk.text).Key("seek")
	if s.phone.on {
		sl.Style(style.Height(36))
	}
	return sl
}

func fineSlider(at *ui.Signal[float64], most float64, ink style.Color) ui.Element {
	c := ui.Current()
	sl := ui.SliderBase(at, 0, most).Style(style.Height(20), style.Padding(0, 4))
	rtl := ui.Untrack(c.Direction) == ui.RightToLeft
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		frac := clamp01f(float32(at.Peek() / most))
		knob := float32(8)
		if p.Hovered() || p.Pressed() || sl.FocusVisible() {
			knob = 12
		}
		mid := r.Y + r.H/2
		line := ui.Rect{X: r.X, Y: mid - 1.5, W: r.W, H: 3}
		p.Fill(line, withAlpha(ink, 0.24), 1.5)
		line.W = 4 + max(0, r.W-8)*frac
		x := r.X + line.W
		if rtl {
			x = r.X + r.W - line.W
			line.X = x
		}
		p.Fill(line, withAlpha(ink, 0.88), 1.5)
		var thumb ui.Path
		p.FillPath(thumb.Circle(x, mid, knob/2), ink)
	})
	ui.Effect(func() {
		at.Get()
		sl.Repaint()
	})
	return sl
}
