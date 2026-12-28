package app

import (
	"context"
	"errors"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"strings"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/media"
)

// ErrJellyfinNoLibrary is returned while the connected Jellyfin server has
// no selected music library to search or play from.
var ErrJellyfinNoLibrary = errors.New("choose a Jellyfin music library first")

// ErrJellyfinLibraryChanged is returned for a track of a library that is no
// longer the one selected on the connected server.
var ErrJellyfinLibraryChanged = errors.New("Jellyfin library changed; choose the library again")

// jellyfinNative names a Jellyfin track by its server, library and item
// IDs, so an ID carried over from another server or library never resolves
// to a song there.
func jellyfinNative(serverID, libraryID, itemID string) string {
	if serverID != "" {
		return serverID + "." + libraryID + "." + itemID
	}
	return libraryID + "." + itemID
}

// parseJellyfinNative splits a Jellyfin track ID into the server (empty for
// an ID kept without one), library and item.
func parseJellyfinNative(native string) (serverID, libraryID, itemID string, err error) {
	parts := strings.Split(native, ".")
	switch len(parts) {
	case 3:
		serverID, libraryID, itemID = parts[0], parts[1], parts[2]
		if !jellyfin.ValidID(serverID) {
			return "", "", "", media.ErrBadID
		}
	case 2:
		libraryID, itemID = parts[0], parts[1]
	default:
		return "", "", "", media.ErrBadID
	}
	if !jellyfin.ValidID(libraryID) || !jellyfin.ValidID(itemID) {
		return "", "", "", media.ErrBadID
	}
	return serverID, libraryID, itemID, nil
}

// jellyfinSourceCredential returns the connection for a search or playback
// operation, refusing while the source is off, the account is signed out,
// or no music library is selected.
func (a *App) jellyfinSourceCredential() (jellyfinCredential, uint64, error) {
	if a.settings != nil && !a.currentSettings().MediaOn(media.SourceJellyfin) {
		return jellyfinCredential{}, 0, errors.New("source disabled")
	}
	cred, generation := a.jellyfinCredentialWithGeneration()
	if a.jellyfin == nil || cred.Server == "" || cred.Token == "" {
		return cred, generation, jellyfin.ErrSignedOut
	}
	if cred.LibraryID == "" {
		return cred, generation, ErrJellyfinNoLibrary
	}
	return cred, generation, nil
}

// jellyfinVerifyServer checks that the address still answers as the saved
// server and that no reconnect or logout happened meanwhile.
func (a *App) jellyfinVerifyServer(ctx context.Context, cred jellyfinCredential, generation uint64) error {
	info, err := a.jellyfin.ServerInfo(ctx)
	if err != nil {
		return err
	}
	if cred.ServerID != "" && info.ID != cred.ServerID {
		return ErrJellyfinServerChanged
	}
	if _, current := a.jellyfinCredentialWithGeneration(); current != generation {
		return ErrJellyfinSessionChanged
	}
	return nil
}

// jellyfinItem reads a track of the selected library after checking its
// server, library and current session.
func (a *App) jellyfinItem(ctx context.Context, native string) (jellyfin.Item, jellyfinCredential, error) {
	cred, generation, err := a.jellyfinSourceCredential()
	if err != nil {
		return jellyfin.Item{}, cred, err
	}
	serverID, libraryID, itemID, err := parseJellyfinNative(native)
	if err != nil {
		return jellyfin.Item{}, cred, err
	}
	if serverID != cred.ServerID {
		return jellyfin.Item{}, cred, ErrJellyfinServerChanged
	}
	if libraryID != cred.LibraryID {
		return jellyfin.Item{}, cred, ErrJellyfinLibraryChanged
	}
	if err := a.jellyfinVerifyServer(ctx, cred, generation); err != nil {
		return jellyfin.Item{}, cred, err
	}
	item, err := a.jellyfin.Lookup(ctx, cred.LibraryID, itemID)
	if err != nil {
		return jellyfin.Item{}, cred, err
	}
	if _, current := a.jellyfinCredentialWithGeneration(); current != generation {
		return jellyfin.Item{}, cred, ErrJellyfinSessionChanged
	}
	return item, cred, nil
}

