package audio

import (
	"math"
	"time"
)

// transition is owned by the engine under mu. The notification is delivered
// on the event loop, before the first Time belonging to the next track.
type transition struct {
	plan               MixPlan
	notify             func()
	started            bool
	at, elapsed, total int64
	filters            [2]biquad
	pitch              pitchReader
	loops              [2]*loopBuffer
}

// Mixing includes the return to the selected speed after the overlap.
func (e *Engine) Mixing() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.mix != nil && e.mix.started
}

// ScheduleMix arms only the current pair of decks. Canceling after the
// render thread crossed the boundary reports that the handoff already ran.
func (e *Engine) ScheduleMix(current, next string, plan MixPlan, notify func()) (cancel func() bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	out, in := e.decks[e.active], e.decks[1-e.active]
	if e.fading || e.chained || e.mix != nil || out == nil || in == nil || out.url != current || in.url != next ||
		out.speed != plan.Speed || e.rate != Rate || out.hz.Load() != Rate || in.hz.Load() != Rate || out.live.Load() || in.live.Load() ||
		in.failure() != nil || out.failure() != nil || out.plan.Load() != nil || in.plan.Load() != nil {
		return nil
	}
	if _, ok := in.info(); !ok || plan.At <= 0 || plan.Duration <= 0 || out.heard() >= frames(plan.At) {
		return nil
	}
	if plan.Shift < -2 || plan.Shift > 2 || plan.Start < 0 || plan.Mode > LoopMix {
		return nil
	}
	if plan.Mode >= Matched && (!(plan.BPM >= 40 && plan.BPM <= 220) || !(plan.NextBPM >= 20 && plan.NextBPM <= 440)) {
		return nil
	}
	m := &transition{plan: plan, at: frames(plan.At), total: frames(plan.Duration), notify: notify}
	if plan.Mode == LoopMix {
		if min(plan.InLoop, plan.OutLoop) < time.Second || max(plan.InLoop, plan.OutLoop) > 24*time.Second ||
			plan.GlideBars < 2 || plan.GlideBars > 24 || plan.Bars != plan.GlideBars+8 {
			return nil
		}
		passes := int(math.Round(float64(plan.Bars) * 4 / (plan.InLoop.Minutes() * plan.NextBPM)))
		m.loops[e.active] = newLoop(frames(plan.OutLoop), out.ring.Load().channels, 64)
		m.loops[1-e.active] = newLoop(frames(plan.InLoop), in.ring.Load().channels, passes)
	}
	if plan.Shift != 0 {
		m.pitch.target = math.Exp2(float64(plan.Shift) / 12)
	}
	if in.ring.Load().start != frames(plan.Start) || in.ring.Load().read.Load() != 0 {
		in.seek(plan.Start)
	}
	e.follow = ""
	e.mix = m
	return func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.mix == m && !m.started {
			e.clearMix()
		}
		return m.started
	}
}

func (e *Engine) clearMix() {
	m := e.mix
	if m == nil {
		return
	}
	if m.started {
		if d := e.decks[e.active]; d != nil {
			d.speed = m.plan.Speed
			d.stretch.matched = false
		}
	}
	e.mix = nil
}

func (e *Engine) mixQuantum() {
	m := e.mix
	p := m.plan
	if !m.started {
		out, in := e.decks[e.active], e.decks[1-e.active]
		if out == nil || in == nil || e.rate != Rate || out.hz.Load() != Rate || in.hz.Load() != Rate || out.speed != p.Speed {
			e.clearMix()
			return
		}
		if e.paused || out.heard() < m.at {
			return
		}
		r := in.ring.Load()
		if r.readable() < stretchHeld || r.start != frames(p.Start) || out.plan.Load() != nil || in.plan.Load() != nil {
			return
		}
		if p.Mode == LoopMix {
			for i, d := range e.decks {
				ring := d.ring.Load()
				l := m.loops[i]
				l.from = ring.read.Load()
				// A previous loop left the stretcher on a virtual clock.
				// Keep that clock monotonic across successive transitions.
				l.base = ring.virtualRead() - l.from
				ring.loop = l
			}
		}
		m.started = true
		e.active = 1 - e.active
		e.levels[e.active] = ramp{value: 1, target: 1}
		in.gain = ramp{}
		e.fading, e.fadeHeld, e.fadeFor = true, true, p.Duration
		e.reported.ended, e.reported.failed = nil, nil
		in.stretch.matched = true
		out.stretch.matched = true
		e.wake()
	}
	in, out := e.decks[e.active], e.decks[1-e.active]
	if !e.fading && m.notify == nil {
		if p.Mode != Matched || m.elapsed >= m.total+8*Rate {
			e.clearMix()
			return
		}
	}
	switch p.Mode {
	case Matched:
		restore := min(1, max(0, float64(m.elapsed-m.total)/(8*Rate)))
		in.speed = clampSpeed(p.Speed * (1 + (p.BPM/p.NextBPM-1)*(1-restore)))
	case LoopMix:
		enter := 4 * 4 * 60 * Rate / (p.BPM * p.Speed)
		glide := float64(p.GlideBars) * 8 * 60 * Rate / ((p.BPM + p.NextBPM) * p.Speed)
		fraction := min(1, max(0, (float64(m.elapsed)-enter)/glide))
		bpm := p.BPM + (p.NextBPM-p.BPM)*fraction
		if out != nil {
			out.speed = clampSpeed(p.Speed * bpm / p.BPM)
		}
		in.speed = clampSpeed(p.Speed * bpm / p.NextBPM)
	}
	if !e.paused && !e.underrun {
		m.elapsed += quantum
	}
}

func (e *Engine) readMix(i int, d *deck, r *ring, buf []float32) int {
	m := e.mix
	if m == nil || !m.started || !e.fading {
		return d.read(r, buf)
	}
	var n int
	if i != e.active && m.pitch.target != 0 {
		// Ease in over the first beat so changing key has no abrupt jump.
		beat := 60 * Rate / (m.plan.BPM * m.plan.Speed)
		ratio := 1 + (m.pitch.target-1)*min(1, float64(m.elapsed)/beat)
		n = m.pitch.read(d, r, buf, ratio)
	} else {
		n = d.read(r, buf)
	}
	if n == 0 || m.plan.Mode == Fade {
		return n
	}
	f := &m.filters[i]
	progress := min(1, float64(m.elapsed)/float64(m.total))
	switch m.plan.Mode {
	case OnBeat:
		if i == e.active {
			f.set(highPass, 20*math.Pow(80, 1-progress), 0, 0, Rate)
		} else {
			f.set(lowPass, 7000*math.Pow(300.0/7000, progress), 0, 0, Rate)
		}
	case Matched, LoopMix:
		if m.plan.Mode == LoopMix && i != e.active {
			f.set(highPass, 20*math.Pow(75, progress), 0, 0, Rate)
		} else {
			handoff := min(float64(m.total)*0.7, 6*Rate)
			if m.plan.Mode == LoopMix {
				handoff = float64(m.total) * 0.8
			}
			halfBeat := 30 * Rate / (m.plan.BPM * m.plan.Speed)
			cut := min(1, max(0, (float64(m.elapsed)-handoff)/halfBeat+0.5))
			if i == e.active {
				cut = 1 - cut
			}
			f.set(lowShelf, 200, 0, -18*cut, Rate)
		}
	}
	f.process(buf[:n*r.channels], r.channels)
	return n
}
