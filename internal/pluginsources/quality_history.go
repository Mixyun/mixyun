package pluginsources

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Retain only the reported tier of recent best-quality resolutions. Audio
// addresses, headers and account identifiers never enter this cache.
type recentQuality struct {
	tier    int
	expires time.Time
}

// The registry lock is held.
func (e *Entry) recordQuality(id, tier string) {
	level := map[string]int{"standard": 1, "high": 2, "lossless": 3, "hires": 4}[tier]
	if level == 0 {
		delete(e.quality, id)
		return
	}
	if e.quality == nil {
		e.quality = make(map[string]recentQuality)
	}
	if len(e.quality) >= maxCachedTracks {
		for key := range e.quality {
			delete(e.quality, key)
			break
		}
	}
	e.quality[id] = recentQuality{level, time.Now().Add(30 * time.Minute)}
}

// RecentQuality reads the available tiers for a ranking pass in one snapshot.
func (r *Registry) RecentQuality(tracks []media.Track) map[string]int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	now := time.Now()
	var levels map[string]int
	for _, track := range tracks {
		if e := r.bySource[track.RecordingSource()]; e != nil {
			if q, ok := e.quality[track.ID]; ok && now.Before(q.expires) {
				if levels == nil {
					levels = make(map[string]int)
				}
				levels[track.ID] = q.tier
			}
		}
	}
	return levels
}
