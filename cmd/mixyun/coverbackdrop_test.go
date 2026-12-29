package main

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestBlurBackdrop(t *testing.T) {
	b := image.Rect(7, 9, 103, 57)
	src := image.NewNRGBA(b)
	draw.Draw(src, b, image.NewUniform(color.NRGBA{B: 255}), image.Point{}, draw.Src)
	left := b
	left.Max.X = b.Min.X + b.Dx()/2
	draw.Draw(src, left, image.NewUniform(color.NRGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	got := blurBackdrop(src).(*image.RGBA)
	if got.Bounds().Size() != b.Size() {
		t.Fatalf("blurred bounds = %v, want size %v", got.Bounds(), b.Size())
	}
	if c := got.RGBAAt(0, 0); c != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("solid corner = %v, want opaque red", c)
	}
	if c := got.RGBAAt(48, 24); c.R == 0 || c.R == 255 || c.A != c.R || c.B != 0 {
		t.Errorf("blurred edge = %v, want red with partial alpha", c)
	}
}

func TestArtworkBackdropCache(t *testing.T) {
	const first = "https://covers.test/first.jpg"
	const second = "https://covers.test/second.jpg"
	a := newTestArt(stageCover{})
	images := []media.Image{{URL: first, Width: backdropPixels}}
	if _, entry := a.backdrop(nil); entry != nil || len(a.m) != 0 {
		t.Fatal("missing artwork created a cache entry")
	}
	if _, entry := a.backdrop(images); entry == nil || entry.palette != nil {
		t.Fatal("backdrop was ready before its worker finished")
	}
	a.settle(t)
	_, b := a.backdrop(images)
	if _, again := a.backdrop(images); b == nil || b.palette == nil || b.bmp == nil || again != b {
		t.Fatal("the same artwork did not reuse its backdrop")
	}
	a.get(first, backdropPixels)
	a.settle(t)
	if plain := a.get(first, backdropPixels); plain == nil || plain == b.bmp {
		t.Fatal("plain artwork did not get its own bitmap")
	}
	images[0].URL = second
	if _, entry := a.backdrop(images); entry == nil || entry.palette != nil {
		t.Fatal("changed artwork returned a stale backdrop")
	}
	a.settle(t)
	if _, next := a.backdrop(images); next == nil || next.palette == nil || next == b || next.bmp == b.bmp {
		t.Fatal("changed artwork did not get a new backdrop")
	}
}
