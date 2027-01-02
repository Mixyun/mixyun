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
	if r.sheetRadii(c, 1, true).TopLeft != r.block || r.sheetRadii(c, 1, false).TopLeft != r.dock {
		t.Fatal("player did not return to its opening surface")
	}
	if got := r.dockCorner(c.BottomRight, 0, 24, phoneBar+phoneTabH); got != 24 {
		t.Fatalf("bottom corner with system inset: %v", got)
	}
	if got := r.dockCorner(c.BottomLeft, 0, 0, phoneShortTabH); got != float32(phoneShortTabH)/2 {
		t.Fatalf("tab-only dock corner: %v", got)
	}
	fallback := phoneRadiiFor(screen.Corners{})
	if fallback.block != 22 || fallback.small != 12 || fallback.dock != 26 {
		t.Fatalf("missing window radii: %+v", fallback)
	}
}
