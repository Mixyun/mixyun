// Package lyricssources implements Mixyun's lyrics source ordering, ranking,
// local file lyrics reading, and NetEase YRC/LRC parsing/alignment without
// depending on MyGo.
package lyricssources

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/tags"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/lyrics"
)

// NetEaseSource names NetEase Cloud Music as the source of lyrics.
const NetEaseSource = "NetEase Cloud Music"

// ErrNotAsked indicates a source of lyrics was skipped for this track (e.g.
// BetterLyrics for a track without an album).
var ErrNotAsked = errors.New("lyrics: not asked")

// Lookup queries one lyrics source for track using query q.
type Lookup func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error)

// Ask queries enabled sources in set.SourceOrder() order and returns the best
// result according to BetterLyrics. Lookups not named by the settings' source
// order, as those of a plugin that adds a source key of its own, are asked
// after the known sources, in key order: native sources come first.
func Ask(ctx context.Context, track media.Track, q lyrics.Query, set settings.Lyrics, lookups map[string]Lookup) (lyrics.Lyrics, error) {
	var best lyrics.Lyrics
	found, note := false, ""
	var errs []error
	order := set.SourceOrder()
	asked := make(map[string]bool, len(order))
	askOne := func(key string) bool {
		l, err := lookups[key](ctx, track, q)
		if err != nil {
			if !IsNone(err) && !errors.Is(err, lyrics.ErrNotFoundYet) {
				log.Printf("mixmusic: the lyrics of %s, on %s: %v", track.ID, key, err)
			}
			errs = append(errs, err)
			return false
		}
		if l.Note != "" && !l.Synced {
			note = l.Note
		}
		if !found || BetterLyrics(l, best, set.LyricsPreferWords) {
			best, found = l, true
		}
		return best.Instrumental || best.Synced && (!set.LyricsPreferWords || best.WordTimed())
	}
	for _, s := range order {
		asked[s.Key] = true
		ask := lookups[s.Key]
		if s.Off || ask == nil {
			continue
		}
		if askOne(s.Key) {
			break
		}
	}
	if !(found && (best.Instrumental || best.Synced && (!set.LyricsPreferWords || best.WordTimed()))) {
		var extra []string
		for key, ask := range lookups {
			if !asked[key] && ask != nil {
				extra = append(extra, key)
			}
		}
		slices.Sort(extra)
		for _, key := range extra {
			if askOne(key) {
				break
			}
		}
	}
	if !found {
		return lyrics.Lyrics{}, LookupFailure(errs)
	}
	if note != "" && !best.Synced && best.Note == "" {
		best.Note = note
	}
	return best, nil
}

// BetterLyrics reports whether l (from a later source) beats best.
func BetterLyrics(l, best lyrics.Lyrics, preferWords bool) bool {
	rank := func(l lyrics.Lyrics) int {
		switch {
		case l.Synced && preferWords && l.WordTimed():
			return 2
		case l.Synced:
			return 1
		}
		return 0
	}
	if a, b := rank(l), rank(best); a != b {
		return a > b
	}
	return !l.Synced && len(l.Lines) > len(best.Lines)
}

// IsNone reports whether err means a source had no lyrics or was skipped rather
// than being unreachable.
func IsNone(err error) bool {
	return errors.Is(err, lyrics.ErrNotFound) || errors.Is(err, ErrNotAsked) ||
		errors.Is(err, youtube.ErrNotFound) || errors.Is(err, match.ErrNoMatch) || errors.Is(err, stream.ErrNoCaptions)
}

// LookupFailure summarizes errors across queried sources into ErrNotFound,
// ErrUnavailable, or ErrNotFoundYet.
func LookupFailure(errs []error) error {
	var none, down []error
	for _, err := range errs {
		switch {
		case errors.Is(err, ErrNotAsked):
		case errors.Is(err, lyrics.ErrNotFoundYet):
			none, down = append(none, err), append(down, err)
		case IsNone(err):
			none = append(none, err)
		default:
			down = append(down, err)
		}
	}
	switch {
	case len(down) == 0:
		return lyrics.ErrNotFound
	case len(none) == 0:
		return Unreached(down)
	}
	return fmt.Errorf("%w (%v)", lyrics.ErrNotFoundYet, Unreached(errs))
}

// Unreached wraps source errors and matches lyrics.ErrUnavailable.
type Unreached []error

func (e Unreached) Error() string {
	parts := make([]string, len(e))
	for i, err := range e {
		parts[i] = err.Error()
	}
	return strings.Join(parts, "; ")
}

func (e Unreached) Unwrap() []error      { return e }
func (e Unreached) Is(target error) bool { return target == lyrics.ErrUnavailable }

