package plugins

// The plugin side of the main program's music-source bridge. A plugin
// declares a source's id, name and allowed hosts, and supplies search and
// resolve callbacks. The main program owns the source's track IDs, checks
// permissions, validates results and hosts, and streams the audio through
// its own range-capable opener, so plugin code never hands the engine an
// arbitrary URL.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/lyrics"
)

const sourceCallTimeout = 30 * time.Second

// sourceContextTracker carries the active source callback across promise
// reactions. Sofbek captures Grab's value when a promise reaction is added
// (an await) and calls Resumed with it before the reaction runs, so an
// async function that awaits a fetch keeps its owner on every continuation.
type sourceContextTracker struct{ pl *plugin }

func (t *sourceContextTracker) Grab() interface{} { return t.pl.currentSourceCall }

func (t *sourceContextTracker) Resumed(context interface{}) {
	if call, ok := context.(*sourceCall); ok {
		t.pl.currentSourceCall = call
	} else {
		t.pl.currentSourceCall = nil
	}
}

func (t *sourceContextTracker) Exited() { t.pl.currentSourceCall = nil }

// sourceCall is one running source callback of a plugin. The fetches it
// starts register their cancel function here, so canceling the caller (a
// new search, leaving the page or closing the window) cancels the request
// instead of letting it run on in the background.
type sourceCall struct {
	mu          sync.Mutex
	canceled    bool
	settled     bool
	outstanding int
	cancels     map[*cancelEntry]struct{}
}

// cancelEntry ties one fetch to the source callback that started it.
type cancelEntry struct {
	call   *sourceCall
	cancel context.CancelFunc
}

func (c *sourceCall) addCancel(cancel context.CancelFunc) *cancelEntry {
	c.mu.Lock()
	if c.canceled {
		c.mu.Unlock()
		cancel()
		return nil
	}
	if c.cancels == nil {
		c.cancels = map[*cancelEntry]struct{}{}
	}
	entry := &cancelEntry{call: c, cancel: cancel}
	c.cancels[entry] = struct{}{}
	c.outstanding++
	c.mu.Unlock()
	return entry
}

func (e *cancelEntry) release() {
	if e == nil {
		return
	}
	c := e.call
	c.mu.Lock()
	if _, ok := c.cancels[e]; ok {
		delete(c.cancels, e)
		c.outstanding--
	}
	c.mu.Unlock()
}

func (c *sourceCall) cancelAll() {
	c.mu.Lock()
	c.canceled, c.settled = true, true
	entries := make([]*cancelEntry, 0, len(c.cancels))
	for entry := range c.cancels {
		entries = append(entries, entry)
	}
	clear(c.cancels)
	c.outstanding = 0
	c.mu.Unlock()
	for _, entry := range entries {
		entry.cancel()
	}
}

func (c *sourceCall) settle() {
	c.mu.Lock()
	c.settled = true
	c.mu.Unlock()
}

// done tells whether a callback is both finished and has no fetch of its
// own still running: it stays registered until then so its fetches can be
// canceled by the caller.
func (c *sourceCall) done() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settled && c.outstanding == 0
}

// inSourceCallback reports whether the JavaScript running on the loop now
// belongs to a plugin source callback, including after an await.
func (pl *plugin) inSourceCallback() bool {
	return pl.currentSourceCall != nil
}

// withSourceCall marks the JavaScript run on the loop as belonging to call,
// so a fetch it starts, even from a promise continuation, is tied to it.
func (pl *plugin) withSourceCall(call *sourceCall, run func()) {
	previous := pl.currentSourceCall
	pl.currentSourceCall = call
	run()
	pl.currentSourceCall = previous
}

// trimSourceCall drops a callback that settled and whose fetches are done.
// It runs on the loop, which owns the list.
func (pl *plugin) trimSourceCall(call *sourceCall) {
	if call.done() {
		pl.removeSourceCall(call)
	}
}

func (pl *plugin) pushSourceCall(call *sourceCall) {
	pl.sourceCalls = append(pl.sourceCalls, call)
}

func (pl *plugin) removeSourceCall(call *sourceCall) {
	for i, c := range pl.sourceCalls {
		if c == call {
			pl.sourceCalls = append(pl.sourceCalls[:i], pl.sourceCalls[i+1:]...)
			return
		}
	}
}

