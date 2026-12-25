package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/locales"
)

// The mini player's progress (#371): a line of the accent along the foot
// of the player, 2 DIPs high at rest, which seeks. A click or a drag on it
// seeks where it lets go, as do its arrow keys once Tab reaches it; under
// the pointer, or with the keyboard's focus, it thickens, shows its thumb,
// and the time where the pointer is shows above it.

// miniSeekRoom is the height of the strip along the player's foot that
// seeks.
const miniSeekRoom = 10

// miniWaveHeight is how far the wave of the mini player's progress rises
// above its line and falls below it at rest, and miniWaveHeightActive
// under the pointer or with the keyboard's focus, in DIPs: the wave stays
// within the strip.
const (
	miniWaveHeight       = 1
	miniWaveHeightActive = 1.5
)

// miniSeek is the progress along the foot of the player, w wide, which
// seeks.
func (s *shell) miniSeek(w func() float32, m *playbackui.Model) {
	c := ui.Current()
	k := &s.lk
	seekVal := ui.NewSignal(m.Position.Peek().Seconds())
	held := ui.NewSignal(false)
	over := ui.NewSignal(false)
	focus := ui.NewSignal(false)
	px := ui.NewSignal(float32(0))
	ui.Watch(func() float64 { return m.Position.Get().Seconds() }, func(pos, _ float64) {
		if !held.Peek() {
			seekVal.Set(pos)
		}
	})
	dur := func() time.Duration { return playbackDuration(m) }
	hi := func() float64 { return max(dur().Seconds(), 1) }
	at := func() time.Duration {
		return time.Duration(seekVal.Get() * float64(time.Second))
	}
	seek := ui.SliderBase(seekVal, 0, hi).Key("mini-seek").Style(
		style.Position(style.Absolute), style.Left(0), style.Bottom(0),
		style.Width(w), style.Height(miniSeekRoom), style.Cursor(style.CursorPointer),
	).Label(locales.PlayerSeek()).
		Value(func() string { return locales.MiniSeekValue(clock(at()), clockLength(dur())) }).
		Disabled(func() bool { return m.Loading.Get() })
	seek.OnHover(func(in bool) { over.Set(in) })
	seek.OnPointerMove(func(x, y float32) { px.Set(x) })
	seek.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove {
			px.Set(ev.X)
		}
		switch ev.Kind {
		case ui.PointerPress:
			held.Set(true)
		case ui.PointerRelease, ui.PointerCancel:
			if held.Peek() {
				held.Set(false)
				m.Seek(time.Duration(seekVal.Peek() * float64(time.Second)))
			}
		}
	})
	seek.OnChange(func() {
		if !held.Peek() {
			m.Seek(time.Duration(seekVal.Peek() * float64(time.Second)))
		}
	})
	ui.Watch(func() bool { return seek.FocusVisible() }, func(v, _ bool) { focus.Set(v) })

	rtl := ui.NewMemo(func() bool { return c.Direction() == ui.RightToLeft })
	still := ui.NewMemo(func() bool { return c.Preferences().ReduceMotion })
	rise := ui.AnimateTo(func() float32 {
		if !s.set.WavyProgress {
			return 0
		}
		return b2f(m.Playing.Get() && !m.Loading.Get())
	}, ui.Animation{Duration: max(waveEase, time.Millisecond), Ease: ui.EaseOut})
	var points [][2]float32
	seek.Draw(func(p *ui.Painter, r ui.Rect) {
		d := playbackDuration(m)
		// Draw does not track signals: read the current values and repaint
		// from the Effect below as they change.
		done := float32(min(max(seekVal.Peek()/max(d.Seconds(), 1), 0), 1))
		active := held.Peek() || over.Peek() && !m.Loading.Peek() || focus.Peek()
		rest, thick := k.accent, k.border
		rightToLeft := rtl.Peek()
		riseV := rise.Peek()
		x, part := r.X, r.W*done
		if rightToLeft {
			x = r.X + r.W - part
		}
		line, amp := float32(2), float32(miniWaveHeight)
		if active {
			line, amp = 4, miniWaveHeightActive
		}
		mirror := func(x float32) float32 {
			if rightToLeft {
				return r.X + r.W - (x - r.X)
			}
			return x
		}
		waving := s.set.WavyProgress && riseV > 0 && part > line
		y := r.Y + r.H - line
		if waving {
			rx := r.X + part - line/2
			if rightToLeft {
				rx = r.X
			}
			if active {
				p.Fill(ui.Rect{X: rx, Y: y, W: r.W - part + line/2, H: line}, thick, 2)
			}
			strokeWave(p, &points, r.X+line/2, r.X+part-line/2, y+line/2-amp, line, riseV*amp, still.Peek(), mirror, rest)
		}
		if !active {
			if !waving {
				p.Fill(ui.Rect{X: x, Y: y, W: part, H: 2}, rest, 0)
			}
			// TODO(mygo 1.0): seekparts.go still reads s.st.Parts/Highlight;
			// playbackui needs sponsorblock parts and highlight signals.
			s.paintMarks(p, ui.Rect{X: r.X, Y: y, W: r.W, H: 2}, d, rightToLeft)
			return
		}
		if !waving {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 4}, thick, 2)
			p.Fill(ui.Rect{X: x, Y: y, W: part, H: 4}, rest, 2)
		}
		s.paintMarks(p, ui.Rect{X: r.X, Y: y, W: r.W, H: line}, d, rightToLeft)
		knob := r.X + part
		if rightToLeft {
			knob = r.X + r.W - part
		}
		knob = min(max(knob, r.X+5), r.X+r.W-5)
		p.Fill(ui.Rect{X: knob - 5, Y: y - 3, W: 10, H: 10}, rest, 5)
	})
	ui.Effect(func() {
		seekVal.Get()
		held.Get()
		over.Get()
		focus.Get()
		m.Loading.Get()
		m.Duration.Get()
		m.Track.Get()
		m.Position.Get()
		rtl.Get()
		still.Get()
		rise.Get()
		seek.Repaint()
	})
	ui.Show(func() bool {
		return (over.Get() && !m.Loading.Get()) || held.Get()
	}, func() {
		th := float32(20)
		tip := ui.NewMemo(func() struct {
			label string
			w     float32
		} {
			d := playbackDuration(m)
			tipTime := time.Duration(seekVal.Get() * float64(time.Second))
			if !held.Get() {
				f := min(max(px.Get()/max(w(), 1), 0), 1)
				if rtl.Get() {
					f = 1 - f
				}
				tipTime = time.Duration(float64(f) * float64(d))
			}
			tw := float32(52)
			label := clock(tipTime)
			// Over a part the player passes over, its kind too.
			// TODO(mygo 1.0): markAt still reads s.st.Parts/Highlight.
			if mark, ok := s.markAt(float64(tipTime)/float64(max(d, 1)), d, float64(6/max(w(), 1))); ok {
				label, tw = mark, max(min(220, w()-4), tw)
			}
			return struct {
				label string
				w     float32
			}{label, tw}
		})
		ui.Box().Key("mini-seek-time").Style(
			style.Position(style.Absolute),
			style.Left(func() float32 {
				ti := tip.Get()
				return min(max(px.Get()-ti.w/2, 2), w()-ti.w-2)
			}),
			style.Bottom(miniSeekRoom+2),
			style.Width(func() float32 { return tip.Get().w }),
			style.Height(th),
			style.Radius(k.radiusSm), style.Background(k.raised),
			style.BorderWidth(1), style.BorderColor(k.border),
			style.Align(style.Center), style.Justify(style.Center),
		).PassThrough(true).AccessHidden(true).Children(func() {
			ui.Text(func() string { return tip.Get().label }).Style(
				style.FontSize(k.captionSize()), style.FontFeatures("tnum"),
				style.TextColor(k.text), style.SingleLine(true),
			)
		})
	})
}
