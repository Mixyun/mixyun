package player

import (
	"strconv"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// BenchmarkPublishTenThousand measures the player publishing its state with
// ten thousand entries in the queue, as its run loop does at every tick of
// progress: a tick replaces neither the queue, the order before a shuffle
// nor the played marks, so publish copies none of them.
func BenchmarkPublishTenThousand(b *testing.B) {
	tracks := make([]media.Track, 10000)
	for i := range tracks {
		tracks[i] = track(strconv.Itoa(i), "Artist")
	}
	p := New(newServices(), &fakeStream{}, &fakeDevice{}, Saved{Tracks: tracks, Index: 0})
	b.Cleanup(p.Close)
	for deadline := time.Now().Add(5 * time.Second); p.State().Index < 0; {
		if time.Now().After(deadline) {
			b.Fatal("the queue didn't load")
		}
		time.Sleep(time.Millisecond)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.publish()
	}
}
