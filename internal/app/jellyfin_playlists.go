package app

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/media"
)

// ErrJellyfinUserRequired is returned when a Jellyfin playlist operation
// needs a user identity but the credential is an API key, which belongs to
// no user. The connection stays usable for library search and playback.
var ErrJellyfinUserRequired = errors.New("Jellyfin playlists need a user access token")

// ErrJellyfinUserChanged is returned for a playlist ID of another user than
// the one whose token is connected now.
var ErrJellyfinUserChanged = errors.New("Jellyfin user changed; reconnect to it")

// JellyfinPlaylistPage is one page of the connected user's playlists.
type JellyfinPlaylistPage struct {
	Playlists []media.Playlist `json:"playlists"`
	Total     int              `json:"total"`
	Start     int              `json:"start"`
	Count     int              `json:"count"`
}

const jellyfinPlaylistPageSize = 100

// jellyfinPlaylistNative names a playlist by its server, user and playlist
// IDs, so an ID from another server or user never resolves to a playlist
// there.
func jellyfinPlaylistNative(serverID, userID, playlistID string) string {
	if serverID != "" {
		return serverID + "." + userID + "." + playlistID
	}
	return userID + "." + playlistID
}

func parseJellyfinPlaylistNative(native string) (serverID, userID, playlistID string, err error) {
	parts := strings.Split(native, ".")
	switch len(parts) {
	case 3:
		serverID, userID, playlistID = parts[0], parts[1], parts[2]
		if !jellyfin.ValidID(serverID) {
			return "", "", "", media.ErrBadID
		}
	case 2:
		userID, playlistID = parts[0], parts[1]
	default:
		return "", "", "", media.ErrBadID
	}
	if !jellyfin.ValidID(userID) || !jellyfin.ValidID(playlistID) {
		return "", "", "", media.ErrBadID
	}
	return serverID, userID, playlistID, nil
}

// jellyfinEnsureUser resolves the token's user through GET /Users/Me when
// the credential predates the user fields, and saves the confirmed identity
// without overwriting a logout or account switch that happened meanwhile.
func (a *App) jellyfinEnsureUser(ctx context.Context, cred jellyfinCredential, generation uint64) (jellyfinCredential, uint64, error) {
	if cred.UserID != "" {
		return cred, generation, nil
	}
	user, err := a.jellyfin.CurrentUser(ctx)
	if errors.Is(err, jellyfin.ErrNoUser) {
		return cred, generation, ErrJellyfinUserRequired
	}
	if err != nil {
		return cred, generation, err
	}
	cred.UserID, cred.UserName = user.ID, user.Name
	a.jellyfinMu.Lock()
	if a.jellyfinGeneration != generation {
		a.jellyfinMu.Unlock()
		return jellyfinCredential{}, 0, ErrJellyfinSessionChanged
	}
	if err := a.jellyfinStore.Save(cred); err != nil {
		a.jellyfinMu.Unlock()
		return jellyfinCredential{}, 0, err
	}
	a.jellyfinState = cred
	a.jellyfinGeneration++
	generation = a.jellyfinGeneration
	a.jellyfinMu.Unlock()
	notify()
	return cred, generation, nil
}

// jellyfinCheckSession verifies that the source is on and the credential and
// generation are still the ones an in-flight playlist request started with.
func (a *App) jellyfinCheckSession(ctx context.Context, cred jellyfinCredential, generation uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.settings != nil && !a.settings.Get().MediaOn(media.SourceJellyfin) {
		return errors.New("source disabled")
	}
	current, currentGeneration := a.jellyfinCredentialWithGeneration()
	if current != cred || currentGeneration != generation {
		return ErrJellyfinSessionChanged
	}
	return nil
}

func jellyfinPlaylist(cred jellyfinCredential, p jellyfin.Playlist) (media.Playlist, bool) {
	if !jellyfin.ValidID(p.ID) {
		return media.Playlist{}, false
	}
	title := p.Name
	if title == "" {
		title = p.ID
	}
	owner := ""
	if p.OwnerID != "" && p.OwnerID == cred.UserID {
		owner = cred.UserName
	}
	return media.Playlist{
		ID:          media.ID(media.SourceJellyfin, jellyfinPlaylistNative(cred.ServerID, cred.UserID, p.ID)),
		Source:      media.SourceJellyfin,
		Title:       title,
		Description: p.Overview,
		Owner:       owner,
		TrackCount:  p.ChildCount,
		Tracks:      []media.Track{},
		Mine:        p.OwnerID != "" && p.OwnerID == cred.UserID,
	}, true
}

