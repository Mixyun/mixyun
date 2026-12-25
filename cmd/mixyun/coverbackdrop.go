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

type backdropTones struct {
	bright, dark uint8
}

// measureBackdrop runs once on the artwork worker, on the already blurred
// thumbnail. Premultiplied channels discount transparent pixels in both themes.
func measureBackdrop(img *image.RGBA) backdropTones {
	var tones backdropTones
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := img.RGBAAt(x, y)
			luma := uint8((54*int(pixel.R) + 183*int(pixel.G) + 19*int(pixel.B)) >> 8)
			tones.bright = max(tones.bright, luma)
			tones.dark = max(tones.dark, pixel.A-luma)
		}
	}
	return tones
}

// Only the part of the range opposite the theme needs a stronger wash.
func (s *shell) backdropExposure(key artKey) float32 {
	entry := s.art.m[key]
	if entry == nil {
		return 0
	}
	peak := entry.tones.dark
	if s.lk.dark {
		peak = entry.tones.bright
	}
	return clamp01f((float32(peak) - 128) / 127)
}

// backdropState is the cover backdrop shown, and the cover fading out
// under it as the track changes.
type backdropState struct {
	url, prevURL string
}

func (a *artworks) backdrop(images []media.Image) *ui.Bitmap {
	return a.bitmap(artKey{
		url:      artworkURL(images, backdropPixels),
		px:       backdropPixels,
		phosphor: a.phosphor,
		backdrop: true,
	})
}

// backdropImage keeps the same crop as the padded cover used for the
// window-space blur. Both views can draw the softened bitmap at any size.
func backdropImage(b *ui.Bitmap) ui.Element {
	return ui.Image(b).
		Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(-backdropBleed), style.Right(-backdropBleed), style.Bottom(-backdropBleed), style.Left(-backdropBleed)).PassThrough(true)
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

// coverBackdrop fills the now playing page with the softened cover, under
// a wash of the cover's toned palette that keeps the text readable. A
// track without a cover gets the ambient fallback ground instead, and a
// track change cross-fades from the previous cover unless the desktop
// asks for less motion.
func (s *shell) coverBackdrop() {
	c := ui.Current()
	cur, ok := s.st.Current()
	if !ok || !s.onBackdrop() {
		return
	}
	tok := s.lk.tokens()
	url := artworkURL(cur.Track.Artwork, backdropPixels)
	reduce := c.Preferences().ReduceMotion
	amb := s.ambientOf(cur.Track.Artwork)
	key := artKey{url: url, px: backdropPixels, phosphor: s.art.phosphor, backdrop: true}
	bitmap := s.art.bitmap(key)
	// Only a cover actually drawn can become the outgoing image. A skipped
	// track may finish loading while the next one is still pending.
	if bitmap == nil {
		entry := s.art.m[key]
		if entry != nil && entry.loading && backdropCrossfade(s.backdrop.url, url, reduce) {
			url = s.backdrop.url
			key.url = url
			bitmap = s.art.backdropURL(url)
		}
		s.backdrop.prevURL = ""
	}
	if bitmap == nil {
		s.backdrop = backdropState{}
		s.backdropGround(amb)
	} else {
		if url != s.backdrop.url {
			previous := s.backdrop.url
			s.backdrop = backdropState{url: url}
			if backdropCrossfade(previous, url, reduce) {
				s.backdrop.prevURL = previous
			}
		}
		backdropImage(bitmap)
		amb.exposure = s.backdropExposure(key)
		if prev := s.backdrop.prevURL; prev != "" {
			opacity := s.fadeBackdrop(prev, tok)
			key.url = prev
			amb.exposure += (s.backdropExposure(key) - amb.exposure) * opacity
		}
	}
	s.backdropWash(amb)
	if bitmap != nil && amb.FromCover && !s.lk.fx.phosphor {
		s.backdropLight(amb)
	}
}

