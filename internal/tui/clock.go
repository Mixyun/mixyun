package tui

import (
	"time"

	"github.com/mixyun/mixyun/lyrics"
)

// Clock abstracts time and timers so tests can drive lyrics and progress-bar
// scheduling deterministically with a fake clock.
type Clock interface {
	Now() time.Time
	NewTimer(d time.Duration) Timer
}

// Timer is a one-shot timer returned by Clock.NewTimer.
type Timer interface {
	C() <-chan time.Time
	Stop() bool
}

// RealClock uses the Go standard library time package.
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }
func (RealClock) NewTimer(d time.Duration) Timer {
	return realTimer{time.NewTimer(d)}
}

type realTimer struct{ *time.Timer }

func (t realTimer) C() <-chan time.Time { return t.Timer.C }

// EffectivePosition extrapolates playback position at now from a Snapshot.
func EffectivePosition(st Snapshot, now time.Time) time.Duration {
	pos := st.Position
	if st.Playing && !st.Loading && !st.CapturedAt.IsZero() && now.After(st.CapturedAt) {
		speed := st.Speed
		if speed <= 0 {
			speed = 1
		}
		elapsed := time.Duration(float64(now.Sub(st.CapturedAt)) * speed)
		pos += elapsed
	}
	if st.Duration > 0 && pos > st.Duration {
		pos = st.Duration
	}
	if pos < 0 {
		pos = 0
	}
	return pos
}

// NextWakeup computes the exact duration until the next visual change while
// playing: never using a fixed frame ticker.
//
// When paused or stopped, ok is false: the event loop sleeps with zero wakeups.
func NextWakeup(st Snapshot, lyr *lyrics.Lyrics, lyricsOffsetMs int, barWidth int, lyricsVisible bool, now time.Time) (time.Duration, bool) {
	if !st.Playing || st.Loading || st.Track == nil {
		return 0, false
	}
	speed := st.Speed
	if speed <= 0 {
		speed = 1
	}
	pos := EffectivePosition(st, now)

	// 1. At most once a second for the elapsed clock (mm:ss), aligned to the
	// next whole-second boundary in media time.
	remSec := time.Second - (pos % time.Second)
	if remSec <= 0 {
		remSec = time.Second
	}
	bestMedia := remSec

	// 2. Progress bar cell step: duration / barWidth, only if finer than 1s
	// and still meaningful (progress cell advances).
	if !st.Live && st.Duration > 0 && barWidth > 0 {
		cellDur := st.Duration / time.Duration(barWidth)
		if cellDur > 0 && cellDur < bestMedia {
			nextCell := (pos/cellDur + 1) * cellDur
			if d := nextCell - pos; d > 0 && d < bestMedia {
				bestMedia = d
			}
		}
	}

	// 3. Synced lyrics: schedule the exact next line or word boundary!
	if lyricsVisible && lyr != nil && lyr.Synced && len(lyr.Lines) > 0 {
		adjPosMs := pos.Milliseconds() + int64(lyricsOffsetMs)
		if dMs, ok := nextLyricEventMs(lyr.Lines, adjPosMs); ok {
			d := time.Duration(dMs) * time.Millisecond
			if d < bestMedia {
				bestMedia = d
			}
		}
	}

	// Convert media-time delta to wall-clock delay.
	wall := time.Duration(float64(bestMedia) / speed)
	if wall < 15*time.Millisecond {
		wall = 15 * time.Millisecond
	}
	return wall, true
}

// ActiveLyricIndex returns the index of the currently active line at adjPosMs,
// or -1 if before the first line.
func ActiveLyricIndex(lines []lyrics.Line, adjPosMs int64) int {
	active := -1
	for i, line := range lines {
		if int64(line.TimeMs) <= adjPosMs {
			active = i
		} else {
			break
		}
	}
	return active
}

// nextLyricEventMs returns the milliseconds until the next line start or next
// word start/end strictly after adjPosMs.
func nextLyricEventMs(lines []lyrics.Line, adjPosMs int64) (int64, bool) {
	best := int64(0)
	has := false
	consider := func(t int64) {
		if t <= adjPosMs {
			return
		}
		d := t - adjPosMs
		if !has || d < best {
			best = d
			has = true
		}
	}

	active := ActiveLyricIndex(lines, adjPosMs)
	if active >= 0 {
		for _, w := range lines[active].Words {
			consider(int64(w.StartMs))
			if w.EndMs > w.StartMs {
				consider(int64(w.EndMs))
			}
		}
	}
	if active+1 < len(lines) {
		consider(int64(lines[active+1].TimeMs))
	}
	return best, has
}
