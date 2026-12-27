package main

import (
	"context"
	"errors"
	"strings"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/core/secrets"
	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// jellyfinCredential is the connection the desktop kept in the shared
// credential store, without the token leaving this package.
type jellyfinCredential struct {
	Server      string `json:"server"`
	Token       string `json:"token"`
	ServerID    string `json:"serverId,omitempty"`
	UserID      string `json:"userId,omitempty"`
	UserName    string `json:"userName,omitempty"`
	LibraryID   string `json:"libraryId,omitempty"`
	LibraryName string `json:"libraryName,omitempty"`
}

var (
	errJellyfinOff            = errPluginSourceOff
	errJellyfinNoLibrary      = errors.New("choose a Jellyfin music library first")
	errJellyfinLibraryChanged = errors.New("Jellyfin library changed; choose the library again")
	errJellyfinServerChanged  = errors.New("Jellyfin server changed; reconnect to it")
	errJellyfinUserRequired   = errors.New("Jellyfin playlists need a user access token")
	errJellyfinUserChanged    = errors.New("Jellyfin user changed; reconnect to it")
	errJellyfinSessionChanged = errors.New("Jellyfin connection changed; try again")
)

// jellyfinNative names a Jellyfin track by its server, library and item IDs.
func jellyfinNative(serverID, libraryID, itemID string) string {
	if serverID != "" {
		return serverID + "." + libraryID + "." + itemID
	}
	return libraryID + "." + itemID
}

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

// getJellyfin lazily opens the shared Jellyfin credential and client.
func (b *StandaloneBackend) getJellyfin() *jellyfin.Client {
	b.jellyfinOnce.Do(func() {
		b.jellyfin = jellyfin.New()
		b.jellyfinStore = secrets.JSON[jellyfinCredential]{
			Store: secrets.NewStoreWithKeeper(b.dirs.Data, secrets.KeyJellyfin, "", "jellyfin.dpapi", b.keeper),
		}
		b.loadJellyfin()
	})
	return b.jellyfin
}

func (b *StandaloneBackend) loadJellyfin() {
	client := b.jellyfin
	cred, err := b.jellyfinStore.Load()
	if err != nil || cred.Server == "" || cred.Token == "" {
		if client != nil {
			_ = client.SetLogin("", "")
		}
		b.jellyfinMu.Lock()
		b.jellyfinState = jellyfinCredential{}
		b.jellyfinMu.Unlock()
		return
	}
	if err := client.SetLogin(cred.Server, cred.Token); err != nil {
		_ = client.SetLogin("", "")
		b.jellyfinMu.Lock()
		b.jellyfinState = jellyfinCredential{}
		b.jellyfinMu.Unlock()
		return
	}
	b.jellyfinMu.Lock()
	b.jellyfinState = cred
	b.jellyfinMu.Unlock()
}

// reloadJellyfin re-reads the shared credential, as a restart or an edit
// made by the desktop does.
func (b *StandaloneBackend) reloadJellyfin() {
	b.getJellyfin()
	b.loadJellyfin()
}

func (b *StandaloneBackend) jellyfinCredentialState() jellyfinCredential {
	b.jellyfinMu.Lock()
	defer b.jellyfinMu.Unlock()
	return b.jellyfinState
}

func (b *StandaloneBackend) jellyfinSourceCredential() (jellyfinCredential, error) {
	if !b.Settings().MediaOn(media.SourceJellyfin) {
		return jellyfinCredential{}, errJellyfinOff
	}
	b.getJellyfin()
	cred := b.jellyfinCredentialState()
	if cred.Server == "" || cred.Token == "" {
		return cred, jellyfin.ErrSignedOut
	}
	if cred.LibraryID == "" {
		return cred, errJellyfinNoLibrary
	}
	return cred, nil
}

func (b *StandaloneBackend) jellyfinVerifyServer(ctx context.Context, cred jellyfinCredential) error {
	info, err := b.getJellyfin().ServerInfo(ctx)
	if err != nil {
		return err
	}
	if cred.ServerID != "" && info.ID != cred.ServerID {
		return errJellyfinServerChanged
	}
	if current := b.jellyfinCredentialState(); current != cred {
		return errJellyfinServerChanged
	}
	return nil
}

func (b *StandaloneBackend) jellyfinItem(ctx context.Context, native string) (jellyfin.Item, jellyfinCredential, error) {
	cred, err := b.jellyfinSourceCredential()
	if err != nil {
		return jellyfin.Item{}, cred, err
	}
	serverID, libraryID, itemID, err := parseJellyfinNative(native)
	if err != nil {
		return jellyfin.Item{}, cred, err
	}
	if serverID != cred.ServerID {
		return jellyfin.Item{}, cred, errJellyfinServerChanged
	}
	if libraryID != cred.LibraryID {
		return jellyfin.Item{}, cred, errJellyfinLibraryChanged
	}
	if err := b.jellyfinVerifyServer(ctx, cred); err != nil {
		return jellyfin.Item{}, cred, err
	}
	item, err := b.getJellyfin().Lookup(ctx, cred.LibraryID, itemID)
	if err != nil {
		return jellyfin.Item{}, cred, err
	}
	if current := b.jellyfinCredentialState(); current != cred {
		return jellyfin.Item{}, cred, errJellyfinServerChanged
	}
	return item, cred, nil
}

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
		album = &media.Ref{Name: item.Album}
	}
	return media.Track{
		ID:         media.ID(media.SourceJellyfin, jellyfinNative(cred.ServerID, cred.LibraryID, item.ID)),
		Source:     media.SourceJellyfin,
		Title:      item.Name,
		Artists:    artists,
		Album:      album,
		DurationMs: int(item.DurationMs()),
	}
}

