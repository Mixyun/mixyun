package artwork

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"net/http"
	"net/url"
)

// Palette is the set of colours a cover lends the interface: the accent
// that marks what is chosen, the ground the cover washes, a surface that
// sits on that ground, and inks that read on them. It is what the
// immersive player draws its backdrop and highlights with, and the base
// of the shared design tokens.
type Palette struct {
	// Regions holds the top left, top right, bottom left and bottom right cover colours.
	Regions    [4]color.RGBA
	Accent     color.RGBA
	Background color.RGBA
	Surface    color.RGBA
	AccentText color.RGBA
	Muted      color.RGBA
}

// defaultAccent is the fallback accent when there is no cover to take
// one from.
var defaultAccent = color.RGBA{0x7b, 0x5c, 0xff, 0xff}

// PickPalette returns the palette of img in a dark or a light interface.
// The accent is Pick's; the ground keeps the cover's hue, toned to a
// depth that lets the interface's ink read, and falls back to a neutral
// grey for covers without a hue.
func PickPalette(img image.Image, dark bool) Palette {
	if img == nil {
		return FallbackPalette(defaultAccent, dark)
	}
	accent := Pick(img)
	bounds := img.Bounds()
	avg := averageColor(img, bounds)
	pal := paletteOf(avg, accent, dark)
	mid := bounds.Min.Add(bounds.Size().Div(2))
	for i := range pal.Regions {
		region := bounds
		if i%2 == 0 {
			region.Max.X = mid.X
		} else {
			region.Min.X = mid.X
		}
		if i < 2 {
			region.Max.Y = mid.Y
		} else {
			region.Min.Y = mid.Y
		}
		if !region.Empty() {
			pal.Regions[i] = averageColor(img, region)
		}
	}
	return pal
}

// FallbackPalette returns the palette used when no cover is available,
// as for a track without artwork or an instrumental: the accent is seed
// and the ground takes a quiet tint of its hue. It is deterministic.
func FallbackPalette(seed color.RGBA, dark bool) Palette {
	if seed == (color.RGBA{}) {
		seed = defaultAccent
	}
	seed.A = 0xff
	return paletteOf(seed, seed, dark)
}

// paletteOf builds a palette from the cover's average colour and accent.
func paletteOf(avg, accent color.RGBA, dark bool) Palette {
	avg.A, accent.A = 0xff, 0xff
	h, s, _ := rgbToHSL(avg)
	ah, as, _ := rgbToHSL(accent)
	// A cover with no hue of its own, or one that is mostly grey, borrows
	// the accent's hue quietly, so the ground still belongs to the cover.
	if s < 0.06 && as > 0.15 {
		h, s = ah, 0.35
	}
	// Blend a little of the accent into the ground so vivid covers colour
	// the wash, while the cover's average keeps its overall mood.
	r, g, b := hslToRGB(h, clamp(s, 0, 0.6), 0.5)
	avg = mixRGB(avg, color.RGBA{uint8(math.Round(r * 255)), uint8(math.Round(g * 255)), uint8(math.Round(b * 255)), 0xff}, 0.2)
	h, s, _ = rgbToHSL(avg)
	var lo, hi float64
	if dark {
		lo, hi = 0.09, 0.17
		s = clamp(s*0.9, 0, 0.5)
	} else {
		lo, hi = 0.91, 0.97
		s = clamp(s*0.7, 0, 0.35)
	}
	// Keep the ground readable: tone its lightness into the range of the
	// mode without changing its hue.
	_, _, l := rgbToHSL(avg)
	l = min(max(l, lo), hi)
	r, g, b = hslToRGB(h, s, l)
	bg := color.RGBA{uint8(math.Round(clamp01(r) * 255)), uint8(math.Round(clamp01(g) * 255)), uint8(math.Round(clamp01(b) * 255)), 0xff}
	var surface color.RGBA
	if dark {
		surface = mixRGB(bg, palWhite, 0.07)
	} else {
		surface = mixRGB(bg, palBlack, 0.04)
	}
	ink := inkOn(bg)
	muted := readableAt(mixRGB(ink, bg, 0.38), bg, 4.5)
	return Palette{
		Regions:    [4]color.RGBA{avg, avg, avg, avg},
		Accent:     accent,
		Background: bg,
		Surface:    surface,
		AccentText: inkOn(accent),
		Muted:      muted,
	}
}

