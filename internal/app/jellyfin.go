package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/fzn0x/mixmusic/internal/jellyfin"
)

// jellyfinSecret is the key of the Jellyfin connection in the system's
// credential store: the server address, its API token, the server's own Id
// and the read-only music library selected there.
const jellyfinSecret = "jellyfin"

// jellyfinCredential is the connection kept for one Jellyfin server. The
// token never leaves Accounts.
type jellyfinCredential struct {
	Server      string `json:"server"`
	Token       string `json:"token"`
	ServerID    string `json:"serverId,omitempty"`
	UserID      string `json:"userId,omitempty"`
	UserName    string `json:"userName,omitempty"`
	LibraryID   string `json:"libraryId,omitempty"`
	LibraryName string `json:"libraryName,omitempty"`
}

// JellyfinAccount is the state of the Jellyfin connection, without the token.
type JellyfinAccount struct {
	SignedIn    bool   `json:"signedIn"`
	Server      string `json:"server,omitempty"`
	ServerID    string `json:"serverId,omitempty"`
	UserID      string `json:"userId,omitempty"`
	UserName    string `json:"userName,omitempty"`
	LibraryID   string `json:"libraryId,omitempty"`
	LibraryName string `json:"libraryName,omitempty"`
}

// JellyfinLibrary is one music library the user may select on the connected
// Jellyfin server.
type JellyfinLibrary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ErrJellyfinServerChanged is returned when the server at the saved address
// answers with another server Id: its libraries and items belong to another
// server, so a fresh connection is required.
var ErrJellyfinServerChanged = errors.New("Jellyfin server changed; reconnect to it")

// ErrJellyfinSessionChanged is returned when the connection changes while a
// Jellyfin request is in flight, so its answer belongs to an old session.
var ErrJellyfinSessionChanged = errors.New("Jellyfin connection changed; try again")

// openJellyfin connects the client with the login kept, if any.
func (a *App) openJellyfin() {
	if a.jellyfin == nil {
		a.jellyfin = jellyfin.New()
	}
	if a.jellyfinStore.secret == nil {
		return
	}
	cred, err := a.jellyfinStore.Load()
	if err != nil || cred.Server == "" || cred.Token == "" {
		return
	}
	if err := a.jellyfin.SetLogin(cred.Server, cred.Token); err != nil {
		return
	}
	a.jellyfinMu.Lock()
	a.jellyfinState = cred
	a.jellyfinMu.Unlock()
}

func (a *App) jellyfinCredential() jellyfinCredential {
	cred, _ := a.jellyfinCredentialWithGeneration()
	return cred
}

// jellyfinCredentialWithGeneration reads the connection and the generation
// of its session together: a request in flight may commit only if the
// generation is still the same, so logout or a reconnect wins over it.
func (a *App) jellyfinCredentialWithGeneration() (jellyfinCredential, uint64) {
	a.jellyfinMu.Lock()
	defer a.jellyfinMu.Unlock()
	return a.jellyfinState, a.jellyfinGeneration
}

// jellyfinAccount is the state of the Jellyfin connection.
func (a *App) jellyfinAccount() JellyfinAccount {
	cred := a.jellyfinCredential()
	if cred.Server == "" || cred.Token == "" {
		return JellyfinAccount{}
	}
	return JellyfinAccount{
		SignedIn:    true,
		Server:      cred.Server,
		ServerID:    cred.ServerID,
		UserID:      cred.UserID,
		UserName:    cred.UserName,
		LibraryID:   cred.LibraryID,
		LibraryName: cred.LibraryName,
	}
}

