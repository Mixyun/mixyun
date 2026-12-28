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
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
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

func TestSearchPlaylistSummaryAndDetail(t *testing.T) {
	h := newTestHost(t)
	h.install("src", sourceManifest("src", "network", "playback"), map[string]string{"index.js": `
export default function activate(api) {
  api.sources.register({id:"demo", name:"Demo", hosts:["audio.kugou.com"],
    search: () => ({tracks:[], playlists: api.sources.searchPlaylists ? [
      {id:"parts.1", title:"Set", trackCount:120, tracks:[{id:"unused",title:"unused"}]},
      {id:"parts.1", title:"duplicate"}, {id:"../bad", title:"invalid"}
    ] : []}),
    playlist: id => ({id, title:"Set", tracks:[{id:"1.42",title:"P2"}]}),
    resolve: () => ({url:"https://audio.kugou.com/song.mp3", mimeType:"audio/mpeg"})
  });
}`})
	h.enable("src")
	source := media.PluginSource("src", "demo")
	r := h.a.PluginSources()
	h.wait("source", func() bool { return r.Has(source) })
	got, err := r.SearchCatalog(t.Context(), source, "set")
	if err != nil || len(got.Tracks) != 0 || len(got.Playlists) != 1 {
		t.Fatalf("search: %+v, %v", got, err)
	}
	p := got.Playlists[0]
	if p.ID != media.ID(source, "parts.1") || p.Source != source || p.TrackCount != 120 || len(p.Tracks) != 0 {
		t.Fatalf("summary: %+v", p)
	}
	detail, err := r.Playlist(t.Context(), source, "parts.1")
	if err != nil || len(detail.Tracks) != 1 || detail.Tracks[0].ID != media.ID(source, "1.42") {
		t.Fatalf("detail: %+v, %v", detail, err)
	}
}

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

func TestPluginSourceQualityLyricsAndIdentity(t *testing.T) {
	h := newTestHost(t)
	h.install("rich", sourceManifest("rich", "network", "playback"), map[string]string{"index.js": `
export default function activate(api) {
  api.sources.register({
    id: "rich",
    name: "Rich Music",
    hosts: ["*.kugou.com"],
    selectQuality: true,
    async search() {
      return [{ id: "ABC", title: "晴天", artists: [{ name: "周杰伦" }], durationMs: 269000, artwork: [] }];
    },
    async resolve(track, options) {
      return {
        url: "https://audio.kugou.com/" + track.id.split(":").pop() + ".mp3?q=" + (options?.quality ?? "none"),
        qualityReport: options.quality === "best" ? {tier: "high", kbps: 320, reason: "account"} : {kbps: "invalid"},
        mimeType: "audio/mpeg",
        trackId: track.id,
        title: track.title,
        durationMs: 270000,
      };
    },
    async lyrics(track) {
      return { synced: true, source: "Kugou Lyrics", lines: [
        { timeMs: 1000, text: "第一句 " + track.title },
        { timeMs: 2000, text: "第二句" },
      ] };
    },
  });
}`})
	h.enable("rich")
	source := media.PluginSource("rich", "rich")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })
	if info := source.Info(); !info.SelectQuality || !info.NativeLyrics {
		t.Fatalf("source info = %+v", info)
	}
	tracks, err := h.a.PluginSources().Search(t.Context(), source, "晴天")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("search = %+v, %v", tracks, err)
	}
	track := tracks[0]
	audio, err := h.a.PluginSources().ResolveQuality(t.Context(), track, pluginsources.QualitySaver)
	if err != nil || !strings.Contains(audio.URL, "q=saver") || audio.Quality != (pluginsources.QualityReport{Requested: "saver"}) {
		t.Fatalf("resolve saver = %+v, %v", audio, err)
	}
	audio, err = h.a.PluginSources().Resolve(t.Context(), track)
	if err != nil || !strings.Contains(audio.URL, "q=best") || audio.Quality != (pluginsources.QualityReport{Requested: "best", Tier: "high", Kbps: 320, Reason: "account"}) {
		t.Fatalf("resolve best = %+v, %v", audio, err)
	}
	l, err := h.a.Services().Catalog.Lyrics(t.Context(), track)
	if err != nil || !l.Synced || l.Source != "Kugou Lyrics" || l.Language != "zh" || len(l.Lines) != 2 || l.Lines[0].Text != "第一句 晴天" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
}

