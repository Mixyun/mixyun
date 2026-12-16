package stream

import "strings"

// netEaseLevelOrder is every audio quality level NetEase Cloud Music names,
// from the smallest to the largest.
var netEaseLevelOrder = []string{"standard", "higher", "exhigh", "lossless", "hires"}

// netEaseLevelName returns level in the form the cache keys use, or "".
func netEaseLevelName(level string) string {
	level = strings.ToLower(strings.TrimSpace(level))
	for _, known := range netEaseLevelOrder {
		if level == known {
			return level
		}
	}
	return ""
}

// netEaseCacheKey returns the cache key of a NetEase Cloud Music song for
// the quality policy asked for and the level NetEase actually returned.
// The policy and level are part of the key so that a data saver entry is
// never read as best, and an old web-player entry under the bare song key
// is never mistaken for either.
func netEaseCacheKey(songID string, q Quality, level string) string {
	level = netEaseLevelName(level)
	if level == "" {
		return ""
	}
	if q != QualitySaver {
		q = QualityBest
	}
	return NetEaseKey(songID) + "." + string(q) + "." + level
}

// CacheKeys returns the cache keys to read for videoID at quality q, in
// the order to try them. Other sources keep their single key. NetEase
// Cloud Music's new cache entries are separated by quality policy and actual
// level; best never reads the old bare key, while data saver still accepts
// it after its own entries, preserving old offline audio.
func CacheKeys(videoID string, q Quality) []string {
	if _, ok := NetEaseSong(videoID); !ok {
		return []string{videoID}
	}
	if q == QualitySaver {
		keys := make([]string, 0, len(netEaseLevelOrder)+1)
		for _, level := range []string{"standard", "higher", "exhigh", "lossless", "hires"} {
			keys = append(keys, netEaseCacheKey(songOf(videoID), QualitySaver, level))
		}
		return append(keys, videoID)
	}
	keys := make([]string, 0, len(netEaseLevelOrder))
	for _, level := range []string{"hires", "lossless", "exhigh", "higher", "standard"} {
		keys = append(keys, netEaseCacheKey(songOf(videoID), QualityBest, level))
	}
	return keys
}

// OfflineCacheKeys returns the cache keys to try when no stream can be
// resolved: the policy's own keys first, then NetEase caches of the other
// policies and the old bare key, so audio kept before the change still
// plays offline. Other sources keep their single key.
func OfflineCacheKeys(videoID string, q Quality) []string {
	if _, ok := NetEaseSong(videoID); !ok {
		return []string{videoID}
	}
	keys := CacheKeys(videoID, q)
	seen := make(map[string]bool, len(keys)+len(netEaseLevelOrder)+1)
	for _, key := range keys {
		seen[key] = true
	}
	for _, policy := range []Quality{QualitySaver, QualityBest} {
		for _, level := range []string{"standard", "higher", "exhigh", "lossless", "hires"} {
			if key := netEaseCacheKey(songOf(videoID), policy, level); !seen[key] {
				keys = append(keys, key)
				seen[key] = true
			}
		}
	}
	if !seen[videoID] {
		keys = append(keys, videoID)
	}
	return keys
}

// songOf returns the song ID of a NetEase key.
func songOf(videoID string) string {
	song, _ := NetEaseSong(videoID)
	return song
}
