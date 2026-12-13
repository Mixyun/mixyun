package tui

import (
	"io"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

const (
	// DEC mode 2026: synchronized output begin/end to prevent terminal tearing.
	syncBegin = "\x1b[?2026h"
	syncEnd   = "\x1b[?2026l"
)

type cell struct {
	mainc rune
	comb  []rune
	style tcell.Style
	width int
}

func (a cell) equal(b cell) bool {
	if a.mainc != b.mainc || a.style != b.style || a.width != b.width || len(a.comb) != len(b.comb) {
		return false
	}
	for i := range a.comb {
		if a.comb[i] != b.comb[i] {
			return false
		}
	}
	return true
}

// Canvas is a diffing cell-buffer renderer backed by a tcell.Screen.
// Only cells that changed since the previous Flush are written to the screen,
// and real terminals are wrapped in DEC mode 2026 synchronized output.
type Canvas struct {
	screen         tcell.Screen
	syncOut        io.Writer
	w, h           int
	curr, prev     []cell
	forceFull      bool
	cursorOn       bool
	shownCursor    bool
	shownX, shownY int
	curX, curY     int
}

// NewCanvas creates a Canvas targeting screen. If syncOut is non-nil (e.g.
// os.Stdout for a real TTY), Flush wraps screen.Show() in DEC mode 2026
// synchronized update sequences.
func NewCanvas(screen tcell.Screen, syncOut io.Writer) *Canvas {
	c := &Canvas{screen: screen, syncOut: syncOut, forceFull: true}
	c.Resize()
	return c
}

// Size returns the current terminal width and height.
func (c *Canvas) Size() (int, int) { return c.w, c.h }

// Resize synchronizes the internal cell buffers with screen.Size().
func (c *Canvas) Resize() {
	w, h := c.screen.Size()
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	if w == c.w && h == c.h && len(c.curr) == w*h {
		return
	}
	c.w, c.h = w, h
	c.curr = make([]cell, w*h)
	c.prev = make([]cell, w*h)
	c.forceFull = true
}

// Clear fills the back buffer with spaces in style.
func (c *Canvas) Clear(style tcell.Style) {
	blank := cell{mainc: ' ', style: style, width: 1}
	for i := range c.curr {
		c.curr[i] = blank
	}
	c.cursorOn = false
}

// SetCursor shows the terminal cursor at (x, y) on the next Flush.
func (c *Canvas) SetCursor(x, y int) {
	c.cursorOn = true
	c.curX, c.curY = x, y
}

// SetCell writes a single rune at (x, y) into the back buffer.
func (c *Canvas) SetCell(x, y int, r rune, style tcell.Style) int {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return 0
	}
	rw := runewidth.RuneWidth(r)
	if rw == 0 {
		rw = 1
	}
	if rw == 2 && x+1 >= c.w {
		c.curr[y*c.w+x] = cell{mainc: ' ', style: style, width: 1}
		return 1
	}
	c.curr[y*c.w+x] = cell{mainc: r, style: style, width: rw}
	if rw == 2 {
		c.curr[y*c.w+x+1] = cell{mainc: 0, style: style, width: 0}
	}
	return rw
}

// DrawText draws s starting at (x, y), truncated cleanly to maxW display columns
// using CJK-aware rune widths. Returns the number of columns written.
func (c *Canvas) DrawText(x, y, maxW int, s string, style tcell.Style) int {
	if y < 0 || y >= c.h || maxW <= 0 || x >= c.w {
		return 0
	}
	if x+maxW > c.w {
		maxW = c.w - x
	}
	s = TruncateWidth(s, maxW)
	col := 0
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			r = ' '
		}
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if col+rw > maxW {
			break
		}
		c.SetCell(x+col, y, r, style)
		col += rw
	}
	return col
}

// DrawCentered draws s centered horizontally within [x, x+width).
func (c *Canvas) DrawCentered(x, y, width int, s string, style tcell.Style) {
	if width <= 0 {
		return
	}
	s = TruncateWidth(s, width)
	sw := DisplayWidth(s)
	off := (width - sw) / 2
	if off < 0 {
		off = 0
	}
	c.DrawText(x+off, y, width-off, s, style)
}

// FillLine fills row y from x to x+width with spaces in style.
func (c *Canvas) FillLine(x, y, width int, style tcell.Style) {
	if y < 0 || y >= c.h {
		return
	}
	for i := 0; i < width && x+i < c.w; i++ {
		if x+i >= 0 {
			c.curr[y*c.w+x+i] = cell{mainc: ' ', style: style, width: 1}
		}
	}
}

// DrawHLine draws a horizontal rule using ch across [x, x+width).
func (c *Canvas) DrawHLine(x, y, width int, ch rune, style tcell.Style) {
	if y < 0 || y >= c.h {
		return
	}
	for i := 0; i < width && x+i < c.w; i++ {
		if x+i >= 0 {
			c.SetCell(x+i, y, ch, style)
		}
	}
}

// Flush diffs curr against prev, pushes only modified cells to tcell.Screen,
// and flushes inside DEC mode 2026 synchronized output when syncOut is set.
// Returns the number of cells updated.
func (c *Canvas) Flush() int {
	changed := 0
	for y := 0; y < c.h; y++ {
		row := y * c.w
		for x := 0; x < c.w; x++ {
			idx := row + x
			nc := c.curr[idx]
			pc := c.prev[idx]
			if !c.forceFull && nc.equal(pc) {
				continue
			}
			// If a wide rune was previously here and is replaced by narrow
			// content, ensure the trailing cell (x+1) is also redrawn.
			if pc.width == 2 && nc.width != 2 && x+1 < c.w {
				c.prev[idx+1] = cell{width: -1}
			}
			if nc.width == 2 && x+1 < c.w {
				// Clear any stale narrow cell in the trailing half before
				// writing the wide rune.
				if c.prev[idx+1].width > 0 {
					c.screen.SetContent(x+1, y, ' ', nil, nc.style)
				}
				c.screen.SetContent(x, y, nc.mainc, nc.comb, nc.style)
				c.prev[idx] = nc
				c.prev[idx+1] = c.curr[idx+1]
				changed += 2
				x++ // skip continuation cell
				continue
			}
			if nc.width > 0 {
				c.screen.SetContent(x, y, nc.mainc, nc.comb, nc.style)
			}
			c.prev[idx] = nc
			changed++
		}
	}
	if c.cursorOn {
		c.screen.ShowCursor(c.curX, c.curY)
	} else {
		c.screen.HideCursor()
	}
	cursorChanged := c.cursorOn != c.shownCursor || (c.cursorOn && (c.curX != c.shownX || c.curY != c.shownY))
	if changed > 0 || c.forceFull || cursorChanged {
		c.shownCursor, c.shownX, c.shownY = c.cursorOn, c.curX, c.curY
		if c.syncOut != nil {
			_, _ = io.WriteString(c.syncOut, syncBegin)
		}
		c.screen.Show()
		if c.syncOut != nil {
			_, _ = io.WriteString(c.syncOut, syncEnd)
		}
	}
	c.forceFull = false
	return changed
}

// DisplayWidth returns the terminal column width of s, accounting for CJK
// double-width runes.
func DisplayWidth(s string) int {
	return runewidth.StringWidth(s)
}

// TruncateWidth truncates s to at most maxW terminal columns, appending "…"
// when truncated.
func TruncateWidth(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	limit := maxW - 1
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if w+rw > limit {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}
