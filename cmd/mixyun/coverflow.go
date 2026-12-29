package main

import (
	"image"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/audio"
)

const (
	coverFade = 1500 * time.Millisecond
	flowFrame = time.Second / 30
	flowSize  = 64
)

// The four corners and a smaller, more vivid pool from the sleeve. The
// artwork worker samples the softened thumbnail once, even when the theme
// has its own accent or the phone doesn't request an artwork palette.
type flowPalette struct {
	colors       [5]style.Color
	bright, dark float32
}

func extractFlowPalette(img *image.RGBA) *flowPalette {
	pal := artwork.PickPalette(img, true)
	var out flowPalette
	for i, c := range pal.Regions {
		out.colors[i] = colRGBA(c)
	}
	out.colors[4] = colRGBA(pal.Accent)
	for _, c := range out.colors {
		luma := (54*float32(c.R) + 183*float32(c.G) + 19*float32(c.B)) / 256
		out.bright = max(out.bright, luma)
		out.dark = max(out.dark, 255-luma)
	}
	return &out
}

// Keep only the current colours and one starting palette. A second skip
// midway through a fade starts from the blended colours actually displayed.
type backdropState struct {
	url                 string
	from, target, shown flowPalette
	fadeAt              time.Time
	motion              flowMotion
	bitmap              *ui.Bitmap
	frames              [2]*image.RGBA
	next                int
	painted             time.Time
	power               *ui.Signal[bool]
	users               int
	cancel              func()
}

func (b *backdropState) setCover(url string, pal flowPalette, now time.Time, still bool) {
	if b.url == url && b.target == pal {
		return
	}
	b.fadeAt = time.Time{}
	if backdropCrossfade(b.url, url, still) {
		b.from, b.fadeAt = b.shown, now
	} else {
		b.shown = pal
	}
	b.url, b.target = url, pal
	b.motion.bass = bassDetector{}
	b.painted = time.Time{}
}

func (b *backdropState) blend(now time.Time, still bool) {
	if b.fadeAt.IsZero() {
		return
	}
	if still || now.Sub(b.fadeAt) >= coverFade {
		b.shown, b.fadeAt = b.target, time.Time{}
		return
	}
	t := clamp01f(float32(now.Sub(b.fadeAt)) / float32(coverFade))
	t = t * t * (3 - 2*t)
	for i, c := range b.from.colors {
		b.shown.colors[i] = c.Mix(b.target.colors[i], t)
	}
	b.shown.bright = b.from.bright + (b.target.bright-b.from.bright)*t
	b.shown.dark = b.from.dark + (b.target.dark-b.from.dark)*t
}

// Detect attacks relative to the recent low end. The analyser's display
// bytes clip at -30 dB; use magnitudes so loud passages still have dynamics.
type bassDetector struct {
	mean, previous float64
	last, hit      time.Time
}

func (d *bassDetector) attack(now time.Time, a *audio.Analysis) float64 {
	var level float64
	for _, db := range a.Decibels[:2] {
		level += math.Pow(10, float64(db)/20)
	}
	dt := now.Sub(d.last).Seconds()
	d.last = now
	if dt > 0.3 || dt <= 0 {
		d.mean, d.previous = level, level
		return 0
	}
	base, rise := max(d.mean, 0.0008), level-d.previous
	d.previous = level
	d.mean += (level - d.mean) * (1 - math.Exp(-dt/0.36))
	if now.Sub(d.hit) < 180*time.Millisecond || rise < level*0.10 || level < 1.28*base {
		return 0
	}
	d.hit = now
	return min(1, (level/base-1)*0.85)
}

type flowMotion struct {
	last                time.Time
	phase, speed, pulse float64
	bass                bassDetector
}

// Integrate velocity so a seek, a pause or a new track never teleports
// the colours. The brief kick decays faster than the pause coast.
func (m *flowMotion) step(now time.Time, playing, still bool, attack float64) bool {
	if still {
		m.last = time.Time{}
		m.speed, m.pulse = 0, 0
		m.bass = bassDetector{}
		return false
	}
	dt := min(0.1, max(0, now.Sub(m.last).Seconds()))
	if m.last.IsZero() {
		dt = 0
	}
	m.last = now
	if playing {
		m.speed = 1
	} else {
		m.speed *= math.Exp(-dt / 0.21)
		if m.speed < 0.015 {
			m.speed = 0
		}
		m.bass = bassDetector{}
	}
	m.pulse = max(attack, m.pulse*math.Exp(-dt/0.17))
	if m.pulse < 0.01 {
		m.pulse = 0
	}
	m.phase += dt * 0.19 * m.speed * (1 + 3*m.pulse)
	return m.speed > 0 || m.pulse > 0
}

func (s *shell) coverAttack(now time.Time) float64 {
	if s.svc.Player == nil {
		return 0
	}
	var a audio.Analysis
	if !s.svc.Player.ReadBackdropAnalysis(&a) {
		return 0
	}
	return s.backdrop.motion.bass.attack(now, &a)
}

// A small, smooth colour field scales to any window in one image draw.
// Offset the centres independently and bend rows and columns to avoid
// rigid rotation. The beat grows the field by up to 5%, never the text.
func drawFlow(img *image.RGBA, colors [5]style.Color, phase, pulse float64) {
	var x, y [5]float32
	for i := range 4 {
		t := phase*(0.8+0.11*float64(i)) + float64(i)*2.4
		x[i] = 0.22 + 0.56*float32(i%2) + 0.23*float32(math.Sin(t))
		y[i] = 0.22 + 0.56*float32(i/2) + 0.24*float32(math.Cos(t*0.83))
	}
	x[4] = 0.5 + 0.34*float32(math.Cos(phase*0.71))
	y[4] = 0.5 + 0.36*float32(math.Sin(phase*1.17))
	var axis, bend [flowSize]float32
	for i := range axis {
		axis[i] = 0.5 + ((float32(i)+0.5)/flowSize-0.5)/float32(1+0.05*pulse)
		bend[i] = 0.10 * float32(math.Sin(float64(axis[i])*5+phase))
	}
	for j := range flowSize {
		row := img.Pix[j*img.Stride:][:4*flowSize]
		for i := range flowSize {
			u, v := axis[i]+bend[j], axis[j]-bend[i]
			var r, g, b, sum float32
			for k, c := range colors {
				dx, dy := u-x[k], v-y[k]
				d := 0.095 + dx*dx + dy*dy
				w := 1 / (d * d)
				r += float32(c.R) * w
				g += float32(c.G) * w
				b += float32(c.B) * w
				sum += w
			}
			offset := 4 * i
			row[offset], row[offset+1], row[offset+2], row[offset+3] = uint8(r/sum+0.5), uint8(g/sum+0.5), uint8(b/sum+0.5), 255
		}
	}
}

func (b *backdropState) render(now time.Time) {
	// Bitmap.Update holds its pixels until the following update.
	img := b.frames[b.next]
	if img == nil {
		img = image.NewRGBA(image.Rect(0, 0, flowSize, flowSize))
		b.frames[b.next] = img
	}
	b.next ^= 1
	drawFlow(img, b.shown.colors, b.motion.phase, b.motion.pulse)
	if b.bitmap == nil {
		b.bitmap = ui.NewBitmap(img)
	} else {
		b.bitmap.Update(img)
	}
	b.painted = now
}