// jellyfinPlaylistsPage reads one page of the connected user's playlists.
func (a *App) jellyfinPlaylistsPage(ctx context.Context, limit, offset int) (JellyfinPlaylistPage, error) {
	cred, generation, err := a.jellyfinSourceCredential()
	if err != nil {
		return JellyfinPlaylistPage{}, err
	}
	if err := a.jellyfinVerifyServer(ctx, cred, generation); err != nil {
		return JellyfinPlaylistPage{}, err
	}
	cred, generation, err = a.jellyfinEnsureUser(ctx, cred, generation)
	if err != nil {
		return JellyfinPlaylistPage{}, err
	}
	page, err := a.jellyfin.UserPlaylists(ctx, cred.UserID, limit, offset)
	if err != nil {
		if sessionErr := a.jellyfinCheckSession(ctx, cred, generation); sessionErr != nil {
			return JellyfinPlaylistPage{}, sessionErr
		}
		return JellyfinPlaylistPage{}, err
	}
	if err := a.jellyfinCheckSession(ctx, cred, generation); err != nil {
		return JellyfinPlaylistPage{}, err
	}
	out := JellyfinPlaylistPage{Playlists: []media.Playlist{}, Total: page.Total, Start: page.Start, Count: len(page.Items)}
	for _, p := range page.Items {
		if playlist, ok := jellyfinPlaylist(cred, p); ok {
			out.Playlists = append(out.Playlists, playlist)
		}
	}
	return out, nil
}

// JellyfinPlaylists returns one page of the connected user's playlists. An
// API key with no user returns ErrJellyfinUserRequired, leaving library
// search and playback untouched.
func (s *Accounts) JellyfinPlaylists(ctx context.Context, limit, offset int) (JellyfinPlaylistPage, error) {
	return s.a.jellyfinPlaylistsPage(ctx, limit, offset)
}

// JellyfinPlaylists returns the connected user's playlists, all pages until
// Total, for the library view.
func (c *Collection) JellyfinPlaylists(ctx context.Context) ([]media.Playlist, error) {
	out := []media.Playlist{}
	for offset := 0; ; {
		page, err := c.a.jellyfinPlaylistsPage(ctx, jellyfinPlaylistPageSize, offset)
		if err != nil {
			return out, err
		}
		out = append(out, page.Playlists...)
		offset += page.Count
		if page.Count == 0 || offset >= page.Total {
			return out, nil
		}
	}
}

// jellyfinPlaylistContext reads and checks a playlist ID against the current
// server, user, library and session.
func (a *App) jellyfinPlaylistContext(ctx context.Context, native string) (string, jellyfinCredential, uint64, error) {
	serverID, userID, playlistID, err := parseJellyfinPlaylistNative(native)
	if err != nil {
		return "", jellyfinCredential{}, 0, err
	}
	cred, generation, err := a.jellyfinSourceCredential()
	if err != nil {
		return "", cred, generation, err
	}
	if err := a.jellyfinVerifyServer(ctx, cred, generation); err != nil {
		return "", cred, generation, err
	}
	cred, generation, err = a.jellyfinEnsureUser(ctx, cred, generation)
	if err != nil {
		return "", cred, generation, err
	}
	if serverID != cred.ServerID {
		return "", cred, generation, ErrJellyfinServerChanged
	}
	if userID != cred.UserID {
		return "", cred, generation, ErrJellyfinUserChanged
	}
	return playlistID, cred, generation, nil
}