// SetupKey returns a cache key capturing the settings that affect lyrics lookup.
func SetupKey(set settings.Lyrics) string {
	var b strings.Builder
	for _, s := range set.SourceOrder() {
		b.WriteString(s.Key)
		if s.Off {
			b.WriteString("-")
		}
		b.WriteString(" ")
	}
	if set.LyricsPreferWords {
		b.WriteString("words ")
	}
	if set.LyricsTimeVideos {
		b.WriteString("timed ")
	}
	b.WriteString(set.LyricsCaptionLanguage)
	return b.String()
}

// Query builds a lyrics.Query for track t.
func Query(t media.Track) lyrics.Query {
	q := lyrics.Query{
		Title:    match.CleanTitle(t.Title),
		Duration: time.Duration(t.DurationMs) * time.Millisecond,
	}
	if len(t.Artists) > 0 {
		q.Artist = t.Artists[0].Name
	}
	if t.Album != nil {
		q.Album = t.Album.Name
	}
	return q
}

// ParseNetEase converts a NetEase SongLyrics response into lyrics.Lyrics.
func ParseNetEase(found netease.SongLyrics) (lyrics.Lyrics, bool) {
	if found.PureMusic {
		return lyrics.Lyrics{Instrumental: true, Lines: []lyrics.Line{}, Source: NetEaseSource}, true
	}
	lines := lyrics.ParseYRC(found.YRC)
	if len(lines) < 2 {
		lines = lyrics.ParseLRC(found.LRC)
	}
	if len(lines) < 2 {
		return lyrics.Lyrics{}, false
	}
	l := lyrics.Lyrics{Synced: true, Lines: lines, Source: NetEaseSource}
	l.Language = lyrics.GuessLanguage(l.Lines)
	return l, true
}

// AlignNetEaseTranslation aligns NetEase's built-in Chinese translation and
// romanization to l's lines.
func AlignNetEaseTranslation(found netease.SongLyrics, l lyrics.Lyrics, to string) (lyrics.Translation, bool) {
	meaning, roman := found.Translation, found.Roman
	if len(l.Lines) > 0 && l.Lines[0].Words != nil {
		meaning, roman = cmp.Or(found.YRCTranslation, meaning), cmp.Or(found.YRCRoman, roman)
	}
	meanings, romans := lyrics.AlignLRC(l.Lines, meaning), lyrics.AlignLRC(l.Lines, roman)
	tr := lyrics.Translation{From: l.Language, To: to, Lines: make([]lyrics.TranslatedLine, len(l.Lines))}
	some := false
	for i, line := range l.Lines {
		if meanings[i] != line.Text {
			tr.Lines[i].Text = meanings[i]
		}
		if romans[i] != line.Text {
			tr.Lines[i].Romanized = romans[i]
		}
		some = some || tr.Lines[i].Text != "" || tr.Lines[i].Romanized != ""
	}
	return tr, some
}

// MaxLRC bounds the bytes of a .lrc file that is read.
const MaxLRC = 1 << 20

// LocalLyrics reads synced or plain lyrics from .lrc files beside paths or from
// embedded tags in those files.
func LocalLyrics(paths []string) (lyrics.Lyrics, bool) {
	var best lyrics.Lyrics
	found := false
	take := func(text, source string) bool {
		l, ok := lyrics.FromText(text, source)
		if ok && (!found || l.Synced) {
			best, found = l, true
		}
		return ok && l.Synced
	}
	for _, path := range paths {
		if text, name := LRCBeside(path); text != "" && take(text, name) {
			break
		}
		t := LyricsTags(path)
		if take(t.SyncedLyrics, filepath.Base(path)) || take(t.Lyrics, filepath.Base(path)) {
			break
		}
	}
	if !found {
		return lyrics.Lyrics{}, false
	}
	if best.Language == "" {
		best.Language = lyrics.GuessLanguage(best.Lines)
	}
	return best, true
}

// LRCBeside returns the text and filename of the .lrc file beside path.
func LRCBeside(path string) (text, name string) {
	dir, file := filepath.Dir(path), filepath.Base(path)
	exact := strings.TrimSuffix(file, filepath.Ext(file)) + ".lrc"
	want := norm.NFC.String(exact)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	for _, d := range entries {
		if n := d.Name(); !d.IsDir() && strings.EqualFold(norm.NFC.String(n), want) && (name == "" || n == exact) {
			name = n
		}
	}
	if name == "" {
		return "", ""
	}
	f, err := store.OpenShared(filepath.Join(dir, name))
	if err != nil {
		return "", ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxLRC+1))
	if err != nil || len(b) > MaxLRC {
		return "", ""
	}
	return lyrics.DecodeText(b), name
}

// LyricsTags reads embedded lyrics tags from the audio file at path.
func LyricsTags(path string) (t tags.Tags) {
	defer func() {
		if recover() != nil {
			t = tags.Tags{}
		}
	}()
	f, err := store.OpenShared(path)
	if err != nil {
		return tags.Tags{}
	}
	defer f.Close()
	t, _ = tags.Read(f)
	return t
}
