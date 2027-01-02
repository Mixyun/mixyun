package main

import (
	"math"
	"slices"

	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

// lyricStyle is how the lyrics look in one style, on the lyrics page
// (panel.go) and in the full-screen stage for large screens
// (lyricsstage.go): what their lines are set in, how those away from the
// line sung fade and blur, and the glow of the words sung. The page keeps
// the theme's ink; the stage sets its own white ink over the cover. A style
// is data: both draw all of them the same way.
type lyricStyle struct {
	id settings.LyricStyle
	// family, weight and size set the line sung now, size in rem, as
	// look.size takes it, and leading its line height, a multiple of its
	// size. There is no letter spacing: the words sung are painted from a
	// layout of their own (lyricswords.go), which has none.
	family  string
	weight  int
	size    float32
	leading float32
	// dim is the opacity of the lines next to the one sung, fade how much
	// each line farther away takes off it, and floor the least they keep.
	dim, fade, floor float32
	// blur is the blur each line of distance from the one sung takes on, in
	// DIPs, up to maxBlur.
	blur, maxBlur float32
	// glow is the blur of the glow behind the words sung, in DIPs; 0 for
	// none.
	glow float32
	// cover is the corner radius of the cover, in DIPs, and scrim how dark
	// the blurred cover is under the lyrics, from 0 to 1: dark enough that
	// the stage's ink reads at 4.5:1 on any cover, a white one included,
	// which a test checks.
	cover, scrim float32
}

// pageReferenceSize is the size a style scales the lyrics page's
// width-fitted text by: its own size relative to the custom style's 2.4
// rem. The stage uses each style's size directly.
const pageReferenceSize = 2.4

// lyricStyles are the styles, in the order of settings.LyricStyles: a test
// keeps the two the same. The custom style is the default shape of
// settings.LyricCustom; the shell overlays the user's own values on it.
var lyricStyles = append([]lyricStyle{
	{
		id:     settings.LyricStyleSpotlight,
		family: face, weight: 700, size: 3.2, leading: 1.1,
		dim: 0.38, fade: 0.06, floor: 0.14, blur: 2.5, maxBlur: 10, cover: 16, scrim: 0.64,
	},
	{
		id:     settings.LyricStyleGlow,
		family: faceRound, weight: 700, size: 2.1, leading: 1.25,
		dim: 0.42, fade: 0.06, floor: 0.16, blur: 1.5, maxBlur: 6, glow: 9, cover: 12, scrim: 0.62,
	},
	{
		id:     settings.LyricStyleFocus,
		family: faceMaterial, weight: 700, size: 2, leading: 1.2,
		dim: 0.45, fade: 0.07, floor: 0.16, blur: 1, maxBlur: 5, cover: 6, scrim: 0.64,
	},
	{
		id:     settings.LyricStyleSimple,
		family: face, weight: 600, size: 1.9, leading: 1.3,
		dim: 0.4, fade: 0.08, floor: 0.2, cover: 4, scrim: 0.62,
	},
	{
		id:     settings.LyricStyleBold,
		family: faceArchivo, weight: 800, size: 2.9, leading: 1.02,
		dim: 0.32, fade: 0.05, floor: 0.12, cover: 0, scrim: 0.68,
	},
	{
		id:     settings.LyricStyleCalm,
		family: faceMaterial, weight: 500, size: 1.5, leading: 1.4,
		dim: 0.5, fade: 0.05, floor: 0.25, blur: 0.5, maxBlur: 2, cover: 14, scrim: 0.62,
	},
}, lyricStyleOfCustom(settings.DefaultLyricCustom()))

// title is the name of the style, and about says what it looks like, in
// the language shown: what Settings and the command palette call it.
func (st lyricStyle) title() string {
	switch st.id {
	case settings.LyricStyleGlow:
		return locales.LyricsStyleGlow()
	case settings.LyricStyleFocus:
		return locales.LyricsStyleFocus()
	case settings.LyricStyleSimple:
		return locales.LyricsStyleSimple()
	case settings.LyricStyleBold:
		return locales.LyricsStyleBold()
	case settings.LyricStyleCalm:
		return locales.LyricsStyleCalm()
	case settings.LyricStyleCustom:
		return locales.LyricsStyleCustom()
	}
	return locales.LyricsStyleSpotlight()
}

func (st lyricStyle) about() string {
	switch st.id {
	case settings.LyricStyleGlow:
		return locales.LyricsStyleGlowAbout()
	case settings.LyricStyleFocus:
		return locales.LyricsStyleFocusAbout()
	case settings.LyricStyleSimple:
		return locales.LyricsStyleSimpleAbout()
	case settings.LyricStyleBold:
		return locales.LyricsStyleBoldAbout()
	case settings.LyricStyleCalm:
		return locales.LyricsStyleCalmAbout()
	case settings.LyricStyleCustom:
		return locales.LyricsStyleCustomAbout()
	}
	return locales.LyricsStyleSpotlightAbout()
}

// lyricStyleOf is the style with the id, or the first, for one it doesn't
// know.
func lyricStyleOf(id settings.LyricStyle) lyricStyle {
	if i := slices.IndexFunc(lyricStyles, func(st lyricStyle) bool { return st.id == id }); i >= 0 {
		return lyricStyles[i]
	}
	return lyricStyles[0]
}

// lyricFace returns the face of the custom style's face name, or the
// plain face for one it doesn't know.
func lyricFace(id string) string {
	switch id {
	case settings.LyricFaceQuicksand:
		return faceRound
	case settings.LyricFaceRoboto:
		return faceMaterial
	case settings.LyricFaceArchivo:
		return faceArchivo
	}
	return face
}

// lyricStyleOfCustom is the custom style shaped by c: its face and weight,
// its line height, its fade and blur, its glow, its cover's corners and its
// scrim. The text's base size is the style's own, scaled by LyricsSize.
func lyricStyleOfCustom(c settings.LyricCustom) lyricStyle {
	c = c.Clean()
	return lyricStyle{
		id: settings.LyricStyleCustom, family: lyricFace(c.Face), weight: c.Weight,
		size: pageReferenceSize, leading: float32(c.Leading),
		dim: float32(c.Dim), fade: float32(c.Fade), floor: float32(c.Floor),
		blur: float32(c.Blur), maxBlur: float32(c.MaxBlur), glow: float32(c.Glow),
		cover: float32(c.Cover), scrim: float32(c.Scrim),
	}
}

// lyricStyleWith is the style with the id, with c shaping the custom style.
func lyricStyleWith(id settings.LyricStyle, c settings.LyricCustom) lyricStyle {
	if id == settings.LyricStyleCustom {
		return lyricStyleOfCustom(c)
	}
	return lyricStyleOf(id)
}

// lyricStyleFor is the style the settings select, with the user's custom
// values when it is the custom style.
func (s *shell) lyricStyleFor(id settings.LyricStyle) lyricStyle {
	return lyricStyleWith(id, s.set.LyricsCustom)
}

// pageScale is how the style sizes the lyrics page's width-fitted text:
// its own size relative to the custom style's, which the page has long
// set its own fit by.
func (st lyricStyle) pageScale() float32 { return st.size / pageReferenceSize }

// opacity is how opaque the line is that lies dist lines from the one sung:
// whole for the line sung, the style's dim for its neighbours, and less
// farther away, down to the floor, which never rises above dim.
func (st lyricStyle) opacity(dist int) float32 {
	if dist <= 0 {
		return 1
	}
	return max(min(st.floor, st.dim), st.dim-st.fade*float32(dist-1))
}

// blurAt is the blur of the line dist lines from the one sung, in whole
// DIPs: a few levels, which the lines keep as the song goes on, so that
// each need not be drawn again.
func (st lyricStyle) blurAt(dist int) float32 {
	if dist <= 0 {
		return 0
	}
	return float32(math.Round(float64(min(st.blur*float32(dist), st.maxBlur))))
}

type lyricDepth struct {
	opacity, blur, scale float32
}

// A positive offset is ahead of the singer. Leave custom fade and blur
// under the user's control.
func (st lyricStyle) depth(offset int) lyricDepth {
	dist := max(offset, -offset)
	d := lyricDepth{opacity: st.opacity(dist), blur: st.blurAt(dist), scale: max(0.92, 1-0.03*float32(dist))}
	if dist == 0 || st.id == settings.LyricStyleCustom {
		return d
	}
	if st.id == settings.LyricStyleSpotlight {
		switch offset {
		case 1:
			d.opacity, d.blur = 0.65, 0
		case -1:
			d.opacity, d.blur = 0.5, 0.5
		case -2, 2:
			d.opacity, d.blur = 0.35, 1.5
		default:
			d.opacity, d.blur = 0.2, 3
		}
		return d
	}
	d.blur = min(3, d.blur/2)
	if offset == 1 {
		d.opacity, d.blur = min(0.7, st.dim+0.2), 0
	} else if offset == -1 {
		d.blur = min(d.blur, 0.5)
	}
	return d
}
