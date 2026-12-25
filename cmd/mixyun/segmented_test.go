package main

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestSegmentFloodKeepsCorners keeps the chosen segment's flood within the
// track's rounded corners: in Mochi, of round corners, its square corner
// stood out of them.
func TestSegmentFloodKeepsCorners(t *testing.T) {
	s := newTestShell(t)
	wear(s, "mochi", nil)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	r, ok := tt.Find("best")
	if !ok {
		t.Fatalf("no segment best: %q", tt.Texts())
	}
	c, want := tt.Image().RGBAAt(int(r.X)+1, int(r.Y)+1), nrgba(s.lk.accent)
	if c.R == want.R && c.G == want.G && c.B == want.B {
		t.Errorf("the chosen segment floods its corner out of the track's: %v", c)
	}
}

// TestSegmentLabelsWhole keeps a segment's label whole: in Mochi's face,
// "best" laid out a hair wider than the box measured for it, and its
// segment showed "be…". The ink of the label in its segment, on the
// settings, is that of the label drawn whole, as text that can't be cut.
func TestSegmentLabelsWhole(t *testing.T) {
	s := newTestShell(t)
	wear(s, "mochi", nil)
	k := &s.lk
	ink := func(img *image.RGBA, r ui.Rect) int {
		n := 0
		want := nrgba(k.accentText)
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				c := img.RGBAAt(x, y)
				d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
				if d(c.R, want.R)+d(c.G, want.G)+d(c.B, want.B) < 120 {
					n++
				}
			}
		}
		return n
	}
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	r, ok := tt.Find("best")
	if !ok {
		t.Fatalf("no segment best: %q", tt.Texts())
	}
	inSegment := ink(tt.Image(), r)
	whole := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&k.theme)
		ui.Row().Style(style.Padding(20)).Children(func() {
			// TODO(mygo 1.0): .Background(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Background(k.accent), style.Padding(0, 40, 0, 40), style.Height(34), style.Align(style.Center), style.Justify(style.Center)).Label("best").Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.accentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("best").Style(style.FontSize(k.smallSize()), style.TextColor(k.accentText))
			})
		})
	}, 400, 120)
	whole.Frame()
	rw, _ := whole.Find("best")
	want := ink(whole.Image(), rw)
	if inSegment < want*9/10 {
		t.Errorf("the segment cuts its label: %d pixels of ink, of %d", inSegment, want)
	}
}