// jellyfinTrack converts a Jellyfin item of the selected library to the
// shared track shape.
func jellyfinTrack(cred jellyfinCredential, item jellyfin.Item) media.Track {
	artists := make([]media.Ref, 0, len(item.Artists))
	for _, name := range item.Artists {
		if name = strings.TrimSpace(name); name != "" {
			artists = append(artists, media.Ref{Name: name})
		}
	}
	if len(artists) == 0 && strings.TrimSpace(item.AlbumArtist) != "" {
		artists = append(artists, media.Ref{Name: strings.TrimSpace(item.AlbumArtist)})
	}
	var album *media.Ref
	if item.Album != "" {
		// Albums are display-only until Jellyfin album lookup exists; a
		// reference ID would offer a navigation that always fails.
		album = &media.Ref{Name: item.Album}
	}
	genre := ""
	if len(item.Genres) > 0 {
		genre = item.Genres[0]
	}
	return media.Track{Genre: genre, Genres: item.Genres, ReleaseYear: item.Year,
		ID:         media.ID(media.SourceJellyfin, jellyfinNative(cred.ServerID, cred.LibraryID, item.ID)),
		Source:     media.SourceJellyfin,
		Title:      item.Name,
		Artists:    artists,
		Album:      album,
		DurationMs: int(item.DurationMs()),
	}
}

// jellyfinSearchReady tells whether Jellyfin can be registered for search:
// signed in with a selected music library.
func (a *App) jellyfinSearchReady() bool {
	cred := a.jellyfinCredential()
	return a.jellyfin != nil && cred.Server != "" && cred.Token != "" && cred.LibraryID != ""
}

// jellyfinSearch searches the selected music library alone.
func (a *App) jellyfinSearch(ctx context.Context, query string) (media.SearchResults, error) {
	out := emptyResults()
	cred, generation, err := a.jellyfinSourceCredential()
	if err != nil {
		return out, err
	}
	if err := a.jellyfinVerifyServer(ctx, cred, generation); err != nil {
		return out, err
	}
	return (catalog.ProviderSearch{Registry: a.PluginSources()}).Jellyfin(ctx, query, func(term string, limit, offset int) (any, error) {
		page, err := a.jellyfin.SearchLibrary(ctx, cred.LibraryID, term, limit, offset)
		if err != nil {
			return nil, err
		}
		if _, current := a.jellyfinCredentialWithGeneration(); current != generation {
			return nil, ErrJellyfinSessionChanged
		}
		items := make([]jellyfin.Item, 0, len(page.Items))
		for _, item := range page.Items {
			if jellyfin.ValidID(item.ID) {
				items = append(items, item)
			}
		}
		return map[string]any{"items": items, "server": cred.ServerID, "library": cred.LibraryID}, nil
	})
}

// jellyfinLookupNative reads one track of the selected library by the
// native part of its Jellyfin track ID.
func (a *App) jellyfinLookupNative(ctx context.Context, native string) (media.Track, error) {
	item, cred, err := a.jellyfinItem(ctx, native)
	if err != nil {
		return media.Track{}, err
	}
	return jellyfinTrack(cred, item), nil
}

// openJellyfinStream opens a track's original file from Jellyfin for the
// audio engine, with range requests and seeks.
func (a *App) openJellyfinStream(ctx context.Context, native string, interrupted func() bool) (audio.Source, error) {
	item, _, err := a.jellyfinItem(ctx, native)
	if err != nil {
		return nil, err
	}
	return a.jellyfin.OpenWithInterrupt(ctx, item, interrupted)
}

// prepareJellyfin validates a Jellyfin track against the selected library
// and server before the player changes its queue, and gives the engine its
// stream address.
func (p *Player) prepareJellyfin(ctx context.Context, track media.Track) (PlaybackSource, error) {
	source, native, err := media.ParseID(track.ID)
	if err != nil || source != media.SourceJellyfin {
		return PlaybackSource{}, media.ErrBadID
	}
	if _, _, err := p.a.jellyfinItem(ctx, native); err != nil {
		return PlaybackSource{}, err
	}
	return PlaybackSource{Mode: PlaybackStream, URL: schemeURL(streamScheme) + "jellyfin/" + native, Track: track}, nil
}
