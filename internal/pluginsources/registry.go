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
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

const (
	// MaxSearchTracks bounds each page supplied by a plugin.
	MaxSearchTracks = 50
	maxCachedTracks = 1024
	maxHosts        = 16
	heldLifetime    = 30 * time.Minute
	maxHeld         = 256
	// maxDurationDrift is how far a resolved audio's reported length may
	// differ from the track's before the bridge treats it as another
	// recording: sources such as Kuwo sign addresses for any id.
	maxDurationDrift = 3000
)

// Stream qualities a source may be asked to resolve.
const (
	QualityBest  = "best"
	QualitySaver = "saver"
)

type qualityKey struct{}

// WithQuality carries the requested stream quality on ctx.
func WithQuality(ctx context.Context, quality string) context.Context {
	return context.WithValue(ctx, qualityKey{}, NormalizeQuality(quality))
}

// Quality returns the requested stream quality on ctx, QualityBest when
// none was set.
func Quality(ctx context.Context) string {
	if q, ok := ctx.Value(qualityKey{}).(string); ok && q != "" {
		return q
	}
	return QualityBest
}

// NormalizeQuality maps any quality to QualityBest or QualitySaver.
func NormalizeQuality(quality string) string {
	if quality == QualitySaver {
		return QualitySaver
	}
	return QualityBest
}

var (
	// ErrDisabled is returned for a track of a source whose plugin is no
	// longer loaded.
	ErrDisabled = errors.New("plugin source is disabled or not loaded")
	// ErrBadAudio is returned when a source resolves an address the main
	// program won't fetch as audio.
	ErrBadAudio = errors.New("plugin source returned an unsafe audio address")
	// ErrMismatch is returned when a source resolves audio that its own
	// identity fields say is another recording than the requested track.
	ErrMismatch = errors.New("plugin source resolved audio for a different recording")
)

