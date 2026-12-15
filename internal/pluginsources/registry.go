// Package pluginsources is the main program's bridge for music sources that
// plugins register at runtime. It holds the source's callbacks, validates
// what the plugin returns, and keeps the temporary audio address of a track
// that was prepared for playback in memory only. It never accepts a local
// file, a URL with credentials, or a host outside the source's declaration.
package pluginsources

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	maxSearchTracks = 50
	maxHosts        = 16
	heldLifetime    = 30 * time.Minute
	maxHeld         = 256
)

var (
	// ErrDisabled is returned for a track of a source whose plugin is no
	// longer loaded.
	ErrDisabled = errors.New("plugin source is disabled or not loaded")
	// ErrBadAudio is returned when a source resolves an address the main
	// program won't fetch as audio.
	ErrBadAudio = errors.New("plugin source returned an unsafe audio address")
)

// Audio is what a source resolves a track to. The address is temporary and
// is kept only in memory by the main program, never logged or saved.
type Audio struct {
	URL      string `json:"url"`
	MimeType string `json:"mimeType"`
}

// SearchFunc searches a source. Track IDs it returns are source-local ids;
// the bridge namespaces and validates the tracks.
type SearchFunc func(ctx context.Context, query string) ([]media.Track, error)

// ResolveFunc resolves one canonical track to its temporary audio address.
type ResolveFunc func(ctx context.Context, track media.Track) (Audio, error)

// Entry is a registered source.
type Entry struct {
	Source  media.Source
	Plugin  string
	ID      string
	Name    string
	Hosts   []string
	search  SearchFunc
	resolve ResolveFunc
}

// Held is a prepared audio address for the engine, under an opaque token
// that the stream scheme opens.
type Held struct {
	Source media.Source
	Track  media.Track
	Audio  Audio
	until  time.Time
}

// Registry holds the loaded plugin sources and the prepared audio handles.
type Registry struct {
	mu       sync.RWMutex
	bySource map[media.Source]*Entry
	held     map[string]*Held
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{bySource: map[media.Source]*Entry{}, held: map[string]*Held{}}
}

// Register adds a source of a plugin. The plugin must be allowed by its
// manifest's permissions by the caller; this validates the source's own
// name, host declaration and that it does not shadow a built-in source.
func (r *Registry) Register(plugin, pluginName, id, name string, hosts []string, search SearchFunc, resolve ResolveFunc) (func(), error) {
	if search == nil || resolve == nil {
		return nil, errors.New("a source needs search and resolve functions")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return nil, errors.New("a source needs a name of 1 to 120 characters")
	}
	normalizedHosts, err := validateHosts(hosts)
	if err != nil {
		return nil, err
	}
	source := media.PluginSource(plugin, id)
	entry := &Entry{Source: source, Plugin: plugin, ID: id, Name: name, Hosts: normalizedHosts, search: search, resolve: resolve}
	r.mu.Lock()
	if _, exists := r.bySource[source]; exists {
		r.mu.Unlock()
		return nil, fmt.Errorf("source %q is already registered", id)
	}
	unregisterMedia, err := media.RegisterPluginSource(plugin, id, name)
	if err != nil {
		r.mu.Unlock()
		return nil, err
	}
	r.bySource[source] = entry
	r.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			if r.bySource[source] == entry {
				delete(r.bySource, source)
			}
			for token, held := range r.held {
				if held.Source == source {
					delete(r.held, token)
				}
			}
			r.mu.Unlock()
			unregisterMedia()
		})
	}, nil
}

// Get returns a registered source.
func (r *Registry) Get(source media.Source) (Entry, bool) {
	r.mu.RLock()
	entry, ok := r.bySource[source]
	r.mu.RUnlock()
	if !ok {
		return Entry{}, false
	}
	return publicEntry(entry), true
}