// Drift the light, not the bitmap. The artwork worker only blurs each
// cover once. Use the player's clock so the light rests on pause.
func (s *shell) backdropLight(amb ambient) {
	c := ui.Current()
	glow := ui.Box().Key("backdrop-light").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0)).PassThrough(true)
	accent := amb.Accent
	if !c.Preferences().ReduceMotion {
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		accent = glow.AnimateColor("color", accent, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	}
	phase := float64(0)
	if !c.Preferences().ReduceMotion {
		phase = s.st.Position.Seconds() * 2 * math.Pi / 36
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	intensity := 0.18 * (1 - s.set.CoverBackdropVeil)
	// TODO(mygo 1.0): .RadialGradient is an attribute now: put ui.GradientFill(…) in the element's Style, given a signal or a function of the state
	glow.RadialGradient(ui.RadialGradient{
		Center: ui.Point{X: 0.23 + 0.09*float32(math.Sin(phase)), Y: 0.32 + 0.12*float32(math.Cos(phase))},
		Radius: min(w*0.68, h*0.92),
		Stops:  []ui.GradientStop{{Color: withAlpha(accent, intensity)}, {Color: withAlpha(accent, 0), At: 1}},
	})
}

// backdropGround paints the opaque fallback ground for a track without a
// cover: the ambient background washing down into the theme's ground.
func (s *shell) backdropGround(amb ambient) {
	// TODO(mygo 1.0): .Gradient(backdropFallback(amb, s.lk.bg, 0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.GradientFill(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("backdrop-fallback").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), ui.GradientFill(ui.LinearGradient{From: backdropFallback(amb, s.lk.bg, 0), To: backdropFallback(amb, s.lk.bg, 1), Angle: 180})).PassThrough(true)

}

// backdropWash paints the veil over the cover backdrop (or the fallback
// ground), from the cover's toned background at the top to the theme's
// ground at the foot.
func (s *shell) backdropWash(amb ambient) {
	c := ui.Current()
	veil := float32(s.set.CoverBackdropVeil)
	wash := ui.Box().Key("backdrop-wash").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true)
	// The palette can arrive after the image. Ease the tint on the existing
	// gradient without generating another blurred bitmap.
	top := backdropWash(amb, s.lk.bg, veil, 0)
	if !c.Preferences().ReduceMotion {
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		top = wash.AnimateColor("tint", top, ui.Animation{Duration: motionSlow, Ease: ui.EaseOut})
	}
	// TODO(mygo 1.0): .Gradient is an attribute now: put ui.GradientFill(…) in the element's Style, given a signal or a function of the state
	wash.Gradient(top, backdropWash(amb, s.lk.bg, veil, 1), 180)
}

// fadeBackdrop fades the previous cover out over the new one. The first
// frame opens the fade at full opacity and the next frame heads it for
// zero: AnimateTo starts a new channel at its first target, so heading for
// zero at once would jump there instead of fading. Once settled it clears
// itself, and while the desktop asks for less motion it clears at once.
func (s *shell) fadeBackdrop(prevURL string, tok designTokens) float32 {
	c := ui.Current()
	if c.Preferences().ReduceMotion {
		s.backdrop.prevURL = ""
		return 0
	}
	pb := s.art.backdropURL(prevURL)
	if pb == nil {
		s.backdrop.prevURL = ""
		return 0
	}
	// TODO(mygo 1.0): backdropImage no longer takes a context: give the key to the element it makes with .Key
	el := backdropImage(pb)
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	started := ui.Local(el, "fade", func() bool { return false })
	anim := ui.Animation{Duration: tok.MotionSlow, Ease: ui.EaseOut}
	op := float32(1)
	if *started {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		op = el.AnimateTo("out", 0, anim)
	} else {
		*started = true
		op = el.AnimateTo("out", 1, anim)
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	el.Style(ui.LiveOpacity(op))
	if *started && op <= 0.001 {
		s.backdrop.prevURL = ""
		c.Invalidate()
	}
	return op
}

// ambientOf resolves the immersive colours for the artwork images: the
// cover's palette when it is known, else the fallback toned from the
// theme's accent.
func (s *shell) ambientOf(images []media.Image) ambient {
	key := paletteKey(artworkURL(images, 120), s.lk.dark)
	has := s.artPaletteOK && s.artPaletteKey == key
	return ambientFor(s.artPalette, has, s.lk.accent, s.lk.dark)
}
