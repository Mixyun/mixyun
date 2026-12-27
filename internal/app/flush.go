package app

import (
	"log"
	"slices"
)

// OnFlush has fn save at once what a window holds back, as MixMusic quits
// or the system suspends it, until cancel. It runs on the main thread.
func (a *App) OnFlush(fn func()) (cancel func()) {
	f := &fn
	a.mu.Lock()
	a.flushers = append(slices.Clone(a.flushers), f)
	a.mu.Unlock()
	return func() {
		a.mu.Lock()
		a.flushers = slices.DeleteFunc(slices.Clone(a.flushers), func(g *func()) bool { return g == f })
		a.mu.Unlock()
	}
}

// OnQuit runs fn once before the final save. Use it for teardown that
// would prevent the app from resuming after a suspend.
func (a *App) OnQuit(fn func()) {
	a.mu.Lock()
	a.quitHooks = append(a.quitHooks, fn)
	a.mu.Unlock()
}

// Close waits for the downloads, the covers fetched beside the app's
// callers and the scrobblers' sends to stop, then saves at once what waits to be saved, as flush
// does. It is for an app whose folders go as it ends, as a test's do, once
// its player closed: MixMusic itself quits with flush, which waits on none
// of them.
func (a *App) Close() {
	a.downloads.Close()
	a.closeLocalFiles()
	a.artStore.Close()
	a.stopScrobbling()
	a.stopMemory()
	a.stopLyricsTiming()
	a.stopOverlay()
	a.stopSync()
	a.flush()
}

// Both OnWillQuit and OnQuit may call flush. Run teardown only once,
// before saving any changes the plugins made during cleanup.
func (a *App) flush() {
	a.mu.Lock()
	stop := a.stopWatch
	hooks := a.quitHooks
	a.quitHooks = nil
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
	for _, fn := range hooks {
		fn()
	}
	a.SavePending()
}

// SavePending writes pending changes to disk, starting with what the windows
// hold back, then the queue and the volume, the index of the downloads,
// where episodes were left,
// then settings.json where it holds no settings MixMusic can read: gone,
// or with a mistake, which is kept as settings.json.broken, so that the
// next start doesn't fall back to the settings of a new install. The
// windows go first, as the main window saves the settings it changed,
// whose volume may be older than the player's. It runs on the main thread
// as MixMusic quits, or as the system suspends it (lifecycle.go), and
// never waits on the player's goroutine, which may wait on the main
// thread itself.
func (a *App) SavePending() {
	a.mu.Lock()
	fns := a.flushers
	a.mu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
	if p := a.goPlayer.Load(); p != nil {
		p.Flush()
	}
	a.downloads.Flush()
	if err := a.positions.Flush(); err != nil {
		log.Printf("mixmusic: keeping where episodes were left: %v", err)
	}
	a.labels.save()
	a.parts.save()
	if err := a.settings.Flush(); err != nil {
		log.Printf("mixmusic: saving settings.json: %v", err)
	}
}
