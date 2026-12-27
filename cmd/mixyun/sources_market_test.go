package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// Rendering fixtures start with the services their pages exercise. Tests
// for installation remove these registrations before loading real plugins.
var renderProviders sync.Map

func setRenderProviders(t testing.TB, s *shell, config settings.Customize) {
	t.Helper()
	value, exists := renderProviders.LoadOrStore(s, map[string]func(){})
	if !exists {
		t.Cleanup(func() { renderProviders.Delete(s) })
	}
	active := value.(map[string]func())
	for _, key := range settings.MusicSources {
		if !config.SourceOn(key) {
			if remove := active[key]; remove != nil {
				remove()
				delete(active, key)
			}
			continue
		}
		if active[key] != nil {
			continue
		}
		remove, err := s.a.PluginSources().RegisterProvider(key, func(_ context.Context, method string, input any) (json.RawMessage, error) {
			if method == "browse" && key == settings.SourceNAS {
				data, _ := json.Marshal(input)
				var entries []json.RawMessage
				if err := json.Unmarshal(data, &entries); err != nil {
					return nil, err
				}
				indices := make([]int, len(entries))
				for i := range entries {
					indices[i] = i
				}
				return json.Marshal(indices)
			}
			if method == "browse" && key == settings.SourceFiles {
				return json.Marshal(map[string]any{"views": []string{"songs", "albums", "artists"}})
			}
			if method == "search" && key == settings.SourceYouTubeMusic {
				return json.Marshal(map[string]any{"query": input, "filters": map[string]string{"songs": "songs"}})
			}
			if method == "search" && (key == settings.SourceNAS || key == settings.SourceFiles) {
				plan := input.(map[string]any)
				plan["kinds"] = []string{"tracks", "albums", "artists"}
				return json.Marshal(plan)
			}
			if method == "resolve" {
				return json.Marshal(map[string]string{"files": "file", "nas": "nas", "jellyfin": "jf", "navidrome": "nd", "youtubeMusic": "yt", "youtube": "yt", "spotify": "match"}[key])
			}
			return json.Marshal(map[string]any{})
		})
		if err != nil {
			t.Fatal(err)
		}
		active[key] = remove
	}
	s.refresh()
}

func TestSourceLinksUsePluginMarket(t *testing.T) {
	if slices.Contains(settingsTabs, "sources") || len(marketTabLabels()) != 2 {
		t.Fatal("unexpected sources tab")
	}
	s := newTestShell(t)
	setRenderProviders(t, s, settings.Customize{SourcesOff: settings.MusicSources})
	if len(s.set.SourcesOff) != len(settings.MusicSources) {
		t.Fatal("empty registry enabled a source")
	}
	s.set.RegistryOff = true
	s.save()
	tt := testerOf(t, s, 1280, 1400)
	for _, path := range []string{"/settings/sources", "/marketplace/sources"} {
		show(s, tt, path)
		if s.router.Path() != "/marketplace/plugins" {
			t.Fatalf("%q led to %q", path, s.router.Path())
		}
	}
	show(s, tt, "/settings/plugins")
	if tt.HasText("Music sources") {
		t.Fatal("obsolete sources settings")
	}
}

// Exercise the exact registry files of a companion marketplace checkout.
func TestProviderRegistryPackages(t *testing.T) {
	dir := os.Getenv("MIXYUN_PLUGIN_CHECKOUT")
	if dir == "" {
		t.Skip("set MIXYUN_PLUGIN_CHECKOUT to the marketplace checkout")
	}
	server := httptest.NewTLSServer(http.FileServer(http.Dir(dir)))
	defer server.Close()
	s := marketplaceSourceShell(t, server.Client())
	setRenderProviders(t, s, settings.Customize{SourcesOff: settings.MusicSources})
	s.plugins = newAppPluginHost(s.a, s.p)
	t.Cleanup(s.plugins.Close)
	url := server.URL + "/registry.json"
	reg, err := s.svc.Addons.UseRegistry(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	providers := s.a.PluginSources()
	ids := []string{"files", "nas", "jellyfin", "navidrome", "youtube", "youtube-music", "spotify", "podcasts"}
	for _, id := range ids {
		entry, ok := reg.Find(addons.KindPlugin, id)
		if !ok {
			t.Fatalf("missing %s", id)
		}
		inv, err := s.svc.Addons.InstallFrom(t.Context(), url, addons.KindPlugin, entry)
		if err != nil {
			t.Fatalf("install %s: %v", id, err)
		}
		s.plugins.SyncAndWait(s.svc.Preferences.Get().EnabledPlugins, inv.Plugins)
		if failure := s.plugins.Failure(id); failure != "" {
			t.Fatalf("activate %s: %s", id, failure)
		}
	}
	s.refresh()
	if len(s.set.SourcesOff) != 0 {
		t.Fatalf("unregistered: %v", s.set.SourcesOff)
	}
	for _, track := range []media.Track{{ID: "file:abc"}, {ID: "nas:key.data"}, {ID: "jf:server.lib.track"}, {ID: "nd:song"}, {ID: "yt:video", Video: true}, {ID: "yt:music"}, {ID: "sp:song"}, {ID: "yt:ep", Video: true, Episode: &media.Episode{}}} {
		if _, err := providers.Playback(t.Context(), track, s.set, true); err != nil {
			t.Errorf("%s: %v", track.ID, err)
		}
	}
	for _, key := range settings.MusicSources {
		var input any = "song"
		switch key {
		case "files", "nas":
			input = map[string]any{"query": "song", "limit": 20}
		case "podcasts":
			input = map[string]bool{"spotify": true}
		}
		var plan any
		if err := providers.CallProvider(t.Context(), key, "search", input, &plan); err != nil {
			t.Errorf("search %s: %v", key, err)
		}
	}
	for _, tt := range []struct{ key, page, want string }{
		{settings.SourceSpotify, `{"page":{"tracks":{"items":[{"id":"s","name":"Song"}]}}}`, "sp:s"},
		{settings.SourceYouTubeMusic, `{"songs":[{"track":{"id":"yt:m","source":"youtube"}}]}`, "yt:m"},
		{settings.SourceYouTube, `[{"itemSectionRenderer":{"contents":[{"videoRenderer":{"videoId":"v","title":{"simpleText":"Test"}}}]}}]`, "yt:v"},
		{settings.SourceJellyfin, `{"server":"s","library":"l","items":[{"Id":"i","Name":"Title"}]}`, "jf:s.l.i"},
		{settings.SourceNavidrome, `{"searchResult3":{"song":[{"id":"a","title":"Song"}]}}`, "nd:a"},
	} {
		var out media.SearchResults
		if err := providers.CallProvider(t.Context(), tt.key, "results", json.RawMessage(tt.page), &out); err != nil {
			t.Fatalf("%s results: %v", tt.key, err)
		}
		tracks := append(out.Tracks, out.Videos...)
		if len(tracks) != 1 || tracks[0].ID != tt.want || tracks[0].RecordingSource() == "" {
			t.Errorf("%s results: %+v", tt.key, tracks)
		}
	}
	for _, id := range ids {
		if _, err := s.svc.Addons.Uninstall(addons.KindPlugin, id); err != nil {
			t.Fatal(err)
		}
		s.refresh()
	}
	if len(s.set.SourcesOff) != len(ids) || len(s.set.EnabledPlugins) != 0 {
		t.Fatal("uninstall retained sources")
	}
}
