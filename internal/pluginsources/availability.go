package pluginsources

import (
	"context"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Availability never carries URLs or credentials.
type Availability struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

type cachedAccess struct {
	state   string
	expires time.Time
}

// Availability reads the cache for all native IDs and asks about at most 60
// misses. Missing or inconclusive answers are retried on the next batch.
func (r *Registry) Availability(ctx context.Context, source media.Source, ids []string, online bool) map[string]string {
	out := make(map[string]string)
	r.mu.RLock()
	entry := r.bySource[source]
	if entry == nil || !entry.Availability {
		r.mu.RUnlock()
		return out
	}
	snapshot := pageTrail{revision: entry.accountRevision}
	now := time.Now()
	var missing []string
	for _, id := range ids {
		if cached, ok := entry.access[id]; ok && now.Before(cached.expires) {
			out[id] = cached.state
			continue
		}
		if online && len(missing) < 60 && !slices.Contains(missing, id) {
			missing = append(missing, id)
		}
	}
	r.mu.RUnlock()
	if len(missing) == 0 || ctx.Err() != nil {
		return out
	}
	var err error
	defer entry.measure.start(OpAvailabilityBatch)(&err)
	rows, err := entry.availabilityBatch(ctx, slices.Clone(missing))
	r.mu.Lock()
	defer r.mu.Unlock()
	if stale := snapshot.checkLocked(ctx, r, entry); stale != nil {
		err = stale
		return nil
	}
	if err != nil {
		return out
	}
	if entry.access == nil {
		entry.access = make(map[string]cachedAccess)
	}
	for _, row := range rows {
		if !slices.Contains(missing, row.ID) {
			continue
		}
		switch row.State {
		case "free", "vip", "purchased", "playable", "restricted", "preview", "unavailable":
		default:
			continue
		}
		if len(entry.access) >= maxCachedTracks {
			for id := range entry.access {
				delete(entry.access, id)
				break
			}
		}
		entry.access[row.ID] = cachedAccess{row.State, now.Add(30 * time.Minute)}
		out[row.ID] = row.State
	}
	return out
}
