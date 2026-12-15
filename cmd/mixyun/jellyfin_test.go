package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

type jellyfinUIServer struct {
	server *httptest.Server
	mu     sync.Mutex
	id     string
	token  string
}

func newJellyfinUIServer(t *testing.T, id, token string) *jellyfinUIServer {
	t.Helper()
	s := &jellyfinUIServer{id: id, token: token}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		id, token := s.id, s.token
		s.mu.Unlock()
		if r.Header.Get("X-Emby-Token") != token {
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
			fmt.Fprint(w, `{"Items":[{"Id":"music","Name":"Music","CollectionType":"music"},{"Id":"jazz","Name":"Jazz","CollectionType":"music"},{"Id":"books","Name":"Books","CollectionType":"books"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *jellyfinUIServer) setID(id string) {
	s.mu.Lock()
	s.id = id
	s.mu.Unlock()
}

func jellyfinUIShell(t *testing.T, keeper *memKeeper) *shell {
	t.Helper()
	return newTestShellOf(t, func(o *app.Options) {
		o.SecretKeeper = keeper
		o.JellyfinSecretKeeper = keeper
		o.NASSecretKeeper = keeper
		o.SyncKeeper = keeper
	})
}

func TestJellyfinAccountUI(t *testing.T) {
	const token = "test-jellyfin-token"
	const serverID = "srv-ui"
	server := newJellyfinUIServer(t, serverID, token)
	keeper := &memKeeper{kept: map[string][]byte{}}
	s := jellyfinUIShell(t, keeper)
	tt := testerOf(t, s, 1280, 2200)
	s.jellyfinServer = server.server.URL + "/"
	s.jellyfinToken = token
	show(s, tt, "/settings/accounts")
	if !tt.HasText("Connect to Jellyfin") || !tt.HasText("Server address") || !tt.HasText("API token") {
		t.Fatalf("Jellyfin form isn't shown: %q", tt.Texts())
	}
	click(t, s, tt, "Connect to Jellyfin")
	waitText(t, s, tt, "Signed in to Jellyfin")
	waitText(t, s, tt, "Use Music")
	if !tt.HasText("Use Jazz") || tt.HasText("Books") {
		t.Fatalf("libraries shown = %q", tt.Texts())
	}
	if tt.HasText(token) {
		t.Fatal("the API token is shown in Settings")
	}
	click(t, s, tt, "Use Music")
	waitText(t, s, tt, "Selected Jellyfin library: Music")

	status := s.svc.Accounts.Status(t.Context())
	if !status.Jellyfin.SignedIn || status.Jellyfin.ServerID != serverID || status.Jellyfin.LibraryID != "music" || status.Jellyfin.LibraryName != "Music" {
		t.Fatalf("connected status = %+v", status.Jellyfin)
	}
	if tt.HasText(token) {
		t.Fatal("the API token is shown in Settings")
	}

	// The same isolated credential store restores the server and library
	// after a restart, and disconnect survives the next one.
	restarted := jellyfinUIShell(t, keeper)
	restarted.forget("accounts")
	rt := testerOf(t, restarted, 1280, 2200)
	show(restarted, rt, "/settings/accounts")
	waitText(t, restarted, rt, "Signed in to Jellyfin")
	waitText(t, restarted, rt, "Selected Jellyfin library: Music")
	if rt.HasText(token) {
		t.Fatal("the API token is shown after restart")
	}
	if got := restarted.svc.Accounts.Status(t.Context()).Jellyfin; got != status.Jellyfin {
		t.Fatalf("restarted status = %+v, want %+v", got, status.Jellyfin)
	}

	click(t, restarted, rt, locales.AccountSettingsDisconnect())
	waitText(t, restarted, rt, "Connect to Jellyfin")
	if got := restarted.svc.Accounts.Status(t.Context()).Jellyfin; got.SignedIn {
		t.Fatalf("disconnect left account signed in: %+v", got)
	}
	after := jellyfinUIShell(t, keeper)
	after.forget("accounts")
	at := testerOf(t, after, 1280, 2200)
	show(after, at, "/settings/accounts")
	waitText(t, after, at, "Connect to Jellyfin")
	if at.HasText("Signed in to Jellyfin") {
		t.Fatalf("logout didn't survive restart: %q", at.Texts())
	}
}

// TestJellyfinRender draws Jellyfin's Settings › Accounts entry before and
// after connecting, selecting a library, restarting and disconnecting to
// MIXMUSIC_RENDER, from a fake server and fake credentials alone.
func TestJellyfinRender(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	const token = "test-jellyfin-token"
	server := newJellyfinUIServer(t, "srv-render", token)
	keeper := &memKeeper{kept: map[string][]byte{}}
	before := jellyfinUIShell(t, keeper)
	bt := testerOf(t, before, 1280, 1600)
	show(before, bt, "/settings/accounts")
	renderTo(t, before, bt, dir, "jellyfin-before-connect")

	s := jellyfinUIShell(t, keeper)
	tt := testerOf(t, s, 1280, 1600)
	s.jellyfinServer = server.server.URL + "/"
	s.jellyfinToken = token
	show(s, tt, "/settings/accounts")
	click(t, s, tt, "Connect to Jellyfin")
	waitText(t, s, tt, "Signed in to Jellyfin")
	waitText(t, s, tt, "Use Music")
	if tt.HasText(token) {
		t.Fatal("the API token is shown in Settings")
	}
	renderTo(t, s, tt, dir, "jellyfin-connected-libraries")

	click(t, s, tt, "Use Jazz")
	waitText(t, s, tt, "Selected Jellyfin library: Jazz")
	renderTo(t, s, tt, dir, "jellyfin-selected-library")

	restarted := jellyfinUIShell(t, keeper)
	restarted.forget("accounts")
	rt := testerOf(t, restarted, 1280, 1600)
	show(restarted, rt, "/settings/accounts")
	waitText(t, restarted, rt, "Signed in to Jellyfin")
	waitText(t, restarted, rt, "Selected Jellyfin library: Jazz")
	renderTo(t, restarted, rt, dir, "jellyfin-after-restart")

	click(t, restarted, rt, locales.AccountSettingsDisconnect())
	waitText(t, restarted, rt, "Connect to Jellyfin")
	renderTo(t, restarted, rt, dir, "jellyfin-after-disconnect")
}
