package audio

import (
	"context"
	"errors"
)

// Replacement tries to switch to the new audio of the same recording.
// Call it again while it returns false, nil. Cancel the preparation context
// when finished: only a successful swap transfers the decoder to the engine.
type Replacement func() (bool, error)

var errReplacement = errors.New("audio replacement no longer applicable")

// Stage opens a temporary decoder without touching either playback deck.
// cacheKey, when supplied, identifies the exact representation requested.
// The caller serializes attempts with playback commands, including Seek.
func (e *Engine) Stage(ctx context.Context, url, cacheKey string) Replacement {
	e.mu.Lock()
	old := e.decks[e.active]
	if old == nil || old.chained || e.fading || old.live.Load() || ctx.Err() != nil {
		e.mu.Unlock()
		return nil
	}
	// Start near the next frame to render. The device already owns the
	// samples between the audible position and that frame.
	start, native := old.timeOf(old.heard()), e.native
	e.mu.Unlock()
	next := newDeckSkipping(url, start, nil, native, e.open, e.wake)
	detach := context.AfterFunc(ctx, next.close)
	return func() (bool, error) {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if err := next.failure(); err != nil {
			return false, err
		}
		if _, ready := next.info(); !ready {
			return false, nil
		}
		if next.live.Load() || cacheKey != "" && next.cacheKey() != cacheKey {
			return false, errReplacement
		}
		e.mu.Lock()
		if e.decks[e.active] != old || e.fading || old.faded() || old.failure() != nil {
			e.mu.Unlock()
			return false, errReplacement
		}
		if old.jump.Load() != nil {
			e.mu.Unlock()
			return false, nil
		}
		// Opening, decoding and seeking can take longer than the ring holds.
		// Follow a moving playhead or a manual seek before committing the swap.
		at := old.timeOf(old.heard())
		r := next.ring.Load()
		skip := next.frames(at) - r.start
		const reserve = ringFrames / 8
		if skip < 0 || skip > ringFrames-reserve {
			e.mu.Unlock()
			if !next.seekPending() {
				next.seek(at)
			}
			return false, nil
		}
		defer e.mu.Unlock()
		if r.readable() < skip+reserve {
			if r.done.Load() {
				return false, errReplacement
			}
			return false, nil
		}
		if ctx.Err() != nil || !detach() {
			return false, context.Canceled
		}
		// The decoder is the only writer. No reader has touched this ring yet.
		r.read.Store(skip)
		select {
		case r.space <- struct{}{}:
		default:
		}
		e.clearMix()
		next.speed = old.speed
		next.inheritSkips(old)
		e.decks[e.active] = next
		e.reported.ended, e.reported.failed = nil, nil
		go old.close()
		e.wake()
		return true, nil
	}
}
