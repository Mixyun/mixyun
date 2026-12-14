package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func TestJellyfinAccountUI(t *testing.T) {
	const token = "test-jellyfin-token"
	const serverID = "srv-ui"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/System/Info":
			fmt.Fprint(w, `{"ServerName":"Home"}`)
		case "/System/Info/Public":
			fmt.Fprintf(w, `{"ServerName":"Home","Version":"10.9","Id":%q}`, serverID)
		case "/Library/MediaFolders":
			fmt.Fprint(w, `{"Items":[{"Id":"music","Name":"Music","CollectionType":"music"},{"Id":"books","Name":"Books","CollectionType":"books"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	keeper := newDelayedNASKeeper()
	s := newTestShellOf(t, func(o *app.Options) { o.JellyfinSecretKeeper = keeper })
	tt := testerOf(t, s, 1280, 2200)
	s.jellyfinServer = server.URL + "/"
	s.jellyfinToken = token
	show(s, tt, "/settings/accounts")
	click(t, s, tt, "Connect to Jellyfin")
	waitText(t, s, tt, "Signed in to Jellyfin")
	waitText(t, s, tt, "Use Music")
	click(t, s, tt, "Use Music")
	waitText(t, s, tt, "Selected Jellyfin library: Music")

	status := s.svc.Accounts.Status(t.Context())
	if !status.Jellyfin.SignedIn || status.Jellyfin.ServerID != serverID || status.Jellyfin.LibraryID != "music" || status.Jellyfin.LibraryName != "Music" {
		t.Fatalf("connected status = %+v", status.Jellyfin)
	}
	if tt.HasText(token) {
		t.Fatal("the API token is shown in Settings")
	}
	click(t, s, tt, locales.AccountSettingsDisconnect())
	waitText(t, s, tt, "Connect to Jellyfin")
	if got := s.svc.Accounts.Status(t.Context()).Jellyfin; got.SignedIn {
		t.Fatalf("disconnect left account signed in: %+v", got)
	}
}
