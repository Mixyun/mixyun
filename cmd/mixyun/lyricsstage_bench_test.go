package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// BenchmarkLyricsStage times a frame during word-synced lyrics, after the
// cover has loaded. The headless tester uses MyGo's software renderer.
func BenchmarkLyricsStage(b *testing.B) {
	for _, width := range []int{1280, 1920} {
		for _, reduce := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/reduce=%t", width, reduce), func(b *testing.B) {
				s, tt := stageOnWith(b, stageSong, 15200*time.Millisecond, stageCover{})
				tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
				tt.Resize(float32(width), float32(width*9/16))
				coversLoad(b, s, tt)
				// Settle the resize, then hold the test clock fixed so both
				// modes draw the same word throughout the benchmark.
				tt.Advance(time.Second)
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					tt.Frame()
				}
			})
		}
	}
}
