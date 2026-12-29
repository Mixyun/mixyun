package main

import (
	"image"
	"image/draw"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	backdropPixels = 96
	backdropSigma  = backdropBlur
	backdropBleed  = 3 * backdropSigma
)

func (a *artworks) backdrop(images []media.Image) (string, *artEntry) {
	key := artKey{
		url:      artworkURL(images, backdropPixels),
		px:       backdropPixels,
		phosphor: a.phosphor,
		backdrop: true,
	}
	a.lookup(key, true)
	return key.url, a.m[key]
}

// blurBackdrop runs on the artwork worker. Use the stretch at a reference
// window size to express the old 60 DIP Gaussian in source pixels. A fixed
// reference lets both pages reuse one bitmap across resizes and DPI changes.
func blurBackdrop(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if b.Empty() {
		return src
	}
	const refW, refH = 1280 + 2*backdropBleed, 720 + 2*backdropBleed
	scale := max(float64(refW)/float64(w), float64(refH)/float64(h))
	sigma := backdropSigma / scale
	radius := int(math.Ceil(3 * sigma))
	weights := make([]float32, 2*radius+1)
	var sum float32
	for i := range weights {
		x := float64(i-radius) / sigma
		weights[i] = float32(math.Exp(-0.5 * x * x))
		sum += weights[i]
	}
	for i := range weights {
		weights[i] /= sum
	}

	// Filter in premultiplied RGBA to keep transparent artwork from bleeding
	// colour into its neighbours. Repeat the edge so the background stays
	// filled all the way to the edges of the window.
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Src)
	rows := make([][4]float32, w*h)
	for y := range h {
		for x := range w {
			p := &rows[y*w+x]
			for i, weight := range weights {
				off := out.PixOffset(min(max(x+i-radius, 0), w-1), y)
				for c := range p {
					p[c] += weight * float32(out.Pix[off+c])
				}
			}
		}
	}
	for y := range h {
		for x := range w {
			var p [4]float32
			for i, weight := range weights {
				row := min(max(y+i-radius, 0), h-1)
				for c, v := range rows[row*w+x] {
					p[c] += weight * v
				}
			}
			off := out.PixOffset(x, y)
			for c, v := range p {
				out.Pix[off+c] = uint8(min(v+0.5, 255))
			}
		}
	}
	return out
}

// Share the flow with the lyrics stage and phone sheet. The desktop
// keeps the user's veil, including on tracks without a cover.
func (s *shell) coverBackdrop() {
	ui.Show(s.onBackdrop, func() {
		ui.Dynamic(func() {
			cur, ok := s.currentTrack()
			if ok && !s.flowBackdrop(cur.Artwork, pageBackdrop, 0) {
				amb := s.ambientOf(cur.Artwork)
				s.backdropGround(amb)
				s.backdropWash(amb)
			}
		})
	})
}

// backdropGround paints the opaque fallback ground for a track without a
// cover: the ambient background washing down into the theme's ground.
func (s *shell) backdropGround(amb ambient) {
	ui.Box().Key("backdrop-fallback").Style(
		style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
		ui.GradientFill(ui.LinearGradient{
			From:  backdropFallback(amb, s.lk.bg, 0),
			To:    backdropFallback(amb, s.lk.bg, 1),
			Angle: 180,
		}),
	).PassThrough(true)
}

func (s *shell) backdropWash(amb ambient) {
	ui.Box().Key("backdrop-wash").Style(style.Position(style.Absolute), style.Insets(0), ui.GradientFill(s.coverWash(amb))).PassThrough(true)
}

func (s *shell) coverWash(amb ambient) ui.LinearGradient {
	veil := float32(s.set.CoverBackdropVeil)
	return ui.LinearGradient{From: backdropWash(amb, s.lk.bg, veil, 0), To: backdropWash(amb, s.lk.bg, veil, 1), Angle: 180}
}

// ambientOf resolves the immersive colours for the artwork images: the
// cover's palette when it is known, else the fallback toned from the
// theme's accent.
func (s *shell) ambientOf(images []media.Image) ambient {
	key := paletteKey(artworkURL(images, 120), s.lk.dark)
	has := s.artPaletteOK && s.artPaletteKey == key
	return ambientFor(s.artPalette, has, s.lk.accent, s.lk.dark)
}

type backdropView int

const (
	pageBackdrop backdropView = iota
	sheetBackdrop
	stageBackdrop
)

