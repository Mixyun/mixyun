package main

import (
	"testing"

	"github.com/mixyun/mixyun/internal/screen"
)

func TestPhoneCorners(t *testing.T) {
	c := screen.Corners{TopLeft: 44, TopRight: 42, BottomRight: 48, BottomLeft: 40}
	r := phoneRadiiFor(c)
	if got := r.sheetRadii(c, 0, false); got != c {
		t.Fatalf("full player corners %v, want %v", got, c)
	}
	if r.sheetRadii(c, 1, true).TopLeft != r.block {
		t.Fatal("player did not return to the home card")
	}
	want := screen.Corners{TopLeft: phoneBarRadius, TopRight: phoneBarRadius, BottomLeft: phoneBarRadius, BottomRight: phoneBarRadius}
	if got := r.sheetRadii(c, 1, false); got != want {
		t.Fatalf("collapsed player corners %v, want %v", got, want)
	}
	fallback := phoneRadiiFor(screen.Corners{})
	if fallback.block != 22 || fallback.small != 12 {
		t.Fatalf("missing window radii: %+v", fallback)
	}
}
