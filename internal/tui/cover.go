package tui

import (
	"context"
	"image"
	"os"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"golang.org/x/image/draw"

	"github.com/fzn0x/mixmusic/internal/media"
)

type coverEntry struct {
	url       string
	cancel    context.CancelFunc
	thumbnail *image.RGBA
	width     int
	cells     []tcell.Style
}

// Prefer the smallest usable thumbnail, or the largest smaller one.
func coverURL(t *media.Track) string {
	if t == nil {
		return ""
	}
	var best media.Image
	for _, img := range t.Artwork {
		if !strings.HasPrefix(img.URL, "https://") && !strings.HasPrefix(img.URL, "localart:") {
			continue
		}
		if best.URL == "" || (best.Width < 128 && img.Width > best.Width) || (img.Width >= 128 && img.Width < best.Width) {
			best = img
		}
	}
	return best.URL
}

func (a *App) clearCover() {
	if a.cover != nil {
		a.cover.cancel()
		a.cover = nil
	}
}

func (a *App) syncCover(ctx context.Context) {
	if a.loadCover == nil {
		return
	}
	raw := coverURL(a.snap.Track)
	if a.cover != nil && a.cover.url == raw {
		return
	}
	a.clearCover()
	w, h := a.canvas.Size()
	if raw == "" || a.view != ViewLyrics || a.showHelp || coverWidth(w, h-6) == 0 || os.Getenv("NO_COLOR") != "" || a.screen.Colors() < 2 {
		return
	}
	request, cancel := context.WithTimeout(ctx, 10*time.Second)
	entry := &coverEntry{url: raw, cancel: cancel}
	a.cover = entry
	go func() {
		defer cancel()
		img := a.loadCover(request, raw)
		if img == nil || img.Bounds().Empty() || request.Err() != nil {
			return
		}
		// Crop wide video thumbnails before filtering. Keep only a small square
		// for future resizes, never the full decoded cover.
		b := img.Bounds()
		side := min(b.Dx(), b.Dy())
		origin := b.Min.Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2))
		thumb := image.NewRGBA(image.Rect(0, 0, 128, 128))
		draw.CatmullRom.Scale(thumb, thumb.Bounds(), img, image.Rect(0, 0, side, side).Add(origin), draw.Src, nil)
		select {
		case a.asyncCh <- asyncMsg{fn: func(a *App) {
			if a.cover == entry {
				entry.thumbnail = thumb
			}
		}}:
		case <-request.Done():
		}
	}()
}

// A terminal cell is roughly twice as tall as it is wide. Leave at least
// 42 columns for lyrics and one row of breathing room above and below.
func coverWidth(w, h int) int {
	width := min(64, w*2/5, w-46, 2*(h-2)) &^ 1
	if width < 20 {
		return 0
	}
	return width
}

func (c *coverEntry) resize(width int) {
	if c.width == width {
		return
	}
	pixels := image.NewRGBA(image.Rect(0, 0, width, width))
	draw.BiLinear.Scale(pixels, pixels.Bounds(), c.thumbnail, c.thumbnail.Bounds(), draw.Src, nil)
	rgb := func(x, y int) tcell.Color {
		p := pixels.RGBAAt(x, y)
		return tcell.NewRGBColor(int32(p.R), int32(p.G), int32(p.B))
	}
	c.width = width
	c.cells = make([]tcell.Style, 0, width*width/2)
	for y := 0; y < width; y += 2 {
		for x := 0; x < width; x++ {
			c.cells = append(c.cells, tcell.StyleDefault.Foreground(rgb(x, y)).Background(rgb(x, y+1)))
		}
	}
}

// drawCover returns the remaining width for lyrics.
func (a *App) drawCover(w, top, h int) int {
	width := coverWidth(w, h)
	c := a.cover
	if width == 0 || c == nil || c.thumbnail == nil || c.url != coverURL(a.snap.Track) {
		return w
	}
	c.resize(width)
	left, y := w-width-2, top+(h-width/2)/2
	// Half blocks occupy one tcell cell even when the locale's text width
	// rules classify block elements as East Asian ambiguous (double width).
	for i, style := range c.cells {
		idx := (y+i/width)*a.canvas.w + left + i%width
		a.canvas.curr[idx] = cell{mainc: '▀', style: style, width: 1}
	}
	return left - 2
}
