package recommend

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

type moodAffinity map[string]float64

// Use one vote per recording. Previously saved feedback can acquire moods
// from the current catalog without mutating the listener's profile.
func buildMoodAffinity(likes, candidates []media.Track, snap Snapshot, keyFn func(media.Track) string) moodAffinity {
	type vote struct {
		labels  []string
		weight  float64
		learned bool
	}
	votes := make(map[string]vote)
	seen := make(map[string]bool)
	add := func(key string, labels []string, weight float64, learned bool) {
		if len(labels) == 0 {
			return
		}
		// Prefer learned feedback over a library baseline, with negative
		// feedback taking precedence across duplicate uploads.
		previous, ok := votes[key]
		if ok && (previous.learned && !learned || previous.learned == learned && previous.weight <= weight) {
			return
		}
		votes[key] = vote{labels, weight, learned}
	}
	for _, pool := range [][]media.Track{likes, candidates} {
		for _, track := range pool {
			id := profileTrackKey(track)
			if pref, ok := snap.tracks[id]; ok {
				labels := snap.moods[id]
				if len(labels) == 0 {
					labels = track.Moods
				}
				add(keyFn(track), labels, pref.Score, true)
				seen[id] = true
			}
		}
	}
	for _, track := range likes {
		add(keyFn(track), track.Moods, 1, false)
	}
	for id, labels := range snap.moods {
		if !seen[id] {
			add(id, labels, snap.tracks[id].Score, true)
		}
	}
	totals := moodAffinity{}
	counts := map[string]int{}
	for _, v := range votes {
		for i, label := range v.labels {
			if label == "" || slices.Contains(v.labels[:i], label) {
				continue
			}
			totals[label] += max(-1.0, min(1.0, v.weight))
			counts[label]++
		}
	}
	for label, n := range counts {
		if n < 2 {
			delete(totals, label)
			continue
		}
		totals[label] /= float64(n)
	}
	return totals
}

// Average distinct moods instead of rewarding densely tagged songs.
func (a moodAffinity) score(labels []string) float64 {
	var sum float64
	var n int
	for i, label := range labels {
		if label != "" && !slices.Contains(labels[:i], label) {
			sum += a[label]
			n++
		}
	}
	return 0.5 * sum / float64(max(1, n))
}
