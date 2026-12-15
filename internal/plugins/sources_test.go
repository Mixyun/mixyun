package plugins

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

const testHash = "ABCDEF0123456789ABCDEF0123456789"

func sourceManifest(id string, perms ...string) string {
	quoted := make([]string, len(perms))
	for i, p := range perms {
		quoted[i] = `"` + p + `"`
	}
	return `{"id": "` + id + `", "name": "` + id + `", "version": "1.0.0", "author": "A", "main": "index.js", "api": 2, "permissions": [` + strings.Join(quoted, ", ") + `]}`
}

const sourcePluginJS = `
const hash = "` + testHash + `";
export default function activate(api) {
  api.sources.register({
    id: "demo",
    name: "Demo Music",
    hosts: ["*.kugou.com"],
    async search(query) {
      return [
        { id: hash, source: "spoofed", title: "Song " + query, artists: [{ name: "Artist" }], durationMs: 1000,
          artwork: [{ url: "https://img.kugou.com/a.jpg" }, { url: "file:///etc/passwd" }], url: "https://www.kugou.com/song/" + hash },
        { id: "../bad", title: "ignored" },
      ];
    },
    async resolve(track) {
      const native = track.id.split(":").pop();
      return { url: "https://audio.kugou.com/" + native + ".mp3?sign=temp", mimeType: "audio/mpeg" };
    },
  });
  api.commands.register({
    id: "search",
    title: "Search",
    run: async () => {
      const tracks = await api.sources.search("demo", "q");
      api.ui.toast("found " + tracks[0].id + " " + tracks[0].title + " " + tracks[0].artwork.length);
    },
  });
}
`

func TestPluginSourceSearchPrepareAndCleanup(t *testing.T) {
	h := newTestHost(t)
	h.install("src", sourceManifest("src", "network", "playback"), map[string]string{"index.js": sourcePluginJS})
	h.enable("src")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(media.PluginSource("src", "demo")) })
	source := media.PluginSource("src", "demo")
	tracks, err := h.a.PluginSources().Search(t.Context(), source, " x ")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("search = %+v, %v", tracks, err)
	}
	track := tracks[0]
	wantID := "pl:src/demo:" + testHash
	if track.ID != wantID || track.Source != source || track.Title != "Song x" {
		t.Fatalf("track = %+v", track)
	}
	if len(track.Artwork) != 1 || track.Artwork[0].URL != "https://img.kugou.com/a.jpg" {
		t.Fatalf("artwork = %+v", track.Artwork)
	}
	// The plugin's own page/command searches through the bridge too,
	// without deadlocking the plugin loop.
	h.wait("the command", func() bool { return len(h.Commands()) == 1 })
	h.Commands()[0].Run()
	h.wait("the command's search", func() bool { return h.ui.said("found " + wantID + " Song q 1") })

	src, err := h.a.Services().Player.PrepareStream(t.Context(), track)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(src.URL, "/plugin/") {
		t.Fatalf("playback URL = %q", src.URL)
	}
	if _, ok := h.a.PluginSources().Held(strings.TrimPrefix(src.URL, "stream://localhost/plugin/")); !ok {
		t.Fatalf("prepared handle missing for %q", src.URL)
	}

	h.enable()
	h.wait("the source to stop", func() bool { return !h.a.PluginSources().Has(source) })
	if _, err := h.a.Services().Player.PrepareStream(t.Context(), track); err == nil || !strings.Contains(err.Error(), "source disabled") {
		t.Fatalf("prepare after disable = %v", err)
	}
	if media.SourceYouTube.Info().Prefix != "yt" || media.SourceSpotify.Info().Prefix != "sp" {
		t.Fatal("a built-in source changed")
	}
}

func TestPluginSourceNeedsNetworkAndPlaybackPermissions(t *testing.T) {
	h := newTestHost(t)
	h.install("noperm", sourceManifest("noperm"), map[string]string{"index.js": sourcePluginJS})
	h.enable("noperm")
	h.wait("the failure", func() bool { return h.Failure("noperm") != "" && h.ui.said("failed to start") })
	if !strings.Contains(h.Failure("noperm"), "network") || !strings.Contains(h.Failure("noperm"), "playback") {
		t.Fatalf("failure = %q", h.Failure("noperm"))
	}
	if h.a.PluginSources().Has(media.PluginSource("noperm", "demo")) {
		t.Fatal("source registered without permissions")
	}
}

func TestPluginSourceRejectsUnsafeResolve(t *testing.T) {
	h := newTestHost(t)
	js := strings.Replace(sourcePluginJS, `"https://audio.kugou.com/" + native + ".mp3?sign=temp"`, `"http://127.0.0.1/a.mp3"`, 1)
	h.install("unsafe", sourceManifest("unsafe", "network", "playback"), map[string]string{"index.js": js})
	h.enable("unsafe")
	source := media.PluginSource("unsafe", "demo")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })
	tracks, err := h.a.PluginSources().Search(t.Context(), source, "x")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("search = %+v, %v", tracks, err)
	}
	if _, err := h.a.Services().Player.PrepareStream(t.Context(), tracks[0]); err == nil {
		t.Fatal("unsafe audio address accepted")
	}
}

func TestPluginSourceSearchCancelsFetch(t *testing.T) {
	started, requestCanceled := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(requestCanceled)
	}))
	defer srv.Close()
	js := `
export default (api) => {
  api.sources.register({
    id: "slow",
    name: "Slow",
    hosts: ["*.kugou.com"],
    async search() {
      try { await fetch(` + "`" + `PLACEHOLDER` + "`" + `); } catch (e) { throw e }
      return []
    },
    async resolve() { return { url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" } },
  });
}`
	js = strings.Replace(js, "PLACEHOLDER", srv.URL, 1)
	h := newTestHost(t)
	h.install("slow", sourceManifest("slow", "network", "playback"), map[string]string{"index.js": js})
	h.enable("slow")
	source := media.PluginSource("slow", "slow")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := h.a.PluginSources().Search(ctx, source, "q")
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the plugin's request didn't start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("search err = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("search didn't stop after cancel")
	}
	select {
	case <-requestCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("the plugin's HTTP request kept running after cancel")
	}
}