func (pl *plugin) hasPermission(permission string) bool {
	return pl.permissions != nil && pl.permissions[permission]
}

// requirePermission panics with a TypeError for the plugin's JavaScript when
// its manifest did not declare permission.
func (pl *plugin) requirePermission(permission string) {
	if !pl.hasPermission(permission) {
		panic(pl.vm.NewTypeError(fmt.Sprintf("this plugin did not declare the %q permission", permission)))
	}
}

func (pl *plugin) registerProvider(id string, fn jsFunc) (func(), error) {
	pl.sourcesMu.Lock()
	defer pl.sourcesMu.Unlock()
	if pl.ctx.Err() != nil || pl.stopping {
		return nil, errStopped
	}
	remove, err := pl.h.env.PluginSources().RegisterProvider(id, func(ctx context.Context, method string, input any) (_ json.RawMessage, err error) {
		defer pl.measure("provider")(&err)
		out, err := pl.callJSON(ctx, fn, method, input)
		return json.RawMessage(out), err
	})
	if err == nil {
		pl.sourceRemovers = append(pl.sourceRemovers, remove)
	}
	return remove, err
}

// closeSources unregisters everything the plugin registered. It is
// idempotent and may be called off the plugin's loop.
func (pl *plugin) closeSources() {
	pl.sourcesMu.Lock()
	removers := pl.sourceRemovers
	pl.sourceRemovers = nil
	pl.sourcesMu.Unlock()
	for i := len(removers) - 1; i >= 0; i-- {
		removers[i]()
	}
}

