package pluginsources

import (
	"context"
	"errors"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	MaxLikedPage   = 100
	maxLikedTracks = 5000
)

// LikedPage is a source-local page. LikedSongs exposes only validated rows
// and a continuation bound to the same registration and account.
type LikedPage struct {
	Tracks     []media.Track `json:"tracks"`
	NextCursor string        `json:"nextCursor,omitempty"`
}

type LikedPageFunc func(context.Context, string) (LikedPage, error)

type LikedSongs struct {
	Tracks   []media.Track
	Next     func(context.Context) (LikedSongs, error) `json:"-"`
	source   media.Source
	revision uint64
}

func (p LikedSongs) Current(r *Registry) bool {
	_, rev, err := r.accountEntry(p.source)
	return err == nil && rev == p.revision
}

// Liked keeps one-shot callers (including roam) on the full collection.
func (r *Registry) Liked(ctx context.Context, source media.Source) ([]media.Track, error) {
	page, err := r.readLiked(ctx, source, pageTrail{}, false, nil)
	return page.Tracks, err
}

// LikedFirst starts an independent Library view. A source may provide just
// the complete reader, in which case the view has no continuation.
func (r *Registry) LikedFirst(ctx context.Context, source media.Source) (LikedSongs, error) {
	return r.readLiked(ctx, source, pageTrail{}, true, nil)
}

func (r *Registry) readLiked(ctx context.Context, source media.Source, p pageTrail, paged bool, seen map[string]bool) (_ LikedSongs, err error) {
	e, p, err := p.begin(ctx, r, source)
	if err != nil {
		return LikedSongs{}, err
	}
	if e.liked == nil {
		return LikedSongs{}, errors.New("this source has no liked tracks")
	}
	var raw LikedPage
	limit := maxLikedTracks
	if paged && e.likedPage != nil {
		limit = MaxLikedPage
		defer e.measure.start("library.likedPage")(&err)
		raw, err = e.likedPage(ctx, p.cursor())
		if err == nil {
			err = raw.Validate()
		}
	} else {
		defer e.measure.start("library.liked")(&err)
		raw.Tracks, err = e.liked(ctx)
	}
	if err != nil {
		return LikedSongs{}, err
	}
	out := LikedSongs{source: source, revision: p.revision}
	out.Tracks = sanitizeTracks(e, raw.Tracks, limit)
	if paged && e.likedPage != nil {
		tracks := out.Tracks
		out.Tracks = tracks[:0]
		ids := make(map[string]bool, len(seen)+len(tracks))
		for id := range seen {
			ids[id] = true
		}
		for _, t := range tracks {
			if !ids[t.ID] {
				ids[t.ID] = true
				out.Tracks = append(out.Tracks, t)
			}
		}
		if next, ok := p.advance(raw.NextCursor, maxLikedTracks/MaxLikedPage); ok && len(out.Tracks) > 0 {
			out.Next = func(ctx context.Context) (LikedSongs, error) { return r.readLiked(ctx, source, next, true, ids) }
		}
	}
	if err := p.publish(ctx, r, e, out.Tracks); err != nil {
		return LikedSongs{}, err
	}

	return out, nil
}

func (p LikedPage) Validate() error {
	if p.Tracks == nil || len(p.Tracks) > MaxLikedPage {
		return errors.New("invalid liked tracks page")
	}
	return CheckCursor(p.NextCursor)
}