func TestPluginSourceRefusesMismatchedAudio(t *testing.T) {
	h := newTestHost(t)
	h.install("wrong", sourceManifest("wrong", "network", "playback"), map[string]string{"index.js": `
export default function activate(api) {
  api.sources.register({
    id: "wrong",
    name: "Wrong",
    hosts: ["*.kugou.com"],
    search: () => [{ id: "ABC", title: "晴天", artists: [], durationMs: 269000, artwork: [] }],
    resolve: (track) => ({ url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg",
      trackId: "pl:wrong/wrong:OTHER" }),
  });
}`})
	h.enable("wrong")
	source := media.PluginSource("wrong", "wrong")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })
	tracks, err := h.a.PluginSources().Search(t.Context(), source, "q")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("search = %+v, %v", tracks, err)
	}
	if _, err := h.a.PluginSources().Resolve(t.Context(), tracks[0]); !errors.Is(err, pluginsources.ErrMismatch) {
		t.Fatalf("resolve err = %v, want ErrMismatch", err)
	}
}

func TestPluginSourceLyricsDoesNotReenter(t *testing.T) {
	h := newTestHost(t)
	if _, err := h.a.Services().Preferences.Update(func(s *settings.Settings) {
		s.LyricsSources = nil
		for _, k := range settings.LyricsSourceKeys {
			s.LyricsSources = append(s.LyricsSources, settings.LyricsSource{Key: k, Off: true})
		}
	}); err != nil {
		t.Fatal(err)
	}
	h.install("own", sourceManifest("own", "network", "playback"), map[string]string{"index.js": `
export default function activate(api) {
  api.sources.register({
    id: "own",
    name: "Own",
    hosts: ["*.kugou.com"],
    search: () => [{ id: "ABC", title: "Song", artists: [], durationMs: 1000, artwork: [] }],
    resolve: () => ({ url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" }),
    async lyrics(track) {
      try { await api.catalog.lyrics(track); api.ui.toast("nested allowed"); }
      catch (e) { api.ui.toast("nested refused"); }
      return { synced: true, source: "Own", lines: [{ timeMs: 0, text: "own line" }] };
    },
  });
}`})
	h.enable("own")
	source := media.PluginSource("own", "own")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })
	tracks, err := h.a.PluginSources().Search(t.Context(), source, "q")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("search = %+v, %v", tracks, err)
	}
	l, err := h.a.Services().Catalog.Lyrics(t.Context(), tracks[0])
	if err != nil || !l.Synced || l.Lines[0].Text != "own line" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	h.wait("the nested lookup", func() bool { return h.ui.said("nested refused") })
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