// QualityReport describes one resolution. Only the host sets Requested and Metered.
// Decoder measurements are separate from the source's claims.
type QualityReport struct {
	Requested string `json:"-"`
	Metered   bool   `json:"-"`
	Tier      string `json:"tier,omitempty"`
	Kbps      int    `json:"kbps,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

func (q QualityReport) checked(request string, selectable bool) QualityReport {
	q.Requested, q.Metered = "", false
	if selectable {
		q.Requested = NormalizeQuality(request)
	}
	switch q.Tier {
	case "standard", "high", "lossless", "hires":
	default:
		q.Tier = ""
	}
	switch q.Reason {
	case "account", "unavailable", "region":
	default:
		q.Reason = ""
	}
	if q.Kbps < 0 || q.Kbps > 100000 {
		q.Kbps = 0
	}
	return q
}

// Audio is what a source resolves a track to. The address is temporary and
// is kept only in memory by the main program, never logged or saved. The
// optional identity fields let a source state which recording the audio
// is, so the bridge can refuse a mismatched one.
type Audio struct {
	Quality    QualityReport     `json:"-"`
	URL        string            `json:"url"`
	MimeType   string            `json:"mimeType"`
	Headers    map[string]string `json:"headers,omitempty"`
	TrackID    string            `json:"trackId,omitempty"`
	Title      string            `json:"title,omitempty"`
	DurationMs int64             `json:"durationMs,omitempty"`
	// revision binds resolved audio to the account and source that supplied it.
	revision uint64
}

// SearchFunc searches a source. Track IDs it returns are source-local ids;
// the bridge namespaces and validates the tracks.
type SearchFunc func(ctx context.Context, query string) ([]media.Track, error)

type SearchPage struct {
	Tracks     []media.Track    `json:"tracks"`
	Playlists  []media.Playlist `json:"playlists"`
	NextCursor string           `json:"nextCursor"`
}

type CatalogSearchFunc func(ctx context.Context, query, cursor string) (SearchPage, error)

// ResolveFunc resolves one canonical track to its temporary audio address.
// The requested stream quality is on ctx, as Quality(ctx).
type ResolveFunc func(ctx context.Context, track media.Track) (Audio, error)

// LyricsFunc returns the lyrics of a track of the source, or
// lyrics.ErrNotFound when it has none.
type LyricsFunc func(ctx context.Context, track media.Track) (lyrics.Lyrics, error)

// AlbumFunc opens an album of the source by its source-local id.
type AlbumFunc func(ctx context.Context, id string) (media.Album, error)

// ArtistFunc opens an artist of the source by its source-local id.
type ArtistFunc func(ctx context.Context, id string) (media.Artist, error)

// PlaylistFunc opens a playlist of the source by its source-local id.
type PlaylistFunc func(ctx context.Context, id string) (media.Playlist, error)

// RadioFunc returns tracks like the one given.
type RadioFunc func(ctx context.Context, track media.Track) ([]media.Track, error)

// RoamFunc returns candidate tracks for the built-in roam system's tag.
// It is the host-side seam for the plugin roam capability, which the
// built-in roam aggregator falls back to search for when absent.
type RoamFunc func(ctx context.Context, tag string) ([]media.Track, error)

// SuggestionsFunc returns what the source suggests for a typed query.
type SuggestionsFunc func(ctx context.Context, query string) (media.Suggestions, error)

// Measure starts one registry operation. Its completion observes the final
// error after host validation and may wrap it without losing the cause.
type Measure func(name string) func(*error)

func (m Measure) start(name string) func(*error) {
	if m == nil {
		return func(*error) {}
	}
	return m(name)
}

// Options are the optional capabilities a source declares.
type Options struct {
	Measure           Measure
	Comments          CommentsFunc
	AvailabilityBatch func(context.Context, []string) ([]Availability, error)
	Metadata          func(context.Context, string) (Metadata, error)
	MetadataBatch     func(context.Context, []string) ([]Metadata, error)
	// SelectQuality is set when resolve honors Quality(ctx).
	SelectQuality bool
	// Lyrics supplies lyrics for the source's own tracks, or nil.
	Lyrics LyricsFunc
	// Album opens albums, Artist artists and Playlist playlists, or nil.
	Album        AlbumFunc
	Artist       ArtistFunc
	Playlist     PlaylistFunc
	PlaylistPage PlaylistPageFunc
	// Radio makes a radio of a track, or nil.
	Radio RadioFunc
	// Suggestions suggests searches and tracks, or nil.
	Suggestions SuggestionsFunc
	// Roam supplies candidates for the built-in roam system, or nil.
	Roam      RoamFunc
	RoamTags  func(context.Context) ([]string, error)
	Auth      AuthHooks
	Playlists func(context.Context) ([]media.Playlist, error)
	Liked     func(context.Context) ([]media.Track, error)
	LikedPage LikedPageFunc
	SetLiked  LikeWriter
	Home      func(context.Context) ([]HomeShelf, error)
}

// Entry is a registered source.
type Entry struct {
	measure           Measure
	Comments          bool
	comments          CommentsFunc
	MetadataBatch     bool
	Availability      bool
	availabilityBatch func(context.Context, []string) ([]Availability, error)
	access            map[string]cachedAccess
	quality           map[string]recentQuality
	Metadata          bool
	metadata          func(context.Context, string) (Metadata, error)
	metadataBatch     func(context.Context, []string) ([]Metadata, error)
	details           map[string]Metadata
	Generation        uint64
	accountRevision   uint64
	accountKnown      bool
	signedIn          bool
	accountID         string
	Source            media.Source
	Plugin            string
	ID                string
	Name              string
	Hosts             []string
	SelectQuality     bool
	Lyrics            bool
	Album             bool
	Artist            bool
	Playlist          bool
	PlaylistPage      bool
	Radio             bool
	Suggestions       bool
	Roam              bool
	RoamTags          bool
	Auth              bool
	QR                bool
	LibraryLists      bool
	LibraryLiked      bool
	LibraryLikedPage  bool
	CanSetLiked       bool
	setLiked          LikeWriter
	grant             *LikeGrant
	Home              bool
	search            CatalogSearchFunc
	resolve           ResolveFunc
	lyrics            LyricsFunc
	album             AlbumFunc
	artist            ArtistFunc
	playlist          PlaylistFunc
	playlistPage      PlaylistPageFunc
	radio             RadioFunc
	suggestions       SuggestionsFunc
	roam              RoamFunc
	roamTags          func(context.Context) ([]string, error)
	auth              AuthHooks
	playlists         func(context.Context) ([]media.Playlist, error)
	liked             func(context.Context) ([]media.Track, error)
	likedPage         LikedPageFunc
	home              func(context.Context) ([]HomeShelf, error)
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
	providers        map[string]*providerEntry
	providersChanged func()
	mu               sync.RWMutex
	bySource         map[media.Source]*Entry
	held             map[string]*Held
	tracks           map[string]media.Track
	trackOrder       []string
	revision         uint64
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{
		bySource: map[media.Source]*Entry{},
		held:     map[string]*Held{},
		tracks:   map[string]media.Track{},
	}
}

// Register adds a source of a plugin. The plugin must be allowed by its
// manifest's permissions by the caller; this validates the source's own
// name, host declaration and that it does not shadow a built-in source.
func (r *Registry) Register(plugin, pluginName, id, name string, hosts []string, search SearchFunc, resolve ResolveFunc, options ...Options) (func(), error) {
	if search == nil {
		return nil, errors.New("a source needs search and resolve functions")
	}
	return r.RegisterCatalog(plugin, pluginName, id, name, hosts, func(ctx context.Context, q, _ string) (SearchPage, error) {
		tracks, err := search(ctx, q)
		return SearchPage{Tracks: tracks}, err
	}, resolve, options...)
}

// RegisterCatalog accepts sources that can also return playlist summaries.
func (r *Registry) RegisterCatalog(plugin, pluginName, id, name string, hosts []string, search CatalogSearchFunc, resolve ResolveFunc, options ...Options) (func(), error) {
	if search == nil || resolve == nil {
		return nil, errors.New("a source needs search and resolve functions")
	}
	var opt Options
	if len(options) > 0 {
		opt = options[0]
	}
	if (opt.Auth.Status == nil) != (opt.Auth.SignOut == nil) || (opt.Auth.Start == nil) != (opt.Auth.Poll == nil) ||
		(opt.Auth.Start != nil && opt.Auth.Status == nil) {
		return nil, errors.New("auth needs status and signOut, and QR login needs both start and poll")
	}
	if opt.LikedPage != nil && opt.Liked == nil {
		return nil, errors.New("library.likedPage requires library.liked")
	}
	if opt.SetLiked != nil && (opt.Auth.Status == nil || opt.Liked == nil) {
		return nil, errors.New("library.setLiked requires auth.status and library.liked")
	}
	if opt.PlaylistPage != nil && opt.Playlist == nil {
		return nil, errors.New("playlistPage requires playlist")
	}
	if opt.Playlists != nil && opt.Playlist == nil {
		return nil, errors.New("library.playlists needs a playlist detail callback")
	}
	if opt.RoamTags != nil && opt.Roam == nil {
		return nil, errors.New("roamTags needs a roam callback")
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
	entry := &Entry{measure: opt.Measure, Comments: opt.Comments != nil, comments: opt.Comments, MetadataBatch: opt.MetadataBatch != nil,
		Availability: opt.AvailabilityBatch != nil, availabilityBatch: opt.AvailabilityBatch, Metadata: opt.Metadata != nil || opt.MetadataBatch != nil, metadata: opt.Metadata, metadataBatch: opt.MetadataBatch, Source: source, Plugin: plugin, ID: id, Name: name, Hosts: normalizedHosts,
		SelectQuality: opt.SelectQuality, Lyrics: opt.Lyrics != nil, Album: opt.Album != nil, Artist: opt.Artist != nil,
		Playlist: opt.Playlist != nil, PlaylistPage: opt.PlaylistPage != nil, Radio: opt.Radio != nil, Suggestions: opt.Suggestions != nil,
		Roam: opt.Roam != nil, search: search, resolve: resolve, lyrics: opt.Lyrics, album: opt.Album, artist: opt.Artist,
		playlist: opt.Playlist, playlistPage: opt.PlaylistPage, radio: opt.Radio, suggestions: opt.Suggestions, roam: opt.Roam,
		RoamTags: opt.RoamTags != nil, Auth: opt.Auth.Status != nil, QR: opt.Auth.Start != nil,
		LibraryLists: opt.Playlists != nil, LibraryLiked: opt.Liked != nil, LibraryLikedPage: opt.LikedPage != nil, CanSetLiked: opt.SetLiked != nil, setLiked: opt.SetLiked, Home: opt.Home != nil,
		roamTags: opt.RoamTags, auth: opt.Auth, playlists: opt.Playlists, liked: opt.Liked, likedPage: opt.LikedPage, home: opt.Home}
	r.mu.Lock()
	if _, exists := r.bySource[source]; exists {
		r.mu.Unlock()
		return nil, fmt.Errorf("source %q is already registered", id)
	}
	unregisterMedia, err := media.RegisterPluginSource(plugin, id, name,
		media.PluginSourceCapabilities{SelectQuality: opt.SelectQuality, Lyrics: opt.Lyrics != nil,
			Playlists: opt.Playlist != nil, Radio: opt.Radio != nil, Suggestions: opt.Suggestions != nil})
	if err != nil {
		r.mu.Unlock()
		return nil, err
	}
	r.revision++
	entry.Generation = r.revision
	entry.accountRevision = r.revision
	r.bySource[source] = entry
	r.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			if r.bySource[source] == entry {
				entry.revokeLikes()
				delete(r.bySource, source)
				r.revision++
			}
			for token, held := range r.held {
				if held.Source == source {
					delete(r.held, token)
				}
			}
			r.dropTracks(source)
			unregisterMedia()
			r.mu.Unlock()
		})
	}, nil
}

// Get returns a registered source.
func (r *Registry) Get(source media.Source) (Entry, bool) {
	r.mu.RLock()
	entry, ok := r.bySource[source]
	defer r.mu.RUnlock()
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
	return Entry{Comments: entry.Comments, MetadataBatch: entry.MetadataBatch,
		Availability: entry.Availability, Metadata: entry.Metadata, Generation: entry.Generation, accountRevision: entry.accountRevision, Source: entry.Source, Plugin: entry.Plugin, ID: entry.ID, Name: entry.Name,
		Hosts: append([]string(nil), entry.Hosts...), SelectQuality: entry.SelectQuality, Lyrics: entry.Lyrics,
		Album: entry.Album, Artist: entry.Artist, Playlist: entry.Playlist, PlaylistPage: entry.PlaylistPage, Radio: entry.Radio, Suggestions: entry.Suggestions, Roam: entry.Roam,
		RoamTags: entry.RoamTags, Auth: entry.Auth, QR: entry.QR, LibraryLists: entry.LibraryLists, LibraryLiked: entry.LibraryLiked, LibraryLikedPage: entry.LibraryLikedPage, CanSetLiked: entry.CanSetLiked, Home: entry.Home}
}

// Current reports whether a public snapshot still names the same registration and account.
func (e Entry) Current(r *Registry) bool {
	_, rev, err := r.accountEntry(e.Source)
	return err == nil && rev == e.accountRevision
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
	results, err := r.SearchCatalog(ctx, source, query)
	return results.Tracks, err
}

// SearchCatalog loads one page. Continuations keep the original query and
// account revision, never an Entry or a plugin runtime, in the search cache.
func (r *Registry) SearchCatalog(ctx context.Context, source media.Source, query string) (media.SearchResults, error) {
	query = truncateUTF8(strings.TrimSpace(query), 200)
	if query == "" {
		return emptySearch(), nil
	}
	return r.searchPage(ctx, source, query, pageTrail{})
}

func emptySearch() media.SearchResults {
	return media.SearchResults{Tracks: []media.Track{}, Playlists: []media.Playlist{}}
}

func (r *Registry) searchPage(ctx context.Context, source media.Source, query string, p pageTrail) (_ media.SearchResults, err error) {
	entry, p, err := p.begin(ctx, r, source)
	if err != nil {
		return emptySearch(), err
	}
	defer entry.measure.start("search")(&err)
	page, err := entry.search(ctx, query, p.cursor())
	if err != nil {
		return emptySearch(), err
	}
	if err := CheckCursor(page.NextCursor); err != nil {
		return emptySearch(), err
	}
	out := emptySearch()
	out.Tracks = sanitizeTracks(entry, page.Tracks, MaxSearchTracks)
	if entry.Playlist && p.cursor() == "" {
		out.Playlists = playlistSummaries(entry, page.Playlists, MaxSearchTracks)
	}
	if next, ok := p.advance(page.NextCursor, maxSourcePages); ok && len(out.Tracks) > 0 {
		out.NextTracks = func(ctx context.Context) (media.SearchResults, error) { return r.searchPage(ctx, source, query, next) }
	}
	if err := p.publish(ctx, r, entry, out.Tracks); err != nil {
		return emptySearch(), err
	}
	return out, nil
}

func (r *Registry) rememberTracksLocked(tracks []media.Track) {
	if r.tracks == nil {
		r.tracks = map[string]media.Track{}
	}
	for _, t := range tracks {
		if _, exists := r.tracks[t.ID]; !exists {
			r.trackOrder = append(r.trackOrder, t.ID)
		}
		r.tracks[t.ID] = t
	}
	for len(r.tracks) > maxCachedTracks && len(r.trackOrder) > 0 {
		oldest := r.trackOrder[0]
		r.trackOrder = r.trackOrder[1:]
		delete(r.tracks, oldest)
	}
}

// dropTracks is called with the registry locked.
func (r *Registry) dropTracks(source media.Source) {
	r.trackOrder = slices.DeleteFunc(r.trackOrder, func(id string) bool {
		if r.tracks[id].Source != source {
			return false
		}
		delete(r.tracks, id)
		return true
	})
}

// LookupTrack returns a recently searched track by its canonical ID while
// its plugin source remains loaded.
func (r *Registry) LookupTrack(id string) (media.Track, bool) {
	if r == nil {
		return media.Track{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tracks[id]
	if !ok {
		return media.Track{}, false
	}
	if _, loaded := r.bySource[t.Source]; !loaded {
		return media.Track{}, false
	}
	return t, true
}

// Resolve asks the source of track for its audio at the best quality,
// verifies the track and the returned address, and returns it without
// keeping it.
func (r *Registry) Resolve(ctx context.Context, track media.Track) (Audio, error) {
	return r.ResolveQuality(ctx, track, QualityBest)
}

// ResolveQuality asks the source of track for its audio at quality, verifies
// the track, the audio's declared identity and its address, and returns it
// without keeping it.
func (r *Registry) ResolveQuality(ctx context.Context, track media.Track, quality string) (_ Audio, err error) {
	source, _, err := media.ParseID(track.ID)
	if err != nil {
		return Audio{}, media.ErrBadID
	}
	if track.Source != "" && track.Source != source {
		return Audio{}, media.ErrBadID
	}
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return Audio{}, err
	}
	defer entry.measure.start("resolve")(&err)
	audio, err := entry.resolve(WithQuality(ctx, quality), track)
	if err != nil {
		return Audio{}, err
	}
	if err := validateIdentity(track, audio); err != nil {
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
	headers, err := validateAudioHeaders(audio.Headers)
	if err != nil {
		return Audio{}, fmt.Errorf("%w: %v", ErrBadAudio, err)
	}
	report := audio.Quality.checked(quality, entry.SelectQuality)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := snapshot.checkLocked(ctx, r, entry); err != nil {
		return Audio{}, err
	}
	if report.Requested == QualityBest {
		entry.recordQuality(track.ID, report.Tier)
	}
	return Audio{URL: rawURL, MimeType: mimeType, Headers: headers, revision: snapshot.revision, Quality: report}, nil
}

// validateIdentity refuses audio whose declared track id, title or length
// says it is a different recording than the requested track. A source that
// does not declare an identity field is left to the caller's host checks.
func validateIdentity(track media.Track, audio Audio) error {
	if audio.TrackID != "" && audio.TrackID != track.ID {
		return fmt.Errorf("%w: it named track %q, not %q", ErrMismatch, audio.TrackID, track.ID)
	}
	if audio.Title != "" && track.Title != "" && normalizeText(audio.Title) != normalizeText(track.Title) {
		return fmt.Errorf("%w: its title is %q, the track's %q", ErrMismatch, audio.Title, track.Title)
	}
	if audio.DurationMs > 0 && track.DurationMs > 0 {
		diff := audio.DurationMs - int64(track.DurationMs)
		if diff < 0 {
			diff = -diff
		}
		if diff > maxDurationDrift {
			return fmt.Errorf("%w: its audio lasts %d ms, the track %d ms", ErrMismatch, audio.DurationMs, track.DurationMs)
		}
	}
	return nil
}

func normalizeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

// Lyrics asks a source for the lyrics of one of its tracks. has is false
// when the source supplies no lyrics; otherwise the lyrics are returned,
// with ErrNotFound when the source has none for the track.
func (r *Registry) Lyrics(ctx context.Context, track media.Track) (l lyrics.Lyrics, has bool, err error) {
	source, _, err := media.ParseID(track.ID)
	if err != nil {
		return lyrics.Lyrics{}, false, media.ErrBadID
	}
	if track.Source != "" && track.Source != source {
		return lyrics.Lyrics{}, false, media.ErrBadID
	}
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return lyrics.Lyrics{}, false, err
	}
	if entry.lyrics == nil {
		return lyrics.Lyrics{}, false, nil
	}
	defer entry.measure.start("lyrics")(&err)
	l, err = entry.lyrics(ctx, track)
	if err != nil {
		return lyrics.Lyrics{}, true, err
	}
	if err := snapshot.check(ctx, r, entry); err != nil {
		return lyrics.Lyrics{}, true, err
	}
	if l.Source == "" {
		l.Source = entry.Name
	}
	return l, true, nil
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
	if entry := r.bySource[source]; entry == nil || audio.revision != 0 && audio.revision != entry.accountRevision {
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
	heldAudio := Audio{URL: audio.URL, MimeType: audio.MimeType, Headers: cloneHeaders(audio.Headers), Quality: audio.Quality}
	r.held[token] = &Held{Source: source, Track: track, Audio: heldAudio, until: now.Add(heldLifetime)}
	return token, nil
}

// Holds reports whether the track's prepared handle is still valid without
// copying its audio headers on every playback tick.
func (r *Registry) Holds(token, trackID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h := r.held[token]
	return h != nil && h.Track.ID == trackID && r.bySource[h.Source] != nil && time.Now().Before(h.until)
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
	value := Held{
		Source: h.Source,
		Track:  h.Track,
		Audio:  Audio{URL: h.Audio.URL, MimeType: h.Audio.MimeType, Headers: cloneHeaders(h.Audio.Headers), Quality: h.Audio.Quality},
	}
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
	native := ""
	if _, n, err := media.ParseID(track.ID); err == nil {
		if src, _, _ := media.ParseID(track.ID); src == entry.Source {
			native = n
		}
	}
	if native == "" && media.ValidPluginNative(track.ID) {
		native = track.ID
	}
	if !media.ValidPluginNative(native) {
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
		Explicit:   track.Explicit,
	}
	metadataOf(track).apply(&out)
	for _, artist := range track.Artists {
		if ref, ok := sanitizeRef(entry, artist, 256); ok {
			out.Artists = append(out.Artists, ref)
			if len(out.Artists) == 32 {
				break
			}
		}
	}
	if track.Album != nil {
		if ref, ok := sanitizeRef(entry, *track.Album, 512); ok {
			out.Album = &ref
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

func sanitizeRef(entry *Entry, ref media.Ref, maxLen int) (media.Ref, bool) {
	name := strings.TrimSpace(ref.Name)
	if name == "" || len(name) > maxLen {
		return media.Ref{}, false
	}
	out := media.Ref{Name: name}
	if ref.ID != "" {
		if _, native, err := media.ParseID(ref.ID); err == nil && media.ValidPluginNative(native) {
			if src, _, _ := media.ParseID(ref.ID); src == entry.Source {
				out.ID = media.ID(entry.Source, native)
			}
		} else if media.ValidPluginNative(ref.ID) {
			out.ID = media.ID(entry.Source, ref.ID)
		}
	}
	return out, true
}

func sanitizeRefs(entry *Entry, refs []media.Ref, maxLen int) []media.Ref {
	out := make([]media.Ref, 0, min(len(refs), 32))
	for _, ref := range refs {
		if clean, ok := sanitizeRef(entry, ref, maxLen); ok {
			out = append(out, clean)
			if len(out) == 32 {
				break
			}
		}
	}
	return out
}

func sanitizeArtwork(entry *Entry, pictures []media.Image) []media.Image {
	out := make([]media.Image, 0, min(len(pictures), 8))
	for _, picture := range pictures {
		raw, err := ValidateAudioURL(picture.URL, entry.Hosts)
		if err != nil {
			continue
		}
		out = append(out, media.Image{URL: raw, Width: max(0, picture.Width), Height: max(0, picture.Height)})
		if len(out) == 8 {
			break
		}
	}
	return out
}

func sanitizePageURL(entry *Entry, raw string) string {
	if raw == "" {
		return ""
	}
	if clean, err := ValidateAudioURL(raw, entry.Hosts); err == nil {
		return clean
	}
	return ""
}

func canonicalCollectionID(entry *Entry, id string) string {
	if id == "" {
		return ""
	}
	if _, native, err := media.ParseID(id); err == nil && media.ValidPluginNative(native) {
		if src, _, _ := media.ParseID(id); src == entry.Source {
			return media.ID(entry.Source, native)
		}
	}
	if media.ValidPluginNative(id) {
		return media.ID(entry.Source, id)
	}
	return ""
}

func sanitizeTracks(entry *Entry, tracks []media.Track, limit int) []media.Track {
	out := make([]media.Track, 0, min(len(tracks), limit))
	for _, track := range tracks {
		if clean, ok := sanitizeTrack(entry, track); ok {
			out = append(out, clean)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

// truncateUTF8 cuts s to at most max bytes without splitting a UTF-8 rune.
func truncateUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func sanitizeAlbum(entry *Entry, a media.Album) media.Album {
	out := media.Album{
		ID:         canonicalCollectionID(entry, a.ID),
		Source:     entry.Source,
		Title:      strings.TrimSpace(a.Title),
		Artists:    sanitizeRefs(entry, a.Artists, 256),
		Year:       strings.TrimSpace(a.Year),
		Artwork:    sanitizeArtwork(entry, a.Artwork),
		TrackCount: max(0, a.TrackCount),
		Tracks:     sanitizeTracks(entry, a.Tracks, 500),
		URL:        sanitizePageURL(entry, a.URL),
		Explicit:   a.Explicit,
	}
	switch a.Kind {
	case media.AlbumKindAlbum, media.AlbumKindSingle, media.AlbumKindEP:
		out.Kind = a.Kind
	}
	out.Title = truncateUTF8(out.Title, 512)
	if out.TrackCount == 0 {
		out.TrackCount = len(out.Tracks)
	}
	return out
}

func sanitizeArtist(entry *Entry, a media.Artist) media.Artist {
	out := media.Artist{
		ID:          canonicalCollectionID(entry, a.ID),
		Source:      entry.Source,
		Name:        truncateUTF8(strings.TrimSpace(a.Name), 256),
		Artwork:     sanitizeArtwork(entry, a.Artwork),
		Subtitle:    truncateUTF8(strings.TrimSpace(a.Subtitle), 512),
		Description: truncateUTF8(a.Description, 4096),
		TopTracks:   sanitizeTracks(entry, a.TopTracks, 50),
		Albums:      make([]media.Album, 0, min(len(a.Albums), 100)),
		Singles:     make([]media.Album, 0, min(len(a.Singles), 100)),
		Related:     sanitizeRefs(entry, a.Related, 256),
		URL:         sanitizePageURL(entry, a.URL),
		SongsID:     canonicalCollectionID(entry, a.SongsID),
	}
	for _, album := range a.Albums {
		if len(out.Albums) == 100 {
			break
		}
		clean := sanitizeAlbum(entry, album)
		if clean.ID == "" {
			continue
		}
		out.Albums = append(out.Albums, clean)
	}
	for _, album := range a.Singles {
		if len(out.Singles) == 100 {
			break
		}
		clean := sanitizeAlbum(entry, album)
		if clean.ID == "" {
			continue
		}
		out.Singles = append(out.Singles, clean)
	}
	return out
}

func sanitizePlaylist(entry *Entry, p media.Playlist) media.Playlist {
	const limit = maxPlaylistTracks
	out := media.Playlist{
		ID:            canonicalCollectionID(entry, p.ID),
		Source:        entry.Source,
		Title:         truncateUTF8(strings.TrimSpace(p.Title), 512),
		Description:   truncateUTF8(p.Description, 4096),
		Owner:         truncateUTF8(strings.TrimSpace(p.Owner), 256),
		Artwork:       sanitizeArtwork(entry, p.Artwork),
		TrackCount:    max(0, p.TrackCount),
		Tracks:        sanitizeTracks(entry, p.Tracks, limit),
		Cut:           len(p.Tracks) > limit || p.TrackCount > limit,
		URL:           sanitizePageURL(entry, p.URL),
		Editable:      p.Editable,
		Saved:         p.Saved,
		Mine:          p.Mine,
		Collaborative: p.Collaborative,
	}
	if out.TrackCount == 0 {
		out.TrackCount = len(out.Tracks)
	}
	return out
}

// Album opens a source's album by its native id and sanitizes its tracks.
func (r *Registry) Album(ctx context.Context, source media.Source, id string) (_ media.Album, err error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return media.Album{}, err
	}
	if entry.album == nil {
		return media.Album{}, errors.New("this source has no albums")
	}
	defer entry.measure.start("album")(&err)
	a, err := entry.album(ctx, id)
	if err != nil {
		return media.Album{}, err
	}
	out := sanitizeAlbum(entry, a)
	if out.ID == "" {
		return media.Album{}, media.ErrBadID
	}
	if err := snapshot.publish(ctx, r, entry, out.Tracks); err != nil {
		return media.Album{}, err
	}
	return out, nil
}

// Artist opens a source's artist by its native id and sanitizes its sections.
func (r *Registry) Artist(ctx context.Context, source media.Source, id string) (_ media.Artist, err error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return media.Artist{}, err
	}
	if entry.artist == nil {
		return media.Artist{}, errors.New("this source has no artists")
	}
	defer entry.measure.start("artist")(&err)
	a, err := entry.artist(ctx, id)
	if err != nil {
		return media.Artist{}, err
	}
	out := sanitizeArtist(entry, a)
	if out.ID == "" {
		return media.Artist{}, media.ErrBadID
	}
	if err := snapshot.publish(ctx, r, entry, out.TopTracks); err != nil {
		return media.Artist{}, err
	}
	return out, nil
}

// Playlist opens a source's playlist by its native id and sanitizes its tracks.
func (r *Registry) Playlist(ctx context.Context, source media.Source, id string) (media.Playlist, error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return media.Playlist{}, err
	}
	return r.wholePlaylist(ctx, entry, snapshot, id)
}

func (r *Registry) wholePlaylist(ctx context.Context, entry *Entry, snapshot pageTrail, id string) (_ media.Playlist, err error) {
	if entry.playlist == nil {
		return media.Playlist{}, errors.New("this source has no playlists")
	}
	defer entry.measure.start("playlist")(&err)
	p, err := entry.playlist(ctx, id)
	if err != nil {
		return media.Playlist{}, err
	}
	out := sanitizePlaylist(entry, p)
	if out.ID == "" {
		return media.Playlist{}, media.ErrBadID
	}
	if err := snapshot.publish(ctx, r, entry, out.Tracks); err != nil {
		return media.Playlist{}, err
	}
	return out, nil
}

// Radio asks a source for tracks like track and sanitizes them.
func (r *Registry) Radio(ctx context.Context, source media.Source, track media.Track) (_ []media.Track, err error) {
	entry, p, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return nil, err
	}
	if entry.radio == nil {
		return nil, errors.New("this source has no radio")
	}
	defer entry.measure.start("radio")(&err)
	tracks, err := entry.radio(ctx, track)
	if err != nil {
		return nil, err
	}
	return r.discoveryTracks(ctx, entry, p, tracks)
}

// Roam asks a source for candidate tracks for a built-in roam tag and
// sanitizes them.
func (r *Registry) Roam(ctx context.Context, source media.Source, tag string) (_ []media.Track, err error) {
	tag = strings.TrimSpace(tag)
	out := []media.Track{}
	if tag == "" {
		return out, nil
	}
	if len(tag) > 200 {
		tag = truncateUTF8(tag, 200)
	}
	entry, p, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return out, err
	}
	if entry.roam == nil {
		return out, errors.New("this source has no roam")
	}
	defer entry.measure.start("roam")(&err)
	tracks, err := entry.roam(ctx, tag)
	if err != nil {
		return out, err
	}
	return r.discoveryTracks(ctx, entry, p, tracks)
}

func (r *Registry) discoveryTracks(ctx context.Context, entry *Entry, p pageTrail, tracks []media.Track) ([]media.Track, error) {
	out := sanitizeTracks(entry, tracks, MaxSearchTracks)
	if err := p.publish(ctx, r, entry, out); err != nil {
		return nil, err
	}
	return out, nil
}

// Suggestions asks a source what it suggests for query, sanitizing searches
// and suggested tracks.
func (r *Registry) Suggestions(ctx context.Context, source media.Source, query string) (_ media.Suggestions, err error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return media.Suggestions{}, nil
	}
	if len(query) > 200 {
		query = truncateUTF8(query, 200)
	}
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return media.Suggestions{}, err
	}
	if entry.suggestions == nil {
		return media.Suggestions{}, nil
	}
	defer entry.measure.start("suggestions")(&err)
	s, err := entry.suggestions(ctx, query)
	if err != nil {
		return media.Suggestions{}, err
	}
	out := media.Suggestions{Searches: make([]string, 0, min(len(s.Searches), 8))}
	seen := map[string]bool{}
	for _, raw := range s.Searches {
		text := strings.TrimSpace(raw)
		if text == "" || len(text) > 200 || seen[strings.ToLower(text)] {
			continue
		}
		seen[strings.ToLower(text)] = true
		out.Searches = append(out.Searches, text)
		if len(out.Searches) == 8 {
			break
		}
	}
	var tracks []media.Track
	for _, item := range s.Items {
		if item.Kind != media.ItemTrack || item.Track == nil || len(out.Items) >= 10 {
			continue
		}
		if clean, ok := sanitizeTrack(entry, *item.Track); ok {
			t := clean
			out.Items = append(out.Items, media.Item{Kind: media.ItemTrack, Track: &t})
			tracks = append(tracks, t)
		}
	}
	if err := snapshot.publish(ctx, r, entry, tracks); err != nil {
		return media.Suggestions{}, err
	}
	return out, nil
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

var allowedAudioHeaders = map[string]string{
	"referer":    "Referer",
	"user-agent": "User-Agent",
	"origin":     "Origin",
}

func validateAudioHeaders(raw map[string]string) (map[string]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(raw))
	seen := make(map[string]string, len(raw))
	for k, v := range raw {
		canon, ok := allowedAudioHeaders[strings.ToLower(strings.TrimSpace(k))]
		if !ok {
			return nil, fmt.Errorf("audio header %q is not allowed", k)
		}
		if prev, duplicate := seen[canon]; duplicate {
			return nil, fmt.Errorf("audio header %q is repeated as %q and %q", canon, prev, k)
		}
		seen[canon] = k
		val := strings.TrimSpace(v)
		if val == "" || len(val) > 512 {
			return nil, fmt.Errorf("audio header %q is empty or too long", canon)
		}
		for _, r := range val {
			if r < 0x20 || r >= 0x7f {
				return nil, fmt.Errorf("audio header %q has an invalid character", canon)
			}
		}
		if canon == "Referer" || canon == "Origin" {
			u, err := url.Parse(val)
			if err != nil || u.Opaque != "" || !strings.EqualFold(u.Scheme, "https") || u.User != nil ||
				u.Fragment != "" || u.Port() != "" || strings.Contains(u.Host, ":") ||
				!validPublicHostname(strings.ToLower(u.Hostname())) {
				return nil, fmt.Errorf("audio header %q must be a public https URL", canon)
			}
			if canon == "Origin" && (u.Path != "" || u.RawQuery != "" || u.ForceQuery) {
				return nil, fmt.Errorf("audio header %q must be a scheme and host without a path or query", canon)
			}
		}
		out[canon] = val
	}
	return out, nil
}

func cloneHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
