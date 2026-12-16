package recommend

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
)

// Signal is what the listener did with a song, artist or genre.
type Signal string

const (
	// SignalLike is a like the user gave a song.
	SignalLike Signal = "like"
	// SignalFavorite is a song the user saved as a favorite.
	SignalFavorite Signal = "favorite"
	// SignalComplete is a song the user played to its end.
	SignalComplete Signal = "complete"
	// SignalSkip is a song the user moved on from quickly.
	SignalSkip Signal = "skip"
	// SignalDislike is a song the user disliked.
	SignalDislike Signal = "dislike"
)

// Half-lives of the short and long terms of a preference: a recent skip or
// like fades in a week, while a long history of likes lasts months.
const (
	ShortHalfLife = 7 * 24 * time.Hour
	LongHalfLife  = 180 * 24 * time.Hour
)

func signalWeight(signal Signal) float64 {
	switch signal {
	case SignalLike:
		return 2
	case SignalFavorite:
		return 3
	case SignalComplete:
		return 1
	case SignalSkip:
		return -0.8
	case SignalDislike:
		return -4
	}
	return 0
}

func validSignal(signal Signal) bool {
	switch signal {
	case SignalLike, SignalFavorite, SignalComplete, SignalSkip, SignalDislike:
		return true
	}
	return false
}

// signalState is one entity's preference over time: Long decays with
// LongHalfLife and Short with ShortHalfLife. Updated is when it was last
// changed; reads decay it to the time they ask of without writing.
type signalState struct {
	Long    float64   `json:"long,omitempty"`
	Short   float64   `json:"short,omitempty"`
	Updated time.Time `json:"updated,omitempty"`
}

func decay(value float64, elapsed, halfLife time.Duration) float64 {
	if value == 0 || elapsed <= 0 || halfLife <= 0 {
		return value
	}
	return value * math.Pow(0.5, float64(elapsed)/float64(halfLife))
}

func (s signalState) at(now time.Time) signalState {
	if s.Updated.IsZero() || !now.After(s.Updated) {
		return s
	}
	elapsed := now.Sub(s.Updated)
	s.Long = decay(s.Long, elapsed, LongHalfLife)
	s.Short = decay(s.Short, elapsed, ShortHalfLife)
	s.Updated = now
	return s
}

// score weighs the long term more than the short one, so a song liked for
// months stays ahead of one liked once yesterday.
func (s signalState) score() float64 { return 0.6*s.Long + 0.4*s.Short }

func (s signalState) add(delta float64, at time.Time) signalState {
	if delta == 0 {
		return s.at(at)
	}
	s = s.at(at)
	if s.Updated.IsZero() {
		s.Updated = at
	}
	s.Long += delta
	s.Short += delta
	return s
}

type trackState struct {
	signalState
	Liked    bool     `json:"liked,omitempty"`
	Favorite bool     `json:"favorite,omitempty"`
	Disliked bool     `json:"disliked,omitempty"`
	Plays    int      `json:"plays,omitempty"`
	Skips    int      `json:"skips,omitempty"`
	Artists  []string `json:"artists,omitempty"`
	Genre    string   `json:"genre,omitempty"`
}

func (t trackState) empty() bool {
	return !t.Liked && !t.Favorite && !t.Disliked && t.Plays == 0 && t.Skips == 0 &&
		math.Abs(t.Long) < 1e-9 && math.Abs(t.Short) < 1e-9
}

type profileData struct {
	Tracks  map[string]trackState  `json:"tracks,omitempty"`
	Artists map[string]signalState `json:"artists,omitempty"`
	Genres  map[string]signalState `json:"genres,omitempty"`
}

// Profile keeps the listener's long- and short-term taste in a local JSON
// file, or in memory when it has no path. Songs, artists and genres all
// hold the signals the listener gave, and dislike can be undone.
type Profile struct {
	mu   sync.Mutex
	path string
	data profileData
}

// OpenProfile opens the profile kept at path, or an empty one when the
// file does not exist yet. A corrupt file is moved aside to path+".broken",
// as store.Open does.
func OpenProfile(path string) (*Profile, error) {
	p := &Profile{path: path, data: newProfileData()}
	data, err := store.ReadFile(path)
	switch {
	case os.IsNotExist(err):
		return p, nil
	case err != nil:
		return nil, err
	}
	var loaded profileData
	if err := json.Unmarshal(data, &loaded); err != nil {
		if renameErr := os.Rename(path, path+".broken"); renameErr != nil {
			return nil, fmt.Errorf("recommend: %s is corrupt and cannot be moved aside: %w", path, renameErr)
		}
		return p, nil
	}
	p.data = loaded.normalized()
	return p, nil
}

