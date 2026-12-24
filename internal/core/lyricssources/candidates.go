package lyricssources

// This file lists and ranks the lyrics candidates of a track. A candidate
// is one source's answer with the details a listener (or a rematch) needs:
// where it came from, its language, whether the source has a translation
// or romanization, how its timeline is timed, and how well the recording
// it names matches the track's own identity (title, artist, duration and
// recording version).
//
// The scoring is deliberately simple and explainable: a source that names
// the record it matched (LRCLIB does) is scored with match.JudgeLyrics, then
// multiplied by a version factor: 1 for the same recording, 0.25 for
// another version (a live take, a remix, an instrumental). A source that
// names no record has no evidence against it, scores a neutral 0.5 and is
// eligible for the automatic path.

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// Timeline says how a candidate's lines are timed.
type Timeline string

const (
	// TimelineWord is timed word by word.
	TimelineWord Timeline = "word"
	// TimelineLine is timed line by line.
	TimelineLine Timeline = "line"
	// TimelinePlain has no times.
	TimelinePlain Timeline = "plain"
	// TimelineInstrumental is a track a source marks as instrumental.
	TimelineInstrumental Timeline = "instrumental"
)

// TimelineOf returns how the lyrics l are timed.
func TimelineOf(l lyrics.Lyrics) Timeline {
	switch {
	case l.Instrumental:
		return TimelineInstrumental
	case l.Synced && l.WordTimed():
		return TimelineWord
	case l.Synced:
		return TimelineLine
	}
	return TimelinePlain
}

// MatchVerdict tells what the record a source matched says about the
// track's own recording.
type MatchVerdict string

const (
	// VerdictSame names the track's own recording, or the same version of
	// the song.
	VerdictSame MatchVerdict = "same"
	// VerdictUnknown means the source named no record, so there is no
	// evidence against it.
	VerdictUnknown MatchVerdict = "unknown"
	// VerdictUncertain means the record matches the song but not clearly
	// enough to show without asking (a close but different length or
	// artist, for example).
	VerdictUncertain MatchVerdict = "uncertain"
	// VerdictDifferent names another recording of the song: another
	// version (live, remix, instrumental), or another song.
	VerdictDifferent MatchVerdict = "different"
)

// The recording versions candidates are classified into.
const (
	VersionStudio       = "studio"
	VersionLive         = "live"
	VersionInstrumental = "instrumental"
	VersionRemix        = "remix"
	VersionAcoustic     = "acoustic"
	VersionCover        = "cover"
	VersionDemo         = "demo"
	VersionAltered      = "altered"
)

var versionPatterns = []struct {
	version string
	re      *regexp.Regexp
}{
	{VersionInstrumental, regexp.MustCompile(`(?i)\b(instrumental|off[\s-]?vocal|karaoke|backing track)\b|伴奏`)},
	{VersionLive, regexp.MustCompile(`(?i)\b(live|in concert|concert)\b`)},
	{VersionRemix, regexp.MustCompile(`(?i)\b(remix|rmx|club mix|extended mix|bootleg)\b`)},
	{VersionAcoustic, regexp.MustCompile(`(?i)\b(acoustic|unplugged)\b`)},
	{VersionCover, regexp.MustCompile(`(?i)\bcover\b`)},
	{VersionDemo, regexp.MustCompile(`(?i)\bdemo\b`)},
	{VersionAltered, regexp.MustCompile(`(?i)\b(sped[\s-]?up|speed[\s-]?up|slowed|nightcore|reverb)\b`)},
}

// RecordingVersion returns the version a title names: studio for a plain
// title, or live, instrumental, remix, acoustic, cover, demo or altered
// when the title says so. "Remastered" and "Radio Edit" stay studio: they
// are release notes, not another recording. "" for an empty title.
func RecordingVersion(title string) string {
	if strings.TrimSpace(title) == "" {
		return ""
	}
	for _, p := range versionPatterns {
		if p.re.MatchString(title) {
			return p.version
		}
	}
	return VersionStudio
}

