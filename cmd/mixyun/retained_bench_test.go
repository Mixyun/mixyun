package main

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// Exercise real model delivery and routing with a silent test stream.
func TestRetainedNavigationAndSkips(t *testing.T) {
	if testing.Short() {
		t.Skip("100 route changes and skips")
	}
	s := newTestShell(t)
	tracks := make([]media.Track, 101)
	for i := range tracks {
		tracks[i] = testTrack(fmt.Sprintf("yt:stress%d", i), fmt.Sprintf("Track %d", i), "Fixture", "Album", media.SourceYouTube)
	}
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	defer tt.Close()
	paths := []string{"/library", "/stats", "/settings", "/"}
	for i := 1; i <= 100; i++ {
		s.p.Next()
		path := paths[i%len(paths)]
		show(s, tt, path)
		until(t, s, tt, "current track", func() bool { return s.playback.Track.Peek().Track.ID == tracks[i].ID })
		if got := s.router.Path(); got != path {
			t.Fatalf("navigation %d: %s, want %s", i, got, path)
		}
	}
}

// Simulated time settles transitions; wall time covers Go layout, paint
// and bindings, excluding the GPU, compositor and audio device.
func BenchmarkRetainedNavigation(b *testing.B) {
	s := newTestShell(b)
	tt := testerOf(b, s, 1280, 820)
	defer tt.Close()
	paths := []string{"/settings", "/library", "/stats", "/"}
	for _, path := range paths {
		show(s, tt, path)
	}
	start := tt.Stats()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		show(s, tt, paths[i%len(paths)])
	}
	b.StopTimer()
	runtime.ReadMemStats(&after)
	end := tt.Stats()
	for unit, n := range map[string]int{"nodes": end.Made - start.Made, "layouts": end.Arranged - start.Arranged, "painted": end.Painted - start.Painted, "bindings": end.Bindings - start.Bindings, "GC": int(after.NumGC - before.NumGC)} {
		b.ReportMetric(float64(n)/float64(b.N), unit+"/op")
	}
}
