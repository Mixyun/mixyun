package app

import (
	"context"
	"slices"
	"sync"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// LyricsProvider is a source of lyrics that a plugin provides. ID names
// the source in the settings' lyrics source order, as "lrclib" does; a
// source that has a built-in implementation keeps it (native first), but
// the one that moved to a plugin, LRCLIB, is replaced while a provider
// of its ID is registered.
type LyricsProvider struct {
	ID    string
	Name  string
	Query func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error)
}

type lyricsProviderEntry struct {
	provider LyricsProvider
}

// lyricsPluginRegistry keeps the lyrics providers plugins registered, and
// which source keys a plugin has taken over. The zero value is ready to
// use; a nil App or a provider registered with no Query is ignored.
type lyricsPluginRegistry struct {
	mu        sync.Mutex
	providers map[string]*lyricsProviderEntry
	managed   map[string]bool
	revision  uint64
}

// RegisterLyricsProvider registers p as the provider of its ID and returns
// the function that unregisters it. Registering another provider of the
// same ID replaces it; releasing the replaced one leaves the newer one in
// place. A key once registered stays managed by plugins for the life of
// the app, so turning the plugin off does not bring back a legacy built-in
// implementation.
func (a *App) RegisterLyricsProvider(p LyricsProvider) func() {
	if a == nil || p.ID == "" || p.Query == nil {
		return func() {}
	}
	r := &a.lyricsPlugins
	r.mu.Lock()
	if r.providers == nil {
		r.providers = map[string]*lyricsProviderEntry{}
	}
	if r.managed == nil {
		r.managed = map[string]bool{}
	}
	entry := &lyricsProviderEntry{provider: p}
	r.providers[p.ID] = entry
	r.managed[p.ID] = true
	r.revision++
	r.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.providers[p.ID] == entry {
				delete(r.providers, p.ID)
				r.revision++
			}
		})
	}
}

// lyricsPluginSnapshot returns the providers currently registered, the
// keys managed by plugins, and a revision that changes whenever a provider
// is registered or released.
func (a *App) lyricsPluginSnapshot() (map[string]LyricsProvider, map[string]bool, uint64) {
	if a == nil {
		return nil, nil, 0
	}
	r := &a.lyricsPlugins
	r.mu.Lock()
	defer r.mu.Unlock()
	providers := make(map[string]LyricsProvider, len(r.providers))
	for id, e := range r.providers {
		providers[id] = e.provider
	}
	managed := make(map[string]bool, len(r.managed))
	for id, on := range r.managed {
		managed[id] = on
	}
	return providers, managed, r.revision
}

// lyricsPluginRevision returns a number that changes when plugin lyrics
// providers are registered or released, for the lyrics memo's key.
func (a *App) lyricsPluginRevision() uint64 {
	if a == nil {
		return 0
	}
	r := &a.lyricsPlugins
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.revision
}

// LyricsProviderRevision returns a number that changes when a lyrics
// provider is registered or released. Windows keep lyrics loads under
// "lyrics:<track id>"; when this changes they drop those loads so a panel
// asks again instead of showing what the old providers gave.
func (a *App) LyricsProviderRevision() uint64 { return a.lyricsPluginRevision() }

type lyricsExcludedKey struct{}

// WithExcludedLyricsProviders carries the source keys that a nested lyrics
// lookup must skip: when a provider asks api.catalog.lyrics for a fallback,
// asking itself again would recurse without end.
func WithExcludedLyricsProviders(ctx context.Context, ids []string) context.Context {
	if len(ids) == 0 {
		return ctx
	}
	return context.WithValue(ctx, lyricsExcludedKey{}, slices.Clone(ids))
}

func excludedLyricsProviders(ctx context.Context) map[string]bool {
	ids := ExcludedLyricsProviderIDs(ctx)
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// ExcludedLyricsProviderIDs returns the source keys a nested lyrics lookup
// must skip, as put there by WithExcludedLyricsProviders.
func ExcludedLyricsProviderIDs(ctx context.Context) []string {
	ids, _ := ctx.Value(lyricsExcludedKey{}).([]string)
	return slices.Clone(ids)
}

// HasLyricsProviderExclusions reports whether ctx is a restricted lookup,
// whose answer must not be kept in, or read from, the ordinary lyrics memo.
func HasLyricsProviderExclusions(ctx context.Context) bool {
	return len(ExcludedLyricsProviderIDs(ctx)) > 0
}