// Candidate is one source's lyrics of a track, with the metadata a
// listener can choose by. Lyrics itself is not written to JSON, which
// keeps the list light for the windows.
type Candidate struct {
	Key             string       `json:"key"`
	Source          string       `json:"source"`
	Language        string       `json:"language,omitempty"`
	Timeline        Timeline     `json:"timeline"`
	Lines           int          `json:"lines"`
	HasTranslation  bool         `json:"hasTranslation"`
	HasRomanization bool         `json:"hasRomanization"`
	Quality         float64      `json:"quality"`
	Match           MatchVerdict `json:"match"`
	Version         string       `json:"version,omitempty"`
	// RecordingID names the recording on the source, when the source or a
	// match named one; "" for sources that don't. A saved preference uses
	// it to fetch the same recording again.
	RecordingID string        `json:"recordingId,omitempty"`
	Lyrics      lyrics.Lyrics `json:"-"`
}

// CandidateInfo is source-specific metadata a candidate carries besides
// its lyrics: whether the source has a translation or romanization, and
// the recording the source matched, when the lyrics themselves don't say.
type CandidateInfo struct {
	HasTranslation  bool
	HasRomanization bool
	MatchedTitle    string
	MatchedArtist   string
	MatchedDuration int
	Version         string
	RecordingID     string
}

// NewCandidate builds a candidate of source key from l and info. Missing
// metadata (language, timeline, line count) is filled from l.
func NewCandidate(key string, l lyrics.Lyrics, info CandidateInfo) Candidate {
	if info.MatchedTitle != "" {
		l.MatchedTitle = info.MatchedTitle
	}
	if info.MatchedArtist != "" {
		l.MatchedArtist = info.MatchedArtist
	}
	if info.MatchedDuration > 0 {
		l.MatchedDurationMs = info.MatchedDuration
	}
	if l.Language == "" {
		l.Language = lyrics.GuessLanguage(l.Lines)
	}
	c := Candidate{
		Key:             key,
		Source:          l.Source,
		Language:        l.Language,
		Timeline:        TimelineOf(l),
		Lines:           len(l.Lines),
		HasTranslation:  info.HasTranslation,
		HasRomanization: info.HasRomanization,
		Version:         info.Version,
		RecordingID:     info.RecordingID,
		Lyrics:          l,
	}
	if c.Source == "" {
		c.Source = key
	}
	if c.Version == "" && l.MatchedTitle != "" {
		c.Version = RecordingVersion(l.MatchedTitle)
	}
	return c
}

// MatchScore is the explainable score of a candidate against a track.
type MatchScore struct {
	// Recording is match.JudgeLyrics of the track and the record the source
	// named: title, artist and duration, 0 to 1.
	Recording float64 `json:"recording"`
	// VersionFactor is 1 for the same version, 0.25 for another version.
	VersionFactor float64 `json:"versionFactor"`
	// Total is Recording × VersionFactor.
	Total   float64      `json:"total"`
	Verdict MatchVerdict `json:"verdict"`
	Reason  string       `json:"reason"`
}

// ScoreCandidate scores c against track. A source that named no record
// scores a neutral 0.5 and VerdictUnknown; one that named a record is
// scored by match.JudgeLyrics and its recording version.
func ScoreCandidate(track media.Track, c Candidate) MatchScore {
	l := c.Lyrics
	if l.MatchedTitle == "" {
		return MatchScore{
			Recording:     0.5,
			VersionFactor: 1,
			Total:         0.5,
			Verdict:       VerdictUnknown,
			Reason:        "source named no recording",
		}
	}
	rec := media.Track{Title: l.MatchedTitle, DurationMs: l.MatchedDurationMs}
	if l.MatchedArtist != "" {
		rec.Artists = []media.Ref{{Name: l.MatchedArtist}}
	}
	track = lyricsRecording(track)
	identity, base := match.JudgeLyrics(track, rec)
	trackVersion := RecordingVersion(track.Title)
	candVersion := RecordingVersion(l.MatchedTitle)
	factor := 1.0
	reason := fmt.Sprintf("recording match %.2f", base)
	if trackVersion != "" && candVersion != "" && trackVersion != candVersion {
		factor = 0.25
		reason += fmt.Sprintf(", version %s vs %s", candVersion, trackVersion)
	}
	total := base * factor
	verdict := VerdictDifferent
	if factor == 1 && identity != match.VerdictDifferent {
		switch {
		case identity == match.VerdictSame && base >= 0.75:
			verdict = VerdictSame
		case base >= 0.45:
			verdict = VerdictUncertain
		}
	}
	return MatchScore{
		Recording:     base,
		VersionFactor: factor,
		Total:         total,
		Verdict:       verdict,
		Reason:        reason,
	}
}