func TestPluginSourceCatalogReentryRefused(t *testing.T) {
	h := newTestHost(t)
	h.install("reenter", sourceManifest("reenter", "network", "playback"), map[string]string{"index.js": `
export default function activate(api) {
  api.sources.register({
    id: "loop",
    name: "Loop",
    hosts: ["*.kugou.com"],
    search: () => [{ id: "ABC", title: "Song", artists: [], durationMs: 1000, artwork: [] }],
    resolve: () => ({ url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" }),
    async album(id) {
      await null;
      try { await api.catalog.album("pl:reenter/loop:" + id); api.ui.toast("album allowed"); }
      catch (e) { api.ui.toast("album refused: " + e.message); }
      return { id, title: "Album" };
    },
    async artist(id) {
      await null;
      try { await api.catalog.artist("pl:reenter/loop:" + id); api.ui.toast("artist allowed"); }
      catch (e) { api.ui.toast("artist refused: " + e.message); }
      return { id, name: "Artist" };
    },
    async playlist(id) {
      await null;
      try { await api.catalog.playlist("pl:reenter/loop:" + id); api.ui.toast("playlist allowed"); }
      catch (e) { api.ui.toast("playlist refused: " + e.message); }
      return { id, title: "Playlist" };
    },
    async radio(track) {
      await null;
      try { await api.catalog.radio(track); api.ui.toast("radio allowed"); }
      catch (e) { api.ui.toast("radio refused: " + e.message); }
      return [];
    },
  });
}`})
	h.enable("reenter")
	source := media.PluginSource("reenter", "loop")
	h.wait("the source", func() bool { return h.a.PluginSources().Has(source) })
	ctx := t.Context()
	if album, err := h.a.PluginSources().Album(ctx, source, "ABC"); err != nil || album.Title != "Album" {
		t.Fatalf("album = %+v, %v", album, err)
	}
	h.wait("album refusal", func() bool { return h.ui.said("album refused") && h.ui.said("cannot re-enter") })
	if artist, err := h.a.PluginSources().Artist(ctx, source, "ABC"); err != nil || artist.Name != "Artist" {
		t.Fatalf("artist = %+v, %v", artist, err)
	}
	h.wait("artist refusal", func() bool { return h.ui.said("artist refused") })
	if playlist, err := h.a.PluginSources().Playlist(ctx, source, "ABC"); err != nil || playlist.Title != "Playlist" {
		t.Fatalf("playlist = %+v, %v", playlist, err)
	}
	h.wait("playlist refusal", func() bool { return h.ui.said("playlist refused") })
	track := media.Track{ID: "pl:reenter/loop:ABC", Source: source, Title: "Song"}
	if tracks, err := h.a.PluginSources().Radio(ctx, source, track); err != nil || len(tracks) != 0 {
		t.Fatalf("radio = %+v, %v", tracks, err)
	}
	h.wait("radio refusal", func() bool { return h.ui.said("radio refused") })
	for _, allowed := range []string{"album allowed", "artist allowed", "playlist allowed", "radio allowed"} {
		if h.ui.said(allowed) {
			t.Fatalf("%s", allowed)
		}
	}
}

func TestPluginSourceCatalogCrossPluginReentryRefused(t *testing.T) {
	h := newTestHost(t)
	h.install("a", sourceManifest("a", "network", "playback"), map[string]string{"index.js": `
export default function activate(api) {
  api.sources.register({
    id: "a",
    name: "A",
    hosts: ["*.kugou.com"],
    search: () => [{ id: "ABC", title: "Song", artists: [], durationMs: 1000, artwork: [] }],
    resolve: () => ({ url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" }),
    async album(id) {
      try { await api.catalog.album("pl:b/b:XYZ"); api.ui.toast("a allowed"); }
      catch (e) { api.ui.toast("a refused: " + e.message); }
      try { await api.sources.search("a", "q"); api.ui.toast("search allowed"); }
      catch (e) { api.ui.toast("search refused"); }
      return { id, title: "A album" };
    },
  });
}`})
	h.install("b", sourceManifest("b", "network", "playback"), map[string]string{"index.js": `
export default function activate(api) {
  api.sources.register({
    id: "b",
    name: "B",
    hosts: ["*.kugou.com"],
    search: () => [{ id: "XYZ", title: "Song", artists: [], durationMs: 1000, artwork: [] }],
    resolve: () => ({ url: "https://audio.kugou.com/a.mp3", mimeType: "audio/mpeg" }),
    async album(id) {
      api.ui.toast("b album ran");
      return { id, title: "B album" };
    },
  });
}`})
	h.enable("a", "b")
	source := media.PluginSource("a", "a")
	h.wait("both sources", func() bool {
		return h.a.PluginSources().Has(source) && h.a.PluginSources().Has(media.PluginSource("b", "b"))
	})
	if album, err := h.a.PluginSources().Album(t.Context(), source, "ABC"); err != nil || album.Title != "A album" {
		t.Fatalf("album = %+v, %v", album, err)
	}
	h.wait("the refusals", func() bool { return h.ui.said("a refused") && h.ui.said("search refused") })
	if h.ui.said("a allowed") || h.ui.said("search allowed") || h.ui.said("b album ran") {
		t.Fatalf("a re-entered another plugin source: %+v", h.ui.toasts)
	}
}
