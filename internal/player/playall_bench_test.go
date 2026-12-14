package player

import (
	"strconv"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// tenThousandTracks is a collection of ten thousand songs to play.
func tenThousandTracks() []media.Track {
	tracks := make([]media.Track, 10000)
	for i := range tracks {
		tracks[i] = track(strconv.Itoa(i), "Artist")
	}
	return tracks
}

// BenchmarkPlayAllPrepareTenThousand measures selecting the entry a
// collection of ten thousand songs starts at, without the caller waiting
// for it: the entries are made once, off the caller's thread, and
// PlayAllPlay plays those same entries rather than making them again. The
// caller-avg-ns metric is what the call itself took, on average.
func BenchmarkPlayAllPrepareTenThousand(b *testing.B) {
	tracks := tenThousandTracks()
	p := New(newServices(), &fakeStream{}, &fakeDevice{}, Saved{})
	b.Cleanup(p.Close)
	var total time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ready := make(chan struct{})
		start := time.Now()
		p.PlayAllPrepare(tracks, false, func(int, int) { close(ready) })
		total += time.Since(start)
		<-ready
	}
	b.ReportMetric(float64(total.Nanoseconds())/float64(b.N), "caller-avg-ns")
}