// NewProfile returns an in-memory profile, for tests and for a run without
// a data folder.
func NewProfile() *Profile { return &Profile{data: newProfileData()} }

func newProfileData() profileData {
	return profileData{
		Tracks:  make(map[string]trackState),
		Artists: make(map[string]signalState),
		Genres:  make(map[string]signalState),
	}
}

func (d profileData) normalized() profileData {
	if d.Tracks == nil {
		d.Tracks = make(map[string]trackState)
	}
	if d.Artists == nil {
		d.Artists = make(map[string]signalState)
	}
	if d.Genres == nil {
		d.Genres = make(map[string]signalState)
	}
	return d
}

func normalizeAt(at time.Time) time.Time {
	if at.IsZero() {
		return time.Now()
	}
	return at
}

func profileTrackKey(track media.Track) string {
	if track.ID != "" {
		return track.ID
	}
	return strings.ToLower(strings.TrimSpace(track.Title)) + "|" + strings.ToLower(strings.TrimSpace(track.ArtistNames()))
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func applyEntities(d *profileData, track media.Track, delta float64, at time.Time) {
	if delta == 0 {
		return
	}
	seenArtists := make(map[string]bool)
	for _, ref := range track.Artists {
		name := normalizeName(ref.Name)
		if name == "" || seenArtists[name] {
			continue
		}
		seenArtists[name] = true
		state := d.Artists[name].add(delta, at)
		d.Artists[name] = state
	}
	genre := normalizeName(track.Genre)
	if genre != "" {
		state := d.Genres[genre].add(delta, at)
		d.Genres[genre] = state
	}
}

// Record adds a signal of track at at. Like, favorite and dislike are
// flags: recording one twice changes nothing, and a like takes a dislike
// back as a dislike takes a like and a favorite back. Complete and skip
// count plays and quick skips.
func (p *Profile) Record(track media.Track, signal Signal, at time.Time) error {
	if p == nil {
		return nil
	}
	if !validSignal(signal) {
		return fmt.Errorf("recommend: unknown signal %q", signal)
	}
	at = normalizeAt(at)
	return p.update(func(d *profileData) bool {
		key := profileTrackKey(track)
		if key == "" {
			return false
		}
		tr := d.Tracks[key]
		delta := 0.0
		switch signal {
		case SignalLike:
			if tr.Liked {
				return false
			}
			delta = signalWeight(SignalLike)
			if tr.Disliked {
				tr.Disliked = false
				delta -= signalWeight(SignalDislike)
			}
			tr.Liked = true
		case SignalFavorite:
			if tr.Favorite {
				return false
			}
			delta = signalWeight(SignalFavorite)
			if tr.Disliked {
				tr.Disliked = false
				delta -= signalWeight(SignalDislike)
			}
			tr.Favorite = true
		case SignalDislike:
			if tr.Disliked {
				return false
			}
			delta = signalWeight(SignalDislike)
			if tr.Liked {
				tr.Liked = false
				delta -= signalWeight(SignalLike)
			}
			if tr.Favorite {
				tr.Favorite = false
				delta -= signalWeight(SignalFavorite)
			}
			tr.Disliked = true
		case SignalComplete:
			tr.Plays++
			delta = signalWeight(SignalComplete)
		case SignalSkip:
			tr.Skips++
			delta = signalWeight(SignalSkip)
		}
		tr.signalState = tr.signalState.add(delta, at)
		if len(tr.Artists) == 0 {
			for _, ref := range track.Artists {
				if name := normalizeName(ref.Name); name != "" && !slices.Contains(tr.Artists, name) {
					tr.Artists = append(tr.Artists, name)
				}
			}
		}
		if tr.Genre == "" {
			tr.Genre = normalizeName(track.Genre)
		}
		d.Tracks[key] = tr
		applyEntities(d, track, delta, at)
		return true
	})
}

// Undo takes a signal back: a like, favorite or dislike flag, or one
// complete or skip count. Undoing a signal the track has not had does
// nothing.
func (p *Profile) Undo(track media.Track, signal Signal, at time.Time) error {
	if p == nil {
		return nil
	}
	if !validSignal(signal) {
		return fmt.Errorf("recommend: unknown signal %q", signal)
	}
	at = normalizeAt(at)
	return p.update(func(d *profileData) bool {
		key := profileTrackKey(track)
		tr, ok := d.Tracks[key]
		if !ok {
			return false
		}
		delta := 0.0
		switch signal {
		case SignalLike:
			if !tr.Liked {
				return false
			}
			tr.Liked = false
			delta = -signalWeight(SignalLike)
		case SignalFavorite:
			if !tr.Favorite {
				return false
			}
			tr.Favorite = false
			delta = -signalWeight(SignalFavorite)
		case SignalDislike:
			if !tr.Disliked {
				return false
			}
			tr.Disliked = false
			delta = -signalWeight(SignalDislike)
		case SignalComplete:
			if tr.Plays == 0 {
				return false
			}
			tr.Plays--
			delta = -signalWeight(SignalComplete)
		case SignalSkip:
			if tr.Skips == 0 {
				return false
			}
			tr.Skips--
			delta = -signalWeight(SignalSkip)
		}
		tr.signalState = tr.signalState.add(delta, at)
		if tr.empty() {
			delete(d.Tracks, key)
		} else {
			d.Tracks[key] = tr
		}
		applyEntities(d, track, delta, at)
		pruneEntities(d)
		return true
	})
}

// SetDisliked dislikes track, or takes the dislike back.
func (p *Profile) SetDisliked(track media.Track, disliked bool, at time.Time) error {
	if disliked {
		return p.Record(track, SignalDislike, at)
	}
	return p.Undo(track, SignalDislike, at)
}

// IsDisliked reports whether track is disliked.
func (p *Profile) IsDisliked(id string) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.data.Tracks[id].Disliked
}