// Scored returns c with its Quality, Match and Version filled from track.
func (c Candidate) Scored(track media.Track) Candidate {
	if c.Source == "" {
		c.Source = c.Lyrics.Source
	}
	if c.Source == "" {
		c.Source = c.Key
	}
	if c.Language == "" {
		c.Language = c.Lyrics.Language
		if c.Language == "" {
			c.Language = lyrics.GuessLanguage(c.Lyrics.Lines)
		}
	}
	if c.Timeline == "" {
		c.Timeline = TimelineOf(c.Lyrics)
	}
	if c.Lines == 0 {
		c.Lines = len(c.Lyrics.Lines)
	}
	if c.Version == "" && c.Lyrics.MatchedTitle != "" {
		c.Version = RecordingVersion(c.Lyrics.MatchedTitle)
	}
	score := ScoreCandidate(track, c)
	c.Quality = score.Total
	c.Match = score.Verdict
	return c
}

// AutoEligible reports whether the candidate may be shown without the user
// choosing it: it names the track's own recording, or names no record.
func (c Candidate) AutoEligible() bool {
	return c.Match == VerdictSame || c.Match == VerdictUnknown
}

// RematchThreshold is the lowest quality a same-recording candidate may
// have before an automatic match is considered weak.
const RematchThreshold = 0.6

// NeedsRematch reports whether an automatic pick of c should be re-checked
// against the other candidates: it names another version, is uncertain, or
// scored below RematchThreshold. A source that named no record is not
// evidence of a bad match and doesn't by itself ask for a rematch.
func (c Candidate) NeedsRematch() bool {
	switch c.Match {
	case VerdictUncertain, VerdictDifferent:
		return true
	case VerdictSame:
		return c.Quality < RematchThreshold
	}
	return false
}

// verdictClass orders candidates for the automatic path: the same
// recording first, then a source that named none, then uncertain, then
// another version.
func verdictClass(v MatchVerdict) int {
	switch v {
	case VerdictSame:
		return 0
	case VerdictUnknown:
		return 1
	case VerdictUncertain:
		return 2
	}
	return 3
}

// RankCandidates orders candidates for track, the best first. Each is
// scored first. The order is:
//
//  1. verdict: same recording, unknown, uncertain, another version;
//  2. higher match quality;
//  3. better lyrics by BetterLyrics (word-timed, synced, longer plain);
//  4. the user's source order;
//  5. the order given.
func RankCandidates(track media.Track, cands []Candidate, set settings.Lyrics) []Candidate {
	out := make([]Candidate, len(cands))
	for i, c := range cands {
		out[i] = c.Scored(track)
	}
	order := make(map[string]int, len(settings.LyricsSourceKeys)+2)
	for i, s := range set.SourceOrder() {
		order[s.Key] = i
	}
	rankOf := func(key string) int {
		if i, ok := order[key]; ok {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if c := cmp.Compare(verdictClass(a.Match), verdictClass(b.Match)); c != 0 {
			return c
		}
		if d := b.Quality - a.Quality; d > 1e-9 {
			return -1
		} else if d < -1e-9 {
			return 1
		}
		if BetterLyrics(a.Lyrics, b.Lyrics, set.LyricsPreferWords) {
			return -1
		}
		if BetterLyrics(b.Lyrics, a.Lyrics, set.LyricsPreferWords) {
			return 1
		}
		if c := cmp.Compare(rankOf(a.Key), rankOf(b.Key)); c != 0 {
			return c
		}
		return cmp.Compare(a.Key, b.Key)
	})
	return out
}

