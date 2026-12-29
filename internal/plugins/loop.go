package plugins

import (
	"errors"
	"sync"
	"time"
)

// Bound one turn of JavaScript, including its microtasks. Waiting for an
// asynchronous API to post its result takes no time out of this budget.
const (
	defaultTurnLimit = 10 * time.Second
	maxPendingJobs   = 1024
)

var (
	errStopped     = errors.New("the plugin stopped")
	errTurnTimeout = errors.New("plugin execution timed out")
	errBacklog     = errors.New("too many pending plugin callbacks")
	errCallback    = errors.New("plugin callback failed unexpectedly")
)

// Each plugin has a single owner of its JavaScript runtime.
type loop struct {
	mu                  sync.Mutex
	jobs                []func()
	stopped, overloaded bool
	wake                chan struct{}
	done                chan struct{}
}

func newLoop() *loop {
	return &loop{wake: make(chan struct{}, 1), done: make(chan struct{})}
}

// If we cannot deliver a promise settlement, retire the instance instead
// of silently losing callbacks. Never block a producer (e.g. the player).
func (l *loop) post(fn func()) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped || l.overloaded {
		return false
	}
	if len(l.jobs) >= maxPendingJobs {
		l.overloaded = true
		l.signal()
		return false
	}
	l.jobs = append(l.jobs, fn)
	l.signal()
	return true
}

func (l *loop) stop() {
	l.mu.Lock()
	l.stopped = true
	l.jobs = nil
	l.mu.Unlock()
	l.signal()
}

func (l *loop) signal() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *loop) run(pl *plugin, activate func()) {
	defer close(l.done)
	defer pl.shutdown()
	// Even an immediate Close must give activation a chance to supply its
	// cleanup. Only queued callbacks are discarded when the plugin stops.
	pl.runTurn(activate)
	pl.markReady()
	for {
		l.mu.Lock()
		if l.stopped {
			l.mu.Unlock()
			return
		}
		if l.overloaded {
			l.mu.Unlock()
			pl.h.fail(pl, errBacklog)
			return
		}
		if len(l.jobs) == 0 {
			l.mu.Unlock()
			<-l.wake
			continue
		}
		job := l.jobs[0]
		l.jobs[0] = nil
		l.jobs = l.jobs[1:]
		l.mu.Unlock()
		pl.runTurn(job)
	}
}

// If the deadline wins, wait for the host to retire this instance before
// the loop can dispatch another callback. A failed VM is never reused.
func (pl *plugin) runTurn(job func()) {
	finished := make(chan struct{})
	timer := time.AfterFunc(pl.h.turnLimit, func() {
		defer close(finished)
		pl.h.fail(pl, errTurnTimeout)
	})
	defer func() {
		if !timer.Stop() {
			<-finished
		}
		if recover() != nil {
			// Values thrown across the VM boundary may contain private data or
			// invoke more plugin code when formatted. Retire this VM without either.
			pl.stopping = true
			pl.h.fail(pl, errCallback)
		}
	}()
	job()
}
