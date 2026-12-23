package main

import "github.com/egoist/mygo/ui"

// Keep the transport wide enough for seven buttons even when the cover
// shrinks in a short window. On narrow panes put the credits beside the art.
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

func (s *shell) deckButton(c *ui.Context, key, name, label string, main, disabled bool) ui.Element {
	k := &s.lk
	size, glyph := float32(32), float32(21)
	if main {
		size, glyph = 44, 22
	}
	b := s.buttonBase(c.Key(key)).Size(size, size).Radius(size / 2).Shrink(0).Label(label).Tooltip(label).Cursor(ui.CursorPointer).Disabled(disabled)
	ink := k.text
	if main {
		b.Background(k.text)
		ink = k.bg
	} else if b.Hovered() {
		b.Background(k.hover)
	}
	if disabled {
		b.Opacity(0.55)
	}
	s.pressMotion(b, 0.92)
	b.Children(func() { ui.Icon(c, icon(name)).FontSize(glyph).TextColor(ink) })
	return b
}

// Give the fine progress line a full-height hit target. Keep the custom
// waveform and chapter markers when the user has enabled them.
func (s *shell) deckSeek(c *ui.Context, most float64) ui.Element {
	if s.set.WavyProgress || s.hasMarks() {
		return s.seekSlider(c, &s.seekTo, most)
	}
	sl := ui.SliderBase(c.Key("seek"), &s.seekTo, 0, most).Height(20).PaddingX(4)
	frac := clamp01f(float32(s.seekTo / most))
	rtl := c.Direction() == ui.RightToLeft
	ink := s.lk.text
	knob := float32(8)
	if sl.Hovered() || sl.Pressed() || sl.FocusVisible() {
		knob = 12
	}
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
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
		p.Fill(ui.Rect{X: x - knob/2, Y: mid - knob/2, W: knob, H: knob}, ink, knob/2)
	})
	return sl
}
