package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep the next line readable. Farther lines soften in whole-pixel steps,
// as on the full-screen stage, with a gentler falloff over the page theme.
var pageFocus = lyricStyle{dim: 0.62, fade: 0.12, floor: 0.24, blur: 1, maxBlur: 3}

type pageLineLook struct{ scale, opacity, blur float32 }

// Before the first cue, preview the opening line without marking it sung.
// Reading and sharing need the same sharp text as untimed lyrics.
func pageLineFocus(index, active int, browsing bool) pageLineLook {
	if browsing {
		return pageLineLook{scale: 1, opacity: 1}
	}
	anchor := max(active, 0)
	distance := max(index-anchor, anchor-index)
	if distance == 0 {
		if active < 0 {
			return pageLineLook{scale: 0.96, opacity: 0.85}
		}
		return pageLineLook{scale: 1, opacity: 1}
	}
	return pageLineLook{scale: 0.91, opacity: pageFocus.opacity(distance), blur: pageFocus.blurAt(distance - 1)}
}

// The dots sit in the space above the first line. Their fill follows the
// same adjusted position as the lyrics, including pauses and backward seeks.
// No animation clock or extra list row is needed.
func introDots(first time.Duration, at func() time.Duration, size, inset float32, ink style.Color) {
	d := size * 0.29
	progress := ui.NewMemo(func() float32 { return 3 * float32(at()) / float32(first) })
	ui.Row().Key("lyrics-intro").PassThrough(true).Style(style.Position(style.Absolute), style.Top(-0.7*size), style.Left(inset), style.Gap(d*0.75)).Children(func() {
		for i := range 3 {
			ui.Box().Style(style.Width(d), style.Height(d), style.Radius(d/2), style.Background(ink), ui.LiveOpacity(func() float32 {
				return 0.24 + 0.76*clamp01f(progress.Get()-float32(i))
			}))
		}
	})
}
