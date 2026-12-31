package player

import (
	"context"
	"time"
)

const focusPauseDelay = 1500 * time.Millisecond

// All decisions run on the player goroutine, including a second Pause
// while already paused. The right to resume never survives a new load.
type audioFocus struct {
	enabled bool
	watch   func(context.Context, func(active, known bool))
	parent  context.Context
	ctx     context.Context
	stop    context.CancelFunc
	// pending waits out short notifications. Once confirmed or manually
	// overridden, the interruption stays busy until the quiet period ends.
	pending *time.Timer
	busy    bool
	// override is set when the user plays or changes tracks during an
	// interruption: the same other stream must not pause the track chosen
	// during it. It ends when the other stream goes quiet or the user pauses.
	override bool
	quiet    *time.Timer
}

// WatchAudio installs the desktop stream observer on the playback owner.
// Remote clients send commands to that same owner. Phones use their session.
func (p *Player) WatchAudio(watch func(context.Context, func(active, known bool))) context.CancelFunc {
	parent, cancel := context.WithCancel(p.ctx)
	p.do(func() { p.focus.parent = parent; p.focus.watch = watch })
	return cancel
}

func (p *Player) localPlayback() bool {
	if p.s.Remote || p.atEnd || p.s.Waiting || p.s.Error != "" || p.s.Source == nil {
		return false
	}
	switch p.s.Source.Mode {
	case ModeStream:
		return p.loaded
	case ModeSpotify:
		return p.connect.active() && p.connect.own(p.connect.device) && !p.connect.lost
	}
	return false
}

// userFocus marks playback the user asked for during an interruption as
// overriding that interruption, so the other audio already playing doesn't
// pause the track the user chose. A play when nothing is interrupting does
// nothing: a later interruption still pauses it.
func (p *Player) userFocus() {
	f := &p.focus
	if f.pending != nil {
		f.cancelPending()
		f.busy = true
	}
	if f.enabled && (p.s.Interrupted || f.busy || f.override) {
		f.override = true
	}
}

func (p *Player) followAudio() {
	f := &p.focus
	if f.watch == nil {
		return
	}
	want := f.enabled && p.localPlayback() && !p.s.Loading && (p.s.Interrupted || !p.paused && (p.s.Playing || f.stop != nil))
	if want == (f.stop != nil) {
		return
	}
	if !want {
		f.stop()
		f.stop, f.ctx = nil, nil
		f.busy = false
		f.cancelPending()
		f.cancelQuiet()
		if !p.s.Loading {
			f.override = false
		}
		return
	}
	ctx, cancel := context.WithCancel(f.parent)
	f.ctx, f.stop = ctx, cancel
	go f.watch(ctx, func(active, known bool) {
		p.do(func() {
			if f.ctx == ctx && ctx.Err() == nil {
				p.activity(active, known)
			}
		})
	})
}

func (f *audioFocus) cancelPending() {
	if f.pending != nil {
		f.pending.Stop()
		f.pending = nil
	}
}

func (f *audioFocus) cancelQuiet() {
	if f.quiet != nil {
		f.quiet.Stop()
		f.quiet = nil
	}
}

// Count overlapping streams as one interruption. Allow a brief gap between
// tracks or during a route change. A lost server never means silence.
func (p *Player) activity(active, known bool) {
	f := &p.focus
	if !known || !active {
		f.cancelPending()
	}
	if !known || active {
		f.cancelQuiet()
	}
	if !known {
		return
	}
	if active {
		if f.override {
			f.busy = true
			return
		}
		if f.busy || f.pending != nil {
			return
		}
		// Observers report changes only. Require continuous activity and
		// ignore a callback already queued when its timer was canceled.
		var timer *time.Timer
		timer = p.after(focusPauseDelay, func() {
			if f.pending != timer || f.ctx.Err() != nil {
				return
			}
			f.pending = nil
			f.busy = true
			p.interrupt(false)
		})
		f.pending = timer
		return
	}
	if f.override && !f.busy {
		f.override = false
	}
	if !f.busy || f.quiet != nil {
		return
	}
	var timer *time.Timer
	timer = p.after(750*time.Millisecond, func() {
		if f.quiet != timer || f.parent != nil && f.parent.Err() != nil {
			return
		}
		f.quiet = nil
		f.busy = false
		f.override = false
		p.endInterruption(true)
	})
	f.quiet = timer
}

// Interrupt reports a system audio interruption on a phone. The output
// can report Playing(false) first on iOS; paused still records user intent.
func (p *Player) Interrupt() { p.do(func() { p.interrupt(true) }) }

func (p *Player) interrupt(system bool) {
	if !p.localPlayback() || p.paused || p.s.Interrupted ||
		(!system && (p.focus.override || !p.s.Playing || !p.focus.enabled)) {
		return
	}
	if p.s.Loading {
		if !system {
			return
		}
		p.s.Loading, p.s.Buffering = false, false
	}
	p.pause()
	p.s.Interrupted = p.focus.enabled
	p.emit(StateChange)
	if !p.s.Playing {
		p.report()
	}
}

// EndInterruption accepts a resume hint only for our own pause.
func (p *Player) EndInterruption(resume bool) { p.do(func() { p.endInterruption(resume) }) }

func (p *Player) endInterruption(resume bool) {
	if !p.s.Interrupted {
		return
	}
	p.s.Interrupted = false
	p.focus.override = false
	p.emit(StateChange)
	if resume && p.focus.enabled && p.localPlayback() && p.paused && !p.s.Loading {
		p.play()
	} else {
		p.report()
	}
}
