package audio

import (
	"math"
	"time"
)

type MixMode uint8

const (
	Fade MixMode = iota
	OnBeat
	Matched
	LoopMix
)

// MixPlan is immutable once scheduled. At and Start refer to each song's
// own timeline. Duration is wall time at the selected playback speed.
type MixPlan struct {
	Mode                MixMode
	At, Start, Duration time.Duration
	BPM, NextBPM, Speed float64
	Bars, Shift         int
	OutLoop, InLoop     time.Duration
	GlideBars           int
}

type Vocals struct {
	Known bool
	Lines [][2]time.Duration
}

func (v Vocals) sung(at, until time.Duration) time.Duration {
	var overlap time.Duration
	for _, line := range v.Lines {
		overlap += max(0, min(until, line[1])-max(at, line[0]))
	}
	return overlap
}

func (p MixPoints) bar() time.Duration { return time.Duration(float64(4*time.Minute) / p.BPM) }

func (p MixPoints) before(t time.Duration) time.Duration {
	return p.Downbeat + time.Duration(math.Floor(float64(t-p.Downbeat)/float64(p.bar())))*p.bar()
}

func (p MixPoints) entry() time.Duration { return p.before(p.First + p.bar() - 1) }

// PlanMix prefers an ordinary overlap to a poorly supported tempo change.
func PlanMix(a, b MixPoints, av, bv Vocals, speed float64, fade time.Duration, bars int, matchKeys bool) MixPlan {
	speed = clampSpeed(speed)
	end, start := a.Last, min(b.First, b.Length/4)
	plain := MixPlan{At: end - time.Duration(float64(fade)*speed), Start: start, Duration: fade, Speed: speed, BPM: a.BPM, NextBPM: b.BPM}
	if bars == 0 || max(a.Confidence, b.Confidence) < 0.2 {
		return plain
	}
	p := plain
	p.Mode = OnBeat
	if b.Confidence >= 0.2 && b.entry() <= min(b.Length/4, b.First+12*time.Second) {
		p.Start = b.entry()
	}
	if a.Confidence < 0.2 {
		return p
	}
	bar := a.bar()
	end = a.before(end)
	count := min(bars, int(min(end/3, 45*time.Second-p.Start)/bar))
	ratio := 1.0
	if min(a.Confidence, b.Confidence) >= 0.55 && p.Start == b.entry() {
		// Compare equivalent half- and double-time readings.
		for _, factor := range []float64{0.5, 2} {
			if math.Abs(math.Log2(a.BPM/(b.BPM*factor))) < math.Abs(math.Log2(a.BPM/p.NextBPM)) {
				p.NextBPM = b.BPM * factor
			}
		}
		ratio = a.BPM / p.NextBPM
		if speed*ratio == clampSpeed(speed*ratio) && ratio >= 0.9 && ratio <= 1.25 {
			p.Mode = Matched
		} else if loop, ok := p.bridge(a, b, av, bv); ok {
			if matchKeys {
				loop.Shift = keyShift(a, b)
			}
			return loop
		}
	}
	if p.Mode != Matched {
		p.NextBPM = b.BPM
		ratio = 1
		count = min(count, max(1, int(math.Round(float64(fade)*speed/float64(bar)))))
	}
	if shift := keyShift(a, b); shift != 0 {
		if matchKeys {
			p.Shift = shift
		} else {
			count = min(count, 2)
		}
	}
	count = min(count, int(float64(min(b.Length/3, 45*time.Second-p.Start))/(float64(bar)*ratio)))
	span := time.Duration(count) * bar
	if count < 1 || float64(span)/speed < float64(4*time.Second) || span > 70*time.Second-(a.Length-end) {
		return plain
	}
	p.At, p.Duration, p.Bars = end-span, time.Duration(float64(span)/speed), count
	// Try up to three earlier exits when both tracks would sing together.
	if av.Known && bv.Known {
		overlap := func(at time.Duration) int {
			both := 0
			for i := range 100 {
				offset := span * time.Duration(i) / 100
				other := p.Start + time.Duration(float64(offset)*ratio)
				if av.sung(at+offset, at+offset+span/100) > 0 && bv.sung(other, other+span/100) > 0 {
					both++
				}
			}
			return both
		}
		if base := overlap(p.At); base > 30 {
			for i := time.Duration(1); i <= 3; i++ {
				at := p.At - i*bar
				if at < 0 || a.Last-at-span > 12*time.Second {
					break
				}
				if overlap(at)*2 <= base {
					p.At = at
					break
				}
			}
		}
	}
	return p
}

func keyShift(a, b MixPoints) int {
	if min(a.KeyConfidence, b.KeyConfidence) < 0.25 {
		return 0
	}
	// Relative major and minor share a position on the circle of fifths.
	distance := func(delta int) int {
		steps := ((a.Key%12 + 3*(a.Key/12) + delta - b.Key%12 - 3*(b.Key/12) + 24) * 7) % 12
		return min(steps, 12-steps)
	}
	best := 0
	if distance(0) > 1 {
		for _, shift := range []int{1, -1, 2, -2} {
			if distance(shift) < distance(best) {
				best = shift
			}
		}
	}
	return best
}

func cleanLoop(p MixPoints, v Vocals, tail bool) (time.Duration, time.Duration) {
	if !v.Known {
		return 0, 0
	}
	bar := p.bar()
	for _, bars := range []time.Duration{4, 2, 1} {
		span := bars * bar
		from, limit := p.entry(), min(p.Length/4, 45*time.Second-span)
		if tail {
			// Leave room for the render block and the stretcher's lookahead.
			from = p.before(min(p.Last, p.Length-100*time.Millisecond) - span)
			limit = max(0, p.Length-60*time.Second, p.Last-span-12*time.Second)
		}
		for at := from; ; {
			if tail && at < limit || !tail && at > limit {
				break
			}
			clean := true
			for i := range bars {
				if v.sung(at+i*bar, at+(i+1)*bar) > min(200*time.Millisecond, bar*3/100) {
					clean = false
					break
				}
			}
			if clean {
				return at, span
			}
			if tail {
				at -= bar
			} else {
				at += bar
			}
		}
	}
	return 0, 0
}

func (p MixPlan) bridge(a, b MixPoints, av, bv Vocals) (MixPlan, bool) {
	in, out := p.Speed*a.BPM/p.NextBPM, p.Speed*p.NextBPM/a.BPM
	if !av.Known || !bv.Known || clampSpeed(in) != in || clampSpeed(out) != out {
		return p, false
	}
	// The shared clock follows a linear tempo ramp in time. Bound the
	// steepest change per bar (at the lower tempo), and end on a loop seam.
	slow, fast := min(a.BPM, p.NextBPM), max(a.BPM, p.NextBPM)
	bars := max(2, int(math.Ceil((fast-slow)*(fast+slow)/(2*slow*2.5))))
	p.At, p.OutLoop = cleanLoop(a, av, true)
	p.Start, p.InLoop = cleanLoop(b, bv, false)
	if p.OutLoop == 0 || p.InLoop == 0 || p.Start > b.First+12*time.Second {
		return p, false
	}
	cycle := max(1, int(math.Round(p.InLoop.Minutes()*p.NextBPM/4)))
	for (bars+8)%cycle != 0 {
		bars++
	}
	if bars > 24 {
		return p, false
	}
	p.Mode, p.GlideBars, p.Bars = LoopMix, bars, bars+8
	minutes := 16/a.BPM + float64(8*bars)/(a.BPM+p.NextBPM) + 16/p.NextBPM
	p.Duration = time.Duration(minutes * float64(time.Minute) / p.Speed)
	return p, true
}
