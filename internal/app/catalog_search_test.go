package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// TestSearchListsSpotifyPlaylistsItOpens leaves out of a search the Spotify
// playlists of others, whose tracks Spotify shows apps none of (#530), and
// keeps the user's own.
func TestSearchListsSpotifyPlaylistsItOpens(t *testing.T) {
	sp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/me":
			w.Write([]byte(`{"id": "me", "display_name": "Me"}`))
		case "/search":
			w.Write([]byte(`{"playlists": {"items": [
				{"id": "p1", "name": "Thai Viral Song", "owner": {"id": "them", "display_name": "Them"}},
				{"id": "p2", "name": "My Thai mix", "owner": {"id": "me", "display_name": "Me"}}]}}`))
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer sp.Close()
	client := spotify.NewClient(spotify.NewAuth("client"))
	client.BaseURL = sp.URL
	client.SetToken(spotify.Token{AccessToken: "ACCESS", Expiry: time.Now().Add(time.Hour)})
	a := &App{auth: spotify.NewAuth("client"), spotify: client, youtube: youtube.New()}

	set := settings.Default()

	st, err := store.Open(filepath.Join(t.TempDir(), "settings.json"), set)
	if err != nil {
		t.Fatal(err)
	}
	a.settings = st
	a.PluginSources().StartProviders(nil)
	remove, err := a.PluginSources().RegisterProvider(settings.SourceSpotify, func(_ context.Context, method string, input any) (json.RawMessage, error) {
		if method == "search" {
			return json.Marshal(map[string]any{"q": input, "type": "playlist", "limit": 10})
		}
		data := input.(map[string]any)
		page := data["page"].(map[string]any)
		items := page["playlists"].(map[string]any)["items"].([]any)
		var out media.SearchResults
		for _, item := range items {
			p := item.(map[string]any)
			if p["owner"].(map[string]any)["id"] == data["user"] {
				out.Playlists = append(out.Playlists, media.Playlist{ID: "sp:" + p["id"].(string), Source: media.SourceSpotify, Title: p["name"].(string)})
			}
		}
		return json.Marshal(out)
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := (&Catalog{a: a}).search(context.Background(), "thailand")
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Spotify.Playlists; len(got) != 1 || got[0].Title != "My Thai mix" {
		t.Errorf("Spotify's playlists = %+v, want only the user's own", got)
	}

	remove()
	if res, err := (&Catalog{a: a}).search(t.Context(), "thailand"); err != nil || len(res.Spotify.Playlists) > 0 {
		t.Errorf("search after uninstall: %+v, %v", res.Spotify, err)
	}
}

// TestPlaylistOfOthersTellsSaved tells whether the user saved a Spotify
// playlist of others, whose tracks Spotify doesn't show apps, so that its
// page offers to unsave it (#530).
func TestPlaylistOfOthersTellsSaved(t *testing.T) {
	sp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/me":
			w.Write([]byte(`{"id": "me", "display_name": "Me"}`))
		case "/playlists/p1":
			w.Write([]byte(`{"id": "p1", "name": "Thai Viral Song", "owner": {"id": "them", "display_name": "Them"}}`))
		case "/me/library/contains":
			w.Write([]byte(`[true]`))
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer sp.Close()
	client := spotify.NewClient(spotify.NewAuth("client"))
	client.BaseURL = sp.URL
	client.SetToken(spotify.Token{AccessToken: "ACCESS", Expiry: time.Now().Add(time.Hour)})
	a := &App{auth: spotify.NewAuth("client"), spotify: client, youtube: youtube.New()}

	p, err := a.playlist(context.Background(), "sp:p1")
	if !errors.Is(err, spotify.ErrPlaylistUnavailable) || p.Title != "Thai Viral Song" || !p.Saved {
		t.Errorf("playlist = %+v, %v; want its title, saved, and the refusal", p, err)
	}
}
