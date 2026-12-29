package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tui"
)

func installMockJSPlugin(t *testing.T, dataDir, id string) {
	t.Helper()
	dir := filepath.Join(dataDir, "addons", "plugins", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "id": "` + id + `",
  "name": "Mock JS Source",
  "version": "1.0.0",
  "author": "Test",
  "api": 2,
  "apiMin": 2,
  "main": "index.js",
  "permissions": ["network", "playback"]
}`
	indexJS := `export default function activate(api) {
  return api.sources.register({
    id: "demo",
    name: "Mock JS Music",
    hosts: ["*.example.com"],
    selectQuality: true,
    async search(query) {
      return [{
        id: "js-1",
        title: "JS Song " + query,
        artists: [{ name: "JS Artist" }],
        album: { name: "JS Album" },
        durationMs: 195000,
        artwork: []
      }];
    },
    async resolve(track, opts) {
      return {
        url: "https://cdn.example.com/" + track.id + "/" + opts.quality + ".mp3",
        mimeType: "audio/mpeg",
        trackId: track.id,
        title: track.title,
        durationMs: track.durationMs
      };
    },
    async lyrics(track) {
      return {
        synced: true,
        source: "Mock JS Music",
        lines: [{ timeMs: 1000, text: "JS lyric line" }]
      };
    }
  });
}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(indexJS), 0o644); err != nil {
		t.Fatal(err)
	}
}

