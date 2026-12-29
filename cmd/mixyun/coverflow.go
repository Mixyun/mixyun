package main

import (
	"image"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
)

const (
	coverFade = 1500 * time.Millisecond
	flowSize  = 64
)

// Keep the spatial layout of the sleeve. A small highlight between dark
// areas should travel through the background without tinting the whole thing.
const flowGrid = 12

type flowRGB struct{ r, g, b float32 }

func (a flowRGB) mix(b flowRGB, t float32) flowRGB {
	return flowRGB{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

type flowPalette struct {
	colors       [flowGrid * flowGrid]flowRGB
	bright, dark float32
}

// A weighted 2.4-norm tracks the brightness of saturated colours as well
// as greys. Blending samples cannot exceed their blended bounds, so the
// veil can stay constant as the brightest part of the cover moves around.
func (c flowRGB) brightness() float32 {
	pow := func(v float32) float64 { return math.Pow(float64(v), 2.4) }
	return float32(math.Pow(0.2126*pow(c.r)+0.7152*pow(c.g)+0.0722*pow(c.b), 1/2.4))
}

// Restore chroma lost to blur, lift shadows and compress highlights.
// Preserve the white point and keep monochrome sleeves neutral.
func extractFlowPalette(img *image.RGBA) *flowPalette {
	var out flowPalette
	bounds := img.Bounds()
	lo, hi := float32(255), float32(0)
	for i := range out.colors {
		x := bounds.Min.X + (2*(i%flowGrid)+1)*bounds.Dx()/(2*flowGrid)
		y := bounds.Min.Y + (2*(i/flowGrid)+1)*bounds.Dy()/(2*flowGrid)
		c := img.RGBAAt(x, y)
		r, g, b := float32(c.R), float32(c.G), float32(c.B)
		l := 0.213*r + 0.715*g + 0.072*b
		channel := func(v float32) float32 { return max(0, l+2.35*(v-l)) }
		r, g, b = channel(r), channel(g), channel(b)
		peak := (flowRGB{r, g, b}).brightness()
		gain := 2.5 / (1 + peak/80)
		gain += (1 - gain) * clamp01f((l-210)/45)
		gain = min(255/max(1, r, g, b), gain)
		out.colors[i] = flowRGB{r * gain, g * gain, b * gain}
		lo, hi = min(lo, peak*gain), max(hi, peak*gain)
	}
	// On nearly flat covers, add a little relief in the same hue. The
	// warped surface carries this shading along with the artwork.
	relief := 0.16 * clamp01f(1-(hi-lo)/40)
	for i, c := range out.colors {
		x, y := float64(i%flowGrid)/flowGrid, float64(i/flowGrid)/flowGrid
		shade := relief * float32(0.5+0.5*math.Sin(6*x+3*y)*math.Cos(5*y-2*x))
		c = c.mix(flowRGB{}, shade)
		out.colors[i] = c
		out.dark = max(out.dark, 255-(0.213*c.r+0.715*c.g+0.072*c.b))
	}
	out.bright = hi
	return &out
}

// Keep only the current texture and one starting point. A second skip
// midway through a fade starts from the blended colours actually displayed.
type backdropState struct {
	url         string
	from, shown flowPalette
	target      *flowPalette
	fadeAt      time.Time
	motion      flowMotion
	bitmap      *ui.Bitmap
	frames      [2]*image.RGBA
	next        int
	painted     time.Time
	due         time.Time
	interval    time.Duration
	power       *ui.Signal[bool]
	users       int
	cancel      func()
}

func (b *backdropState) setCover(url string, pal *flowPalette, now time.Time, still bool) {
	if b.url == url && b.target == pal {
		return
	}
	b.fadeAt = time.Time{}
	if backdropCrossfade(b.url, url, still) {
		b.from, b.fadeAt = b.shown, now
	} else {
		b.shown = *pal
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
		b.shown, b.fadeAt = *b.target, time.Time{}
		return
	}
	t := clamp01f(float32(now.Sub(b.fadeAt)) / float32(coverFade))
	t = t * t * (3 - 2*t)
	for i, c := range b.from.colors {
		b.shown.colors[i] = c.mix(b.target.colors[i], t)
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
	swell               float64
	bass                bassDetector
}

// Integrate velocity so a seek, a pause or a new track never teleports
// the colours. The brief kick decays faster than the pause coast.
func (m *flowMotion) step(now time.Time, playing, still bool, attack float64) bool {
	if still {
		m.last = time.Time{}
		m.speed, m.pulse, m.swell = 0, 0, 0
		m.bass = bassDetector{}
		return false
	}
	// Allow the full interval even at a custom rate of one frame per second.
	dt := min(1.0, max(0, now.Sub(m.last).Seconds()))
	if m.last.IsZero() || m.speed == 0 && m.pulse == 0 {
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
	// Ease into a kick over several frames instead of zooming in one step.
	m.swell += (m.pulse - m.swell) * (1 - math.Exp(-dt/0.065))
	if m.pulse < 0.01 {
		m.pulse, m.swell = 0, 0
	}
	m.phase += dt * 0.16 * m.speed * (1 + 1.85*m.pulse)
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

// Cubic B-splines smooth the thumbnail without a visible grid or a sharp
// fold at the edges. The outer texels extend beyond the edge of the cover.
func splineAxis(v float32) (int, [4]float32) {
	v = min(flowGrid-1, max(0, v*(flowGrid-1)))
	i := int(v)
	t := v - float32(i)
	u := 1 - t
	return i - 1, [4]float32{
		u * u * u / 6, (4 - 6*t*t + 3*t*t*t) / 6,
		(4 - 6*u*u + 3*u*u*u) / 6, t * t * t / 6,
	}
}

func (p *flowPalette) sample(x, y float32) flowRGB {
	ix, wx := splineAxis(x)
	iy, wy := splineAxis(y)
	var c flowRGB
	for j, b := range wy {
		row := min(flowGrid-1, max(0, iy+j)) * flowGrid
		for i, a := range wx {
			k := row + min(flowGrid-1, max(0, ix+i))
			v := p.colors[k]
			w := a * b
			c.r += v.r * w
			c.g += v.g * w
			c.b += v.b * w
		}
	}
	return c
}

// Sweep two differently scaled parts of the cover past each other. Bending
// the axes before rotation stretches highlights into broad, curved bands.
// The beat expands both layers around the centre, leaving the UI still.
func drawFlow(img *image.RGBA, pal *flowPalette, phase, swell float64) {
	var axis, dx, dy [flowSize]float32
	for i := range axis {
		v := ((float64(i)+0.5)/flowSize - 0.5) / (1 + 0.05*swell)
		axis[i] = float32(v)
		dx[i] = float32(0.16*math.Sin(5*v+phase) + 0.055*math.Cos(7*v-0.67*phase))
		dy[i] = float32(0.18*math.Cos(5*v-0.87*phase) - 0.05*math.Sin(6*v+phase))
	}
	sin, cos := math.Sincos(0.47*phase - 0.68)
	s, c := float32(sin), float32(cos)
	cx := 0.5 + 0.08*float32(math.Sin(phase*0.71))
	cy := 0.5 + 0.08*float32(math.Cos(phase*0.83))
	for j := range flowSize {
		row := img.Pix[j*img.Stride:][:4*flowSize]
		for i := range flowSize {
			u, v := axis[i]+dx[j], axis[j]+dy[i]
			x, y := u*c-v*s, u*s+v*c
			front := pal.sample(cx+0.84*x, cy+0.84*y)
			back := pal.sample(cy-0.68*(u*c+v*s), cx+0.68*(v*c-u*s))
			col := front.mix(back, 0.24+dx[j]*0.48-dy[i]*0.34)
			off := 4 * i
			row[off], row[off+1], row[off+2], row[off+3] = uint8(col.r+0.5), uint8(col.g+0.5), uint8(col.b+0.5), 255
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
	drawFlow(img, &b.shown, b.motion.phase, b.motion.swell)
	if b.bitmap == nil {
		b.bitmap = ui.NewBitmap(img)
	} else {
		b.bitmap.Update(img)
	}
	b.painted = now
}
