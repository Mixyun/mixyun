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

// contribution is one signal the listener gave, with the weight it carried
// when recorded and when. Its weight fades with the two half-lives from
// that moment, so taking it back later removes exactly what it added, not
// the raw weight from a total that has faded since.
type contribution struct {
	Signal Signal    `json:"signal"`
	Weight float64   `json:"weight"`
	At     time.Time `json:"at"`
}

// entityContribution is one track's signal as the preference of an artist
// or a genre. Track names the track it came from, so undoing or forgetting
// that track takes out its share, whatever has been recorded since.
type entityContribution struct {
	Track  string    `json:"track,omitempty"`
	Weight float64   `json:"weight"`
	At     time.Time `json:"at"`
}

// signalState is an entity's preference at one time: its long term fades
// with LongHalfLife and its short term with ShortHalfLife.
type signalState struct {
	Long  float64
	Short float64
}

// score weighs the long term more than the short one, so a song liked for
// months stays ahead of one liked once yesterday.
func (s signalState) score() float64 { return 0.6*s.Long + 0.4*s.Short }

func decay(value float64, elapsed, halfLife time.Duration) float64 {
	if value == 0 || elapsed <= 0 || halfLife <= 0 {
		return value
	}
	return value * math.Pow(0.5, float64(elapsed)/float64(halfLife))
}

// fades sums what a list of weighted moments is worth at now.
func fades(list []entityContribution, now time.Time) signalState {
	var s signalState
	for _, c := range list {
		elapsed := now.Sub(c.At)
		s.Long += decay(c.Weight, elapsed, LongHalfLife)
		s.Short += decay(c.Weight, elapsed, ShortHalfLife)
	}
	return s
}

// stateAt sums a track's contributions at now.
func (t trackState) stateAt(now time.Time) signalState {
	var s signalState
	for _, c := range t.Contributions {
		elapsed := now.Sub(c.At)
		s.Long += decay(c.Weight, elapsed, LongHalfLife)
		s.Short += decay(c.Weight, elapsed, ShortHalfLife)
	}
	return s
}

func (t trackState) has(signal Signal) bool {
	return slices.ContainsFunc(t.Contributions, func(c contribution) bool { return c.Signal == signal })
}

func (t trackState) count(signal Signal) int {
	n := 0
	for _, c := range t.Contributions {
		if c.Signal == signal {
			n++
		}
	}
	return n
}

type trackState struct {
	// Artists and Genre are those of the track when its first signal was
	// recorded, so undoing or forgetting it takes its share out of the same
	// entities it was added to.
	Moods         []string       `json:"moods,omitempty"`
	Artists       []string       `json:"artists,omitempty"`
	Genre         string         `json:"genre,omitempty"`
	Contributions []contribution `json:"contributions,omitempty"`
}

type profileData struct {
	Tracks  map[string]trackState           `json:"tracks,omitempty"`
	Artists map[string][]entityContribution `json:"artists,omitempty"`
	Genres  map[string][]entityContribution `json:"genres,omitempty"`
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
		Artists: make(map[string][]entityContribution),
		Genres:  make(map[string][]entityContribution),
	}
}

