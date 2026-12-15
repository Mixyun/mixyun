package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/jellyfin"
)

type jellyfinFixture struct {
	server    *httptest.Server
	mu        sync.Mutex
	serverID  string
	token     string
	libraries string
	seenToken []string
}

func newJellyfinFixture(t *testing.T, serverID, token string, libraries string) *jellyfinFixture {
	t.Helper()
	f := &jellyfinFixture{serverID: serverID, token: token, libraries: libraries}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		id, wantToken, libs := f.serverID, f.token, f.libraries
		f.seenToken = append(f.seenToken, r.Header.Get("X-Emby-Token"))
		f.mu.Unlock()
		if r.Header.Get("X-Emby-Token") != wantToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/System/Info":
			fmt.Fprint(w, `{"ServerName":"Home"}`)
		case "/System/Info/Public":
			fmt.Fprintf(w, `{"ServerName":"Home","Version":"10.9","Id":%q}`, id)
		case "/Users/Me":
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"Message":"Token is not owned by a user."}`)
		case "/Library/MediaFolders":
			fmt.Fprint(w, libs)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *jellyfinFixture) setID(id string) {
	f.mu.Lock()
	f.serverID = id
	f.mu.Unlock()
}

func jellyfinApp(t *testing.T, keeper *fakeKeeper) (*App, *Accounts) {
	t.Helper()
	app := &App{
		jellyfin:      jellyfin.New(),
		jellyfinStore: jsonSecret[jellyfinCredential]{&secretStore{key: jellyfinSecret, keep: keeper}},
	}
	return app, &Accounts{app}
}

const jellyfinTestLibraries = `{"Items":[{"Id":"lib-a","Name":"Music","CollectionType":"music"},{"Id":"lib-b","Name":"Jazz","CollectionType":"music"},{"Id":"books","Name":"Books","CollectionType":"books"}]}`

func TestJellyfinConnectSelectAndPersist(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinFixture(t, "srv-a", "tok-a", jellyfinTestLibraries)
	app, accounts := jellyfinApp(t, keeper)
	ctx := t.Context()
	acc, err := accounts.JellyfinConnect(ctx, f.server.URL+"/", " tok-a ")
	if err != nil {
		t.Fatal(err)
	}
	if !acc.SignedIn || acc.Server != f.server.URL || acc.ServerID != "srv-a" || acc.LibraryID != "" {
		t.Fatalf("connected account = %+v", acc)
	}
	data, _ := json.Marshal(acc)
	if strings.Contains(string(data), "tok-a") {
		t.Fatalf("status JSON leaked token: %s", data)
	}
	stored, err := app.jellyfinStore.Load()
	if err != nil || stored.Token != "tok-a" || stored.ServerID != "srv-a" {
		t.Fatalf("stored credential = %+v, %v", stored, err)
	}

	libs, err := accounts.JellyfinLibraries(ctx)
	if err != nil || len(libs) != 2 || libs[0] != (JellyfinLibrary{"lib-a", "Music"}) || libs[1] != (JellyfinLibrary{"lib-b", "Jazz"}) {
		t.Fatalf("libraries = %+v, %v", libs, err)
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "books"); err == nil {
		t.Fatal("selected a non-music library")
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "missing"); err == nil {
		t.Fatal("selected a missing library")
	}
	if got := app.jellyfinAccount(); got.LibraryID != "" {
		t.Fatalf("failed selection changed account: %+v", got)
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "lib-b"); err != nil {
		t.Fatal(err)
	}
	got := app.jellyfinAccount()
	if !got.SignedIn || got.LibraryID != "lib-b" || got.LibraryName != "Jazz" {
		t.Fatalf("selected account = %+v", got)
	}

	// A new app with the same credential store restores the connection and
	// selection without a request until a Jellyfin operation runs.
	reloaded, accounts2 := jellyfinApp(t, keeper)
	reloaded.openJellyfin()
	if got := reloaded.jellyfinAccount(); got != app.jellyfinAccount() {
		t.Fatalf("reloaded account = %+v, want %+v", got, app.jellyfinAccount())
	}
	if _, err := accounts2.JellyfinLibraries(ctx); err != nil {
		t.Fatal(err)
	}

	if err := accounts.JellyfinLogout(ctx); err != nil {
		t.Fatal(err)
	}
	if got := app.jellyfinAccount(); got.SignedIn {
		t.Fatalf("logout left account signed in: %+v", got)
	}
	if _, err := accounts.JellyfinLibraries(ctx); !errors.Is(err, jellyfin.ErrSignedOut) {
		t.Fatalf("signed-out libraries error = %v", err)
	}
	if _, err := app.jellyfinStore.Load(); err == nil {
		t.Fatal("logout left credential in store")
	}
}

func TestJellyfinServerIDIsolation(t *testing.T) {
	keeper := newKeeper()
	a := newJellyfinFixture(t, "srv-a", "tok-a", `{"Items":[{"Id":"lib-shared","Name":"A Music","CollectionType":"music"}]}`)
	b := newJellyfinFixture(t, "srv-b", "tok-b", `{"Items":[{"Id":"lib-b","Name":"B Music","CollectionType":"music"}]}`)
	app, accounts := jellyfinApp(t, keeper)
	ctx := t.Context()
	if _, err := accounts.JellyfinConnect(ctx, a.server.URL, "tok-a"); err != nil {
		t.Fatal(err)
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "lib-shared"); err != nil {
		t.Fatal(err)
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "lib-a-only"); err == nil {
		t.Fatal("selected library from another server")
	}

	// Reconnecting to a different server Id clears the old library.
	acc, err := accounts.JellyfinConnect(ctx, b.server.URL, "tok-b")
	if err != nil {
		t.Fatal(err)
	}
	if acc.ServerID != "srv-b" || acc.LibraryID != "" || acc.LibraryName != "" {
		t.Fatalf("after server switch account = %+v", acc)
	}
	libs, err := accounts.JellyfinLibraries(ctx)
	if err != nil || len(libs) != 1 || libs[0].ID != "lib-b" {
		t.Fatalf("server B libraries = %+v, %v", libs, err)
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "lib-shared"); err == nil {
		t.Fatal("server B selected server A's library id")
	}
	b.mu.Lock()
	bTokens := append([]string(nil), b.seenToken...)
	b.mu.Unlock()
	for _, tok := range bTokens {
		if tok != "tok-b" {
			t.Fatalf("server B saw token %q", tok)
		}
	}

	// Reconnecting with a failed token keeps the previous connection.
	if _, err := accounts.JellyfinConnect(ctx, b.server.URL, "wrong"); err == nil {
		t.Fatal("bad token connected")
	}
	if got := app.jellyfinAccount(); got.ServerID != "srv-b" || !got.SignedIn {
		t.Fatalf("failed reconnect changed account: %+v", got)
	}

	// Same URL answering with a different server Id is refused for libraries
	// and selection, without changing the saved selection.
	if err := accounts.JellyfinSelectLibrary(ctx, "lib-b"); err != nil {
		t.Fatal(err)
	}
	b.setID("srv-changed")
	if _, err := accounts.JellyfinLibraries(ctx); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("changed server libraries error = %v", err)
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "lib-b"); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("changed server select error = %v", err)
	}
	if got := app.jellyfinAccount(); got.ServerID != "srv-b" || got.LibraryID != "lib-b" {
		t.Fatalf("changed server altered account: %+v", got)
	}

	// A server that stops naming its own Id is not the saved server either.
	b.setID("")
	if _, err := accounts.JellyfinLibraries(ctx); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("unnamed server libraries error = %v", err)
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "lib-b"); !errors.Is(err, ErrJellyfinServerChanged) {
		t.Fatalf("unnamed server select error = %v", err)
	}
	if got := app.jellyfinAccount(); got.ServerID != "srv-b" || got.LibraryID != "lib-b" {
		t.Fatalf("unnamed server altered account: %+v", got)
	}
}

// TestJellyfinReconnectSameAddressNewServer clears the old library when the
// address answers as another server: a library Id belongs to the server that
// named it, never to the new one at the same address.
func TestJellyfinReconnectSameAddressNewServer(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinFixture(t, "srv-old", "tok", jellyfinTestLibraries)
	app, accounts := jellyfinApp(t, keeper)
	ctx := t.Context()
	if _, err := accounts.JellyfinConnect(ctx, f.server.URL, "tok"); err != nil {
		t.Fatal(err)
	}
	if err := accounts.JellyfinSelectLibrary(ctx, "lib-a"); err != nil {
		t.Fatal(err)
	}
	f.setID("srv-new")
	acc, err := accounts.JellyfinConnect(ctx, f.server.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if acc.ServerID != "srv-new" || acc.LibraryID != "" || acc.LibraryName != "" {
		t.Fatalf("same address new server account = %+v", acc)
	}
	if got := app.jellyfinAccount(); got != acc {
		t.Fatalf("state = %+v, want %+v", got, acc)
	}
	libs, err := accounts.JellyfinLibraries(ctx)
	if err != nil || len(libs) != 2 || libs[0].ID != "lib-a" {
		t.Fatalf("new server libraries = %+v, %v", libs, err)
	}
}

func TestJellyfinConnectRejectsEmptyAndBadAddress(t *testing.T) {
	_, accounts := jellyfinApp(t, newKeeper())
	if _, err := accounts.JellyfinConnect(t.Context(), "", "t"); err == nil {
		t.Fatal("empty server connected")
	}
	if _, err := accounts.JellyfinConnect(t.Context(), "ftp://example.com", "t"); err == nil {
		t.Fatal("bad scheme connected")
	}
}

// TestJellyfinLegacyCredentialAndRestart keeps a stored credential written
// before the server Id and library fields existed: opening it restores the
// connection, selecting a library fills the server Id, and logout survives a
// restart without keeping the token.
func TestJellyfinLegacyCredentialAndRestart(t *testing.T) {
	keeper := newKeeper()
	f := newJellyfinFixture(t, "srv-legacy", "legacy-token", `{"Items":[{"Id":"lib-old","Name":"Old Music","CollectionType":"music"}]}`)
	legacy := []byte(fmt.Sprintf(`{"server":%q,"token":"legacy-token"}`, f.server.URL))
	if err := keeper.Set(jellyfinSecret, legacy); err != nil {
		t.Fatal(err)
	}
	app, accounts := jellyfinApp(t, keeper)
	app.openJellyfin()
	if got := app.jellyfinAccount(); !got.SignedIn || got.Server != f.server.URL || got.ServerID != "" || got.LibraryID != "" {
		t.Fatalf("legacy open = %+v", got)
	}
	libs, err := accounts.JellyfinLibraries(t.Context())
	if err != nil || len(libs) != 1 || libs[0].Name != "Old Music" {
		t.Fatalf("legacy libraries = %+v, %v", libs, err)
	}
	if err := accounts.JellyfinSelectLibrary(t.Context(), "lib-old"); err != nil {
		t.Fatal(err)
	}
	got := app.jellyfinAccount()
	if got.ServerID != "srv-legacy" || got.LibraryID != "lib-old" || got.LibraryName != "Old Music" {
		t.Fatalf("legacy selected = %+v", got)
	}

	restarted, accounts2 := jellyfinApp(t, keeper)
	restarted.openJellyfin()
	if got := restarted.jellyfinAccount(); got != app.jellyfinAccount() {
		t.Fatalf("restart account = %+v, want %+v", got, app.jellyfinAccount())
	}
	if err := accounts2.JellyfinLogout(t.Context()); err != nil {
		t.Fatal(err)
	}
	afterLogout, accounts3 := jellyfinApp(t, keeper)
	afterLogout.openJellyfin()
	if got := afterLogout.jellyfinAccount(); got.SignedIn {
		t.Fatalf("logout did not survive restart: %+v", got)
	}
	if _, err := accounts3.JellyfinLibraries(t.Context()); !errors.Is(err, jellyfin.ErrSignedOut) {
		t.Fatalf("logged-out libraries = %v", err)
	}
}

func TestJellyfinMalformedSavedCredentialIsSignedOut(t *testing.T) {
	keeper := newKeeper()
	if err := keeper.Set(jellyfinSecret, []byte(`{"server":"ftp://bad.example","token":"tok"}`)); err != nil {
		t.Fatal(err)
	}
	app, accounts := jellyfinApp(t, keeper)
	app.openJellyfin()
	if got := app.jellyfinAccount(); got.SignedIn {
		t.Fatalf("malformed stored credential opened: %+v", got)
	}
	if _, err := accounts.JellyfinLibraries(t.Context()); !errors.Is(err, jellyfin.ErrSignedOut) {
		t.Fatalf("malformed stored credential libraries = %v", err)
	}
}

// TestJellyfinPendingSelectionDoesNotUndoLogout: a selection waiting on the
// server must not write its old connection back after logout, nor bring the
// account back on the next start.
func TestJellyfinPendingSelectionDoesNotUndoLogout(t *testing.T) {
	keeper := newKeeper()
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/System/Info":
			fmt.Fprint(w, `{"ServerName":"Home"}`)
		case "/System/Info/Public":
			fmt.Fprint(w, `{"ServerName":"Home","Version":"10.9","Id":"srv-race"}`)
		case "/Users/Me":
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"Message":"Token is not owned by a user."}`)
		case "/Library/MediaFolders":
			close(started)
			<-release
			fmt.Fprint(w, `{"Items":[{"Id":"lib-a","Name":"Music","CollectionType":"music"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	app, accounts := jellyfinApp(t, keeper)
	ctx := t.Context()
	if _, err := accounts.JellyfinConnect(ctx, server.URL, "tok"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- accounts.JellyfinSelectLibrary(ctx, "lib-a") }()
	<-started
	if err := accounts.JellyfinLogout(ctx); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; !errors.Is(err, ErrJellyfinSessionChanged) {
		t.Fatalf("pending selection error = %v", err)
	}
	if got := app.jellyfinAccount(); got.SignedIn {
		t.Fatalf("pending selection undid logout: %+v", got)
	}
	if _, err := app.jellyfinStore.Load(); err == nil {
		t.Fatal("pending selection restored saved credential")
	}

	restarted, restartedAccounts := jellyfinApp(t, keeper)
	restarted.openJellyfin()
	if got := restarted.jellyfinAccount(); got.SignedIn {
		t.Fatalf("restart restored logged-out account: %+v", got)
	}
	if _, err := restartedAccounts.JellyfinLibraries(ctx); !errors.Is(err, jellyfin.ErrSignedOut) {
		t.Fatalf("logged-out libraries = %v", err)
	}
}
