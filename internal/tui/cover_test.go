package tui

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/gdamore/tcell/v2"
)

func TestCoverCellPairs(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	img.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	img.SetRGBA(0, 1, color.RGBA{0, 0, 255, 255})
	c := coverEntry{thumbnail: img}
	c.resize(20)
	want := tcell.StyleDefault.Foreground(tcell.NewRGBColor(255, 0, 0)).Background(tcell.NewRGBColor(0, 0, 255))
	if len(c.cells) != 200 || c.cells[0] != want {
		t.Fatal("top and bottom pixels must occupy foreground and background of one cell")
	}
}

func coverCells(sim tcell.SimulationScreen) int {
	cells, _, _ := sim.GetContents()
	n := 0
	for _, c := range cells {
		if len(c.Runes) > 0 && c.Runes[0] == '▀' {
			n++
		}
	}
	return n
}

func TestLyricsCoverResizeAndChange(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	sim := newSimScreen(t, 80, 24)
	fb := newFakeBackend(time.Now())
	fb.snap.Track.Artwork = []media.Image{{URL: "https://example.com/big", Width: 500}, {URL: "https://example.com/small", Width: 128}}
	app := New(Options{Screen: sim, Backend: fb, LoadCover: func(ctx context.Context, raw string) image.Image {
		if raw != "https://example.com/small" {
			t.Errorf("unexpected cover %s", raw)
		}
		return image.NewRGBA(image.Rect(0, 0, 32, 16))
	}})
	defer app.clearCover()
	app.syncCover(t.Context())
	select {
	case msg := <-app.asyncCh:
		msg.fn(app)
	case <-time.After(2 * time.Second):
		t.Fatal("missing cover")
	}
	app.RenderNow()
	if n := coverCells(sim); n != 32*16 {
		t.Fatalf("cover contains %d cells", n)
	}
	entry := app.cover
	sim.SetSize(50, 24)
	app.RenderNow()
	if coverCells(sim) != 0 {
		t.Fatal("cover overlaps narrow lyrics")
	}
	sim.SetSize(120, 40)
	app.syncCover(t.Context())
	app.RenderNow()
	if app.cover != entry || coverCells(sim) != 48*24 {
		t.Fatal("resize should reuse and rescale the thumbnail")
	}
	fb.snap.Track.Artwork = nil
	app.RenderNow()
	if coverCells(sim) != 0 {
		t.Fatal("stale cover after track change")
	}
	app.syncCover(t.Context())
	if app.cover != nil {
		t.Fatal("old thumbnail retained")
	}
}

func TestCoverDisabled(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	fb := newFakeBackend(time.Now())
	fb.snap.Track.Artwork = []media.Image{{URL: "https://example.com/cover"}}
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb, LoadCover: func(context.Context, string) image.Image { return nil }})
	app.syncCover(t.Context())
	if app.cover != nil {
		t.Fatal("NO_COLOR must skip loading")
	}
}
