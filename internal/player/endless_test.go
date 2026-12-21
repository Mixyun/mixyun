package player

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestLateEndlessBatchAfterQueueReplacement(t *testing.T) {
	harness := newHarness(t, Saved{})
	release := make(chan struct{})
	harness.p.PlayEndless(tracks("first"), func(ctx context.Context) ([]media.Track, error) {
		select {
		case <-release:
			return tracks("late"), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	harness.wait("initial roam", playing("first"))
	finished := make(chan bool, 1)
	harness.on(func(player *Player) {
		seed, _ := player.radioSeed()
		player.extendWithRadio(seed, func(added bool, err error) { finished <- added })
	})
	harness.p.PlayTracks(tracks("chosen"), 0)
	harness.wait("manual selection", playing("chosen"))
	close(release)
	select {
	case added := <-finished:
		if got := queueIDs(harness.p.State()); added || !slices.Equal(got, []string{"chosen"}) {
			t.Fatalf("late batch added=%v, queue=%v", added, got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the delayed request did not finish")
	}
}

// TestPlayEndless has an endless queue go on with more of its own where
// it runs out, again and again, in the radio's place; a queue played
// after it goes on with its radio.
func TestPlayEndless(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.settings.Autoplay = true
		f.radio = []media.Track{track("r1", "Radio")}
	})
	n := 0
	more := func(context.Context) ([]media.Track, error) {
		n++
		// The song it gave already isn't queued twice.
		return []media.Track{track("a", "Artist a"), track("m"+string(rune('0'+n)), "More")}, nil
	}
	h.p.PlayEndless(tracks("a"), more)
	h.wait("a playing", playing("a"))
	h.p.Ended()
	h.wait("m1 playing", playing("m1"))
	h.p.Ended()
	h.wait("m2 playing", playing("m2"))
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"a", "m1*", "m2*"}) {
		t.Errorf("the queue is %v", got)
	}

	h.p.PlayTracks(tracks("b"), 0)
	h.wait("b playing", playing("b"))
	h.p.Ended()
	h.wait("r1 playing", playing("r1"))
	if n != 2 {
		t.Errorf("more was asked %d times, the last for a queue of others", n)
	}
}

func TestEndlessExhausted(t *testing.T) {
	for _, candidates := range [][]media.Track{nil, tracks("first", "first")} {
		harness := newHarness(t, Saved{}, func(services *fakeServices) {
			services.settings.Autoplay = true
		})
		requests := 0
		harness.p.PlayEndless(tracks("first"), func(context.Context) ([]media.Track, error) {
			requests++
			return candidates, nil
		})
		harness.wait("first song", playing("first"))
		harness.p.Ended()
		harness.wait("exhausted queue", func(player *Player) bool { return player.atEnd })
		state := harness.p.State()
		if requests != 1 || state.Playing || len(state.Queue) != 1 {
			t.Errorf("requests=%d playing=%v tracks=%d", requests, state.Playing, len(state.Queue))
		}
	}
}

func TestEndlessLocalTailKeepsNewRecording(t *testing.T) {
	for _, src := range []media.Source{media.SourceFile, media.SourceNAS} {
		t.Run(string(src), func(t *testing.T) {
			h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.Autoplay = true })
			seed := track("studio", "Band")
			seed.Source, seed.ID = src, media.ID(src, "studio")
			copyTrack := track("upload", "Band")
			copyTrack.Title = seed.Title + " (Official Audio)"
			live := track("live", "Band")
			live.Title = seed.Title + " (Live Video)"
			h.p.PlayEndless([]media.Track{seed}, func(context.Context) ([]media.Track, error) { return []media.Track{copyTrack, live}, nil })
			h.wait("local seed", func(p *Player) bool { return p.s.Playing && p.s.Roaming })
			h.p.Ended()
			h.wait("next batch or stop", func(p *Player) bool { return p.atEnd || playing("live")(p) || playing("upload")(p) })
			if st := h.p.State(); len(st.Queue) != 2 || st.Queue[1].Track.ID != live.ID || !st.Playing {
				t.Fatalf("unexpected continuation %v", queueIDs(st))
			}
		})
	}
}

func TestEndlessPrefetchAtFive(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.Autoplay = true })
	called := make(chan struct{}, 2)
	h.p.PlayEndless(tracks("a", "b", "c", "d", "e", "f"), func(context.Context) ([]media.Track, error) {
		called <- struct{}{}
		return tracks("g"), nil
	})
	h.wait("first", playing("a"))
	h.p.Next()
	h.wait("second", playing("b"))
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("no prefetch")
	}
	h.p.PlayAt(5)
	h.wait("last", playing("f"))
	h.p.Ended()
	h.wait("continuation", playing("g"))
	if len(called) != 0 {
		t.Fatal("batch was requested twice")
	}
}
