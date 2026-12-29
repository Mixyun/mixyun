package plugins

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/lyrics"
)

// SourceError preserves the original cause for callers. Only Code may be
// included in diagnostics: the original message can contain private URLs.
type SourceError struct {
	Code  string
	cause error
}

func (e *SourceError) Error() string { return e.cause.Error() }
func (e *SourceError) Unwrap() error { return e.cause }

func transportCode(err error) string {
	var network net.Error
	if errors.Is(err, context.DeadlineExceeded) {
		return "TIMEOUT"
	}
	if errors.As(err, &network) {
		if network.Timeout() {
			return "TIMEOUT"
		}
		return "NETWORK_ERROR"
	}
	return ""
}

func sourceCode(s string) string {
	switch s {
	case "AUTH_REQUIRED", "AUTH_EXPIRED", "NETWORK_ERROR", "TIMEOUT", "RATE_LIMITED", "NOT_FOUND", "UNAVAILABLE", "PERMISSION_DENIED", "UNSUPPORTED", "INVALID_RESPONSE", "RESOURCE_LIMIT", "RESPONSE_TOO_LARGE":
		return s
	}
	return "PLUGIN_ERROR"
}

// Inspect thrown errors and rejected promises on the owning loop. Reading
// a property or formatting an arbitrary JS value can itself throw.
func (pl *plugin) sourceRejection(v sobek.Value) error {
	code := "PLUGIN_ERROR"
	cause := errors.New("plugin source call failed")
	if exc := pl.vm.Try(func() {
		if obj, ok := v.(*sobek.Object); ok {
			if text, ok := obj.Get("code").(sobek.String); ok && text.Length() <= 32 {
				code = sourceCode(text.String())
			}
			if msg, ok := obj.Get("message").(sobek.String); ok && msg.Length() <= 4096 {
				cause = errors.New(msg.String())
				return
			}
		}
		if msg, ok := v.(sobek.String); ok && msg.Length() <= 4096 {
			cause = errors.New(msg.String())
		}
	}); exc != nil {
		code = "PLUGIN_ERROR"
	}
	return &SourceError{code, cause}
}

func (pl *plugin) sourceException(err error) error {
	var exc *sobek.Exception
	if errors.As(err, &exc) {
		return pl.sourceRejection(exc.Value())
	}
	return &SourceError{"PLUGIN_ERROR", err}
}

// CapabilityStats contains only host-defined names, counters and timing.
// LastCode clears on success. Canceled requests don't affect health.
type CapabilityStats struct {
	Name                     string
	Calls, Failures, Pending int
	Total                    time.Duration
	LastCode                 string
}

type callStats struct {
	mu     sync.Mutex
	byName map[string]*CapabilityStats
}

// measure runs from dispatch through the registry’s final validation. A pending
// promise doesn't hold the lock. Each instance owns its own bounded map.
func (pl *plugin) measure(name string) func(*error) {
	stats := &pl.stats
	stats.mu.Lock()
	if stats.byName == nil {
		stats.byName = make(map[string]*CapabilityStats)
	}
	row := stats.byName[name]
	if row == nil {
		row = &CapabilityStats{Name: name}
		stats.byName[name] = row
	}
	row.Pending++
	stats.mu.Unlock()
	start := time.Now()
	return func(result *error) {
		elapsed := time.Since(start)
		err := *result
		canceled := errors.Is(err, context.Canceled) || errors.Is(err, pluginsources.ErrAccountChanged) || errors.Is(err, pluginsources.ErrProviderMissing) || errors.Is(err, pluginsources.ErrLikeConsent) ||
			errors.Is(err, lyricssources.ErrNotAsked) || pl.ctx.Err() != nil
		code := ""
		if !canceled && err != nil && !errors.Is(err, lyrics.ErrNotFound) && !errors.Is(err, lyrics.ErrNotFoundYet) {
			var source *SourceError
			transport := transportCode(err)
			switch {
			case errors.As(err, &source):
				code = sourceCode(source.Code)
			case limitCode(err) != "":
				code = limitCode(err)
			case transport != "":
				code = transport
			case errors.Is(err, lyrics.ErrUnavailable):
				code = "UNAVAILABLE"
			default:
				code = "INVALID_RESPONSE"
			}
			if source == nil {
				*result = &SourceError{code, err}
			}
		}
		stats.mu.Lock()
		defer stats.mu.Unlock()
		row.Pending--
		if canceled {
			return
		}
		row.Calls++
		row.Total += elapsed
		row.LastCode = code
		if code != "" {
			row.Failures++
		}
	}
}

// SourceCapabilities lists the effective operations before any are invoked.
type SourceCapabilities struct {
	ID         string
	Operations []string
}

// Diagnostics is an on-demand snapshot. No per-request history or
// plugin-supplied messages are retained in it.
type Diagnostics struct {
	Sources      []SourceCapabilities
	State        string
	Uptime       time.Duration
	Queued       int
	Capabilities []CapabilityStats
}

func (h *Host) Diagnostics(id string) Diagnostics {
	d := Diagnostics{State: "stopped"}
	if h == nil {
		return d
	}
	h.mu.Lock()
	pl := h.running[id]
	if _, failed := h.failures[id]; failed && pl == nil {
		d.State = "failed"
	}
	h.mu.Unlock()
	if pl == nil {
		return d
	}
	for _, e := range h.env.PluginSources().List() {
		if e.Plugin == id {
			d.Sources = append(d.Sources, SourceCapabilities{ID: e.ID, Operations: e.Capabilities()})
		}
	}
	d.Uptime = time.Since(pl.start)
	select {
	case <-pl.ready:
		d.State = "running"
	default:
		d.State = "starting"
	}
	pl.loop.mu.Lock()
	d.Queued = len(pl.loop.jobs)
	pl.loop.mu.Unlock()
	pl.stats.mu.Lock()
	for _, row := range pl.stats.byName {
		d.Capabilities = append(d.Capabilities, *row)
	}
	pl.stats.mu.Unlock()
	slices.SortFunc(d.Capabilities, func(a, b CapabilityStats) int { return strings.Compare(a.Name, b.Name) })
	return d
}

// RetryFailed allows the next Sync to retry just this failed version.
// Sync still checks whether it is installed and enabled.
func (h *Host) RetryFailed(id, version string) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	f, ok := h.failures[id]
	if !ok || f.version != version || h.running[id] != nil || h.closed {
		return false
	}
	delete(h.failures, id)
	return true
}
