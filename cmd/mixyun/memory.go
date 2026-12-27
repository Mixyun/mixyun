package main

// The memory and the battery of a phone (#907). Phones end an app that
// keeps too much memory: as the system runs short, the windows let go of
// what they can make again (freeMemory), and MyGo of its own caches after
// them. Desktops never say so. Phones draw no blur of what shows under a
// panel, nor glow (phoneEffects), which cost the GPU about three times a
// frame without them, and a large blur 130 MB (#764). The visualizer
// pauses with the screen off by itself: it asks the engine for its bars
// as a frame paints, and no frame paints while the screen is off.

import (
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// onMemoryWarning has fn run on the main thread as the system runs short of
// memory; tests replace it.
var onMemoryWarning = func(fn func()) (off func()) { return mygo.App.OnMemoryWarning(fn) }

// watchMemory has the windows let go of what they can make again as the
// system runs short of memory, until the shell stops.
func (s *shell) watchMemory() {
	s.stop = append(s.stop, onMemoryWarning(func() { s.update(s.freeMemory) }))
}

// freeMemory drops offscreen artwork and completed background queries.
// Revisiting an old search can require another request.
func (s *shell) freeMemory() {
	s.pruneQueries("search:", 0)
	s.pruneQueries("search-podcasts:", 0)
	s.pruneQueries("suggest:", 0)
	s.searchGroupsCache = searchGroupsCache{}
	s.art.trim()
	s.moving.trim()
}

// trim keeps visible GIFs and pending decodes.
func (m *movingCovers) trim() {
	for url, g := range m.m {
		if g.refs == 0 && !g.loading {
			delete(m.m, url)
		}
	}
}

// phoneEffects are fx as a phone or a tablet draws them: no blur of what
// shows under the dialogs and panels, which show their colour instead,
// nor the glow of the titles (#907).
func phoneEffects(fx effects) effects {
	fx.blur, fx.glow = 0, 0
	return fx
}

func (s *shell) idleWindow() {
	s.idleVideo()
	s.freeMemory()
	s.releaseIdleHeap(time.Now(), true)
}

// Only bound reproducible query results. Other loads include mutable playlist
// edits, account state, and the queue's paging cursors.
func queryBudget(key string) (string, int) {
	switch {
	case strings.HasPrefix(key, "search:"):
		return "search:", 6
	case strings.HasPrefix(key, "search-podcasts:"):
		return "search-podcasts:", 6
	case strings.HasPrefix(key, "suggest:"):
		return "suggest:", 12
	}
	return "", 0
}

func (l *loaded[T]) queryAge() (uint64, bool) {
	return l.used, l.done && !l.pending && !l.again && !l.refreshing && !l.quiet
}

// pruneQueries runs on completion or when shedding caches. The most
// recently viewed results survive Back. Visible and in-flight queries may
// temporarily take the cache over budget.
func (s *shell) pruneQueries(prefix string, limit int) {
	for {
		count := 0
		oldest := ""
		var age uint64
		for key, entry := range s.loads {
			if !strings.HasPrefix(key, prefix) {
				continue
			}
			q, ok := entry.(interface{ queryAge() (uint64, bool) })
			if !ok {
				continue
			}
			used, ready := q.queryAge()
			if !ready {
				continue
			}
			count++
			if s.shown[key] || s.showing[key] || (s.searchRun != nil && entry == s.searchRun.result) {
				continue
			}
			if limit == 0 {
				s.forget(key)
				continue
			}
			if oldest == "" || used < age {
				oldest, age = key, used
			}
		}
		if count <= limit || oldest == "" {
			return
		}
		s.forget(oldest)
	}
}

// Give Back a grace period. Once the listener stays on the player, keep
// just the visible artwork and current queries. Use the UI clock so a
// stale wakeup cannot trim a page the listener has returned to.
func (s *shell) playbackMemory(c *ui.Context) {
	if runtime.GOOS != "linux" || !s.main {
		return
	}
	if ui.Untrack(s.router.Path) != "/now-playing" {
		s.playerSince = time.Time{}
		if s.playerCancel != nil {
			s.playerCancel()
			s.playerCancel = nil
		}
		return
	}
	now := c.Now()
	if s.playerSince.IsZero() {
		s.playerSince = now
		s.playerTrimmed = false
	}
	if s.playerTrimmed {
		return
	}
	if left := playerGrace - now.Sub(s.playerSince); left > 0 {
		if s.playerCancel != nil {
			s.playerCancel()
		}
		s.playerCancel = c.After(left, func() {
			s.playerCancel = nil
			s.playbackMemory(c)
		})
		return
	}
	if s.playerCancel != nil {
		s.playerCancel()
		s.playerCancel = nil
	}
	s.playerTrimmed = true
	s.freeMemory()
	s.releaseIdleHeap(time.Now(), false)
}

const playerGrace = 10 * time.Second

var trimNativeHeap = func() {}

// A burst of large temporary images can leave many pages resident until
// the next GC. Only scavenge a large heap after settling or hiding, off
// the UI thread, and at most once per minute across those events.
func (s *shell) releaseIdleHeap(now time.Time, hidden bool) {
	if runtime.GOOS != "linux" || !s.main || now.Sub(s.lastRelease) < time.Minute {
		return
	}
	s.lastRelease = now
	go func() {
		samples := []metrics.Sample{
			{Name: "/memory/classes/heap/objects:bytes"},
			{Name: "/memory/classes/heap/free:bytes"},
			{Name: "/memory/classes/heap/unused:bytes"},
		}
		metrics.Read(samples)
		var heap uint64
		for _, sample := range samples {
			heap += sample.Value.Uint64()
		}
		large := heap >= 96<<20
		if large {
			debug.FreeOSMemory()
		}
		// Hiding can free native window buffers even with a small Go heap.
		if hidden || large {
			trimNativeHeap()
		}
	}()
}