func (d profileData) normalized() profileData {
	if d.Tracks == nil {
		d.Tracks = make(map[string]trackState)
	}
	if d.Artists == nil {
		d.Artists = make(map[string][]entityContribution)
	}
	if d.Genres == nil {
		d.Genres = make(map[string][]entityContribution)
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

// fillEntities records the track's artists and genre the first time a
// signal of it is kept.
func fillEntities(tr *trackState, track media.Track) {
	if len(tr.Artists) == 0 {
		for _, ref := range track.Artists {
			if name := normalizeName(ref.Name); name != "" && !slices.Contains(tr.Artists, name) {
				tr.Artists = append(tr.Artists, name)
			}
		}
	}
	if len(tr.Moods) == 0 {
		tr.Moods = slices.Clone(track.Moods)
	}
	if tr.Genre == "" {
		tr.Genre = normalizeName(track.Genre)
	}
}

// addContribution keeps c on the track and its weight on each of the
// track's artists and its genre, as recorded with the track.
func addContribution(d *profileData, key string, tr *trackState, c contribution) {
	tr.Contributions = append(tr.Contributions, c)
	ec := entityContribution{Track: key, Weight: c.Weight, At: c.At}
	for _, artist := range tr.Artists {
		d.Artists[artist] = append(d.Artists[artist], ec)
	}
	if tr.Genre != "" {
		d.Genres[tr.Genre] = append(d.Genres[tr.Genre], ec)
	}
}

// removeContribution takes the latest contribution of signal out of the
// track, and its share out of each of the track's artists and its genre.
func removeContribution(d *profileData, key string, tr *trackState, signal Signal) bool {
	idx := -1
	for i := len(tr.Contributions) - 1; i >= 0; i-- {
		if tr.Contributions[i].Signal == signal {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	c := tr.Contributions[idx]
	tr.Contributions = slices.Delete(tr.Contributions, idx, idx+1)
	ec := entityContribution{Track: key, Weight: c.Weight, At: c.At}
	for _, artist := range tr.Artists {
		list := removeEntity(d.Artists[artist], ec)
		if len(list) == 0 {
			delete(d.Artists, artist)
		} else {
			d.Artists[artist] = list
		}
	}
	if tr.Genre != "" {
		list := removeEntity(d.Genres[tr.Genre], ec)
		if len(list) == 0 {
			delete(d.Genres, tr.Genre)
		} else {
			d.Genres[tr.Genre] = list
		}
	}
	return true
}

// removeEntity takes one contribution equal to ec out of list.
func removeEntity(list []entityContribution, ec entityContribution) []entityContribution {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Track == ec.Track && list[i].Weight == ec.Weight && list[i].At.Equal(ec.At) {
			return slices.Delete(list, i, i+1)
		}
	}
	return list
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
		switch signal {
		case SignalLike:
			if tr.has(SignalLike) {
				return false
			}
			fillEntities(&tr, track)
			removeContribution(d, key, &tr, SignalDislike)
			addContribution(d, key, &tr, contribution{Signal: SignalLike, Weight: signalWeight(SignalLike), At: at})
		case SignalFavorite:
			if tr.has(SignalFavorite) {
				return false
			}
			fillEntities(&tr, track)
			removeContribution(d, key, &tr, SignalDislike)
			addContribution(d, key, &tr, contribution{Signal: SignalFavorite, Weight: signalWeight(SignalFavorite), At: at})
		case SignalDislike:
			if tr.has(SignalDislike) {
				return false
			}
			fillEntities(&tr, track)
			removeContribution(d, key, &tr, SignalLike)
			removeContribution(d, key, &tr, SignalFavorite)
			addContribution(d, key, &tr, contribution{Signal: SignalDislike, Weight: signalWeight(SignalDislike), At: at})
		default:
			fillEntities(&tr, track)
			addContribution(d, key, &tr, contribution{Signal: signal, Weight: signalWeight(signal), At: at})
		}
		d.Tracks[key] = tr
		return true
	})
}

// Undo takes a signal back: a like, favorite or dislike flag, or one
// complete or skip count. It removes what that signal added, faded as it
// would have faded had it never been recorded, so the remaining preference
// equals the one of the other signals alone. Undoing a signal the track has
// not had does nothing.
func (p *Profile) Undo(track media.Track, signal Signal, at time.Time) error {
	if p == nil {
		return nil
	}
	if !validSignal(signal) {
		return fmt.Errorf("recommend: unknown signal %q", signal)
	}
	return p.update(func(d *profileData) bool {
		key := profileTrackKey(track)
		tr, ok := d.Tracks[key]
		if !ok {
			return false
		}
		if !removeContribution(d, key, &tr, signal) {
			return false
		}
		if len(tr.Contributions) == 0 {
			delete(d.Tracks, key)
		} else {
			d.Tracks[key] = tr
		}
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
	return p.data.Tracks[id].has(SignalDislike)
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

// ForgetTrack forgets a song and takes its share out of the artists and
// genre it was recorded with, leaving the rest of their preference as if
// the song had never been recorded.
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
	for _, c := range tr.Contributions {
		ec := entityContribution{Track: id, Weight: c.Weight, At: c.At}
		for _, artist := range tr.Artists {
			list := removeEntity(p.data.Artists[artist], ec)
			if len(list) == 0 {
				delete(p.data.Artists, artist)
			} else {
				p.data.Artists[artist] = list
			}
		}
		if tr.Genre != "" {
			list := removeEntity(p.data.Genres[tr.Genre], ec)
			if len(list) == 0 {
				delete(p.data.Genres, tr.Genre)
			} else {
				p.data.Genres[tr.Genre] = list
			}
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
		state := tr.stateAt(now)
		out = append(out, Preference{
			Kind: "track", Key: key, Long: state.Long, Short: state.Short, Score: state.score(),
			Liked: tr.has(SignalLike), Favorite: tr.has(SignalFavorite), Disliked: tr.has(SignalDislike),
			Plays: tr.count(SignalComplete), Skips: tr.count(SignalSkip),
		})
	}
	for key, list := range p.data.Artists {
		state := fades(list, now)
		out = append(out, Preference{Kind: "artist", Key: key, Long: state.Long, Short: state.Short, Score: state.score()})
	}
	for key, list := range p.data.Genres {
		state := fades(list, now)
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
	moods   map[string][]string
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
		moods: map[string][]string{},
		now:   now, tracks: map[string]TrackPreference{}, artists: map[string]float64{},
		genres: map[string]float64{}, known: map[string]bool{},
	}
	if p == nil {
		return s
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, tr := range p.data.Tracks {
		state := tr.stateAt(now)
		if len(tr.Moods) > 0 {
			s.moods[key] = tr.Moods
		}
		s.tracks[key] = TrackPreference{
			Long: state.Long, Short: state.Short, Score: state.score(),
			Liked: tr.has(SignalLike), Favorite: tr.has(SignalFavorite), Disliked: tr.has(SignalDislike),
			Plays: tr.count(SignalComplete), Skips: tr.count(SignalSkip),
		}
	}
	for key, list := range p.data.Artists {
		s.artists[key] = fades(list, now).score()
		s.known["artist:"+key] = true
	}
	for key, list := range p.data.Genres {
		s.genres[key] = fades(list, now).score()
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
