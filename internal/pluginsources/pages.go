package pluginsources

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// A pageTrail belongs to one chain of requests. Copies may be retried
// independently; no cursor or callback is stored on the registry.
type pageTrail struct {
	revision uint64
	cursors  []string
}

const maxSourcePages = 20

// CheckCursor validates the opaque continuation token supplied by a source.
func CheckCursor(cursor string) error {
	if len(cursor) > 512 || strings.ContainsAny(cursor, "\x00\r\n") {
		return errors.New("invalid source cursor")
	}
	return nil
}

func (p pageTrail) begin(ctx context.Context, r *Registry, source media.Source) (*Entry, pageTrail, error) {
	if err := ctx.Err(); err != nil {
		return nil, p, err
	}
	entry, rev, err := r.accountEntry(source)
	if err != nil {
		return nil, p, err
	}
	if p.revision != 0 && p.revision != rev {
		return nil, p, ErrAccountChanged
	}
	p.revision = rev
	return entry, p, nil
}

func (p pageTrail) cursor() string {
	if len(p.cursors) == 0 {
		return ""
	}
	return p.cursors[len(p.cursors)-1]
}

func (p pageTrail) advance(next string, maxPages int) (pageTrail, bool) {
	if next == "" || len(p.cursors)+1 >= maxPages || slices.Contains(p.cursors, next) || CheckCursor(next) != nil {
		return pageTrail{}, false
	}
	p.cursors = append(slices.Clip(p.cursors), next)
	return p, true
}

// The caller holds r.mu while checking and publishing the page.
func (p pageTrail) checkLocked(ctx context.Context, r *Registry, entry *Entry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.bySource[entry.Source] != entry || entry.accountRevision != p.revision {
		return ErrAccountChanged
	}
	return nil
}

func (p pageTrail) check(ctx context.Context, r *Registry, e *Entry) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return p.checkLocked(ctx, r, e)
}

// A one-shot read is a page with no cursor. Check even empty results, and
// keep the lock from the final check through the entire cache update.
func (p pageTrail) publish(ctx context.Context, r *Registry, e *Entry, tracks []media.Track) error {
	if len(tracks) == 0 {
		return p.check(ctx, r, e)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := p.checkLocked(ctx, r, e); err != nil {
		return err
	}
	r.rememberTracksLocked(tracks)
	return nil
}
