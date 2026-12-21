package match

// Composite scoring of a candidate recording against a source track. The
// score is a weighted sum of explainable dimensions: title, artist set,
// duration, album and ISRC. Title version marks and artist disagreement can
// veto a pair whatever the score says, and an ISRC present on both sides
// decides whether they are the same recording.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Assessment is the score of a candidate for a source track, its
// dimensions, and what the metadata says about the recording.
type Assessment struct {
	// Score is the weighted total, 0 to 1.
	Score float64 `json:"score"`
	// Threshold is the score a match must reach.
	Threshold float64 `json:"threshold"`
	// Title, Artist, Duration, Album and ISRC are the dimension scores,
	// 0 to 1; a dimension with no evidence on both sides is neutral.
	Title    float64 `json:"title"`
	Artist   float64 `json:"artist"`
	Duration float64 `json:"duration"`
	Album    float64 `json:"album"`
	ISRC     float64 `json:"isrc"`
	// Version is the verdict: Same only when the metadata does not name
	// another recording and the artists agree.
	Version Verdict `json:"version"`
	// Reasons explains the verdict and the dimensions in plain words.
	Reasons []string `json:"reasons,omitempty"`
}

// Accepted reports whether the candidate is the same recording and scores
// at or above Threshold.
func (a Assessment) Accepted() bool {
	return a.Version == VerdictSame && a.Score >= a.Threshold
}

// Judge tells whether candidate holds the recording of t, and how likely,
// by their titles, artists, durations, albums and ISRCs: a title naming
// another recording, artists that are not one of t's, or ISRCs that differ
// decide on their own, whatever the score says.
func Judge(t, candidate media.Track) (Verdict, float64) {
	a := Evaluate(t, candidate)
	return a.Version, a.Score
}

// Evaluate scores candidate against t and explains the result.
func Evaluate(t, candidate media.Track) Assessment {
	return evaluate(t, candidate, true)
}

// JudgeLyrics scores a lyrics provider's partial recording metadata. The
// provider may list only the lead artist and omit the release album.
func JudgeLyrics(t, candidate media.Track) (Verdict, float64) {
	a := evaluate(t, candidate, false)
	return a.Version, a.Score
}

