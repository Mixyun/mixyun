// Package screen reads the shape of the current Android window.
package screen

// Corners holds the visible corner radii in DIPs, clockwise from top left.
type Corners struct {
	TopLeft, TopRight, BottomRight, BottomLeft float32
}

//mygo:native
//mygo:mainthread
type Window interface {
	RoundedCorners() (Corners, error)
}
