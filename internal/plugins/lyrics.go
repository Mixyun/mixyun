package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lyricsRegistration is a lyrics provider a plugin registered. Its fields
// belong to its plugin's loop, but release may be called from anywhere and
// is only called once.
type lyricsRegistration struct {
	key, name, plugin string
	pl                *plugin
	fn                jsFunc
	release           func()
}

// pluginLyricsQuery is the track query JavaScript sees beside the track.
type pluginLyricsQuery struct {
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album"`
	DurationMs int64  `json:"durationMs"`
	VideoID    string `json:"videoId"`
}

// registerLyricsProvider adds a provider of pl's, replacing one of the same
// key from the same plugin if it is still registered, and returns what
// removes it. It runs on the plugin's loop.
func (pl *plugin) registerLyricsProvider(key, name string, fn jsFunc) func() {
	h := pl.h
	reg := &lyricsRegistration{key: key, name: name, plugin: pl.id, pl: pl, fn: fn}
	reg.release = h.a.RegisterLyricsProvider(app.LyricsProvider{
		ID:   key,
		Name: name,
		Query: func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			return pl.callLyricsProvider(ctx, fn, track, q)
		},
	})
	h.mu.Lock()
	if h.running[pl.id] != pl || h.closed {
		h.mu.Unlock()
		if reg.release != nil {
			reg.release()
		}
		return func() {}
	}
	h.providers = slices.DeleteFunc(h.providers, func(old *lyricsRegistration) bool {
		return old.pl == pl && old.key == key
	})
	h.providers = append(h.providers, reg)
	h.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			h.mu.Lock()
			h.providers = slices.DeleteFunc(h.providers, func(r *lyricsRegistration) bool { return r == reg })
			h.mu.Unlock()
			if reg.release != nil {
				reg.release()
			}
		})
	}
}

// releaseLyricsLocked unregisters every lyrics provider of pl. It is
// called with h.mu held, as removeLocked is.
// releaseLyrics unregisters every lyrics provider of pl, as its loop's
// shutdown runs; it is harmless when removeLocked released them already.
// lyricsProviderKeys returns the source keys pl has registered, so a
// nested catalog.lyrics call can exclude them and not ask its own provider
// again for a track it is looking up.
func (h *Host) lyricsProviderKeys(pluginID string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var keys []string
	for _, r := range h.providers {
		if r.plugin == pluginID {
			keys = append(keys, r.key)
		}
	}
	return keys
}

func (h *Host) releaseLyrics(pl *plugin) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.releaseLyricsLocked(pl)
}

func (h *Host) releaseLyricsLocked(pl *plugin) {
	var release []func()
	h.providers = slices.DeleteFunc(h.providers, func(r *lyricsRegistration) bool {
		if r.pl == pl {
			if r.release != nil {
				release = append(release, r.release)
			}
			return true
		}
		return false
	})
	for _, fn := range release {
		fn()
	}
}

type lyricsProviderResult struct {
	lyrics lyrics.Lyrics
	err    error
}

// lyricsQueryScope is a provider lookup in flight on the plugin's loop:
// the caller's context, and the sources already excluded along the chain.
type lyricsQueryScope struct {
	ctx      context.Context
	excluded []string
}

func (pl *plugin) pushLyricsScope(s *lyricsQueryScope) {
	pl.lyricsScopes = append(pl.lyricsScopes, s)
}

func (pl *plugin) popLyricsScope(s *lyricsQueryScope) {
	pl.lyricsScopes = slices.DeleteFunc(pl.lyricsScopes, func(x *lyricsQueryScope) bool { return x == s })
}

// lyricsScope returns what a nested catalog.lyrics call of this plugin
// inherits: the innermost query's context for cancellation, and every
// source excluded so far, from every plugin in the chain.
func (pl *plugin) lyricsScope() (context.Context, []string) {
	parent := context.Context(pl.ctx)
	var excluded []string
	for _, s := range pl.lyricsScopes {
		if s.ctx != nil {
			parent = s.ctx
		}
		excluded = append(excluded, s.excluded...)
	}
	return parent, excluded
}

