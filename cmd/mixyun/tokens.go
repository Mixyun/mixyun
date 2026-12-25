package main

import (
	"image/color"
	"math"
	"time"

	s "github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/artwork"
)

// The shared design tokens of the interface. The immersive player uses
// them first; the other pages can take them as they are restyled.
//
// spacing is on a 4 DIP grid, tightened by the compact density; radii
// follow the theme and layout design; type sizes follow the user's text
// size; and the motion durations are the ones new transitions use,
// shortened to nothing while the desktop asks for less motion.
const (
	spaceUnit = 4
	// backdropBlur is the Gaussian sigma, in DIPs, of the cover backdrop at
	// a reference 1280×720 window. The blur runs at a fixed reference size
	// so one bitmap serves every window size and DPI.
	backdropBlur = 60
	// glassAlpha is the faint fill of a glass surface over the backdrop,
	// and glowAlpha the tint of an ambient glow behind a cover.
	glassAlpha = 0.08
	glowAlpha  = 0.22
	// The motion scale of new transitions.
	motionFast = 150 * time.Millisecond
	motionBase = 260 * time.Millisecond
	motionSlow = 420 * time.Millisecond
	// lyricsMeasure is the widest a line of the page's lyrics runs before
	// wrapping, so long lines stay readable on wide screens.
	lyricsMeasure = 760
)

// designTokens are the measures the interface shares.
type designTokens struct {
	Space1, Space2, Space3, Space4, Space5, Space6, Space7 float32
	RadiusSm, RadiusMd, RadiusLg                           float32
	TypeCaption, TypeSmall, TypeBody, TypeSubtitle         float32
	TypeTitle                                              float32
	Blur, Glass, Glow                                      float32
	MotionFast, MotionBase, MotionSlow                     time.Duration
}

// tokensOf is the token set of the look k.
func (k *look) tokens() designTokens {
	space := func(n float32) float32 {
		if k.compact {
			return float32(math.Round(float64(spaceUnit*n) * 0.85))
		}
		return spaceUnit * n
	}
	return designTokens{
		Space1: space(1), Space2: space(2), Space3: space(3), Space4: space(4),
		Space5: space(6), Space6: space(8), Space7: space(12),
		RadiusSm: k.radiusSm, RadiusMd: k.radius, RadiusLg: k.radius * 1.5,
		TypeCaption: k.captionSize(), TypeSmall: k.smallSize(), TypeBody: k.bodySize(),
		TypeSubtitle: k.subtitleSize(), TypeTitle: k.titleSize(),
		Blur: backdropBlur, Glass: glassAlpha, Glow: glowAlpha,
		MotionFast: motionFast, MotionBase: motionBase, MotionSlow: motionSlow,
	}
}

// ambient is the colour set the immersive player draws with, derived
// from the cover when one is known and from the theme otherwise.
type ambient struct {
	exposure                                       float32
	Accent, Background, Surface, AccentText, Muted s.Color
	FromCover                                      bool
}

// ambientFor resolves the palette of the current track: the cover's when
// hasCover is set, else a fallback toned from the theme's accent, so
// tracks without artwork keep the same immersive look.
func ambientFor(pal artwork.Palette, hasCover bool, themeAccent s.Color, dark bool) ambient {
	if !hasCover {
		seed := color.RGBA{R: themeAccent.R, G: themeAccent.G, B: themeAccent.B, A: 255}
		pal = artwork.FallbackPalette(seed, dark)
	}
	return ambient{
		Accent:     colRGBA(pal.Accent),
		Background: colRGBA(pal.Background),
		Surface:    colRGBA(pal.Surface),
		AccentText: colRGBA(pal.AccentText),
		Muted:      colRGBA(pal.Muted),
		FromCover:  hasCover,
	}
}

// backdropWash is the veil over the blurred cover at vertical position t,
// from 0 (top) to 1 (bottom). The top lets the cover's colours show
// through; the bottom sinks into the theme's ground so the page's text
// stays readable. veil is the user's setting, from 0 to 0.9.
func backdropWash(a ambient, themeBg s.Color, veil, t float32) s.Color {
	t = clamp01f(t)
	top := float64(veil) * 0.78
	bottom := math.Min(0.94, float64(veil)+0.22)
	alpha := top + (bottom-top)*float64(t)
	// At the default veil, attenuate up to 70% of the remaining light or
	// shadow. Scale down with lighter user settings, including zero.
	alpha += (1 - alpha) * 0.7 * float64(a.exposure) * min(1, float64(veil)/0.55)
	ground := mixUI(themeBg, a.Background, 0.55)
	c := mixUI(ground, themeBg, float64(t))
	c.A = uint8(math.Round(alpha * 255))
	return c
}

// backdropFallback is the opaque ground painted when a track has no cover
// to blur: the ambient background washing into the theme's ground.
func backdropFallback(a ambient, themeBg s.Color, t float32) s.Color {
	c := mixUI(a.Background, themeBg, float64(clamp01f(t))*0.85)
	c.A = 255
	return c
}

func colRGBA(c color.RGBA) s.Color {
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return s.Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

func clamp01f(v float32) float32 { return min(max(v, 0), 1) }

// mixUI mixes b into a by t, from 0 (a) to 1 (b), in sRGB.
func mixUI(a, b s.Color, t float64) s.Color {
	return col(mix(nrgba(a), nrgba(b), t))
}

// nowLayout is the arrangement of the now playing page for its pane: the
// sleeve's size, the gap between the sleeve and the lyrics, whether they
// stack, the padding around them, and the widest measure the lyrics wrap
// at.
type nowLayout struct {
	Stack             bool
	Sleeve            float32
	Gap, CreditGap    float32
	PadTop, PadBottom float32
	PadX              float32
	LyricsMax         float32
}

// nowPlayingLayout computes the arrangement of the now playing page for a
// pane of width pane and height room, with tokens tok and horizontal
// gutter gutter.
func nowPlayingLayout(pane, room float32, tok designTokens, gutter float32) nowLayout {
	lay := nowLayout{
		Gap:       tok.Space7,
		CreditGap: tok.Space4,
		PadTop:    tok.Space2,
		PadBottom: tok.Space5,
		PadX:      gutter,
	}
	if room <= 0 {
		room = 300
	}
	if pane < 640 {
		// The sleeve goes above the lyrics, leaving them room.
		lay.Stack = true
		lay.Gap = tok.Space4
		lay.Sleeve = min(pane*0.28, room*0.26, 144)
		return lay
	}
	lay.Sleeve = max(0, min(max(200, pane*0.36), room-128, 460))
	col := pane - lay.Sleeve - lay.Gap
	lay.LyricsMax = min(max(col, 0), lyricsMeasure)
	return lay
}

// backdropCrossfade reports whether the cover backdrop cross-fades from
// the previous track's cover: only when both covers exist and the desktop
// does not ask for less motion.
func backdropCrossfade(prevURL, nextURL string, reduceMotion bool) bool {
	return !reduceMotion && prevURL != "" && nextURL != "" && prevURL != nextURL
}