// averageColor is the mean colour of img, sampled on the same grid as
// Pick so that it stays cheap on large covers.
func averageColor(img image.Image, bounds image.Rectangle) color.RGBA {
	stepX := max(bounds.Dx()/48, 1)
	stepY := max(bounds.Dy()/48, 1)
	var r, g, b, n float64
	for y := bounds.Min.Y; y < bounds.Max.Y; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X; x += stepX {
			cr, cg, cb, ca := img.At(x, y).RGBA()
			if ca == 0 {
				continue
			}
			r += float64(cr >> 8)
			g += float64(cg >> 8)
			b += float64(cb >> 8)
			n++
		}
	}
	if n == 0 {
		return defaultAccent
	}
	return color.RGBA{
		uint8(math.Round(r / n)),
		uint8(math.Round(g / n)),
		uint8(math.Round(b / n)),
		0xff,
	}
}

var (
	palBlack = color.RGBA{0, 0, 0, 0xff}
	palWhite = color.RGBA{255, 255, 255, 0xff}
)

func clamp01(v float64) float64 { return min(max(v, 0), 1) }
func clamp(v, lo, hi float64) float64 {
	return min(max(v, lo), hi)
}

// mixRGB mixes b into a by t, from 0 (a) to 1 (b).
func mixRGB(a, b color.RGBA, t float64) color.RGBA {
	f := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*clamp01(t)))
	}
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 0xff}
}

// luminance is the relative luminance of c, as WCAG computes it.
func luminance(c color.RGBA) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// inkOn picks black or white, whichever reads better on c.
func inkOn(c color.RGBA) color.RGBA {
	if luminance(c) > 0.179 {
		return palBlack
	}
	return palWhite
}

// contrast is the contrast ratio of a and b, as WCAG computes it.
func contrast(a, b color.RGBA) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// readableAt shifts c toward white or black until it reads on ground at
// ratio, keeping its hue where it can.
func readableAt(c, ground color.RGBA, ratio float64) color.RGBA {
	if contrast(c, ground) >= ratio {
		return c
	}
	toward, other := palWhite, palBlack
	if luminance(c) < luminance(ground) {
		toward, other = palBlack, palWhite
	}
	if contrast(toward, ground) < ratio {
		toward = other
	}
	for range 40 {
		if c = mixRGB(c, toward, 0.15); contrast(c, ground) >= ratio {
			return c
		}
	}
	return toward
}

// rgbToHSL converts c to its hue in degrees, and its saturation and
// lightness from 0 to 1.
func rgbToHSL(c color.RGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (hi + lo) / 2
	d := hi - lo
	if d == 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return 60 * h, clamp01(s), l
}

// hslToRGB converts hue in degrees, saturation and lightness to channels
// from 0 to 1.
func hslToRGB(h, s, l float64) (r, g, b float64) {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 360
	s, l = clamp01(s), clamp01(l)
	if s == 0 {
		return l, l, l
	}
	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - l*s
	}
	p := 2*l - q
	hue := func(t float64) float64 {
		t = math.Mod(t+1, 1)
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return hue(h + 1.0/3), hue(h), hue(h - 1.0/3)
}

// Palette returns the palette of the artwork at rawURL in a dark or light
// interface, as PickPalette does. It reads https addresses only, and uses
// Store when it is set.
func (c *Client) Palette(ctx context.Context, rawURL string, dark bool) (Palette, error) {
	img, err := c.image(ctx, rawURL)
	if err != nil {
		return Palette{}, err
	}
	return PickPalette(img, dark), nil
}

// image decodes the artwork at rawURL, through Store when it is set.
func (c *Client) image(ctx context.Context, rawURL string) (image.Image, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return nil, errors.New("artwork: only https artwork is read")
	}
	if c.Store != nil {
		return c.Store.Image(ctx, u.String())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("artwork: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("artwork: HTTP %d", res.StatusCode)
	}
	img, _, err := image.Decode(io.LimitReader(res.Body, maxSize))
	if err != nil {
		return nil, fmt.Errorf("artwork: %w", err)
	}
	return img, nil
}