func (pl *plugin) registerSource(id, name string, hosts []string, opts pluginsources.Options, searchFn, resolveFn, lyricsFn, albumFn, artistFn, playlistFn, radioFn, suggestionsFn jsFunc) (func(), error) {
	if pl.stopping {
		return nil, errStopped
	}
	if !nameRe.MatchString(id) {
		return nil, fmt.Errorf("source %q is not lowercase letters, digits and dashes", id)
	}
	if !pl.hasPermission("network") || !pl.hasPermission("playback") {
		return nil, errors.New("a music source needs the plugin's \"network\" and \"playback\" permissions")
	}
	search := func(ctx context.Context, query, cursor string) (_ pluginsources.SearchPage, err error) {
		defer pl.measure("search")(&err)
		options := map[string]any{"limit": pluginsources.MaxSearchTracks}
		if cursor != "" {
			options["cursor"] = cursor
		}
		out, err := pl.callJSON(ctx, searchFn, query, options)
		if err != nil {
			return pluginsources.SearchPage{}, err
		}
		var page pluginsources.SearchPage
		if err := json.Unmarshal([]byte(out), &page.Tracks); err != nil {
			if err := json.Unmarshal([]byte(out), &page); err != nil {
				return pluginsources.SearchPage{}, fmt.Errorf("invalid source search results: %w", err)
			}
		}
		if len(page.NextCursor) > 512 || strings.ContainsAny(page.NextCursor, "\x00\r\n") {
			return pluginsources.SearchPage{}, errors.New("invalid search cursor")
		}
		return page, nil
	}
	resolve := func(ctx context.Context, track media.Track) (_ pluginsources.Audio, err error) {
		defer pl.measure("resolve")(&err)
		out, err := pl.callJSON(ctx, resolveFn, track, map[string]string{"quality": pluginsources.Quality(ctx)})
		if err != nil {
			return pluginsources.Audio{}, err
		}
		var raw struct {
			URL           string            `json:"url"`
			QualityReport json.RawMessage   `json:"qualityReport"`
			MimeType      string            `json:"mimeType"`
			Mime          string            `json:"mime"`
			Headers       map[string]string `json:"headers"`
			TrackID       string            `json:"trackId"`
			Title         string            `json:"title"`
			DurationMs    int64             `json:"durationMs"`
		}
		if err := json.Unmarshal([]byte(out), &raw); err != nil {
			return pluginsources.Audio{}, errors.New("the source's resolve returned no {url, mimeType}")
		}
		if raw.MimeType == "" {
			raw.MimeType = raw.Mime
		}
		// Optional diagnostics must never make otherwise valid audio unplayable.
		var report pluginsources.QualityReport
		if len(raw.QualityReport) > 0 && json.Unmarshal(raw.QualityReport, &report) != nil {
			report = pluginsources.QualityReport{}
		}
		return pluginsources.Audio{URL: raw.URL, MimeType: raw.MimeType, Headers: raw.Headers, Quality: report,
			TrackID: raw.TrackID, Title: raw.Title, DurationMs: raw.DurationMs}, nil
	}
	if lyricsFn != nil {
		opts.Lyrics = func(ctx context.Context, track media.Track) (_ lyrics.Lyrics, err error) {
			defer pl.measure("lyrics")(&err)
			out, err := pl.callJSON(ctx, lyricsFn, track)
			if err != nil {
				return lyrics.Lyrics{}, err
			}
			return pl.lyricsFromJSON(out)
		}
	}
	if albumFn != nil {
		opts.Album = func(ctx context.Context, id string) (_ media.Album, err error) {
			defer pl.measure("album")(&err)
			out, err := pl.callJSON(ctx, albumFn, id)
			if err != nil {
				return media.Album{}, err
			}
			var album media.Album
			if err := json.Unmarshal([]byte(out), &album); err != nil {
				return media.Album{}, errors.New("the source's album returned no album")
			}
			return album, nil
		}
	}
	if artistFn != nil {
		opts.Artist = func(ctx context.Context, id string) (_ media.Artist, err error) {
			defer pl.measure("artist")(&err)
			out, err := pl.callJSON(ctx, artistFn, id)
			if err != nil {
				return media.Artist{}, err
			}
			var artist media.Artist
			if err := json.Unmarshal([]byte(out), &artist); err != nil {
				return media.Artist{}, errors.New("the source's artist returned no artist")
			}
			return artist, nil
		}
	}
	if playlistFn != nil {
		opts.Playlist = func(ctx context.Context, id string) (_ media.Playlist, err error) {
			defer pl.measure("playlist")(&err)
			out, err := pl.callJSON(ctx, playlistFn, id)
			if err != nil {
				return media.Playlist{}, err
			}
			var playlist media.Playlist
			if err := json.Unmarshal([]byte(out), &playlist); err != nil {
				return media.Playlist{}, errors.New("the source's playlist returned no playlist")
			}
			return playlist, nil
		}
	}
	if radioFn != nil {
		opts.Radio = func(ctx context.Context, track media.Track) (_ []media.Track, err error) {
			defer pl.measure("radio")(&err)
			out, err := pl.callJSON(ctx, radioFn, track)
			if err != nil {
				return nil, err
			}
			return decodeTracks("radio", out)
		}
	}
	if suggestionsFn != nil {
		opts.Suggestions = func(ctx context.Context, query string) (_ media.Suggestions, err error) {
			defer pl.measure("suggestions")(&err)
			out, err := pl.callJSON(ctx, suggestionsFn, query)
			if err != nil {
				return media.Suggestions{}, err
			}
			return decodeSuggestions(out)
		}
	}
	pl.sourcesMu.Lock()
	if pl.ctx.Err() != nil {
		pl.sourcesMu.Unlock()
		return nil, errStopped
	}
	remove, err := pl.h.env.PluginSources().RegisterCatalog(pl.id, pl.name, id, name, hosts, search, resolve, opts)
	if err == nil {
		pl.sourceRemovers = append(pl.sourceRemovers, remove)
	}
	pl.sourcesMu.Unlock()
	if err != nil {
		return nil, err
	}
	pl.h.changed()
	return func() {
		remove()
		pl.h.changed()
	}, nil
}

func sourceJSON[T any](pl *plugin, ctx context.Context, fn jsFunc, args ...any) (T, error) {
	var value T
	out, err := pl.callJSON(ctx, fn, args...)
	if err == nil {
		err = json.Unmarshal([]byte(out), &value)
	}
	return value, err
}

func decodeTracks(what, out string) ([]media.Track, error) {
	var tracks []media.Track
	if err := json.Unmarshal([]byte(out), &tracks); err != nil {
		var wrapped struct {
			Tracks []media.Track `json:"tracks"`
		}
		if err2 := json.Unmarshal([]byte(out), &wrapped); err2 != nil {
			return nil, fmt.Errorf("the source's %s returned neither tracks nor {tracks}: %v", what, err)
		}
		tracks = wrapped.Tracks
	}
	return tracks, nil
}

