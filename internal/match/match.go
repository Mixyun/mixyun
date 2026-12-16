// Package match finds a Spotify track's recording on YouTube Music, so
// that Spotify tracks play through MixMusic's own player, with its
// equalizer, crossfade and visualizer, and without Spotify Premium.
package match

import (
	"context"
	"errors"
	"strings"
	"sync"

	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// Threshold is the lowest score of a match MixMusic plays.
const Threshold = 0.6

// threshold keeps the package's older name for Threshold.
const threshold = Threshold

// ErrNoMatch is returned when YouTube Music has no recording close enough.
var ErrNoMatch = errors.New("no matching recording found on YouTube Music")

// ErrLocal is returned for a track on the user's computer, which is never
// looked for on YouTube Music: MixMusic plays it from its file.
var ErrLocal = errors.New("a track on this computer isn't looked for on YouTube Music")

// Searcher searches YouTube Music.
type Searcher interface {
	Search(ctx context.Context, query string, filter youtube.Filter) ([]media.Item, error)
}

// Matcher matches tracks, remembering the matches it found.
type Matcher struct {
	YouTube Searcher
	// Fallback, when set, is searched when YouTube found no match, or
	// failed: NetEase Cloud Music first, then YouTube Music itself.
	Fallback Searcher
	// Known keeps the matches found, by the ID of the matched track.
	Known *store.File[map[string]media.Track]

	mu       sync.Mutex
	inflight map[string]chan struct{}
}

// New returns a matcher searching yt and remembering matches in known.
func New(yt Searcher, known *store.File[map[string]media.Track]) *Matcher {
	return &Matcher{YouTube: yt, Known: known, inflight: map[string]chan struct{}{}}
}

// Match returns the YouTube Music track of the same recording as t.
func (m *Matcher) Match(ctx context.Context, t media.Track) (media.Track, error) {
	t.Source = t.RecordingSource()
	switch t.Source.Info().Playback {
	case media.NativeStream:
		return t, nil
	case media.LocalFile, media.NASFile, media.JellyfinFile:
		return media.Track{}, ErrLocal
	case media.SpotifyPlayback: // Use a cached match or search below.
	default:
		return media.Track{}, media.ErrBadID
	}
	if found, ok := m.known(t.ID); ok {
		return found, nil
	}
	// One search per track, however many ask at once.
	m.mu.Lock()
	wait, running := m.inflight[t.ID]
	if !running {
		wait = make(chan struct{})
		m.inflight[t.ID] = wait
	}
	m.mu.Unlock()
	if running {
		select {
		case <-wait:
			if found, ok := m.known(t.ID); ok {
				return found, nil
			}
			return media.Track{}, ErrNoMatch
		case <-ctx.Done():
			return media.Track{}, ctx.Err()
		}
	}
	defer func() {
		m.mu.Lock()
		delete(m.inflight, t.ID)
		m.mu.Unlock()
		close(wait)
	}()

	found, err := m.search(ctx, t)
	if err != nil {
		return media.Track{}, err
	}
	if m.Known != nil {
		m.Known.Update(func(known *map[string]media.Track) error {
			if *known == nil {
				*known = map[string]media.Track{}
			}
			(*known)[t.ID] = found
			return nil
		})
	}
	return found, nil
}

// Forget drops the match of a track, for when the user says it is wrong.
func (m *Matcher) Forget(trackID string) error {
	if m.Known == nil {
		return nil
	}
	return m.Known.Update(func(known *map[string]media.Track) error {
		delete(*known, trackID)
		return nil
	})
}

// Matched returns the YouTube Music track matched to t without searching:
// t itself for a YouTube Music track, the match found before for others,
// if any.
func (m *Matcher) Matched(t media.Track) (media.Track, bool) {
	t.Source = t.RecordingSource()
	switch t.Source.Info().Playback {
	case media.NativeStream:
		return t, true
	case media.SpotifyPlayback:
		return m.known(t.ID)
	}
	return media.Track{}, false
}

func (m *Matcher) known(id string) (media.Track, bool) {
	if m.Known == nil {
		return media.Track{}, false
	}
	found, ok := m.Known.Get()[id]
	return found, ok
}

// search looks for t with the searcher, then with the fallback.
func (m *Matcher) search(ctx context.Context, t media.Track) (media.Track, error) {
	found, err := m.searchIn(ctx, m.YouTube, t)
	if err == nil || m.Fallback == nil || ctx.Err() != nil {
		return found, err
	}
	found, fbErr := m.searchIn(ctx, m.Fallback, t)
	if fbErr == nil || errors.Is(err, ErrNoMatch) {
		return found, fbErr
	}
	if errors.Is(fbErr, ErrNoMatch) {
		return found, err
	}
	return found, errors.Join(err, fbErr)
}

// searchIn looks for t with one searcher, among songs, then among videos.
func (m *Matcher) searchIn(ctx context.Context, searcher Searcher, t media.Track) (media.Track, error) {
	query := t.Title
	if len(t.Artists) > 0 {
		query += " " + t.Artists[0].Name
	}
	var errs []error
	for _, filter := range []youtube.Filter{youtube.FilterSongs, youtube.FilterVideos} {
		items, err := searcher.Search(ctx, query, filter)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if best, ok := Best(t, items); ok {
			return best, nil
		}
	}
	if len(errs) == 2 {
		return media.Track{}, errors.Join(errs...)
	}
	return media.Track{}, ErrNoMatch
}

// Best returns the candidate closest to t, if one is close enough and its
// title does not name another recording. A candidate whose titles cannot
// tell it from t is not returned: weak evidence stays out of the way.
func Best(t media.Track, candidates []media.Item) (media.Track, bool) {
	best, v := BestVerdict(t, candidates)
	return best, v == VerdictSame
}

// BestVerdict returns the candidate closest to t and what its title tells
// of the recording: the closest one that is not another recording, and
// VerdictUncertain when only such a one is close enough, so that a caller
// can ask the user instead of playing the wrong audio.
func BestVerdict(t media.Track, candidates []media.Item) (media.Track, Verdict) {
	var same, unsure media.Track
	sameScore, unsureScore := 0.0, 0.0
	for _, c := range candidates {
		if c.Kind != media.ItemTrack {
			continue
		}
		v, s := Judge(t, *c.Track)
		if s < threshold {
			continue
		}
		switch v {
		case VerdictSame:
			if s > sameScore {
				same, sameScore = *c.Track, s
			}
		case VerdictUncertain:
			if s > unsureScore {
				unsure, unsureScore = *c.Track, s
			}
		}
	}
	if sameScore > 0 {
		return same, VerdictSame
	}
	if unsureScore > 0 {
		return unsure, VerdictUncertain
	}
	return media.Track{}, VerdictDifferent
}

// Score rates how likely candidate is the recording of t, from 0 to 1, by
// their titles, artists, durations, albums and ISRCs. Evaluate returns the
// same score with its dimensions and the version verdict.
func Score(t, candidate media.Track) float64 { return Evaluate(t, candidate).Score }

// artistScore rates whether the candidate is by one of the artists, by its
// artists, or failing that its title, as "Artist - Song" videos have it.
func artistScore(artists []media.Ref, candidate media.Track) float64 {
	if len(artists) == 0 {
		return 0.5
	}
	theirs := normalize(candidate.ArtistNames() + " " + candidate.Title)
	best := 0.0
	for _, a := range artists {
		name := normalize(a.Name)
		if name == "" {
			continue
		}
		if strings.Contains(theirs, name) {
			return 1
		}
		best = max(best, similarity(words(name), words(theirs)))
	}
	return best
}

// durationScore rates how close two durations are; 0.5 when one is
// unknown.
func durationScore(a, b int) float64 {
	if a == 0 || b == 0 {
		return 0.5
	}
	d := max(a-b, b-a)
	switch {
	case d <= 2000:
		return 1
	case d <= 5000:
		return 0.8
	case d <= 10000:
		return 0.5
	case d <= 20000:
		return 0.2
	}
	return 0
}

// CleanTitle removes from a title what names the release or an upload
// rather than the song, such as "(Remastered 2011)" or "[Official Video]",
// and the artists a feat. clause names. Unlike ParseVersion it keeps the
// marks of another recording, such as "(Live)" or "(Remix)", so that Song
// can still tell those uploads apart by their extra words.
func CleanTitle(s string) string {
	rest := strings.TrimSpace(norm.NFKC.String(s))
	original := rest
	for range 6 {
		head, tail, bracketed, ok := cutTrailing(rest)
		if !ok || strings.TrimSpace(tail) == "" {
			break
		}
		if _, ok := featuredOf(tail, bracketed); ok {
			rest = head
			continue
		}
		if m, ok := markOf(tail); ok {
			if m.family == VersionRemaster || m.family == VersionEdit {
				rest = head
				continue
			}
			break
		}
		if isNoise(tail) {
			rest = head
			continue
		}
		break
	}
	if _, head, ok := cutInlineFeat(rest); ok {
		rest = head
	}
	if _, head, ok := cutBracketWith(rest); ok {
		rest = head
	}
	base := strings.TrimSpace(strings.Trim(rest, " \t-–—:|·"))
	if base == "" {
		return original
	}
	return base
}

func words(s string) []string { return strings.Fields(normalize(s)) }

// similarity is the share of the words of the shorter list that the other
// has.
func similarity(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	set := map[string]bool{}
	for _, w := range b {
		set[w] = true
	}
	shared := 0
	for _, w := range a {
		if set[w] {
			shared++
		}
	}
	return float64(shared) / float64(len(a))
}