// List returns the registered sources in sorted order of their IDs.
func (r *Registry) List() []Entry {
	r.mu.RLock()
	out := make([]Entry, 0, len(r.bySource))
	for _, entry := range r.bySource {
		out = append(out, publicEntry(entry))
	}
	r.mu.RUnlock()
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && string(out[j].Source) < string(out[j-1].Source); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func publicEntry(entry *Entry) Entry {
	return Entry{Source: entry.Source, Plugin: entry.Plugin, ID: entry.ID, Name: entry.Name, Hosts: append([]string(nil), entry.Hosts...)}
}

// Has reports whether a source is currently registered.
func (r *Registry) Has(source media.Source) bool {
	r.mu.RLock()
	_, ok := r.bySource[source]
	r.mu.RUnlock()
	return ok
}

// Search queries a registered source and sanitizes what it returns. A blank
// query returns no results and asks the plugin nothing.
func (r *Registry) Search(ctx context.Context, source media.Source, query string) ([]media.Track, error) {
	query = strings.TrimSpace(query)
	out := []media.Track{}
	if query == "" {
		return out, nil
	}
	if len(query) > 200 {
		query = query[:200]
	}
	r.mu.RLock()
	entry, ok := r.bySource[source]
	r.mu.RUnlock()
	if !ok {
		return out, ErrDisabled
	}
	tracks, err := entry.search(ctx, query)
	if err != nil {
		return out, err
	}
	for _, track := range tracks {
		if clean, ok := sanitizeTrack(entry, track); ok {
			out = append(out, clean)
			if len(out) == maxSearchTracks {
				break
			}
		}
	}
	return out, nil
}

// Resolve asks the source of track for its audio, verifies the track and
// the returned address, and returns it without keeping it.
func (r *Registry) Resolve(ctx context.Context, track media.Track) (Audio, error) {
	source, _, err := media.ParseID(track.ID)
	if err != nil {
		return Audio{}, media.ErrBadID
	}
	if track.Source != "" && track.Source != source {
		return Audio{}, media.ErrBadID
	}
	r.mu.RLock()
	entry, ok := r.bySource[source]
	r.mu.RUnlock()
	if !ok {
		return Audio{}, ErrDisabled
	}
	audio, err := entry.resolve(ctx, track)
	if err != nil {
		return Audio{}, err
	}
	rawURL, err := ValidateAudioURL(audio.URL, entry.Hosts)
	if err != nil {
		return Audio{}, fmt.Errorf("%w: %v", ErrBadAudio, err)
	}
	mimeType, err := validateAudioMime(audio.MimeType)
	if err != nil {
		return Audio{}, fmt.Errorf("%w: %v", ErrBadAudio, err)
	}
	return Audio{URL: rawURL, MimeType: mimeType}, nil
}

// Hold keeps a prepared, verified audio address under a fresh opaque token
// for the engine to open. The address is not persisted and is dropped when
// the source is unregistered.
func (r *Registry) Hold(track media.Track, audio Audio) (string, error) {
	source, _, err := media.ParseID(track.ID)
	if err != nil {
		return "", media.ErrBadID
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.bySource[source]; !ok {
		return "", ErrDisabled
	}
	now := time.Now()
	for token, h := range r.held {
		if now.After(h.until) {
			delete(r.held, token)
		}
	}
	for len(r.held) >= maxHeld {
		var oldest string
		var at time.Time
		for token, h := range r.held {
			if oldest == "" || h.until.Before(at) {
				oldest, at = token, h.until
			}
		}
		delete(r.held, oldest)
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b[:])
	r.held[token] = &Held{Source: source, Track: track, Audio: audio, until: now.Add(heldLifetime)}
	return token, nil
}

// Held returns the prepared audio of token while its source remains loaded.
func (r *Registry) Held(token string) (Held, bool) {
	r.mu.RLock()
	h, ok := r.held[token]
	if !ok {
		r.mu.RUnlock()
		return Held{}, false
	}
	_, loaded := r.bySource[h.Source]
	value := Held{Source: h.Source, Track: h.Track, Audio: h.Audio}
	r.mu.RUnlock()
	if !loaded || time.Now().After(h.until) {
		return Held{}, false
	}
	return value, true
}

// Drop removes a prepared handle.
func (r *Registry) Drop(token string) {
	r.mu.Lock()
	delete(r.held, token)
	r.mu.Unlock()
}

func sanitizeTrack(entry *Entry, track media.Track) (media.Track, bool) {
	source, native, err := media.ParseID(track.ID)
	if err != nil || source != entry.Source || !media.ValidPluginNative(native) {
		return media.Track{}, false
	}
	title := strings.TrimSpace(track.Title)
	if title == "" || len(title) > 512 {
		return media.Track{}, false
	}
	out := media.Track{
		ID:         media.PluginSourceID(entry.Plugin, entry.ID, native),
		Source:     entry.Source,
		Title:      title,
		Artists:    make([]media.Ref, 0, min(len(track.Artists), 32)),
		DurationMs: max(0, track.DurationMs),
		Artwork:    make([]media.Image, 0, min(len(track.Artwork), 8)),
	}
	for _, artist := range track.Artists {
		name := strings.TrimSpace(artist.Name)
		if name == "" || len(name) > 256 {
			continue
		}
		out.Artists = append(out.Artists, media.Ref{Name: name})
		if len(out.Artists) == 32 {
			break
		}
	}
	if track.Album != nil {
		if name := strings.TrimSpace(track.Album.Name); name != "" && len(name) <= 512 {
			out.Album = &media.Ref{Name: name}
		}
	}
	for _, picture := range track.Artwork {
		raw, err := ValidateAudioURL(picture.URL, entry.Hosts)
		if err != nil {
			continue
		}
		width := picture.Width
		height := picture.Height
		if width < 0 {
			width = 0
		}
		if height < 0 {
			height = 0
		}
		out.Artwork = append(out.Artwork, media.Image{URL: raw, Width: width, Height: height})
		if len(out.Artwork) == 8 {
			break
		}
	}
	if track.URL != "" {
		if raw, err := ValidateAudioURL(track.URL, entry.Hosts); err == nil {
			out.URL = raw
		}
	}
	return out, true
}

var hostLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// validateHosts checks an allowlist of https host names and wildcards.
func validateHosts(hosts []string) ([]string, error) {
	if len(hosts) == 0 {
		return nil, errors.New("a source must declare the hosts it returns audio and artwork from")
	}
	seen := map[string]bool{}
	out := make([]string, 0, min(len(hosts), maxHosts))
	for _, raw := range hosts {
		pattern := strings.ToLower(strings.TrimSpace(raw))
		if pattern == "" || len(pattern) > 253 || strings.ContainsAny(pattern, "*/:?#@ ") {
			if strings.HasPrefix(pattern, "*.") && !strings.ContainsAny(pattern[2:], "*/:?#@ ") {
				// handled below
			} else {
				return nil, fmt.Errorf("host %q is not a host name or *.domain", raw)
			}
		}
		domain := pattern
		if wildcard := strings.HasPrefix(pattern, "*."); wildcard {
			domain = pattern[2:]
			if domain == "" || strings.Contains(domain, "*") {
				return nil, fmt.Errorf("host %q is not a *.domain wildcard", raw)
			}
		}
		if !validPublicHostname(domain) {
			return nil, fmt.Errorf("host %q is not a public host name", raw)
		}
		if !seen[pattern] {
			seen[pattern] = true
			out = append(out, pattern)
		}
		if len(out) == maxHosts {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("a source must declare at least one host")
	}
	return out, nil
}

func validPublicHostname(host string) bool {
	if host == "" || len(host) > 253 || strings.HasSuffix(host, ".") || strings.Contains(host, ":") || net.ParseIP(host) != nil {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".home.arpa") || strings.HasSuffix(host, ".lan") {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !hostLabelRe.MatchString(label) {
			return false
		}
	}
	return true
}

func hostAllowed(host string, patterns []string) bool {
	for _, pattern := range patterns {
		if pattern == host {
			return true
		}
		if domain, ok := strings.CutPrefix(pattern, "*."); ok && strings.HasSuffix(host, "."+domain) && host != domain {
			return true
		}
	}
	return false
}

// ValidateAudioURL accepts only an https address on a declared public host,
// without credentials, a custom port, a fragment or a climbing path. It is
// used both for audio and for artwork and track links, so a plugin cannot
// point the main program or the interface at local files or carry secrets.
func ValidateAudioURL(raw string, hosts []string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 4096 {
		return "", errors.New("address is empty or too long")
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("address has a control character")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" {
		return "", errors.New("address is not a URL")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", errors.New("address must use https")
	}
	u.Scheme = "https"
	if u.User != nil {
		return "", errors.New("address must not carry credentials")
	}
	if u.Port() != "" || strings.Contains(u.Host, ":") {
		return "", errors.New("address must not use a custom port")
	}
	if u.Fragment != "" {
		return "", errors.New("address must not have a fragment")
	}
	host := strings.ToLower(u.Hostname())
	if !validPublicHostname(host) || !hostAllowed(host, hosts) {
		return "", fmt.Errorf("host %q is not one this source declared", host)
	}
	u.Host = host
	if !strings.HasPrefix(u.Path, "/") || strings.Contains(u.Path, "..") || strings.Contains(strings.ToLower(u.EscapedPath()), "%2e%2e") {
		return "", errors.New("address path is not safe")
	}
	return u.String(), nil
}

var audioMimeTypes = map[string]bool{
	"audio/mpeg": true, "audio/mp3": true, "audio/mp4": true, "audio/aac": true,
	"audio/flac": true, "audio/ogg": true, "audio/opus": true, "audio/wav": true,
	"audio/x-wav": true, "audio/webm": true,
}

func validateAudioMime(raw string) (string, error) {
	base, _, err := mime.ParseMediaType(strings.TrimSpace(raw))
	if err != nil {
		return "", errors.New("audio MIME type is missing or invalid")
	}
	base = strings.ToLower(base)
	if !audioMimeTypes[base] {
		return "", fmt.Errorf("MIME type %q is not an audio type Mixyun plays", base)
	}
	return base, nil
}
