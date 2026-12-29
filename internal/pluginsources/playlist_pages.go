package pluginsources

import (
	"context"
	"errors"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	MaxPlaylistPage   = 100
	maxPlaylistTracks = 5000
)

// PlaylistPage carries the header on the first page only. Repeated songs
// are intentional in playlists, so never deduplicate or reorder them.
type PlaylistPage struct {
	media.Playlist
	NextCursor string `json:"nextCursor,omitempty"`
}

type PlaylistPageFunc func(ctx context.Context, id, cursor string) (PlaylistPage, error)

func (p PlaylistPage) Validate(id, cursor string) error {
	wrongID := (cursor == "" || p.ID != "") && p.ID != id
	emptyContinuation := p.NextCursor != "" && len(p.Tracks) == 0
	if wrongID || emptyContinuation || p.Tracks == nil || len(p.Tracks) > MaxPlaylistPage {
		return errors.New("invalid playlist page")
	}
	return CheckCursor(p.NextCursor)
}

// PlaylistStart lets the catalog display the header while the tracks load.
// Playlist remains the whole-playlist operation for standalone callers.
func (r *Registry) PlaylistStart(ctx context.Context, source media.Source, id string) (media.Playlist, error) {
	return r.playlistPage(ctx, source, id, pageTrail{})
}

func (r *Registry) playlistPage(ctx context.Context, source media.Source, id string, p pageTrail) (media.Playlist, error) {
	e, p, err := p.begin(ctx, r, source)
	if err != nil {
		return media.Playlist{}, err
	}
	if e.playlistPage == nil {
		return r.Playlist(ctx, source, id)
	}
	if !media.ValidPluginNative(id) {
		return media.Playlist{}, media.ErrBadID
	}
	raw, err := e.playlistPage(ctx, id, p.cursor())
	if err != nil {
		return media.Playlist{}, err
	}
	if err := raw.Validate(id, p.cursor()); err != nil {
		return media.Playlist{}, err
	}
	raw.ID = id
	out := sanitizePlaylist(e, raw.Playlist)
	if len(raw.Tracks) > 0 && len(out.Tracks) == 0 {
		return media.Playlist{}, errors.New("no valid playlist tracks")
	}
	if raw.TrackCount <= 0 && raw.NextCursor != "" {
		out.TrackCount = 0
	}
	if raw.NextCursor != "" {
		next, ok := p.advance(raw.NextCursor, maxPlaylistTracks/MaxPlaylistPage)
		switch {
		case len(p.cursors)+1 >= maxPlaylistTracks/MaxPlaylistPage:
			out.Cut = true
		case !ok:
			return media.Playlist{}, errors.New("repeated playlist cursor")
		default:
			out.NextPage = func(ctx context.Context) (media.Playlist, error) { return r.playlistPage(ctx, source, id, next) }
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := p.checkLocked(ctx, r, e); err != nil {
		return media.Playlist{}, err
	}
	r.rememberTracksLocked(out.Tracks)
	return out, nil
}

// ReadPlaylist resumes exactly where a previous read failed. Leave retries
// to the caller; a failed page may be rate limited or require a new login.
func ReadPlaylist(ctx context.Context, p media.Playlist, onPage func(media.Playlist)) (media.Playlist, error) {
	p.Tracks = slices.Clip(p.Tracks)
	for p.NextPage != nil {
		if err := ctx.Err(); err != nil {
			return p, err
		}
		page, err := p.NextPage(ctx)
		if err != nil {
			return p, err
		}
		if page.ID != p.ID || page.Source != p.Source {
			return p, media.ErrBadID
		}
		p.Tracks = append(p.Tracks, page.Tracks...)
		p.NextPage = page.NextPage
		p.Cut = p.Cut || page.Cut
		if p.NextPage == nil && p.TrackCount == 0 {
			p.TrackCount = len(p.Tracks)
		}
		if onPage != nil {
			now := p
			now.Tracks = slices.Clip(p.Tracks)
			onPage(now)
		}
	}
	return p, nil
}
