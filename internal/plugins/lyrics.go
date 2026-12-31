package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/grafana/sobek"

	"github.com/mixyun/mixyun/internal/core/lyricssources"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/lyrics"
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
	ParsedTitle bool   `json:"parsedTitle,omitempty"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Album       string `json:"album"`
	DurationMs  int64  `json:"durationMs"`
	VideoID     string `json:"videoId"`
}

// registerLyricsProvider adds a provider of pl's, replacing one of the same
// key from the same plugin if it is still registered, and returns what
// removes it. It runs on the plugin's loop.
func (pl *plugin) registerLyricsProvider(key, name string, fn jsFunc) func() {
	if pl.ctx.Err() != nil {
		return func() {}
	}
	h := pl.h
	reg := &lyricsRegistration{key: key, name: name, plugin: pl.id, pl: pl, fn: fn}
	reg.release = h.env.RegisterLyricsProvider(key, name, func(ctx context.Context, track media.Track, q lyrics.Query) (_ lyrics.Lyrics, err error) {
		defer pl.measure("lyrics.provider")(&err)
		return pl.callLyricsProvider(ctx, fn, track, q)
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

// ownsLyricsProvider reports whether the plugin registered a lyrics
// provider. Only such a plugin's catalog.lyrics call is a provider fallback
// and gets the native-only lookup; a plugin that only shows lyrics keeps
// the ordinary path and the memo like the app's own windows.
func (h *Host) ownsLyricsProvider(pluginID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.providers {
		if r.plugin == pluginID {
			return true
		}
	}
	return false
}

// releaseLyricsLocked unregisters this instance's providers under h.mu.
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

// callLyricsProvider calls a plugin's provider on its loop and waits for
// its answer. The plugin's context and the caller's context both interrupt
// the wait, so stopping a plugin releases a lookup in flight. A cancelled
// lookup is never dispatched: the provider would start work nobody waits
// for, such as a fetch after the user's request already ended.
func (pl *plugin) callLyricsProvider(ctx context.Context, fn jsFunc, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
	if err := ctx.Err(); err != nil {
		return lyrics.Lyrics{}, err
	}
	select {
	case pl.calls <- struct{}{}:
		defer func() { <-pl.calls }()
	default:
		return lyrics.Lyrics{}, errSourceLimit
	}
	ctx, cancel := context.WithTimeout(ctx, sourceCallTimeout)
	defer cancel()
	owner := &sourceCall{}
	defer owner.cancelAll()
	ch := make(chan lyricsProviderResult, 1)
	var once sync.Once
	deliver := func(r lyricsProviderResult) {
		once.Do(func() { ch <- r })
	}
	if !pl.loop.post(func() {
		if err := ctx.Err(); err != nil {
			deliver(lyricsProviderResult{err: err})
			return
		}
		if pl.stopping || fn == nil {
			deliver(lyricsProviderResult{err: errStopped})
			return
		}
		trackArg := pl.fromGo(track)
		bili := track.RecordingSource() == media.PluginSource("bilibili", "bilibili")
		queryArg := pl.fromGo(pluginLyricsQuery{
			ParsedTitle: bili,
			Title:       q.Title, Artist: q.Artist, Album: q.Album,
			DurationMs: q.Duration.Milliseconds(), VideoID: q.VideoID,
		})
		var ranked, plain bool
		if bili {
			obj := queryArg.(*sobek.Object)
			if err := obj.Set("rankSongs", func(v sobek.Value) sobek.Value {
				var songs []media.Track
				pl.toGo(v, &songs)
				var indexes []int
				indexes, plain = lyricssources.RankVideoLyrics(track, q, songs)
				ranked = true
				return pl.fromGo(append([]int{}, indexes...))
			}); err != nil {
				deliver(lyricsProviderResult{err: err})
				return
			}
		}
		finish := func(value sobek.Value) {
			l, err := pl.lyricsResult(value)
			if err == nil && bili && !ranked && !l.Matched() {
				// A cached ID may skip rankSongs and carry no duration.
				plain = lyricssources.IsTaggedClip(track, q)
			}
			if err == nil && plain {
				if l.Instrumental {
					err = lyrics.ErrNotFound
				} else if l.Synced {
					l = l.Untimed()
					l.Note = lyricssources.VideoNote
				}
			}
			deliver(lyricsProviderResult{lyrics: l, err: err})
		}
		var v sobek.Value
		var err error
		pl.withSourceCall(owner, func() { v, err = fn(sobek.Undefined(), trackArg, queryArg) })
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
					finish(call.Argument(0))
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
		finish(v)
	}) {
		return lyrics.Lyrics{}, errStopped
	}
	select {
	case r := <-ch:
		if cause := context.Cause(pl.ctx); cause != nil {
			return lyrics.Lyrics{}, cause
		}
		return r.lyrics, r.err
	case <-ctx.Done():
		return lyrics.Lyrics{}, ctx.Err()
	case <-pl.ctx.Done():
		return lyrics.Lyrics{}, context.Cause(pl.ctx)
	}
}

// lyricsResult turns a provider's answer into lyrics: null or undefined
// means the source has no lyrics of the track.
func (pl *plugin) lyricsResult(v sobek.Value) (lyrics.Lyrics, error) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return lyrics.Lyrics{}, lyrics.ErrNotFound
	}
	s, err := pl.resultJSON(v)
	if err == errResultLimit {
		return lyrics.Lyrics{}, err
	}
	if err != nil {
		return lyrics.Lyrics{}, fmt.Errorf("%w: the lyrics provider returned an unusable value", lyrics.ErrUnavailable)
	}
	return pl.lyricsFromJSON(s)
}

// lyricsFromJSON turns the JSON of a source's lyrics callback into lyrics.
func (pl *plugin) lyricsFromJSON(text string) (lyrics.Lyrics, error) {
	if text == "" || text == "null" {
		return lyrics.Lyrics{}, lyrics.ErrNotFound
	}
	var l lyrics.Lyrics
	if err := json.Unmarshal([]byte(text), &l); err != nil {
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
			case "RESOURCE_LIMIT", "RESPONSE_TOO_LARGE":
				return &SourceError{code.String(), lyrics.ErrUnavailable}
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