// ChooseCandidate returns the candidate to show from cands for track: the
// user's pin (source key) when one is given and it is not another version
// unless versionConfirmed, else the best auto-eligible candidate. When
// versionConfirmed is set and no auto-eligible candidate exists, the best
// candidate is returned even if it is another version.
func ChooseCandidate(track media.Track, cands []Candidate, set settings.Lyrics, pin string, versionConfirmed bool) (Candidate, bool) {
	ranked := RankCandidates(track, cands, set)
	if pin != "" {
		for _, c := range ranked {
			if c.Key != pin && c.Source != pin {
				continue
			}
			if versionConfirmed || c.Match != VerdictDifferent {
				return c, true
			}
		}
	}
	for _, c := range ranked {
		if c.AutoEligible() {
			return c, true
		}
	}
	if versionConfirmed && len(ranked) > 0 {
		return ranked[0], true
	}
	return Candidate{}, false
}

// Answer is one source's answer in Gather: its key, its lyrics when it
// found some, and its error otherwise.
type Answer struct {
	Key    string
	Lyrics lyrics.Lyrics
	Err    error
}

// Gather asks every enabled source of lookups for track, in the user's
// order and then the extra plugin keys in key order, without stopping at
// the first answer, and returns each answer in the order asked. It is the
// candidate-list counterpart of Ask.
func Gather(ctx context.Context, track media.Track, q lyrics.Query, set settings.Lyrics, lookups map[string]Lookup) []Answer {
	var out []Answer
	asked := make(map[string]bool, len(lookups))
	for _, s := range set.SourceOrder() {
		asked[s.Key] = true
		ask := lookups[s.Key]
		if s.Off || ask == nil {
			continue
		}
		l, err := ask(ctx, track, q)
		out = append(out, Answer{Key: s.Key, Lyrics: l, Err: err})
	}
	var extra []string
	for key, ask := range lookups {
		if !asked[key] && ask != nil {
			extra = append(extra, key)
		}
	}
	slices.Sort(extra)
	for _, key := range extra {
		l, err := lookups[key](ctx, track, q)
		out = append(out, Answer{Key: key, Lyrics: l, Err: err})
	}
	return out
}

// LocalCandidate is lyrics read from a local file: a .lrc beside it
// (Key "lrc") or its embedded tags (Key "local").
type LocalCandidate struct {
	Key    string
	Source string
	Lyrics lyrics.Lyrics
}

// LocalCandidates returns every lyrics candidate the local files paths
// hold, the .lrc beside each before its tags, in the order of paths. It
// doesn't choose among them; LocalLyrics does that for the automatic path.
func LocalCandidates(paths []string) []LocalCandidate {
	var out []LocalCandidate
	for _, path := range paths {
		if text, name := LRCBeside(path); text != "" {
			if l, ok := lyrics.FromText(text, name); ok {
				if l.Language == "" {
					l.Language = lyrics.GuessLanguage(l.Lines)
				}
				out = append(out, LocalCandidate{Key: "lrc", Source: name, Lyrics: l})
			}
		}
		t := LyricsTags(path)
		base := filepath.Base(path)
		for _, text := range []string{t.SyncedLyrics, t.Lyrics} {
			if strings.TrimSpace(text) == "" {
				continue
			}
			if l, ok := lyrics.FromText(text, base); ok {
				if l.Language == "" {
					l.Language = lyrics.GuessLanguage(l.Lines)
				}
				out = append(out, LocalCandidate{Key: "local", Source: base, Lyrics: l})
			}
		}
	}
	return out
}