// JellyfinConnect checks a Jellyfin server and API token, reads the server's
// own Id, and keeps the connection until disconnect. A failed connection
// changes nothing saved. Reconnecting to another server clears its library
// selection; the same server keeps the selection.
func (s *Accounts) JellyfinConnect(ctx context.Context, server, token string) (JellyfinAccount, error) {
	a := s.a
	server, token = strings.TrimSpace(server), strings.TrimSpace(token)
	if server == "" || token == "" {
		return JellyfinAccount{}, errors.New("Jellyfin needs its server address and an API token")
	}
	check := jellyfin.New()
	if a.jellyfin != nil && a.jellyfin.HTTP != nil {
		check.HTTP = a.jellyfin.HTTP
	}
	if err := check.SetLogin(server, token); err != nil {
		return JellyfinAccount{}, err
	}
	old, generation := a.jellyfinCredentialWithGeneration()
	if err := check.Ping(ctx); err != nil {
		return JellyfinAccount{}, fmt.Errorf("Mixyun couldn't connect to Jellyfin, so nothing was kept: %w", err)
	}
	info, err := check.ServerInfo(ctx)
	if err != nil {
		return JellyfinAccount{}, err
	}
	userID, userName := "", ""
	if user, err := check.CurrentUser(ctx); err == nil {
		userID, userName = user.ID, user.Name
	} else if !errors.Is(err, jellyfin.ErrNoUser) {
		return JellyfinAccount{}, err
	}
	normalized, _ := check.Login()
	libraryID, libraryName := "", ""
	if old.Server == normalized && old.ServerID == info.ID {
		libraryID, libraryName = old.LibraryID, old.LibraryName
	}
	cred := jellyfinCredential{
		Server: normalized, Token: token, ServerID: info.ID,
		UserID: userID, UserName: userName,
		LibraryID: libraryID, LibraryName: libraryName,
	}
	a.jellyfinMu.Lock()
	if a.jellyfinGeneration != generation {
		a.jellyfinMu.Unlock()
		return JellyfinAccount{}, ErrJellyfinSessionChanged
	}
	if a.jellyfin == nil {
		a.jellyfin = jellyfin.New()
	}
	if err := a.jellyfin.SetLogin(normalized, token); err != nil {
		a.jellyfinMu.Unlock()
		return JellyfinAccount{}, err
	}
	if err := a.jellyfinStore.Save(cred); err != nil {
		_ = a.jellyfin.SetLogin(old.Server, old.Token)
		a.jellyfinMu.Unlock()
		return JellyfinAccount{}, err
	}
	a.jellyfinState = cred
	a.jellyfinGeneration++
	a.jellyfinMu.Unlock()
	notify()
	return a.jellyfinAccount(), nil
}

// JellyfinLogout forgets the Jellyfin connection.
func (s *Accounts) JellyfinLogout(ctx context.Context) error {
	a := s.a
	a.jellyfinMu.Lock()
	if a.jellyfin != nil {
		_ = a.jellyfin.SetLogin("", "")
	}
	err := a.jellyfinStore.Clear()
	a.jellyfinState = jellyfinCredential{}
	a.jellyfinGeneration++
	a.jellyfinMu.Unlock()
	notify()
	return err
}

// JellyfinLibraries returns the music libraries of the connected server,
// checking that the address still answers as the same server Id.
func (s *Accounts) JellyfinLibraries(ctx context.Context) ([]JellyfinLibrary, error) {
	a := s.a
	cred := a.jellyfinCredential()
	if a.jellyfin == nil || cred.Server == "" || cred.Token == "" {
		return nil, jellyfin.ErrSignedOut
	}
	info, err := a.jellyfin.ServerInfo(ctx)
	if err != nil {
		return nil, err
	}
	if cred.ServerID != "" && info.ID != cred.ServerID {
		return nil, ErrJellyfinServerChanged
	}
	libs, err := a.jellyfin.MusicLibraries(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]JellyfinLibrary, 0, len(libs))
	for _, lib := range libs {
		out = append(out, JellyfinLibrary{ID: lib.ID, Name: lib.Name})
	}
	return out, nil
}

// JellyfinSelectLibrary chooses one of the connected server's music
// libraries. The id must be one that server answers for its own current
// server Id, so an id from another server or a stale connection is refused.
func (s *Accounts) JellyfinSelectLibrary(ctx context.Context, id string) error {
	a := s.a
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("choose a Jellyfin music library")
	}
	cred, generation := a.jellyfinCredentialWithGeneration()
	if a.jellyfin == nil || cred.Server == "" || cred.Token == "" {
		return jellyfin.ErrSignedOut
	}
	info, err := a.jellyfin.ServerInfo(ctx)
	if err != nil {
		return err
	}
	if cred.ServerID != "" && info.ID != cred.ServerID {
		return ErrJellyfinServerChanged
	}
	libs, err := a.jellyfin.MusicLibraries(ctx)
	if err != nil {
		return err
	}
	for _, lib := range libs {
		if lib.ID != id {
			continue
		}
		cred.LibraryID, cred.LibraryName = lib.ID, lib.Name
		if cred.ServerID == "" {
			cred.ServerID = info.ID
		}
		a.jellyfinMu.Lock()
		if a.jellyfinGeneration != generation {
			a.jellyfinMu.Unlock()
			return ErrJellyfinSessionChanged
		}
		if err := a.jellyfinStore.Save(cred); err != nil {
			a.jellyfinMu.Unlock()
			return err
		}
		a.jellyfinState = cred
		a.jellyfinGeneration++
		a.jellyfinMu.Unlock()
		notify()
		return nil
	}
	return errors.New("Jellyfin has no such music library on this server")
}
