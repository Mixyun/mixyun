package player

import (
	"context"
	"testing"
	"time"
)

type focusObserver struct {
	ctx    context.Context
	report func(active, known bool)
}

func watchFocus(t *testing.T, p *Player) <-chan focusObserver {
	t.Helper()
	ch := make(chan focusObserver, 8)
	p.WatchAudio(func(ctx context.Context, report func(bool, bool)) {
		ch <- focusObserver{ctx: ctx, report: report}
		<-ctx.Done()
	})
	return ch
}

func nextObserver(t *testing.T, ch <-chan focusObserver) focusObserver {
	t.Helper()
	select {
	case ob := <-ch:
		return ob
	case <-time.After(3 * time.Second):
		t.Fatal("audio focus monitor did not start")
		return focusObserver{}
	}
}

func TestNextDuringInterruptionPlaysOn(t *testing.T) {
	h := focusHarness(t)
	observers := watchFocus(t, h.p)
	ob := nextObserver(t, observers)
	h.p.Time(12*time.Second, 200*time.Second)
	ob.report(true, true)
	h.wait("automatic pause", interrupted)

	h.p.Next()
	h.wait("b playing", playing("b"))
	// The other app is still active when the new track starts: the watcher
	// restarted for it, and its report must not pause the user's choice.
	ob = nextObserver(t, observers)
	ob.report(true, true)
	h.on(func(p *Player) {
		if !playing("b")(p) || p.s.Interrupted || !p.focus.override || !p.focus.busy {
			t.Fatalf("next was interrupted again: playing=%v interrupted=%v override=%v busy=%v",
				p.s.Playing, p.s.Interrupted, p.focus.override, p.focus.busy)
		}
	})

	// Once the other app stops, the override ends; a later stream interrupts.
	ob.report(false, true)
	h.wait("override ends after other audio stops", func(p *Player) bool {
		return !p.focus.override && !p.focus.busy && !p.s.Interrupted
	})
	if !h.p.State().Playing {
		t.Error("b stopped when the other app stopped")
	}
	ob.report(true, true)
	h.wait("later interruption pauses b", interrupted)
}

func TestNextAfterManualPlayOverInterruption(t *testing.T) {
	h := focusHarness(t)
	observers := watchFocus(t, h.p)
	ob := nextObserver(t, observers)
	ob.report(true, true)
	h.wait("automatic pause", interrupted)

	h.p.Play()
	h.wait("playing over interruption", playing("a"))
	h.p.Next()
	h.wait("b playing", playing("b"))
	ob = nextObserver(t, observers)
	ob.report(true, true)
	h.on(func(p *Player) {
		if !playing("b")(p) || p.s.Interrupted || !p.focus.override || !p.focus.busy {
			t.Fatalf("next after manual play was interrupted again: playing=%v interrupted=%v override=%v busy=%v",
				p.s.Playing, p.s.Interrupted, p.focus.override, p.focus.busy)
		}
	})
	// A system interruption (a call, on a phone) still pauses the override.
	h.p.Interrupt()
	h.wait("system interruption pauses", interrupted)
}

func TestManualPauseCancelsFocusOverride(t *testing.T) {
	h := focusHarness(t)
	observers := watchFocus(t, h.p)
	ob := nextObserver(t, observers)
	ob.report(true, true)
	h.wait("automatic pause", interrupted)

	h.p.Play()
	h.wait("playing over interruption", playing("a"))
	h.p.Pause()
	h.wait("manual pause", func(p *Player) bool {
		return !p.s.Playing && !p.s.Interrupted && !p.focus.override
	})
	// A fresh play starts a fresh watcher, which honors active other audio.
	h.p.Play()
	h.wait("playing", playing("a"))
	ob = nextObserver(t, observers)
	ob.report(true, true)
	h.wait("fresh interruption", interrupted)
}