// Clear forgets every preference.
func (p *Profile) Clear() error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.data = newProfileData()
	return p.saveLocked()
}

// ForgetTrack forgets a song and takes its contribution out of its
// artists and genre.
func (p *Profile) ForgetTrack(id string) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	tr, ok := p.data.Tracks[id]
	if !ok {
		return nil
	}
	delete(p.data.Tracks, id)
	for _, name := range tr.Artists {
		state := p.data.Artists[name]
		state.Long -= tr.Long
		state.Short -= tr.Short
		if math.Abs(state.Long) < 1e-9 && math.Abs(state.Short) < 1e-9 {
			delete(p.data.Artists, name)
		} else {
			p.data.Artists[name] = state
		}
	}
	if tr.Genre != "" {
		state := p.data.Genres[tr.Genre]
		state.Long -= tr.Long
		state.Short -= tr.Short
		if math.Abs(state.Long) < 1e-9 && math.Abs(state.Short) < 1e-9 {
			delete(p.data.Genres, tr.Genre)
		} else {
			p.data.Genres[tr.Genre] = state
		}
	}
	return p.saveLocked()
}

// ForgetArtist forgets an artist's preference.
func (p *Profile) ForgetArtist(name string) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.data.Artists, normalizeName(name))
	return p.saveLocked()
}

// ForgetGenre forgets a genre's preference.
func (p *Profile) ForgetGenre(name string) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.data.Genres, normalizeName(name))
	return p.saveLocked()
}

func pruneEntities(d *profileData) {
	for name, state := range d.Artists {
		if math.Abs(state.Long) < 1e-9 && math.Abs(state.Short) < 1e-9 {
			delete(d.Artists, name)
		}
	}
	for name, state := range d.Genres {
		if math.Abs(state.Long) < 1e-9 && math.Abs(state.Short) < 1e-9 {
			delete(d.Genres, name)
		}
	}
}

func (p *Profile) update(fn func(*profileData) bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !fn(&p.data) {
		return nil
	}
	return p.saveLocked()
}

