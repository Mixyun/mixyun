package match

// Composite scoring of a candidate recording against a source track. The
// score is a weighted sum of explainable dimensions: title, artist set,
// duration, album and ISRC. Title version marks and artist disagreement can
// veto a pair whatever the score says, and an ISRC present on both sides
// decides whether they are the same recording.

import (
	"fmt"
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
	sv, cv := ParseVersion(t.Title), ParseVersion(candidate.Title)
	version := CompareVersions(sv, cv)

	title := titleScore(sv.BaseTitle, cv.BaseTitle)
	artist, overlap := artistSetScore(t, candidate, sv, cv)
	duration := durationScore(t.DurationMs, candidate.DurationMs)
	album, albumKnown := albumScore(t.Album, candidate.Album)
	isrc, isrcKnown := isrcScore(t.ISRC, candidate.ISRC)

	// Version marks, artist disagreement and a very different duration gate
	// the verdict.
	verdict := version
	if verdict == VerdictSame && !overlap {
		verdict = VerdictDifferent
	}
	farApart := t.DurationMs > 0 && candidate.DurationMs > 0 && abs(t.DurationMs-candidate.DurationMs) > 30000
	if verdict == VerdictSame && farApart {
		verdict = VerdictDifferent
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
	if verdict != VerdictSame {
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
	if title < 0.5 {
		a.Reasons = append(a.Reasons, "title: different song")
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

func titleScore(a, b string) float64 {
	an, bn := normalize(a), normalize(b)
	if an == "" || bn == "" {
		return 0
	}
	if titleKey(an) == titleKey(bn) {
		return 1
	}
	return similarity(strings.Fields(an), strings.Fields(bn))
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

// SameRecording reports whether a and b name the same recording, with
// enough score in either direction to be played as one.
func SameRecording(a, b media.Track) bool {
	ea, eb := Evaluate(a, b), Evaluate(b, a)
	return ea.Version == VerdictSame && eb.Version == VerdictSame && max(ea.Score, eb.Score) >= Threshold
}