func (b *StandaloneBackend) jellyfinSearch(ctx context.Context, query string) (media.SearchResults, error) {
	out := catalog.EmptyResults()
	cred, err := b.jellyfinSourceCredential()
	if err != nil {
		return out, err
	}
	if err := b.jellyfinVerifyServer(ctx, cred); err != nil {
		return out, err
	}
	return (catalog.ProviderSearch{Registry: b.PluginSources()}).Jellyfin(ctx, query, func(term string, limit, offset int) (any, error) {
		page, err := b.getJellyfin().SearchLibrary(ctx, cred.LibraryID, term, limit, offset)
		if err != nil {
			return nil, err
		}
		if b.jellyfinCredentialState() != cred {
			return nil, errJellyfinServerChanged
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

func (b *StandaloneBackend) jellyfinLookupNative(ctx context.Context, native string) (media.Track, error) {
	item, cred, err := b.jellyfinItem(ctx, native)
	if err != nil {
		return media.Track{}, err
	}
	return jellyfinTrack(cred, item), nil
}

func (b *StandaloneBackend) openJellyfinStream(ctx context.Context, native string, interrupted func() bool) (audio.Source, error) {
	item, _, err := b.jellyfinItem(ctx, native)
	if err != nil {
		return nil, err
	}
	return b.getJellyfin().OpenWithInterrupt(ctx, item, interrupted)
}

func (b *StandaloneBackend) prepareJellyfinStream(ctx context.Context, track media.Track) (player.Source, error) {
	source, native, err := media.ParseID(track.ID)
	if err != nil || source != media.SourceJellyfin {
		return player.Source{}, media.ErrBadID
	}
	if _, _, err := b.jellyfinItem(ctx, native); err != nil {
		return player.Source{}, err
	}
	return player.Source{Mode: player.ModeStream, URL: "stream://mixyun/jellyfin/" + native, Track: track}, nil
}

func (b *StandaloneBackend) jellyfinOff(t media.Track) bool {
	return t.RecordingSource() == media.SourceJellyfin && !b.Settings().MediaOn(media.SourceJellyfin)
}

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

func (b *StandaloneBackend) jellyfinEnsureUser(ctx context.Context, cred jellyfinCredential) (jellyfinCredential, error) {
	if cred.UserID != "" {
		return cred, nil
	}
	user, err := b.getJellyfin().CurrentUser(ctx)
	if errors.Is(err, jellyfin.ErrNoUser) {
		return cred, errJellyfinUserRequired
	}
	if err != nil {
		return cred, err
	}
	updated := cred
	updated.UserID, updated.UserName = user.ID, user.Name
	b.jellyfinMu.Lock()
	if b.jellyfinState != cred {
		b.jellyfinMu.Unlock()
		return cred, errJellyfinSessionChanged
	}
	if err := b.jellyfinStore.Save(updated); err != nil {
		b.jellyfinMu.Unlock()
		return cred, err
	}
	b.jellyfinState = updated
	b.jellyfinMu.Unlock()
	return updated, nil
}

func (b *StandaloneBackend) jellyfinCheckSession(cred jellyfinCredential) error {
	if !b.Settings().MediaOn(media.SourceJellyfin) {
		return errJellyfinOff
	}
	if b.jellyfinCredentialState() != cred {
		return errJellyfinSessionChanged
	}
	return nil
}

func (b *StandaloneBackend) jellyfinPlaylists(ctx context.Context) ([]media.Playlist, error) {
	cred, err := b.jellyfinSourceCredential()
	if err != nil {
		return nil, err
	}
	if err := b.jellyfinVerifyServer(ctx, cred); err != nil {
		return nil, err
	}
	cred, err = b.jellyfinEnsureUser(ctx, cred)
	if err != nil {
		return nil, err
	}
	out := []media.Playlist{}
	for offset := 0; ; {
		limit, err := (catalog.ProviderSearch{Registry: b.PluginSources()}).JellyfinLimit(ctx, "playlists", 100)
		if err != nil {
			return nil, err
		}
		page, err := b.getJellyfin().UserPlaylists(ctx, cred.UserID, limit, offset)
		if err != nil {
			return out, err
		}
		if err := b.jellyfinCheckSession(cred); err != nil {
			return nil, err
		}
		for _, p := range page.Items {
			if !jellyfin.ValidID(p.ID) {
				continue
			}
			title := p.Name
			if title == "" {
				title = p.ID
			}
			owner := ""
			if p.OwnerID != "" && p.OwnerID == cred.UserID {
				owner = cred.UserName
			}
			out = append(out, media.Playlist{
				ID:          media.ID(media.SourceJellyfin, jellyfinPlaylistNative(cred.ServerID, cred.UserID, p.ID)),
				Source:      media.SourceJellyfin,
				Title:       title,
				Description: p.Overview,
				Owner:       owner,
				TrackCount:  p.ChildCount,
				Tracks:      []media.Track{},
				Mine:        p.OwnerID != "" && p.OwnerID == cred.UserID,
			})
		}
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			return out, nil
		}
	}
}

const jellyfinLibraryBatchSize = 100

func (b *StandaloneBackend) jellyfinTracksInLibrary(ctx context.Context, cred jellyfinCredential, items []jellyfin.Item) ([]media.Track, error) {
	if err := b.jellyfinCheckSession(cred); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	unique := make([]string, 0, len(items))
	for _, item := range items {
		if !jellyfin.ValidID(item.ID) || seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		unique = append(unique, item.ID)
	}
	found := make(map[string]jellyfin.Item, len(unique))
	for start := 0; start < len(unique); start += jellyfinLibraryBatchSize {
		end := min(start+jellyfinLibraryBatchSize, len(unique))
		if err := b.jellyfinCheckSession(cred); err != nil {
			return nil, err
		}
		batch, err := b.getJellyfin().LookupMany(ctx, cred.LibraryID, unique[start:end])
		if err != nil {
			if sessionErr := b.jellyfinCheckSession(cred); sessionErr != nil {
				return nil, sessionErr
			}
			return nil, err
		}
		for id, item := range batch {
			found[id] = item
		}
		if err := b.jellyfinCheckSession(cred); err != nil {
			return nil, err
		}
	}
	tracks := make([]media.Track, 0, len(items))
	for _, item := range items {
		looked, ok := found[item.ID]
		if !ok || !jellyfin.ValidID(item.ID) {
			continue
		}
		tracks = append(tracks, jellyfinTrack(cred, looked))
	}
	return tracks, nil
}

func (b *StandaloneBackend) jellyfinPlaylistTracks(ctx context.Context, native string) ([]media.Track, error) {
	serverID, userID, playlistID, err := parseJellyfinPlaylistNative(native)
	if err != nil {
		return nil, err
	}
	cred, err := b.jellyfinSourceCredential()
	if err != nil {
		return nil, err
	}
	if err := b.jellyfinVerifyServer(ctx, cred); err != nil {
		return nil, err
	}
	cred, err = b.jellyfinEnsureUser(ctx, cred)
	if err != nil {
		return nil, err
	}
	if serverID != cred.ServerID {
		return nil, errJellyfinServerChanged
	}
	if userID != cred.UserID {
		return nil, errJellyfinUserChanged
	}
	if _, err := b.getJellyfin().PlaylistInfo(ctx, playlistID); err != nil {
		return nil, err
	}
	var out []media.Track
	for offset := 0; ; {
		limit, err := (catalog.ProviderSearch{Registry: b.PluginSources()}).JellyfinLimit(ctx, "tracks", 100)
		if err != nil {
			return nil, err
		}
		page, err := b.getJellyfin().PlaylistItems(ctx, playlistID, cred.UserID, limit, offset)
		if err != nil {
			return nil, err
		}
		if err := b.jellyfinCheckSession(cred); err != nil {
			return nil, err
		}
		tracks, err := b.jellyfinTracksInLibrary(ctx, cred, page.Items)
		if err != nil {
			return nil, err
		}
		out = append(out, tracks...)
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			return out, nil
		}
	}
}
