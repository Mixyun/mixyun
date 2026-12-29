package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
