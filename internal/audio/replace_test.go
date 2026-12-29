package audio

import (
	"context"
	"slices"
	"testing"
	"time"
)

func finishReplacement(t *testing.T, swap Replacement) error {
	t.Helper()
	if swap == nil {
		t.Fatal("no replacement staged")
	}
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		ok, err := swap()
		if ok || err != nil {
			return err
		}
		if time.Now().After(deadline) {
			t.Fatal("replacement never finished")
		}
	}
}

func TestStageFollowsRenderedPosition(t *testing.T) {
	for _, paused := range []bool{false, true} {
		gate := make(chan struct{})
		e, dev, rec := newGatedEngine(t, oggOpus, gate)
		if err := e.Load(cuesFront, Cue{Autoplay: true}); err != nil {
			t.Fatal(err)
		}
		dev.play(t, Rate/10)
		e.Preload(speech)
		buffered(t, e, 1, quantum)
		ctx, cancel := context.WithCancel(t.Context())
		swap := e.Stage(ctx, oggOpus, "")
		if ok, err := swap(); ok || err != nil {
			t.Fatalf("switched before ready: %v, %v", ok, err)
		}
		// Advance beyond a full decoder ring or seek backwards while paused.
		dev.play(t, Rate*3/2)
		if paused {
			e.Pause()
			dev.play(t, Rate/10)
			e.Seek(50 * time.Millisecond)
			e.SetSpeed(1.5)
		}
		at := e.Position()
		close(gate)
		if err := finishReplacement(t, swap); err != nil {
			t.Fatal(err)
		}
		cancel()
		l := loadedOf(t, e)
		if l.URL != oggOpus || e.Position() != at || rec.has("ended") {
			t.Fatalf("at %v, after %v: %+v", at, e.Position(), l)
		}
		dev.play(t, Rate/10)
		if paused {
			if e.Position() != at || l.Speed != 1.5 {
				t.Fatal("lost pause or speed")
			}
			if err := e.Play(); err != nil {
				t.Fatal(err)
			}
			dev.play(t, Rate/10)
		}
		if e.Position() <= at {
			t.Fatal("replacement didn't play")
		}
		e.mu.Lock()
		idle := e.decks[1-e.active]
		e.mu.Unlock()
		if idle == nil || idle.url != speech {
			t.Fatal("lost the next deck")
		}
	}
}

func TestStageFailureKeepsOriginal(t *testing.T) {
	e, dev, rec := newTestEngine(t)
	if err := e.Load(cuesFront, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	dev.play(t, Rate/10)
	for _, tc := range []struct{ url, key string }{{"missing", ""}, {"engine.go", ""}, {oggOpus, "wrong-quality"}} {
		ctx, cancel := context.WithCancel(t.Context())
		err := finishReplacement(t, e.Stage(ctx, tc.url, tc.key))
		cancel()
		if err == nil {
			t.Fatal("accepted", tc)
		}
		before := e.Position()
		dev.play(t, Rate/10)
		if loadedOf(t, e).URL != cuesFront || e.Position() <= before || rec.has("playing false") {
			t.Fatal("replacement failure disturbed playback")
		}
	}
}

func TestStageCancelledOrTrackChanged(t *testing.T) {
	gate := make(chan struct{})
	e, dev, _ := newGatedEngine(t, oggOpus, gate)
	if err := e.Load(cuesFront, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	dev.play(t, Rate/10)
	ctx, cancel := context.WithCancel(t.Context())
	stale := e.Stage(ctx, oggOpus, "")
	cancel()
	if ok, err := stale(); ok || err != context.Canceled {
		t.Fatalf("cancelled: %v, %v", ok, err)
	}
	pending := e.Stage(t.Context(), oggOpus, "")
	if err := e.Load(speech, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	close(gate)
	if err := finishReplacement(t, pending); err != errReplacement || loadedOf(t, e).URL != speech {
		t.Fatalf("stale replacement: %v", err)
	}
}

func TestStagePreservesPassedParts(t *testing.T) {
	e, dev, rec := newSkipEngine(t)
	e.SetSkips(cuesFront, []Skip{{To: time.Second}})
	if err := e.Load(cuesFront, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	rec.waitFor(t, "skipped "+cuesFront+" 0s 1s")
	e.Seek(time.Second / 2)
	if err := finishReplacement(t, e.Stage(t.Context(), cuesFront, "")); err != nil {
		t.Fatal(err)
	}
	dev.play(t, Rate/10)
	if at := e.Position(); at <= time.Second/2 || at >= time.Second {
		t.Fatalf("skipped a part twice: %v", at)
	}
}

// Switch while the output still holds part of a rendered quantum. Decoding
// the same fixture twice lets us check every sample across the handoff.
func TestStageNoRepeatedOrMissingFrames(t *testing.T) {
	e, dev, _ := newTestEngine(t)
	if err := e.Load(cuesFront, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	swap := e.Stage(t.Context(), cuesFront, "")
	const before = Rate/4 + 1
	dev.play(t, before)
	if err := finishReplacement(t, swap); err != nil {
		t.Fatal(err)
	}
	got := dev.play(t, Rate/10)
	want := reference(t, cuesFront)[2*before : 2*before+len(got)]
	if !slices.Equal(got, want) {
		t.Fatal("replacement audio differs from uninterrupted playback")
	}
}
