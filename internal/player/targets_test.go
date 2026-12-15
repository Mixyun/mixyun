package player

import (
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func targetTracks(ids ...string) []media.Track {
	out := make([]media.Track, len(ids))
	for i, id := range ids {
		out[i] = media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: id}
	}
	return out
}

// TestManualNextIgnoresRepeatOne keeps manual Next moving forward under
// repeat one, and preserves skipped entries and repeat-all wrapping.
func TestManualNextIgnoresRepeatOne(t *testing.T) {
	q := []Item{{Track: targetTracks("a")[0]}, {Track: targetTracks("b")[0]}}
	st := State{Queue: q, Index: 0, Repeat: RepeatOne}
	if next, _ := st.UpNext(); next.Track.ID != "yt:a" {
		t.Fatalf("UpNext under repeat one = %s", next.Track.ID)
	}
	if next, ok := st.ManualNext(); !ok || next.Track.ID != "yt:b" {
		t.Fatalf("ManualNext under repeat one = %+v, %v", next, ok)
	}
	skipped := []Item{{Track: targetTracks("a")[0]}, {Track: targetTracks("b")[0], Skip: SkipDisliked}, {Track: targetTracks("c")[0]}}
	st = State{Queue: skipped, Index: 0}
	if next, ok := st.ManualNext(); !ok || next.Track.ID != "yt:c" {
		t.Fatalf("ManualNext over skipped entry = %+v, %v", next, ok)
	}
	st = State{Queue: q, Index: 1, Repeat: RepeatAll}
	if next, ok := st.ManualNext(); !ok || next.Track.ID != "yt:a" {
		t.Fatalf("ManualNext repeat all = %+v, %v", next, ok)
	}
	st.Repeat = RepeatOff
	if next, ok := st.ManualNext(); ok {
		t.Fatalf("ManualNext at end = %+v, %v", next, ok)
	}
}

// TestPreviousEntryUsesEffectiveRestart checks the guard target against
// skipped parts, speed, live playback and skipped entries.
func TestPreviousEntryUsesEffectiveRestart(t *testing.T) {
	a, b := targetTracks("a")[0], targetTracks("b")[0]
	q := []Item{{Track: a}, {Track: b}}
	st := State{Queue: q, Index: 1, Position: 42 * time.Second, Duration: 200 * time.Second,
		Parts: []Part{{From: 0, To: 40 * time.Second}}, Speed: 1}
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:a" {
		t.Fatalf("previous after skipped intro = %+v, %v", prev, ok)
	}
	st.Position = 50 * time.Second
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:b" {
		t.Fatalf("previous past restart point = %+v, %v", prev, ok)
	}
	st.Position = 10 * time.Second
	st.Live = true
	st.Parts = nil
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:a" {
		t.Fatalf("previous of live track = %+v, %v", prev, ok)
	}
	st.Live = false
	st.Position = 45 * time.Second
	st.Duration = 200 * time.Second
	st.Parts = []Part{{From: 0, To: 40 * time.Second}}
	st.Speed = 2
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:a" {
		t.Fatalf("previous at 2x with skipped intro = %+v, %v", prev, ok)
	}
	st.Position = 45 * time.Second
	st.Parts = nil
	st.Speed = 2
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:b" {
		t.Fatalf("previous at 2x past restart point = %+v, %v", prev, ok)
	}
	skipped := State{Queue: []Item{{Track: a, Skip: SkipDisliked}, {Track: b}}, Index: 1, Repeat: RepeatAll}
	if prev, ok := skipped.PreviousEntry(); !ok || prev.Track.ID != "yt:b" {
		t.Fatalf("previous with only skipped before = %+v, %v", prev, ok)
	}
	skipped.Repeat = RepeatOff
	if prev, ok := skipped.PreviousEntry(); !ok || prev.Track.ID != "yt:b" {
		t.Fatalf("previous with skipped before and no repeat = %+v, %v", prev, ok)
	}
	if !slices.Equal([]string{a.ID, b.ID}, []string{"yt:a", "yt:b"}) {
		t.Fatal("test fixture changed")
	}
}
