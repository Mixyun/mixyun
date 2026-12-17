package tui

import (
	"context"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Targets are recorded while drawing so clicks use the visible rows and
// measured terminal columns, including wide characters and compact layouts.
type mouseTarget struct {
	x, y, width int
	kind        mouseAction
	index       int
}

type mouseAction int

const (
	clickView mouseAction = iota
	clickCategory
	clickHelp
	clickBack
	clickSearch
	clickSourceFilter
	clickSource
	clickRetry
	clickRow
	clickToggle
	clickSeek
	clickVolume
)

func (a *App) target(x, y, width int, kind mouseAction, index int) {
	a.targets = append(a.targets, mouseTarget{x, y, width, kind, index})
}

func (a *App) rowTarget(y, w, index int) {
	_, h := a.canvas.Size()
	if y < h-5 && !a.searchTyping {
		a.target(0, y, w, clickRow, index)
	}
}

func (a *App) handleMouse(ctx context.Context, ev *tcell.EventMouse) {
	x, y := ev.Position()
	buttons := ev.Buttons()
	if buttons == tcell.ButtonNone {
		a.mouseDown = false
		return
	}
	if buttons == tcell.Button1 {
		if a.mouseDown {
			return
		}
		a.mouseDown = true
	}
	w, h := a.canvas.Size()
	if x < 0 || x >= w || y < 0 || y >= h {
		return
	}
	var hit *mouseTarget
	for i := range a.targets {
		t := &a.targets[i]
		if y == t.y && x >= t.x && x < t.x+t.width {
			hit = t
			break
		}
	}
	if buttons == tcell.WheelUp || buttons == tcell.WheelDown {
		key := tcell.KeyDown
		if buttons == tcell.WheelUp {
			key = tcell.KeyUp
		}
		if hit != nil && hit.kind == clickVolume {
			delta := 0.05
			if buttons == tcell.WheelDown {
				delta = -delta
			}
			a.backend.ChangeVolume(delta)
		} else if a.showHelp || (y >= 2 && y < h-4 && !a.searchTyping) {
			a.handleKey(ctx, tcell.NewEventKey(key, 0, 0))
		}
		return
	}
	if buttons != tcell.Button1 || hit == nil {
		return
	}
	a.toast = ""
	switch hit.kind {
	case clickToggle:
		a.backend.Toggle()
	case clickSeek:
		if hit.width > 1 && a.snap.Duration > 0 && !a.snap.Live && a.snap.Track != nil {
			ratio := float64(x-hit.x) / float64(hit.width-1)
			a.backend.Seek(time.Duration(ratio * float64(a.snap.Duration)))
		}
	case clickVolume:
		a.backend.ToggleMute()
	case clickSearch:
		if !a.searchTyping {
			a.handleKey(ctx, tcell.NewEventKey(tcell.KeyRune, '/', 0))
		}
	case clickSourceFilter:
		if !a.searchTyping && a.canSearch() {
			a.cycleSearchSource(ctx, 1)
		}
	case clickSource:
		if !a.searchTyping && hit.index >= 0 && hit.index < len(a.searchSources) {
			a.selectSearchSource(ctx, a.searchSources[hit.index].source)
		}
	case clickHelp:
		a.showHelp = !a.showHelp
		a.helpOffset = 0
	case clickBack:
		a.handleKey(ctx, tcell.NewEventKey(tcell.KeyEscape, 0, 0))
	case clickRetry:
		if !a.searchTyping && hit.index < len(a.searchSources) {
			a.retrySearch(ctx, a.searchSources[hit.index].source)
		}
	case clickView, clickCategory, clickRow:
		if a.searchTyping {
			a.handleSearchInputKey(ctx, tcell.NewEventKey(tcell.KeyEscape, 0, 0))
		}
		switch hit.kind {
		case clickView:
			a.handleKey(ctx, tcell.NewEventKey(tcell.KeyRune, '1'+rune(hit.index), 0))
		case clickCategory:
			a.selectCategory(ctx, hit.index)
		case clickRow:
			switch a.view {
			case ViewQueue:
				a.queueCursor = hit.index
			case ViewLibrary:
				a.libCursor = hit.index
			case ViewSearch:
				a.searchCursor = hit.index
			case ViewAccounts:
				a.accountCursor = hit.index
			}
			a.handleEnter(ctx)
		}
	}
}
