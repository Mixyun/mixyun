package main

import (
	"fmt"
	"testing"
	"time"
)

// BenchmarkLyricsStage times a frame during word-synced lyrics, after the
// cover has loaded. The headless tester uses MyGo's software renderer.
func BenchmarkLyricsStage(b *testing.B) {
	for _, width := range []int{1280, 1920} {
		b.Run(fmt.Sprint(width), func(b *testing.B) {
			s, tt := stageOnWith(b, stageSong, 15200*time.Millisecond, stageCover{})
			tt.Resize(float32(width), float32(width*9/16))
			coversLoad(b, s, tt)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				tt.Frame()
			}
		})
	}
}