// callLyricsProvider calls a plugin's provider on its loop and waits for
// its answer. The plugin's context and the caller's context both interrupt
// the wait, so stopping a plugin releases a lookup in flight.
func (pl *plugin) callLyricsProvider(ctx context.Context, fn jsFunc, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
	ch := make(chan lyricsProviderResult, 1)
	var once sync.Once
	scope := &lyricsQueryScope{ctx: ctx, excluded: app.ExcludedLyricsProviderIDs(ctx)}
	deliver := func(r lyricsProviderResult) {
		once.Do(func() {
			pl.popLyricsScope(scope)
			ch <- r
		})
	}
	if !pl.loop.post(func() {
		pl.pushLyricsScope(scope)
		if pl.stopping || fn == nil {
			deliver(lyricsProviderResult{err: errors.New("lyrics provider stopped")})
			return
		}
		trackArg := pl.fromGo(track)
		queryArg := pl.fromGo(pluginLyricsQuery{
			Title: q.Title, Artist: q.Artist, Album: q.Album,
			DurationMs: q.Duration.Milliseconds(), VideoID: q.VideoID,
		})
		v, err := fn(sobek.Undefined(), trackArg, queryArg)
		if err != nil {
			deliver(lyricsProviderResult{err: pl.lyricsFailure(err)})
			return
		}
		if obj, ok := v.(*sobek.Object); ok {
			if thenValue := obj.Get("then"); thenValue != nil && !sobek.IsUndefined(thenValue) && !sobek.IsNull(thenValue) {
				then, ok := sobek.AssertFunction(thenValue)
				if !ok {
					deliver(lyricsProviderResult{err: fmt.Errorf("%w: its then is not a function", lyrics.ErrUnavailable)})
					return
				}
				fulfilled := pl.vm.ToValue(func(call sobek.FunctionCall) sobek.Value {
					l, err := pl.lyricsResult(call.Argument(0))
					deliver(lyricsProviderResult{lyrics: l, err: err})
					return sobek.Undefined()
				})
				rejected := pl.vm.ToValue(func(call sobek.FunctionCall) sobek.Value {
					deliver(lyricsProviderResult{err: pl.lyricsFailure(call.Argument(0))})
					return sobek.Undefined()
				})
				if _, err := then(v, fulfilled, rejected); err != nil {
					deliver(lyricsProviderResult{err: pl.lyricsFailure(err)})
				}
				return
			}
		}
		l, err := pl.lyricsResult(v)
		deliver(lyricsProviderResult{lyrics: l, err: err})
	}) {
		return lyrics.Lyrics{}, errors.New("lyrics provider stopped")
	}
	select {
	case r := <-ch:
		return r.lyrics, r.err
	case <-ctx.Done():
		return lyrics.Lyrics{}, ctx.Err()
	case <-pl.ctx.Done():
		return lyrics.Lyrics{}, errors.New("lyrics provider stopped")
	}
}

// lyricsResult turns a provider's answer into lyrics: null or undefined
// means the source has no lyrics of the track.
func (pl *plugin) lyricsResult(v sobek.Value) (lyrics.Lyrics, error) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return lyrics.Lyrics{}, lyrics.ErrNotFound
	}
	s, err := pl.stringify(sobek.Undefined(), v)
	if err != nil || s == nil || sobek.IsUndefined(s) || sobek.IsNull(s) {
		return lyrics.Lyrics{}, fmt.Errorf("%w: the lyrics provider returned an unusable value", lyrics.ErrUnavailable)
	}
	var l lyrics.Lyrics
	if err := json.Unmarshal([]byte(s.String()), &l); err != nil {
		return lyrics.Lyrics{}, fmt.Errorf("%w: the lyrics provider returned invalid lyrics: %v", lyrics.ErrUnavailable, err)
	}
	// Empty lyrics of a track that isn't instrumental aren't lyrics: let
	// the next source answer instead of showing a blank panel.
	if len(l.Lines) == 0 && !l.Instrumental {
		return lyrics.Lyrics{}, lyrics.ErrNotFound
	}
	if l.Lines == nil {
		l.Lines = []lyrics.Line{}
	}
	return l, nil
}

// lyricsFailure turns what a provider threw into the lyrics error it
// stands for: error.code may be "not-found", "not-found-yet" or
// "not-asked"; anything else is the source being unavailable.
func (pl *plugin) lyricsFailure(v any) error {
	var value sobek.Value
	switch x := v.(type) {
	case error:
		if x == nil {
			return fmt.Errorf("%w: the lyrics provider failed", lyrics.ErrUnavailable)
		}
		var exc *sobek.Exception
		if errors.As(x, &exc) {
			value = exc.Value()
		} else {
			return fmt.Errorf("%w: %v", lyrics.ErrUnavailable, x)
		}
	case sobek.Value:
		value = x
	default:
		return fmt.Errorf("%w: the lyrics provider failed", lyrics.ErrUnavailable)
	}
	if value == nil || sobek.IsUndefined(value) || sobek.IsNull(value) {
		return fmt.Errorf("%w: the lyrics provider failed", lyrics.ErrUnavailable)
	}
	message := ""
	if obj, ok := value.(*sobek.Object); ok {
		if code := obj.Get("code"); code != nil && !sobek.IsUndefined(code) && !sobek.IsNull(code) {
			switch code.String() {
			case "not-found":
				return lyrics.ErrNotFound
			case "not-found-yet":
				return lyrics.ErrNotFoundYet
			case "not-asked":
				return lyricssources.ErrNotAsked
			}
		}
		if msg := obj.Get("message"); msg != nil && !sobek.IsUndefined(msg) && !sobek.IsNull(msg) {
			message = msg.String()
		}
	}
	if message == "" {
		message = jsValueError(value).Error()
	}
	return fmt.Errorf("%w: %s", lyrics.ErrUnavailable, message)
}
