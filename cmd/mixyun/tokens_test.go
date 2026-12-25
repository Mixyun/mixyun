package main

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/media"
)

// solidTestCover is a square cover of one colour.
func solidTestCover(c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// TestDesignTokens checks the shared tokens: a 4 DIP spacing grid that
// compacts with the density, the theme's radii and type scale, and
// positive motion durations.
func TestDesignTokens(t *testing.T) {
	k := look{radius: 20, radiusSm: 10, scale: 1}
	tok := k.tokens()
	for i, want := range []float32{tok.Space1, tok.Space2, tok.Space3, tok.Space4, tok.Space5, tok.Space6, tok.Space7} {
		if want != []float32{4, 8, 12, 16, 24, 32, 48}[i] {
			t.Errorf("space %d = %v", i+1, want)
		}
	}
	if tok.RadiusMd != 20 || tok.RadiusSm != 10 || tok.RadiusLg != 30 {
		t.Errorf("radii = %v, %v, %v", tok.RadiusSm, tok.RadiusMd, tok.RadiusLg)
	}
	if tok.Blur != 60 || tok.Glass <= 0 || tok.Glow <= 0 {
		t.Errorf("effect tokens = %v, %v, %v", tok.Blur, tok.Glass, tok.Glow)
	}
	if tok.MotionFast <= 0 || tok.MotionFast >= tok.MotionBase || tok.MotionBase >= tok.MotionSlow {
		t.Errorf("motion tokens out of order: %v, %v, %v", tok.MotionFast, tok.MotionBase, tok.MotionSlow)
	}
	compactLook := look{radius: 20, radiusSm: 10, scale: 1, compact: true}
	compact := compactLook.tokens()
	if compact.Space4 >= tok.Space4 || compact.Space7 >= tok.Space7 {
		t.Errorf("compact spacing is not tighter: %v vs %v", compact.Space4, tok.Space4)
	}
	scaledLook := look{radius: 20, radiusSm: 10, scale: 1.25}
	scaled := scaledLook.tokens()
	if scaled.TypeBody <= tok.TypeBody {
		t.Errorf("text scale didn't grow the type: %v vs %v", scaled.TypeBody, tok.TypeBody)
	}
}

// TestAmbientFallback checks that a cover palette is used when known and a
// toned fallback from the theme's accent when not, in both modes.
func TestAmbientFallback(t *testing.T) {
	accent := color.RGBA{0x00, 0xbd, 0xe3, 0xff}
	cover := artwork.PickPalette(solidTestCover(color.RGBA{0xe0, 0x40, 0x60, 0xff}), true)
	a := ambientFor(cover, true, uiColorOf(accent), true)
	if !a.FromCover || a.Accent.R != cover.Accent.R || a.Background.R != cover.Background.R {
		t.Errorf("cover palette not used: %+v", a)
	}
	for _, dark := range []bool{true, false} {
		f := ambientFor(artwork.Palette{}, false, uiColorOf(accent), dark)
		if f.FromCover {
			t.Error("fallback claims to come from a cover")
		}
		if f.Accent.R != accent.R || f.Accent.G != accent.G || f.Accent.B != accent.B {
			t.Errorf("dark=%v fallback accent = %+v, want %+v", dark, f.Accent, accent)
		}
		if f.Background.A != 255 || f.Surface.A != 255 || f.Muted.A != 255 {
			t.Errorf("dark=%v fallback colours aren't opaque: %+v", dark, f)
		}
	}
	// The fallback is deterministic for the same accent and mode.
	if a, b := ambientFor(artwork.Palette{}, false, uiColorOf(accent), true), ambientFor(artwork.Palette{}, false, uiColorOf(accent), true); a != b {
		t.Error("fallback is not deterministic")
	}
}

func uiColorOf(c color.RGBA) style.Color {
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return style.Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

// TestBackdropWash checks the veil: it deepens from top to bottom, within
// the user's setting, and the fallback is opaque and washes into the
// theme's ground.
func TestBackdropWash(t *testing.T) {
	amb := ambientFor(artwork.Palette{}, false, uiColorOf(color.RGBA{0x00, 0xbd, 0xe3, 0xff}), true)
	themeBg := uiColorOf(color.RGBA{0x15, 0x16, 0x19, 0xff})
	for _, veil := range []float32{0, 0.55, 0.9} {
		top, bottom := backdropWash(amb, themeBg, veil, 0), backdropWash(amb, themeBg, veil, 1)
		if top.A > bottom.A {
			t.Errorf("veil %v: top alpha %d > bottom %d", veil, top.A, bottom.A)
		}
		if bottom.A > 240 {
			t.Errorf("veil %v: bottom alpha %d is too opaque", veil, bottom.A)
		}
	}
	if backdropWash(amb, themeBg, 0.9, 0.5).A <= backdropWash(amb, themeBg, 0.1, 0.5).A {
		t.Error("a stronger veil is not more opaque")
	}
	start, end := backdropFallback(amb, themeBg, 0), backdropFallback(amb, themeBg, 1)
	if start.A != 255 || end.A != 255 {
		t.Errorf("fallback isn't opaque: %v, %v", start, end)
	}
	if start == end || start == themeBg {
		t.Errorf("fallback doesn't wash into the ground: %v, %v, %v", start, end, themeBg)
	}
}

// TestNowPlayingLayout checks the arrangement of the immersive page: side
// by side on wide panes with a bounded sleeve and lyric measure, stacked on
// narrow ones, and the sleeve kept within the pane's height.
func TestNowPlayingLayout(t *testing.T) {
	tok := (&look{radius: 20, radiusSm: 10, scale: 1}).tokens()
	wide := nowPlayingLayout(1000, 700, tok, 28)
	if wide.Stack {
		t.Error("a 1000 DIP pane stacked")
	}
	if wide.Sleeve < 200 || wide.Sleeve > 460 || wide.LyricsMax != 592 {
		t.Errorf("wide layout = %+v", wide)
	}
	narrow := nowPlayingLayout(500, 700, tok, 28)
	if !narrow.Stack || narrow.Sleeve > 500 || narrow.LyricsMax != 0 {
		t.Errorf("narrow layout = %+v", narrow)
	}
	short := nowPlayingLayout(1000, 480, tok, 28)
	if short.Sleeve > 480-48 {
		t.Errorf("short pane sleeve = %v", short.Sleeve)
	}
	if got := nowPlayingLayout(1600, 900, tok, 28).LyricsMax; got != 760 {
		t.Errorf("wide lyric measure = %v, want 760", got)
	}
}

// TestBackdropCrossfade checks that the backdrop only cross-fades between
// two covers, and never while the desktop asks for less motion.
func TestBackdropCrossfade(t *testing.T) {
	if !backdropCrossfade("a", "b", false) {
		t.Error("two covers don't cross-fade")
	}
	for _, c := range []struct {
		prev, next string
		reduce     bool
	}{
		{"a", "b", true}, {"a", "a", false}, {"", "b", false}, {"a", "", false}, {"", "", false},
	} {
		if backdropCrossfade(c.prev, c.next, c.reduce) {
			t.Errorf("cross-faded %q to %q with reduce=%v", c.prev, c.next, c.reduce)
		}
	}
}

// TestShellAmbient checks that the shell uses the cover palette only for
// the artwork it was made for, and falls back for tracks without one.
func TestShellAmbient(t *testing.T) {
	s := newTestShell(t)
	if a := s.ambientOf(nil); a.FromCover {
		t.Error("no artwork used a cover palette")
	}
	art := []media.Image{{URL: "https://covers.test/a.jpg", Width: 300, Height: 300}}
	s.artPalette = artwork.PickPalette(solidTestCover(color.RGBA{0x20, 0x60, 0xe0, 0xff}), s.lk.dark)
	s.artPaletteOK = true
	s.artPaletteKey = paletteKey(artworkURL(art, 120), s.lk.dark)
	if a := s.ambientOf(art); !a.FromCover || a.Accent != colRGBA(s.artPalette.Accent) {
		t.Errorf("cover palette not used: %+v", a)
	}
	other := []media.Image{{URL: "https://covers.test/b.jpg", Width: 300, Height: 300}}
	if a := s.ambientOf(other); a.FromCover {
		t.Error("a stale cover palette was used for another cover")
	}
}
