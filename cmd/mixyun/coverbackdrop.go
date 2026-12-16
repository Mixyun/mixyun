package main

import (
	"image"
	"image/draw"
	"math"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	backdropPixels = 96
	backdropSigma  = backdropBlur
	backdropBleed  = 3 * backdropSigma
	// backdropBands is how many strips the backdrop wash is painted in.
	backdropBands = 24
)

// backdropState is the cover backdrop shown, and the cover fading out
// under it as the track changes.
type backdropState struct {
	url, prevURL string
}

func (a *artworks) backdrop(c *ui.Context, images []media.Image) *ui.Bitmap {
	return a.bitmap(c, artKey{
		url:      artworkURL(images, backdropPixels),
		px:       backdropPixels,
		phosphor: a.phosphor,
		backdrop: true,
	})
}

// backdropImage keeps the same crop as the padded cover used for the
// window-space blur. Both views can draw the softened bitmap at any size.
func backdropImage(c *ui.Context, b *ui.Bitmap) ui.Element {
	return ui.Image(c, b).Absolute().Top(-backdropBleed).Right(-backdropBleed).
		Bottom(-backdropBleed).Left(-backdropBleed).Fit(ui.Cover).PassThrough()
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
func (s *shell) coverBackdrop(c *ui.Context) {
	cur, ok := s.st.Current()
	if !ok || !s.onBackdrop() {
		return
	}
	tok := s.lk.tokens()
	url := artworkURL(cur.Track.Artwork, backdropPixels)
	reduce := c.Preferences().ReduceMotion
	if url != s.backdrop.url {
		if backdropCrossfade(s.backdrop.url, url, reduce) {
			s.backdrop.prevURL = s.backdrop.url
		} else {
			s.backdrop.prevURL = ""
		}
		s.backdrop.url = url
	}
	amb := s.ambientOf(cur.Track.Artwork)
	b := s.art.backdrop(c, cur.Track.Artwork)
	if b != nil {
		backdropImage(c, b)
		if prev := s.backdrop.prevURL; prev != "" && prev != url {
			s.fadeBackdrop(c, prev, tok)
		}
	} else if prev := s.backdrop.prevURL; prev != "" && prev != url {
		// The new cover is still loading: keep the previous one showing until
		// it arrives, then cross-fade.
		if pb := s.art.backdropURL(c, prev); pb != nil {
			backdropImage(c, pb)
		} else {
			s.backdropGround(c, amb)
		}
	} else {
		s.backdropGround(c, amb)
	}
	s.backdropWash(c, amb)
}

// backdropGround paints the opaque fallback ground for a track without a
// cover: the ambient background washing down into the theme's ground.
func (s *shell) backdropGround(c *ui.Context, amb ambient) {
	ui.Box(c.Key("backdrop-fallback")).Absolute().Top(0).Right(0).Bottom(0).Left(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			for i := range backdropBands {
				t0 := float32(i) / float32(backdropBands)
				t1 := float32(i+1) / float32(backdropBands)
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H*t0, W: r.W, H: r.H*(t1-t0) + 1},
					backdropFallback(amb, s.lk.bg, (t0+t1)/2), 0)
			}
		})
}

// backdropWash paints the veil over the cover backdrop (or the fallback
// ground), from the cover's toned background at the top to the theme's
// ground at the foot.
func (s *shell) backdropWash(c *ui.Context, amb ambient) {
	veil := float32(s.set.CoverBackdropVeil)
	ui.Box(c.Key("backdrop-wash")).Absolute().Top(0).Right(0).Bottom(0).Left(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			for i := range backdropBands {
				t0 := float32(i) / float32(backdropBands)
				t1 := float32(i+1) / float32(backdropBands)
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H*t0, W: r.W, H: r.H*(t1-t0) + 1},
					backdropWash(amb, s.lk.bg, veil, (t0+t1)/2), 0)
			}
		})
}

// fadeBackdrop fades the previous cover out over the new one. The first
// frame opens the fade at full opacity and the next frame heads it for
// zero: AnimateTo starts a new channel at its first target, so heading for
// zero at once would jump there instead of fading. Once settled it clears
// itself, and while the desktop asks for less motion it clears at once.
func (s *shell) fadeBackdrop(c *ui.Context, prevURL string, tok designTokens) {
	if c.Preferences().ReduceMotion {
		s.backdrop.prevURL = ""
		return
	}
	pb := s.art.backdropURL(c, prevURL)
	if pb == nil {
		s.backdrop.prevURL = ""
		return
	}
	el := backdropImage(c.Key("backdrop-prev-"+prevURL), pb)
	started := ui.Local(el, "fade", func() bool { return false })
	anim := ui.Animation{Duration: tok.MotionSlow, Ease: ui.EaseOut}
	op := float32(1)
	if *started {
		op = el.AnimateTo("out", 0, anim)
	} else {
		*started = true
		op = el.AnimateTo("out", 1, anim)
		c.Invalidate()
	}
	el.Opacity(op)
	if *started && op <= 0.001 {
		s.backdrop.prevURL = ""
		c.Invalidate()
	}
}

// ambientOf resolves the immersive colours for the artwork images: the
// cover's palette when it is known, else the fallback toned from the
// theme's accent.
func (s *shell) ambientOf(images []media.Image) ambient {
	key := paletteKey(artworkURL(images, 120), s.lk.dark)
	has := s.artPaletteOK && s.artPaletteKey == key
	return ambientFor(s.artPalette, has, s.lk.accent, s.lk.dark)
}