func decodeSuggestions(out string) (media.Suggestions, error) {
	trimmed := strings.TrimSpace(out)
	if strings.HasPrefix(trimmed, "[") {
		tracks, err := decodeTracks("suggestions", out)
		if err != nil {
			return media.Suggestions{}, err
		}
		return tracksToSuggestions(tracks), nil
	}
	var raw struct {
		Searches []string      `json:"searches"`
		Tracks   []media.Track `json:"tracks"`
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return media.Suggestions{}, errors.New("the source's suggestions returned neither tracks nor {searches, tracks}")
	}
	return tracksToSuggestions(raw.Tracks, raw.Searches...), nil
}

func tracksToSuggestions(tracks []media.Track, searches ...string) media.Suggestions {
	out := media.Suggestions{Searches: searches}
	for i := range tracks {
		t := tracks[i]
		out.Items = append(out.Items, media.Item{Kind: media.ItemTrack, Track: &t})
	}
	return out
}

// callJSON calls a plugin callback on its loop with args converted from Go,
// waits for its value or promise, and returns the value's JSON. The caller
// must not hold the loop while waiting: a callback's fetch posts its result
// back to the same loop.
func (pl *plugin) callJSON(ctx context.Context, fn jsFunc, args ...any) (string, error) {
	type outcome struct {
		text string
		err  error
	}
	ch := make(chan outcome, 1)
	send := func(o outcome) {
		select {
		case ch <- o:
		default:
		}
	}
	call := &sourceCall{}
	posted := pl.loop.post(func() {
		if pl.stopping || pl.ctx.Err() != nil {
			send(outcome{err: errStopped})
			return
		}
		if err := ctx.Err(); err != nil {
			send(outcome{err: err})
			return
		}
		// The source deadline can expire in the queue even when ctx is live.
		if call.done() {
			return
		}
		pl.pushSourceCall(call)
		finished := false
		finish := func(out outcome) {
			if !finished {
				finished = true
				call.settle()
				pl.trimSourceCall(call)
			}
			send(out)
		}
		values := make([]sobek.Value, len(args))
		for i, arg := range args {
			if arg == nil {
				values[i] = sobek.Undefined()
			} else {
				values[i] = pl.fromGo(arg)
			}
		}
		var result sobek.Value
		var err error
		pl.withSourceCall(call, func() { result, err = fn(sobek.Undefined(), values...) })
		if err != nil {
			finish(outcome{err: pl.sourceException(err)})
			return
		}
		serialize := func(v sobek.Value) {
			if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
				finish(outcome{text: "null"})
				return
			}
			out, err := pl.stringify(sobek.Undefined(), v)
			if err != nil {
				finish(outcome{err: pl.sourceException(err)})
				return
			}
			if out == nil || sobek.IsUndefined(out) {
				finish(outcome{text: "null"})
				return
			}
			finish(outcome{text: out.String()})
		}
		if _, ok := result.Export().(*sobek.Promise); !ok {
			serialize(result)
			return
		}
		obj := result.ToObject(pl.vm)
		then, ok := sobek.AssertFunction(obj.Get("then"))
		if !ok {
			finish(outcome{err: errors.New("the source returned a value that is not a promise")})
			return
		}
		fulfilled := pl.vm.ToValue(func(v sobek.FunctionCall) sobek.Value {
			pl.withSourceCall(call, func() { serialize(v.Argument(0)) })
			return sobek.Undefined()
		})
		rejected := pl.vm.ToValue(func(v sobek.FunctionCall) sobek.Value {
			pl.withSourceCall(call, func() { finish(outcome{err: pl.sourceRejection(v.Argument(0))}) })
			return sobek.Undefined()
		})
		if _, err := then(result, fulfilled, rejected); err != nil {
			finish(outcome{err: pl.sourceException(err)})
		}
	})
	if !posted {
		return "", errStopped
	}
	drop := func() {
		call.cancelAll()
		pl.loop.post(func() { pl.trimSourceCall(call) })
	}
	timer := time.NewTimer(sourceCallTimeout)
	defer timer.Stop()
	select {
	case out := <-ch:
		if cause := context.Cause(pl.ctx); cause != nil {
			return "", cause
		}
		if out.err != nil {
			return "", out.err
		}
		return out.text, nil
	case <-ctx.Done():
		drop()
		return "", ctx.Err()
	case <-pl.ctx.Done():
		drop()
		return "", context.Cause(pl.ctx)
	case <-timer.C:
		drop()
		return "", &SourceError{"TIMEOUT", context.DeadlineExceeded}
	}
}