func (p *Profile) saveLocked() error {
	if p.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(p.data, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return store.WriteFile(p.path, data)
}

// Preference is one entry of a profile's summary, for management screens.
type Preference struct {
	Kind     string  `json:"kind"`
	Key      string  `json:"key"`
	Long     float64 `json:"long"`
	Short    float64 `json:"short"`
	Score    float64 `json:"score"`
	Liked    bool    `json:"liked,omitempty"`
	Favorite bool    `json:"favorite,omitempty"`
	Disliked bool    `json:"disliked,omitempty"`
	Plays    int     `json:"plays,omitempty"`
	Skips    int     `json:"skips,omitempty"`
}

// Summary returns the tracks, artists and genres the profile knows, the
// strongest first, with their terms decayed to now.
func (p *Profile) Summary(now time.Time) []Preference {
	if p == nil {
		return nil
	}
	now = normalizeAt(now)
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []Preference
	for key, tr := range p.data.Tracks {
		state := tr.signalState.at(now)
		out = append(out, Preference{
			Kind: "track", Key: key, Long: state.Long, Short: state.Short, Score: state.score(),
			Liked: tr.Liked, Favorite: tr.Favorite, Disliked: tr.Disliked, Plays: tr.Plays, Skips: tr.Skips,
		})
	}
	for key, state := range p.data.Artists {
		state = state.at(now)
		out = append(out, Preference{Kind: "artist", Key: key, Long: state.Long, Short: state.Short, Score: state.score()})
	}
	for key, state := range p.data.Genres {
		state = state.at(now)
		out = append(out, Preference{Kind: "genre", Key: key, Long: state.Long, Short: state.Short, Score: state.score()})
	}
	slices.SortFunc(out, func(a, b Preference) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.Kind != b.Kind {
			return strings.Compare(a.Kind, b.Kind)
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

// TrackPreference is what the profile knows of one song at a time.
type TrackPreference struct {
	Long     float64
	Short    float64
	Score    float64
	Liked    bool
	Favorite bool
	Disliked bool
	Plays    int
	Skips    int
}

// ReplayFavorite reports whether the song is one the listener replays or
// saved, rather than one they have yet to discover.
func (t TrackPreference) ReplayFavorite() bool {
	return t.Liked || t.Favorite || t.Plays >= 2
}

// Discovery reports whether the song is new to the listener: never played,
// liked or favorited.
func (t TrackPreference) Discovery(played bool) bool {
	return !played && t.Plays == 0 && !t.Liked && !t.Favorite
}

// Snapshot is a profile read at one time, with every term decayed to it.
type Snapshot struct {
	now     time.Time
	tracks  map[string]TrackPreference
	artists map[string]float64
	genres  map[string]float64
	known   map[string]bool
}

// Snapshot reads the profile at now. A nil profile is an empty snapshot.
func (p *Profile) Snapshot(now time.Time) Snapshot {
	now = normalizeAt(now)
	s := Snapshot{
		now: now, tracks: map[string]TrackPreference{}, artists: map[string]float64{},
		genres: map[string]float64{}, known: map[string]bool{},
	}
	if p == nil {
		return s
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, tr := range p.data.Tracks {
		state := tr.signalState.at(now)
		s.tracks[key] = TrackPreference{
			Long: state.Long, Short: state.Short, Score: state.score(),
			Liked: tr.Liked, Favorite: tr.Favorite, Disliked: tr.Disliked, Plays: tr.Plays, Skips: tr.Skips,
		}
	}
	for key, state := range p.data.Artists {
		state = state.at(now)
		s.artists[key] = state.score()
		s.known["artist:"+key] = true
	}
	for key, state := range p.data.Genres {
		state = state.at(now)
		s.genres[key] = state.score()
		s.known["genre:"+key] = true
	}
	return s
}

// Track returns what the snapshot knows of track.
func (s Snapshot) Track(track media.Track) TrackPreference {
	return s.tracks[profileTrackKey(track)]
}

// Artist returns the preference of an artist, positive for liked and
// negative for skipped or disliked.
func (s Snapshot) Artist(name string) float64 { return s.artists[normalizeName(name)] }

// Genre returns the preference of a genre.
func (s Snapshot) Genre(name string) float64 { return s.genres[normalizeName(name)] }

// HasArtist reports whether the profile has any signal of an artist.
func (s Snapshot) HasArtist(name string) bool {
	name = normalizeName(name)
	if name == "" {
		return false
	}
	return s.known["artist:"+name]
}

// HasGenre reports whether the profile has any signal of a genre.
func (s Snapshot) HasGenre(name string) bool {
	name = normalizeName(name)
	if name == "" {
		return false
	}
	return s.known["genre:"+name]
}

// Disliked reports whether track is disliked.
func (s Snapshot) Disliked(track media.Track) bool { return s.Track(track).Disliked }

// Empty reports whether the profile holds no signal.
func (s Snapshot) Empty() bool {
	return len(s.tracks) == 0 && len(s.artists) == 0 && len(s.genres) == 0
}
