package plugins

import (
	"context"
	"errors"
	"fmt"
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
	token := src.URL[strings.LastIndex(src.URL, "/plugin/")+len("/plugin/"):]
	if _, ok := h.a.PluginSources().Held(token); !ok {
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

func TestPluginSourceFetchesAreCanceledPerCallback(t *testing.T) {
	startedSearch, canceledSearch := make(chan struct{}), make(chan struct{})
	startedResolve, canceledResolve := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			close(startedSearch)
			<-r.Context().Done()
			close(canceledSearch)
		case "/resolve":
			close(startedResolve)
			<-r.Context().Done()
			close(canceledResolve)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	js := `
export default (api) => {
  api.sources.register({
    id: "both",
    name: "Both",
    hosts: ["*.kugou.com"],
    async search() {
      await null; // the fetch starts in a promise continuation
      try { await fetch("PLACEHOLDER/search") } catch (e) {}
      return [];
    },
    async resolve() {
      try { await fetch("PLACEHOLDER/resolve") } catch (e) {}
      return { url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" };
    },
  });
}`
	js = strings.ReplaceAll(js, "PLACEHOLDER", srv.URL)
	h := newTestHost(t)
	h.install("both", sourceManifest("both", "network", "playback"), map[string]string{"index.js": js})
	h.enable("both")
	source := media.PluginSource("both", "both")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })

	searchCtx, cancelSearch := context.WithCancel(context.Background())
	defer cancelSearch()
	searchDone := make(chan error, 1)
	go func() {
		_, err := h.a.PluginSources().Search(searchCtx, source, "q")
		searchDone <- err
	}()
	select {
	case <-startedSearch:
	case <-time.After(3 * time.Second):
		t.Fatal("the search fetch didn't start")
	}
	resolveCtx, cancelResolve := context.WithCancel(context.Background())
	defer cancelResolve()
	resolveDone := make(chan error, 1)
	track := media.Track{ID: "pl:both/both:ABC", Source: source, Title: "Song"}
	go func() {
		_, err := h.a.PluginSources().Resolve(resolveCtx, track)
		resolveDone <- err
	}()
	select {
	case <-startedResolve:
	case <-time.After(3 * time.Second):
		t.Fatal("the resolve fetch didn't start")
	}

	cancelSearch()
	select {
	case <-canceledSearch:
	case <-time.After(3 * time.Second):
		t.Fatal("canceling the search didn't cancel its fetch")
	}
	select {
	case <-canceledResolve:
		t.Fatal("canceling the search also canceled the resolve fetch")
	case <-time.After(200 * time.Millisecond):
	}
	cancelResolve()
	select {
	case <-canceledResolve:
	case <-time.After(3 * time.Second):
		t.Fatal("canceling the resolve didn't cancel its fetch")
	}
	select {
	case err := <-searchDone:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("search returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("search didn't return")
	}
	select {
	case err := <-resolveDone:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("resolve returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("resolve didn't return")
	}
}

func TestPluginIndependentFetchSurvivesSourceCancel(t *testing.T) {
	started, canceled := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(canceled)
	}))
	defer srv.Close()
	// The fetch runs at activation time: no source callback owns it.
	js := `
export default (api) => {
  api.sources.register({
    id: "independent",
    name: "Independent",
    hosts: ["*.kugou.com"],
    search: () => [],
    resolve: () => ({ url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" }),
  });
  fetch("PLACEHOLDER").catch(() => {});
}`
	js = strings.Replace(js, "PLACEHOLDER", srv.URL, 1)
	h := newTestHost(t)
	h.install("independent", sourceManifest("independent", "network", "playback"), map[string]string{"index.js": js})
	h.enable("independent")
	source := media.PluginSource("independent", "independent")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the plugin's independent fetch didn't start")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := h.a.PluginSources().Search(ctx, source, "q")
		done <- err
	}()
	cancel()
	<-done
	select {
	case <-canceled:
		t.Fatal("canceling a source canceled an independent plugin fetch")
	case <-time.After(200 * time.Millisecond):
	}
	h.enable() // stopping the plugin ends the independent fetch with it.
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("the plugin's own stop didn't cancel its fetch")
	}
}

func TestPluginSourceTwoRealFetchesKeepOwner(t *testing.T) {
	tokenDone, resultsStarted, resultsCanceled := make(chan struct{}), make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			close(tokenDone)
			fmt.Fprint(w, "token-1")
		case "/results":
			close(resultsStarted)
			<-r.Context().Done()
			close(resultsCanceled)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	js := `
export default (api) => {
  api.sources.register({
    id: "twofetch",
    name: "Two Fetch",
    hosts: ["*.kugou.com"],
    async search() {
      const first = await fetch("PLACEHOLDER/token");
      const token = await first.text();
      try { await fetch("PLACEHOLDER/results?token=" + token) } catch (e) {}
      return [];
    },
    resolve: () => ({ url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" }),
  });
}`
	js = strings.ReplaceAll(js, "PLACEHOLDER", srv.URL)
	h := newTestHost(t)
	h.install("twofetch", sourceManifest("twofetch", "network", "playback"), map[string]string{"index.js": js})
	h.enable("twofetch")
	source := media.PluginSource("twofetch", "twofetch")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := h.a.PluginSources().Search(ctx, source, "q")
		done <- err
	}()
	select {
	case <-tokenDone:
	case <-time.After(3 * time.Second):
		t.Fatal("the token request didn't happen")
	}
	select {
	case <-resultsStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("the second request didn't start after the awaits")
	}
	cancel()
	select {
	case <-resultsCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("the second request kept running after cancel")
	}
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("search returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("search didn't return")
	}
}

func TestPluginSourceCanceledCallsAreReleased(t *testing.T) {
	// One event per request: the same handler runs for every iteration.
	started, canceled := make(chan struct{}, 3), make(chan struct{}, 3)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-r.Context().Done()
		canceled <- struct{}{}
	}))
	defer srv.Close()
	js := `
export default (api) => {
  api.sources.register({
    id: "release",
    name: "Release",
    hosts: ["*.kugou.com"],
    async search() {
      try { await fetch("PLACEHOLDER") } catch (e) {}
      return [];
    },
    resolve: () => ({ url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" }),
  });
}`
	js = strings.Replace(js, "PLACEHOLDER", srv.URL, 1)
	h := newTestHost(t)
	h.install("release", sourceManifest("release", "network", "playback"), map[string]string{"index.js": js})
	h.enable("release")
	source := media.PluginSource("release", "release")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })

	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			h.a.PluginSources().Search(ctx, source, "q")
			close(done)
		}()
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("the source fetch didn't start")
		}
		cancel()
		select {
		case <-canceled:
		case <-time.After(3 * time.Second):
			t.Fatal("the fetch wasn't canceled")
		}
		<-done
	}
	h.mu.Lock()
	pl := h.running["release"]
	h.mu.Unlock()
	deadline := time.Now().Add(3 * time.Second)
	for {
		count := make(chan int, 1)
		pl.loop.post(func() { count <- len(pl.sourceCalls) })
		n := 0
		select {
		case n = <-count:
		case <-time.After(3 * time.Second):
			t.Fatal("the plugin loop didn't answer the source call count")
		}
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d canceled source calls stayed registered", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
