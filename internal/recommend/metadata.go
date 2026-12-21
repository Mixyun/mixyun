package recommend

import (
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Keep original labels for display. Only compare known aliases and the
// broad parent of a hierarchical style, preserving J-Pop and other names.
func genreFamily(label string) string {
	key := normalizeName(label)
	parent, _, _ := strings.Cut(key, "-")
	switch parent {
	case "流行":
		return "pop"
	case "摇滚":
		return "rock"
	case "电子":
		return "electronic"
	case "古典":
		return "classical"
	case "爵士":
		return "jazz"
	case "民谣":
		return "folk"
	case "说唱":
		return "rap"
	}
	return key
}

func languageKey(label string) string {
	key := normalizeName(label)
	switch key {
	case "国语", "普通话", "mandarin", "zh-cn", "zh-hans":
		return "zh"
	case "粤语", "cantonese":
		return "yue"
	case "日语", "japanese", "ja-jp":
		return "ja"
	case "英语", "english", "en-us", "en-gb":
		return "en"
	case "韩语", "korean", "ko-kr":
		return "ko"
	}
	return key
}

type metadataAffinity struct {
	genres                   map[string]float64
	languages                map[string]int
	decades                  map[int]int
	languageCount, yearCount int
}

func newMetadataAffinity(likes []media.Track, snap Snapshot) metadataAffinity {
	a := metadataAffinity{genres: map[string]float64{}, languages: map[string]int{}, decades: map[int]int{}}
	for name, score := range snap.genres {
		key := genreFamily(name)
		if key != "" {
			a.genres[key] += score
		}
	}
	seen := make(map[string]bool, len(likes))
	for _, t := range likes {
		if seen[t.ID] || snap.Disliked(t) {
			continue
		}
		seen[t.ID] = true
		for _, label := range append([]string{t.Genre}, t.Genres...) {
			if key := genreFamily(label); key != "" {
				if _, ok := a.genres[key]; !ok {
					a.genres[key] = 1
				}
			}
		}
		if lang := languageKey(t.Language); lang != "" {
			a.languages[lang]++
			a.languageCount++
		}
		if t.ReleaseYear >= 1000 {
			a.decades[t.ReleaseYear/10]++
			a.yearCount++
		}
	}
	return a
}

func (a metadataAffinity) genre(t media.Track, snap Snapshot) (float64, string) {
	best, label := a.genres[genreFamily(t.Genre)], t.Genre
	if snap.HasGenre(label) {
		best = snap.Genre(label)
	}
	if best < 0 {
		return best, label
	}
	for _, g := range t.Genres {
		score := a.genres[genreFamily(g)]
		if snap.HasGenre(g) {
			score = snap.Genre(g)
		}
		if score > best {
			best, label = score, g
		}
	}
	return best, label
}

// Missing dimensions cast no vote. Only nudge discoveries once several
// likes support a preference; a year or language alone can't dominate.
func (a metadataAffinity) additional(t media.Track) float64 {
	var score, weight float64
	if lang := languageKey(t.Language); lang != "" && a.languageCount >= 3 {
		score += 2 * float64(a.languages[lang]) / float64(a.languageCount)
		weight += 2
	}
	if t.ReleaseYear >= 1000 && a.yearCount >= 3 {
		score += float64(a.decades[t.ReleaseYear/10]) / float64(a.yearCount)
		weight++
	}
	if weight == 0 {
		return 0
	}
	return 0.5 * score / weight
}
