package main

import "github.com/mixyun/mixyun/internal/screen"

// A card inset from the screen follows the same curve at a smaller
// radius. Bound that radius so controls still fit on very round displays.
type phoneRadii struct {
	card, block, item, small float32
}

func phoneRadiiFor(c screen.Corners) phoneRadii {
	outer := max(c.TopLeft, c.TopRight, c.BottomLeft, c.BottomRight)
	block := float32(22)
	if outer > 0 {
		block = min(30, max(16, outer-phoneGutter))
	}
	return phoneRadii{
		card: block + 2, block: block,
		item: min(20, block-6), small: min(16, block-10),
	}
}