func evaluate(t, candidate media.Track, compareReleases bool) Assessment {
	sv, cv := ParseVersion(titleWithoutArtist(t)), ParseVersion(titleWithoutArtist(candidate))
	version := CompareVersions(sv, cv)

	tm := compareTitles(sv.BaseTitle, cv.BaseTitle)
	title := tm.score
	artist, overlap := artistSetScore(t, candidate, sv, cv)
	duration := durationScore(t.DurationMs, candidate.DurationMs)
	album, albumKnown := albumScore(t.Album, candidate.Album)
	isrc, isrcKnown := isrcScore(t.ISRC, candidate.ISRC)

	// Version marks, artist disagreement, a sequel number and a very
	// different duration gate the verdict.
	verdict := version
	if verdict == VerdictSame && tm.partConflict {
		verdict = VerdictDifferent
	}
	if verdict == VerdictSame && !overlap {
		verdict = VerdictDifferent
	}
	farApart := t.DurationMs > 0 && candidate.DurationMs > 0 && abs(t.DurationMs-candidate.DurationMs) > 30000
	if verdict == VerdictSame && farApart {
		verdict = VerdictDifferent
	}
	// Titles that only partly overlap, as "Love Story" and "Love Song", are
	// not the same recording unless something stronger says so: an equal
	// ISRC, or one title holding the other's words and nothing that
	// distinguishes it (strong).
	if verdict == VerdictSame && !tm.strong && !(isrcKnown && isrc == 1) {
		verdict = VerdictUncertain
	}
	if isrcKnown {
		switch isrc {
		case 1:
			// An identical ISRC is the same recording, unless the title
			// itself names another version (a live take or edit).
			if verdict != VerdictDifferent {
				verdict = VerdictSame
			}
		case 0:
			verdict = VerdictDifferent
		}
	}

	// A credited original artist can also appear on a remix. Without a
	// common ISRC, only merge audio releases with compatible credits and
	// timing. Music videos can credit the channel and include an intro.
	var conflict string
	if compareReleases && verdict == VerdictSame && !isrcKnown && !t.Video && !candidate.Video {
		switch {
		case t.DurationMs > 0 && candidate.DurationMs > 0 && abs(t.DurationMs-candidate.DurationMs) > 5000:
			conflict = "duration: audio lengths differ by more than five seconds"
		case sv.IsOriginal() && cv.IsOriginal() && albumTake(t.Album) != albumTake(candidate.Album):
			conflict = "album: conflicting performance or mix credits"
		case len(t.Artists) > 0 && len(candidate.Artists) > 0:
			reverse, _ := artistSetScore(candidate, t, cv, sv)
			if artist < 1 || reverse < 1 {
				conflict = "artist: incomplete credit match"
			}
		}
		if conflict != "" {
			verdict = VerdictUncertain
		}
	}

	// Weights; optional dimensions only enter when both sides carry them.
	wTitle, wArtist, wDuration, wAlbum, wISRC := 0.45, 0.35, 0.20, 0.0, 0.0
	if albumKnown {
		wTitle, wArtist, wDuration, wAlbum = 0.40, 0.30, 0.15, 0.15
	}
	if isrcKnown {
		wTitle, wArtist, wDuration, wISRC = 0.35, 0.25, 0.15, 0.25
		if albumKnown {
			wAlbum, wISRC = 0.05, 0.20
		}
	}
	score := wTitle*title + wArtist*artist + wDuration*duration + wAlbum*album + wISRC*isrc
	if !candidate.Video {
		score += 0.05 // audio tracks are the released recordings
	}
	if title < 0.5 {
		score *= 0.5 // another song, whoever sings it
	}
	if version == VerdictDifferent {
		score = min(score, 0.45) // another recording never scores as a match
	}
	if isrcKnown && isrc == 0 {
		score = min(score, 0.45)
	}
	if isrcKnown && isrc == 1 && verdict == VerdictSame {
		score = max(score, 0.90)
	}
	score = min(max(score, 0), 1)

	a := Assessment{
		Score:     score,
		Threshold: Threshold,
		Title:     round3(title),
		Artist:    round3(artist),
		Duration:  round3(duration),
		Album:     round3(album),
		ISRC:      round3(isrc),
		Version:   verdict,
	}
	if conflict != "" {
		a.Reasons = append(a.Reasons, conflict)
	} else if verdict != VerdictSame {
		a.Reasons = append(a.Reasons, fmt.Sprintf("version: %s (%s vs %s)", verdict, versionLabel(sv), versionLabel(cv)))
	}
	if isrcKnown {
		if isrc == 1 {
			a.Reasons = append(a.Reasons, "isrc: equal")
		} else {
			a.Reasons = append(a.Reasons, "isrc: different")
		}
	}
	if !overlap && len(t.Artists) > 0 {
		a.Reasons = append(a.Reasons, "artist: no shared artist")
	}
	if farApart {
		a.Reasons = append(a.Reasons, fmt.Sprintf("duration: %dms apart", abs(t.DurationMs-candidate.DurationMs)))
	}
	if tm.partConflict {
		a.Reasons = append(a.Reasons, "title: another part number")
	}
	if title < 0.5 {
		a.Reasons = append(a.Reasons, "title: different song")
	} else if !tm.strong && !(isrcKnown && isrc == 1) {
		a.Reasons = append(a.Reasons, "title: only part of the name matches")
	}
	return a
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func round3(v float64) float64 {
	return float64(int(v*1000+0.5)) / 1000
}

func versionLabel(v Version) string {
	if v.Kind == "" {
		return string(VersionOriginal)
	}
	return string(v.Kind)
}

// titleWithoutArtist cuts a leading "Artist - " from a title when the part
// before the dash names one of the track's artists, as uploads write it:
// "Daft Punk - One More Time (Official Video)" names the song "One More
// Time".
func titleWithoutArtist(track media.Track) string {
	head, rest, ok := strings.Cut(track.Title, " - ")
	if !ok || strings.TrimSpace(rest) == "" {
		return track.Title
	}
	hn := normalize(head)
	for _, a := range track.Artists {
		for _, n := range artistNames(a.Name) {
			if n == hn {
				return rest
			}
		}
	}
	return track.Title
}

// titleMatch is how two base titles compare: the score, whether they name
// the same song (strong), and whether their sequel numbers disagree.
type titleMatch struct {
	score        float64
	strong       bool
	partConflict bool
}

// titleStopwords are the words of a name that don't tell one song from
// another, dropped when titles are compared word by word.
var titleStopwords = map[string]bool{
	"the": true, "a": true, "an": true, "of": true, "and": true,
	"in": true, "on": true, "to": true, "for": true, "at": true,
	"by": true, "from": true, "with": true,
}

// romanParts are the roman numerals a title writes a sequel number with.
var romanParts = map[string]int{
	"ii": 2, "iii": 3, "iv": 4, "v": 5, "vi": 6, "vii": 7,
	"viii": 8, "ix": 9, "x": 10, "xi": 11, "xii": 12,
}

// partWords introduce a sequel number before it, as "Pt. 2" or "Part II".
var partWords = map[string]bool{
	"part": true, "pt": true, "vol": true, "volume": true, "no": true, "chapter": true, "ep": true,
}

// splitPartNumber cuts a sequel number from the end of a normalized title:
// "the unforgiven ii" becomes "the unforgiven", 2, and "song part 2"
// becomes "song", 2. A title without one comes back whole, 0.
func splitPartNumber(norm string) (string, int) {
	tokens := strings.Fields(norm)
	if len(tokens) < 2 {
		return norm, 0
	}
	last := tokens[len(tokens)-1]
	n := 0
	if v, ok := romanParts[last]; ok {
		n = v
	} else if isDigits(last) {
		n, _ = strconv.Atoi(last)
	}
	if n <= 0 {
		return norm, 0
	}
	cut := len(tokens) - 1
	if cut > 1 && partWords[tokens[cut-1]] {
		cut--
	}
	base := strings.Join(tokens[:cut], " ")
	if base == "" {
		return norm, 0
	}
	return base, n
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// titleTokens splits a normalized title into its words, resolving the
// aliases one word can be (as "idol" for "アイドル") and dropping the
// stopwords.
func titleTokens(norm string) []string {
	fields := strings.Fields(norm)
	out := make([]string, 0, len(fields))
	seen := map[string]bool{}
	for _, tok := range fields {
		if k, ok := titleAliases[tok]; ok {
			tok = k
		}
		if titleStopwords[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	if len(out) == 0 {
		return fields
	}
	return out
}

// compareTitles scores two base titles against each other. The score is 1
// when they are the same name (exactly, by alias, or word for word once
// aliases and stopwords are resolved), and the overlap of their words
// otherwise, so that a word or two in common, as "Love Story" and "Love
// Song", never reads as the same song. strong reports the former. A sequel
// number on one side alone, as "The Unforgiven" against "The Unforgiven
// II", is a conflict whatever the words share.
func compareTitles(a, b string) titleMatch {
	an, bn := normalize(a), normalize(b)
	if an == "" || bn == "" {
		return titleMatch{}
	}
	if titleKey(an) == titleKey(bn) {
		return titleMatch{score: 1, strong: true}
	}
	ap, aPart := splitPartNumber(an)
	bp, bPart := splitPartNumber(bn)
	if aPart != bPart && (aPart > 0 || bPart > 0) {
		return titleMatch{partConflict: true}
	}
	at, bt := titleTokens(ap), titleTokens(bp)
	if len(at) == 0 || len(bt) == 0 {
		return titleMatch{}
	}
	in := make(map[string]bool, len(bt))
	for _, w := range bt {
		in[w] = true
	}
	shared := 0
	for _, w := range at {
		if in[w] {
			shared++
		}
	}
	if shared == len(at) && len(at) == len(bt) {
		return titleMatch{score: 1, strong: true}
	}
	return titleMatch{score: float64(2*shared) / float64(len(at)+len(bt))}
}

func albumScore(a, b *media.Ref) (float64, bool) {
	if a == nil || b == nil {
		return 0.5, false
	}
	an, bn := normalize(a.Name), normalize(b.Name)
	if an == "" || bn == "" {
		return 0.5, false
	}
	if an == bn {
		return 1, true
	}
	return similarity(strings.Fields(an), strings.Fields(bn)), true
}

func normalizeISRC(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isrcScore(a, b string) (float64, bool) {
	an, bn := normalizeISRC(a), normalizeISRC(b)
	if an == "" || bn == "" {
		return 0.5, false
	}
	if an == bn {
		return 1, true
	}
	return 0, true
}

// Some catalogs keep the concert or remix credit only on the album.
func albumTake(album *media.Ref) string {
	if album == nil {
		return ""
	}
	name := normalize(album.Name)
	if strings.Contains(name, "演唱会") || strings.Contains(name, "ライブ盤") || strings.Contains(name, "live at ") || strings.Contains(name, "live cd") {
		return name
	}
	if strings.Contains(name, "remix") || strings.Contains(name, "混音版") {
		return name
	}
	return ""
}

// SameRecording reports whether a and b name the same recording, with
// enough score in either direction to be played as one.
func SameRecording(a, b media.Track) bool {
	ea, eb := Evaluate(a, b), Evaluate(b, a)
	return ea.Version == VerdictSame && eb.Version == VerdictSame && max(ea.Score, eb.Score) >= Threshold
}
