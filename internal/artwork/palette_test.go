package artwork

import (
	"context"
	"image"
	"image/color"
	"testing"
)

func solidCover(size int, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.Set(x, y, c)
		}
	}
	return img
}

// TestPickPalette checks that a cover yields an accent, a toned ground and
// readable inks in both modes, and that grey covers stay neutral.
func TestPickPalette(t *testing.T) {
	blue := solidCover(120, color.RGBA{0x20, 0x60, 0xe0, 0xff})
	grey := solidCover(120, color.RGBA{0x80, 0x80, 0x80, 0xff})
	for _, dark := range []bool{true, false} {
		p := PickPalette(blue, dark)
		if p.Accent != (color.RGBA{0x20, 0x60, 0xe0, 0xff}) {
			t.Errorf("dark=%v accent = %v", dark, p.Accent)
		}
		l := luminance(p.Background)
		if dark && l > 0.12 {
			t.Errorf("dark ground luminance = %.3f", l)
		}
		if !dark && l < 0.7 {
			t.Errorf("light ground luminance = %.3f", l)
		}
		if contrast(p.Muted, p.Background) < 4.5 {
			t.Errorf("dark=%v muted contrast = %.2f", dark, contrast(p.Muted, p.Background))
		}
		if contrast(p.AccentText, p.Accent) < 4.5 {
			t.Errorf("dark=%v accent text contrast = %.2f", dark, contrast(p.AccentText, p.Accent))
		}
		if p.Surface == p.Background {
			t.Errorf("dark=%v surface equals ground", dark)
		}
		g := PickPalette(grey, dark)
		dr, dg := int(g.Background.R)-int(g.Background.G), int(g.Background.G)-int(g.Background.B)
		if dr < -2 || dr > 2 || dg < -2 || dg > 2 {
			t.Errorf("dark=%v grey cover ground is not neutral: %v", dark, g.Background)
		}
	}
}

// TestFallbackPalette checks that the no-cover fallback is deterministic,
// keeps the seed as its accent and yields a readable ground.
func TestFallbackPalette(t *testing.T) {
	seed := color.RGBA{0x00, 0xbd, 0xe3, 0xff}
	for _, dark := range []bool{true, false} {
		a := FallbackPalette(seed, dark)
		b := FallbackPalette(seed, dark)
		if a != b {
			t.Errorf("dark=%v fallback is not deterministic: %v, %v", dark, a, b)
		}
		if a.Accent != seed {
			t.Errorf("dark=%v fallback accent = %v, want %v", dark, a.Accent, seed)
		}
		if contrast(a.Muted, a.Background) < 4.5 {
			t.Errorf("dark=%v fallback muted contrast = %.2f", dark, contrast(a.Muted, a.Background))
		}
	}
	other := FallbackPalette(color.RGBA{0xe6, 0x00, 0x7e, 0xff}, true)
	if other.Background == FallbackPalette(seed, true).Background {
		t.Error("fallback ground ignores the seed's hue")
	}
	// A zero seed falls back to the default accent rather than black.
	if p := FallbackPalette(color.RGBA{}, true); p.Accent != defaultAccent {
		t.Errorf("zero seed accent = %v", p.Accent)
	}
	// No image uses the same fallback.
	if p := PickPalette(nil, true); p != FallbackPalette(defaultAccent, true) {
		t.Errorf("nil image palette = %v", p)
	}
}

func TestClientPalette(t *testing.T) {
	c := &Client{}
	if _, err := c.Palette(context.Background(), "http://example.com/a.jpg", true); err == nil {
		t.Error("an insecure address was read")
	}
}