// Draw only a loaded cover. Keep the current field while a replacement
// loads; a late answer for a skipped song never enters the transition.
func (s *shell) flowBackdrop(images []media.Image, view backdropView, scrim float32) bool {
	c := ui.Current()
	b := &s.backdrop
	url, entry := s.art.backdrop(images)
	if entry == nil || entry.palette == nil && !entry.loading {
		b.url = ""
		b.fadeAt = time.Time{}
		b.motion = flowMotion{}
		return false
	}
	if entry.palette == nil && b.url == "" {
		return false
	}
	low := b.watchPower(c)
	hidden := c.WindowHidden()
	stage := s.stageOpenSignal()
	el := ui.Box().Key("cover-flow").Style(style.Position(style.Absolute), style.Insets(0)).PassThrough(true)
	if view == stageBackdrop {
		el.Style(style.ZIndex(-1))
	}
	var playing, still, covered bool
	ui.Effect(func() {
		playing = s.audioPlaying()
		still = c.Preferences().ReduceMotion || low.Get()
		covered = hidden.Get() || view != stageBackdrop && stage.Get()
		el.Repaint()
	})
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		if !covered && entry.palette != nil {
			b.setCover(url, entry.palette, now, still)
		}
		if b.url == "" {
			return
		}
		if !covered {
			s.advanceFlow(p, playing, still)
		}
		if b.bitmap != nil {
			p.Image(b.bitmap, r, ui.FillBox)
		}
		switch view {
		case pageBackdrop:
			peak := b.shown.dark
			if s.lk.dark {
				peak = b.shown.bright
			}
			amb := ambient{Background: s.lk.bg, exposure: clamp01f((peak - 158) / 97)}
			p.FillGradient(r, s.coverWash(amb), 0)
		case sheetBackdrop:
			shade := style.RGB(6, 12, 15)
			alpha := 0.22 + 0.32*clamp01f((b.shown.bright-110)/145)
			p.FillGradient(r, ui.LinearGradient{Angle: 180, From: shade.Alpha(alpha), To: shade.Alpha(alpha + 0.24)}, 0)
		case stageBackdrop:
			paintStageVeil(p, r, b.shown.stageVeil(scrim))
		}
	})
	return true
}

// On a white cover use the style's full scrim. Let darker covers show
// through until they reach the same brightness under the lyrics.
func (p *flowPalette) stageVeil(scrim float32) float32 {
	return max(0.14, 1-(1-scrim)*255/max(1, p.bright))
}

func (s *shell) advanceFlow(p *ui.Painter, playing, still bool) {
	b, now := &s.backdrop, p.Now()
	fading := !b.fadeAt.IsZero()
	deadline := b.fadeAt.Add(coverFade)
	var interval time.Duration
	if fps := s.set.CoverBackdropFPS; fps > 0 {
		interval = time.Second / time.Duration(fps)
	}
	// Leave uncapped motion to the display clock. A custom limit applies to
	// this bitmap alone, including repaints triggered by lyrics or controls.
	if still || b.painted.IsZero() || b.interval != interval {
		b.due = time.Time{}
		b.interval = interval
	}
	if !b.due.IsZero() && now.Before(b.due) && (playing || b.motion.speed > 0 || fading) {
		p.RepaintAfter(b.due.Sub(now))
		return
	}
	b.blend(now, still)
	var attack float64
	if playing && !still {
		attack = s.coverAttack(now)
	}
	// A window that was hidden may not have painted for several seconds.
	if now.Sub(b.motion.last) > max(300*time.Millisecond, 2*interval) {
		b.motion.last = time.Time{}
	}
	moving := b.motion.step(now, playing, still, attack)
	if b.painted.IsZero() || fading || moving {
		b.render(now)
	}
	if !moving && b.fadeAt.IsZero() {
		b.due = time.Time{}
		return
	}
	if interval == 0 {
		p.AnimationFrame()
		return
	}
	// Advance from the previous deadline to avoid rounding each interval up
	// to whole refreshes. Skip missed frames after a stall or a hidden window.
	if b.due.IsZero() || now.Sub(b.due) >= interval {
		b.due = now
	}
	b.due = b.due.Add(interval)
	if !b.fadeAt.IsZero() && deadline.Before(b.due) {
		b.due = deadline
	}
	p.RepaintAfter(b.due.Sub(now))
}