// jellyfinPlaylistItemsPage reads one page of a playlist and keeps only the
// tracks of the selected music library, checking each through Lookup (which
// also checks the song's ServerId). Songs of another library or server count
// as unplayable for this connection.
func (a *App) jellyfinPlaylistItemsPage(ctx context.Context, native string, offset int) ([]media.Track, string, media.Unplayable, int, error) {
	playlistID, cred, generation, err := a.jellyfinPlaylistContext(ctx, native)
	if err != nil {
		return nil, "", media.Unplayable{}, 0, err
	}
	page, err := a.jellyfin.PlaylistItems(ctx, playlistID, cred.UserID, jellyfinPlaylistPageSize, offset)
	if err != nil {
		if sessionErr := a.jellyfinCheckSession(ctx, cred, generation); sessionErr != nil {
			return nil, "", media.Unplayable{}, 0, sessionErr
		}
		return nil, "", media.Unplayable{}, 0, err
	}
	if err := a.jellyfinCheckSession(ctx, cred, generation); err != nil {
		return nil, "", media.Unplayable{}, 0, err
	}
	tracks := make([]media.Track, 0, len(page.Items))
	var left media.Unplayable
	for _, item := range page.Items {
		if err := a.jellyfinCheckSession(ctx, cred, generation); err != nil {
			return nil, "", media.Unplayable{}, 0, err
		}
		if !jellyfin.ValidID(item.ID) {
			left.Gone++
			continue
		}
		looked, err := a.jellyfin.Lookup(ctx, cred.LibraryID, item.ID)
		if err != nil {
			if sessionErr := a.jellyfinCheckSession(ctx, cred, generation); sessionErr != nil {
				return nil, "", media.Unplayable{}, 0, sessionErr
			}
			switch {
			case errors.Is(err, jellyfin.ErrNotFound), errors.Is(err, jellyfin.ErrForeignItem), errors.Is(err, jellyfin.ErrBadItemID):
				left.Gone++
				continue
			default:
				return nil, "", media.Unplayable{}, 0, err
			}
		}
		tracks = append(tracks, jellyfinTrack(cred, looked))
	}
	if err := a.jellyfinCheckSession(ctx, cred, generation); err != nil {
		return nil, "", media.Unplayable{}, 0, err
	}
	next := ""
	if len(page.Items) > 0 && page.Start+len(page.Items) < page.Total {
		next = strconv.Itoa(page.Start + len(page.Items))
	}
	return tracks, next, left, page.Total, nil
}

// jellyfinPlaylist opens a playlist's first page, with metadata and the
// selected library's tracks; ReadOn reads the pages after it.
func (a *App) jellyfinPlaylist(ctx context.Context, native string) (media.Playlist, error) {
	playlistID, cred, generation, err := a.jellyfinPlaylistContext(ctx, native)
	if err != nil {
		return media.Playlist{}, err
	}
	info, err := a.jellyfin.PlaylistInfo(ctx, playlistID)
	if err != nil {
		if sessionErr := a.jellyfinCheckSession(ctx, cred, generation); sessionErr != nil {
			return media.Playlist{}, sessionErr
		}
		return media.Playlist{}, err
	}
	if err := a.jellyfinCheckSession(ctx, cred, generation); err != nil {
		return media.Playlist{}, err
	}
	if info.ID == "" {
		info.ID = playlistID
	}
	title := info.Name
	if title == "" {
		title = playlistID
	}
	owner := ""
	if info.OwnerID != "" && info.OwnerID == cred.UserID {
		owner = cred.UserName
	}
	p := media.Playlist{
		ID:          media.ID(media.SourceJellyfin, native),
		Source:      media.SourceJellyfin,
		Title:       title,
		Description: info.Overview,
		Owner:       owner,
		TrackCount:  info.ChildCount,
		Tracks:      []media.Track{},
		Mine:        info.OwnerID != "" && info.OwnerID == cred.UserID,
	}
	tracks, next, left, total, err := a.jellyfinPlaylistItemsPage(ctx, native, 0)
	if err != nil {
		return media.Playlist{}, err
	}
	p.Tracks, p.More, p.Unplayable = tracks, next, left
	if total > 0 {
		p.TrackCount = total
	} else if p.TrackCount == 0 {
		p.TrackCount = len(tracks)
	}
	return p, nil
}

// jellyfinPlaylistReader reads pages after the first for Playlist.ReadOn.
func (a *App) jellyfinPlaylistReader(native string) media.CountedPageFunc {
	return func(ctx context.Context, token string) ([]media.Track, string, media.Unplayable, error) {
		offset, err := strconv.Atoi(token)
		if err != nil || offset < 0 {
			return nil, "", media.Unplayable{}, media.ErrBadID
		}
		tracks, next, left, _, err := a.jellyfinPlaylistItemsPage(ctx, native, offset)
		return tracks, next, left, err
	}
}