func startStandaloneIPC(t *testing.T, dirs paths.Dirs, b *StandaloneBackend) {
	t.Helper()
	clients := control.Clients{
		Plugins: b.PluginSources(),
		Library: func() []media.Track { return b.library.Liked() },
	}
	lookup := func(ctx context.Context, source media.Source, id string) (media.Track, error) {
		if _, _, ok := media.ParsePluginSource(source); ok {
			b.syncPlugins()
		}
		return clients.Lookup(ctx, source, id)
	}
	stop, err := control.Listen(dirs.Data, "daemon", control.Service{
		Player:        b.player,
		Settings:      b.Settings,
		Search:        b.SearchFuncs,
		PluginSources: b.PluginSources(),
		Lookup:        lookup,
		Lyrics:        lyricSource(b),
		SyncPlugins:   b.syncPlugins,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
}

func TestStandaloneJSPluginSourceCLIAndDisable(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	installMockJSPlugin(t, dirs.Data, "mockjs")

	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	if err := b.settingsFile.Update(func(st *settings.Settings) error {
		st.SourcesOff = append([]string(nil), settings.MusicSources...)
		st.EnabledPlugins = []string{"mockjs"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	startStandaloneIPC(t, dirs, b)

	call := func(want int, args ...string) (control.Response, string) {
		t.Helper()
		var out, errBuf bytes.Buffer
		got := command(t.Context(), append(args, "--json"), &out, &errBuf)
		var res control.Response
		if json.Unmarshal(out.Bytes(), &res) != nil || got != want || res.OK != (want == 0) {
			t.Fatalf("%v: exit %d, stdout=%s stderr=%s", args, got, out.String(), errBuf.String())
		}
		return res, out.String()
	}

	pluginSrc := media.PluginSource("mockjs", "demo")
	trackID := media.PluginSourceID("mockjs", "demo", "js-1")

	// 1. CLI sources (JSON and plain text) lists the enabled JS plugin source.
	srcRes, _ := call(0, "sources")
	if !slices.ContainsFunc(srcRes.Sources, func(s control.Source) bool {
		return s.ID == pluginSrc && s.Name == "Mock JS Music" && s.Lyrics
	}) {
		t.Fatalf("sources JSON = %+v", srcRes.Sources)
	}
	var plainOut, plainErr bytes.Buffer
	if code := command(t.Context(), []string{"sources"}, &plainOut, &plainErr); code != 0 || !strings.Contains(plainOut.String(), "plugin:mockjs/demo\tMock JS Music") {
		t.Fatalf("sources plain: code=%d out=%q err=%q", code, plainOut.String(), plainErr.String())
	}

	// 2. CLI search --source plugin:mockjs/demo returns the JS plugin's track.
	searchRes, _ := call(0, "search", "starlight", "--source", string(pluginSrc))
	if len(searchRes.Tracks) != 1 || searchRes.Tracks[0].ID != trackID || searchRes.Tracks[0].Title != "JS Song starlight" {
		t.Fatalf("search --source = %+v", searchRes.Tracks)
	}

	// 3. PrepareStream resolves the JS plugin track and holds an opaque token; lyrics uses plugin lyrics.
	prep, err := (tuiPlayerServices{b}).PrepareStream(t.Context(), media.Track{
		ID: trackID, Source: pluginSrc, Title: "JS Song starlight", DurationMs: 195000,
	})
	if err != nil || !strings.HasPrefix(prep.URL, "stream://mixyun/plugin/") {
		t.Fatalf("PrepareStream = %+v, %v", prep, err)
	}
	token := strings.TrimPrefix(prep.URL, "stream://mixyun/plugin/")
	if held, ok := b.PluginSources().Held(token); !ok || held.Audio.URL != "https://cdn.example.com/pl:mockjs/demo:js-1/best.mp3" {
		t.Fatalf("held = %+v, %v", held, ok)
	}
	lyr, err := b.Lyrics(t.Context(), media.Track{ID: trackID, Source: pluginSrc, Title: "JS Song starlight"})
	if err != nil || len(lyr.Lyrics.Lines) != 1 || lyr.Lyrics.Lines[0].Text != "JS lyric line" {
		t.Fatalf("plugin lyrics = %+v, %v", lyr, err)
	}

	// 4. CLI play --id pl:mockjs/demo:js-1 queues the track.
	playRes, _ := call(0, "play", "--id", trackID)
	if playRes.Status == nil || playRes.Status.Track == nil || playRes.Status.Track.ID != trackID {
		t.Fatalf("play --id status = %+v", playRes.Status)
	}

	// 5. Disable the plugin in settings: source disappears from sources, search & play refuse cleanly.
	if err := b.settingsFile.Update(func(st *settings.Settings) error {
		st.EnabledPlugins = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	afterSrc, _ := call(0, "sources")
	if slices.ContainsFunc(afterSrc.Sources, func(s control.Source) bool { return s.ID == pluginSrc }) {
		t.Fatalf("disabled plugin still listed: %+v", afterSrc.Sources)
	}
	disSearch, _ := call(1, "search", "starlight", "--source", string(pluginSrc))
	if !strings.Contains(disSearch.Error, "source disabled") {
		t.Fatalf("disabled search error = %q", disSearch.Error)
	}
	disPlay, _ := call(1, "play", "--id", trackID)
	if !strings.Contains(disPlay.Error, "source disabled") {
		t.Fatalf("disabled play error = %q", disPlay.Error)
	}
	if _, ok := b.PluginSources().Held(token); ok {
		t.Fatal("held token survived plugin disable")
	}
}

func TestCLIPluginSearchPartialErrorAndPlayByQuery(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	if err := b.settingsFile.Update(func(st *settings.Settings) error {
		st.SourcesOff = append([]string(nil), settings.MusicSources...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	goodSrc := media.PluginSource("mock", "good")
	badSrc := media.PluginSource("mock", "bad")
	rmGood, err := b.PluginSources().Register("mock", "Mock", "good", "Mock Good", []string{"*.example.com"},
		func(_ context.Context, q string) ([]media.Track, error) {
			return []media.Track{{
				ID: media.PluginSourceID("mock", "good", "g1"), Source: goodSrc,
				Title: "Good " + q, Artists: []media.Ref{{Name: "Good Band"}}, DurationMs: 120000,
			}}, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://cdn.example.com/g1.mp3", MimeType: "audio/mpeg"}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rmGood()
	rmBad, err := b.PluginSources().Register("mock", "Mock", "bad", "Mock Bad", []string{"*.example.com"},
		func(context.Context, string) ([]media.Track, error) {
			return nil, errors.New("upstream error")
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://cdn.example.com/b1.mp3", MimeType: "audio/mpeg"}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rmBad()
	startStandaloneIPC(t, dirs, b)

	// Plain text search reports partial results on stdout and unavailable source on stderr.
	var out, errOut bytes.Buffer
	if code := command(t.Context(), []string{"search", "dawn"}, &out, &errOut); code != 0 {
		t.Fatalf("search exit %d: out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "pl:mock/good:g1\tGood dawn\tGood Band") {
		t.Fatalf("missing good track in stdout: %q", out.String())
	}
	if !strings.Contains(errOut.String(), "Unavailable sources:") || !strings.Contains(errOut.String(), string(badSrc)) {
		t.Fatalf("missing failed source on stderr: %q", errOut.String())
	}

	// play --query with --source plugin:mock/good plays its first result.
	out.Reset()
	errOut.Reset()
	if code := command(t.Context(), []string{"play", "--query", "dawn", "--source", string(goodSrc), "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("play --query exit %d: %s", code, out.String())
	}
	var playRes control.Response
	if err := json.Unmarshal(out.Bytes(), &playRes); err != nil || !playRes.OK || playRes.Status == nil || playRes.Status.Track == nil || playRes.Status.Track.ID != "pl:mock/good:g1" {
		t.Fatalf("play --query = %+v, %v", playRes, err)
	}
}

func TestRemoteAccountsFallbackToSearchablePlugins(t *testing.T) {
	dirs := paths.Dirs{Data: t.TempDir()}
	src := media.PluginSource("mock", "legacy")
	stop, err := control.Listen(dirs.Data, "desktop", control.Service{Search: func(media.Source) catalog.SearchFuncs {
		var fn catalog.SearchFuncs
		fn.RegisterDirect(src, func(context.Context, string) (media.SearchResults, error) { return catalog.EmptyResults(), nil })
		return fn
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	rb := &RemoteBackend{dirs: dirs, canSearch: true}
	rows := rb.AccountStatuses(t.Context())
	if len(rows) != 1 || rows[0].ID != string(src) || !rows[0].Unavailable {
		t.Fatalf("fallback accounts: %+v", rows)
	}
}

func TestPluginAccountErrorKeepsSourceSelectable(t *testing.T) {
	reg := pluginsources.New()
	opts := mockPlaylistOptions()
	opts.Auth.Status = func(context.Context) (pluginsources.AccountStatus, error) {
		return pluginsources.AccountStatus{}, errors.New("private provider error")
	}
	remove, err := reg.Register("mock", "Mock", "error", "Mock Error", []string{"*.example.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	rows := control.PluginAccounts(t.Context(), reg)
	if len(rows) != 1 || !rows[0].Unavailable || rows[0].Detail != "" || rows[0].ID != "plugin:mock/error" {
		t.Fatalf("account error: %+v", rows)
	}
}

func mockPlaylistOptions() pluginsources.Options {
	return pluginsources.Options{
		Auth: pluginsources.AuthHooks{
			Status: func(context.Context) (pluginsources.AccountStatus, error) {
				return pluginsources.AccountStatus{SignedIn: true, Name: "Listener"}, nil
			},
			SignOut: func(context.Context) error { return nil },
		},
		Playlists: func(context.Context) ([]media.Playlist, error) {
			return []media.Playlist{{ID: "mix", Title: "Plugin mix"}}, nil
		},
		Playlist: func(_ context.Context, id string) (media.Playlist, error) {
			if id != "mix" {
				return media.Playlist{}, media.ErrBadID
			}
			return media.Playlist{ID: id, Title: "Plugin mix", Tracks: []media.Track{{ID: "song", Title: "Playlist song"}}}, nil
		},
	}
}

func TestStandaloneTUIFilterSearchAndPlayPluginSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	if err := b.settingsFile.Update(func(st *settings.Settings) error {
		st.SourcesOff = append([]string(nil), settings.MusicSources...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	src := media.PluginSource("mock", "tui")
	rm, err := b.PluginSources().Register("mock", "Mock", "tui", "Mock TUI", []string{"*.example.com"},
		func(_ context.Context, q string) ([]media.Track, error) {
			return []media.Track{{
				ID: media.PluginSourceID("mock", "tui", "s1"), Source: src,
				Title: "TUI Song " + q, Artists: []media.Ref{{Name: "TUI Artist"}}, DurationMs: 200000,
			}}, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://cdn.example.com/s1.mp3", MimeType: "audio/mpeg"}, nil
		},
		mockPlaylistOptions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rm()
	accounts := b.AccountStatuses(t.Context())
	if !slices.ContainsFunc(accounts, func(row tui.AccountStatus) bool {
		return row.ID == string(src) && row.SignedIn && row.Detail == "Listener"
	}) {
		t.Fatalf("missing standalone plugin account: %+v", accounts)
	}
	groups, err := b.ServicePlaylists(t.Context())
	if err != nil || len(groups) != 1 || len(groups[0].Playlists) != 1 {
		t.Fatalf("plugin library: %+v, %v", groups, err)
	}
	tracks, err := b.PlaylistTracks(t.Context(), groups[0].Playlists[0].ID)
	if err != nil || len(tracks) != 1 || tracks[0].ID != "pl:mock/tui:song" {
		t.Fatalf("plugin tracks: %+v, %v", tracks, err)
	}

	sim := &lockedScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	sim.SetSize(80, 24)
	defer sim.Fini()

	ctx, cancel := context.WithCancel(t.Context())
	tapp := tui.New(tui.Options{Screen: sim, Backend: b, Locale: "en"})
	done := make(chan error, 1)
	go func() { done <- tapp.Run(ctx) }()
	defer func() {
		cancel()
		<-done
	}()

	// Open Search, cycle filter 'f' to Mock TUI, type query, press Enter to search, then Enter to play.
	sim.InjectKey(tcell.KeyRune, '4', tcell.ModNone)
	waitUntil(t, "search view ready", 3*time.Second, func() bool {
		return strings.Contains(remoteScreenText(sim), "[All]")
	})
	for range 6 {
		txt := remoteScreenText(sim)
		if strings.Contains(txt, "[Mock TUI]") {
			break
		}
		sim.InjectKey(tcell.KeyRune, 'f', tcell.ModNone)
		waitUntil(t, "filter step", 2*time.Second, func() bool {
			return remoteScreenText(sim) != txt
		})
	}
	waitUntil(t, "plugin filter selected", 3*time.Second, func() bool {
		return strings.Contains(remoteScreenText(sim), "[Mock TUI]")
	})
	sim.InjectKey(tcell.KeyRune, '/', tcell.ModNone)
	for _, r := range "rain" {
		sim.InjectKey(tcell.KeyRune, r, tcell.ModNone)
	}
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitUntil(t, "plugin track displayed", 3*time.Second, func() bool {
		return strings.Contains(remoteScreenText(sim), "TUI Song rain")
	})
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitUntil(t, "plugin track queued on standalone player", 3*time.Second, func() bool {
		st := b.Snapshot()
		return st.Track != nil && st.Track.ID == "pl:mock/tui:s1"
	})
}

func TestRemoteTUIAndDesktopIPCPluginSources(t *testing.T) {
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.ResolveWith("linux", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	id, err := remote.NewIdentity()
	if err != nil {
		t.Fatal(err)
	}
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{})
	defer p.Close()
	a, err := app.New(app.Options{
		DataDir:  dirs.Data,
		CacheDir: dirs.Cache,
		Builtin:  builtin.FS,
		Version:  "test",
		Remote: &app.RemoteOptions{
			Identity: id,
			Name:     "Desktop",
			Player:   func() *player.Player { return p },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.Services().Preferences.Update(func(st *settings.Settings) {
		st.DiscordPresence = false
		st.Notifications = false
		st.SourcesOff = append([]string(nil), settings.MusicSources...)
	}); err != nil {
		t.Fatal(err)
	}

	goodSrc := media.PluginSource("remote", "good")
	badSrc := media.PluginSource("remote", "bad")
	var badFail atomic.Bool
	badFail.Store(true)

	removeGood, err := a.PluginSources().RegisterCatalog("remote", "Remote", "good", "Remote Good", []string{"*.example.com"},
		func(_ context.Context, q, _ string) (pluginsources.SearchPage, error) {
			return pluginsources.SearchPage{Playlists: []media.Playlist{{ID: "mix", Title: "Plugin mix"}}, Tracks: []media.Track{{
				ID: media.PluginSourceID("remote", "good", "r1"), Source: goodSrc,
				Title: "Remote Plugin " + q, Artists: []media.Ref{{Name: "Remote Band"}}, DurationMs: 180000,
			}}}, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://cdn.example.com/r1.mp3", MimeType: "audio/mpeg"}, nil
		},
		mockPlaylistOptions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer removeGood()
	removeBad, err := a.PluginSources().Register("remote", "Remote", "bad", "Remote Bad", []string{"*.example.com"},
		func(context.Context, string) ([]media.Track, error) {
			if badFail.Load() {
				return nil, errors.New("remote plugin down")
			}
			return []media.Track{{
				ID: media.PluginSourceID("remote", "bad", "r2"), Source: badSrc,
				Title: "Remote Recovered", Artists: []media.Ref{{Name: "Band 2"}},
			}}, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://cdn.example.com/r2.mp3", MimeType: "audio/mpeg"}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer removeBad()

	clients := control.Clients{Plugins: a.PluginSources()}
	searchFn := func(only media.Source) catalog.SearchFuncs {
		fn := catalog.SearchFuncs{Settings: a.Services().Preferences.Get()}
		for _, entry := range a.PluginSources().List() {
			s := entry.Source
			if only != "" && only != s {
				continue
			}
			fn.Register(s, func(ctx context.Context, q string) (media.SearchResults, error) {
				return a.PluginSources().SearchCatalog(ctx, s, q)
			})
		}
		return fn
	}
	stopControl, err := control.Listen(dirs.Data, "desktop", control.Service{
		Player:        p,
		Settings:      a.Services().Preferences.Get,
		Search:        searchFn,
		PluginSources: a.PluginSources(),
		Lookup:        clients.Lookup,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stopControl()
	addr, err := a.StartLocalRemote()
	if err != nil {
		t.Fatal(err)
	}

	rb, err := NewRemoteBackend(t.Context(), dirs, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer rb.Flush()
	if !rb.CanSearch() {
		t.Fatal("expected RemoteBackend.CanSearch() == true when desktop IPC supports sources")
	}
	if got := rb.SourceName(goodSrc); got != "Remote Good" {
		t.Fatalf("SourceName = %q, want Remote Good", got)
	}

	sim := &lockedScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	sim.SetSize(80, 24)
	defer sim.Fini()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tapp := tui.New(tui.Options{Screen: sim, Backend: rb, Locale: "en"})
	done := make(chan error, 1)
	go func() { done <- tapp.Run(ctx) }()

	// 1. Open Search in Remote TUI, search all sources -> sees Remote Good result + Remote Bad failure.
	sim.InjectKey(tcell.KeyRune, '/', tcell.ModNone)
	for _, r := range "wave" {
		sim.InjectKey(tcell.KeyRune, r, tcell.ModNone)
	}
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		txt := remoteScreenText(sim)
		if strings.Contains(txt, "Remote Plugin wave") && strings.Contains(txt, "Remote Bad ! R Retry") {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if txt := remoteScreenText(sim); !strings.Contains(txt, "Remote Plugin wave") || !strings.Contains(txt, "Remote Bad ! R Retry") {
		t.Fatalf("remote plugin search result and error missing:\n%s", txt)
	}

	// 2. Retry failing plugin source over IPC.
	badFail.Store(false)
	sim.InjectKey(tcell.KeyRune, 'R', tcell.ModNone)
	waitUntil(t, "remote plugin retry recovered", 5*time.Second, func() bool {
		return strings.Contains(remoteScreenText(sim), "Remote Recovered")
	})

	// 3. Filter ('f') to Remote Good and play selected track -> updates Desktop player & Remote snapshot.
	for range 6 {
		txt := remoteScreenText(sim)
		if strings.Contains(txt, "[Remote Good]") {
			break
		}
		sim.InjectKey(tcell.KeyRune, 'f', tcell.ModNone)
		waitUntil(t, "remote filter step", 2*time.Second, func() bool {
			return remoteScreenText(sim) != txt
		})
	}
	waitUntil(t, "remote filter to Remote Good", 3*time.Second, func() bool {
		txt := remoteScreenText(sim)
		return strings.Contains(txt, "[Remote Good]") && strings.Contains(txt, "Remote Plugin wave")
	})
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitUntil(t, "desktop received plugin track and pushed pl: ID to remote", 5*time.Second, func() bool {
		snap := rb.Snapshot()
		return snap.Track != nil && snap.Track.ID == "pl:remote/good:r1" && snap.Track.Source == goodSrc
	})

	sim.InjectKey(tcell.KeyRune, '5', tcell.ModNone)
	waitUntil(t, "remote account", 3*time.Second, func() bool { return strings.Contains(remoteScreenText(sim), "Signed in (Listener)") })
	sim.InjectKey(tcell.KeyEnd, 0, tcell.ModNone)
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitUntil(t, "account source selected", 3*time.Second, func() bool { return strings.Contains(remoteScreenText(sim), "[Remote Good]") })
	sim.InjectKey(tcell.KeyBacktab, 0, tcell.ModNone)
	waitUntil(t, "remote playlist summary", 3*time.Second, func() bool { return strings.Contains(remoteScreenText(sim), "Plugin mix") })
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitUntil(t, "remote playlist tracks", 3*time.Second, func() bool { return strings.Contains(remoteScreenText(sim), "Playlist song") })
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitUntil(t, "desktop playing playlist track", 3*time.Second, func() bool { snap := rb.Snapshot(); return snap.Track != nil && snap.Track.ID == "pl:remote/good:song" })
	sim.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	sim.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	// 4. Disable Remote Good on desktop while Remote TUI is filtered to it -> graceful error on search.
	removeGood()
	if _, err := rb.PlaylistTracks(t.Context(), "pl:remote/good:mix"); err == nil {
		t.Fatal("disabled playlist still available")
	}
	if rows := rb.AccountStatuses(t.Context()); len(rows) != 1 || !rows[0].NoAuth || rows[0].ID != string(badSrc) {
		t.Fatalf("stale accounts: %+v", rows)
	}
	sim.InjectKey(tcell.KeyRune, '/', tcell.ModNone)
	sim.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitUntil(t, "remote TUI shows disabled plugin error", 5*time.Second, func() bool {
		txt := remoteScreenText(sim)
		return strings.Contains(txt, "Remote Good !") || strings.Contains(txt, "Search failed")
	})

	// Also verify RemoteBackend sources exclude disabled plugin.
	fn := rb.SearchFuncs("")
	if slices.Contains(fn.Sources(), goodSrc) {
		t.Fatalf("disabled source still in RemoteBackend.SearchFuncs: %v", fn.Sources())
	}

	cancel()
	<-done
}
