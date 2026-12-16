package match

// Artist matching across aliases and featured credits: one artist on one
// service may be a Chinese name, a romanization, a name with the alias in
// brackets, or a byline joining several artists. Matching compares the set
// of artists rather than one string.

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/fzn0x/mixmusic/internal/media"
)

var (
	joiners     = regexp.MustCompile(`(?i)\s+(?:ft\.?|feat\.?|featuring|&|x|with)\s+|\s*,\s*`)
	bracketPart = regexp.MustCompile(`[\(\[（【]([^\)\]）】]+)[\)\]）】]`)
)

// artistNames returns the names in a byline, split on the joiners, without
// a bracketed alias and with the alias itself, normalized and with their
// canonical alias key, deduplicated.
func artistNames(s string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(raw string) {
		n := normalize(raw)
		if n == "" {
			return
		}
		for _, k := range []string{n, canonicalArtistKey(n)} {
			if k != "" && !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	for _, part := range joiners.Split(s, -1) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		matches := bracketPart.FindAllStringSubmatch(part, -1)
		base := strings.TrimSpace(bracketPart.ReplaceAllString(part, " "))
		add(base)
		for _, m := range matches {
			content := strings.TrimSpace(m[1])
			if content == "" || isNoise(content) {
				continue
			}
			if _, ok := featuredOf(content, true); ok {
				continue
			}
			add(content)
		}
	}
	return out
}

// artistIdentity is one artist in a track's credit, with the keys any of
// its spellings can match.
type artistIdentity struct {
	norm string
	keys map[string]bool
}

func identitiesOf(names []string) []artistIdentity {
	var out []artistIdentity
	for _, raw := range names {
		for _, part := range joiners.Split(raw, -1) {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			matches := bracketPart.FindAllStringSubmatch(part, -1)
			base := strings.TrimSpace(bracketPart.ReplaceAllString(part, " "))
			keys := map[string]bool{}
			baseNorm := ""
			addKey := func(raw string) {
				n := normalize(raw)
				if n == "" {
					return
				}
				keys[n] = true
				keys[canonicalArtistKey(n)] = true
				if baseNorm == "" {
					baseNorm = n
				}
			}
			addKey(base)
			for _, m := range matches {
				content := strings.TrimSpace(m[1])
				if content == "" || isNoise(content) {
					continue
				}
				if _, ok := featuredOf(content, true); ok {
					continue
				}
				addKey(content)
			}
			if len(keys) > 0 {
				out = append(out, artistIdentity{norm: baseNorm, keys: keys})
			}
		}
	}
	return out
}

// identitiesOfRefs turns a track's artist refs into identities.
func identitiesOfNamesAndFeatured(names []string, featured []string) []artistIdentity {
	all := append(append([]string{}, names...), featured...)
	return identitiesOf(all)
}

func titlePrefixIdentities(title string) []artistIdentity {
	head, _, ok := strings.Cut(title, " - ")
	if !ok {
		return nil
	}
	// The prefix of an "Artist - Title" upload names the artist. A
	// bracketed or tagged tail is not one; identitiesOf drops noise parts.
	return identitiesOf([]string{head})
}

func keysIntersect(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

// artistSetScore rates how much of the source's artists the candidate
// names, 1 for all of them, 0 for none; 0.5 when the source names none.
func artistSetScore(source, candidate media.Track, sv, cv Version) (float64, bool) {
	srcNames := make([]string, 0, len(source.Artists))
	for _, a := range source.Artists {
		srcNames = append(srcNames, a.Name)
	}
	src := identitiesOfNamesAndFeatured(srcNames, sv.Featured)
	if len(src) == 0 {
		return 0.5, true
	}
	candNames := make([]string, 0, len(candidate.Artists))
	for _, a := range candidate.Artists {
		candNames = append(candNames, a.Name)
	}
	cand := identitiesOfNamesAndFeatured(candNames, cv.Featured)
	cand = append(cand, titlePrefixIdentities(candidate.Title)...)
	candText := normalize(candidate.ArtistNames() + " " + candidate.Title)

	total, matched := 0.0, 0
	for _, s := range src {
		best := 0.0
		for _, c := range cand {
			if keysIntersect(s.keys, c.keys) {
				best = 1
				break
			}
			best = max(best, artistNameSimilarity(s.norm, c.norm))
		}
		if best < 0.9 && containsName(candText, s.norm) {
			best = 0.9
		}
		if best > 0 {
			matched++
		}
		total += best
	}
	return total / float64(len(src)), matched > 0
}

func artistNameSimilarity(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1
	}
	return similarity(words(a), words(b))
}

// containsName reports whether text names norm as a whole word (or, for
// CJK names written without spaces, as a substring).
func containsName(text, norm string) bool {
	if norm == "" || text == "" {
		return false
	}
	if isCJK(norm) {
		return strings.Contains(text, norm)
	}
	return strings.Contains(" "+text+" ", " "+norm+" ")
}

func isCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}
