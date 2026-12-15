package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tui"
)

// remoteDesktop is an isolated desktop instance with a local remote server,
// sharing its data folder with the remote terminal under test.
type remoteDesktop struct {
	a     *app.App
	p     *player.Player
	dirs  paths.Dirs
	prefs *app.Preferences
	addr  string
}

func startRemoteDesktop(t *testing.T, tracks []media.Track) *remoteDesktop {
	return startRemoteDesktopWith(t, tracks, nil)
}

func startRemoteDesktopWith(t *testing.T, tracks []media.Track, setup func(paths.Dirs)) *remoteDesktop {
	t.Helper()
	dirs, err := paths.ResolveWith("linux", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	if setup != nil {
		setup(dirs)
	}
	id, err := remote.NewIdentity()
	if err != nil {
		t.Fatal(err)
	}
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{Tracks: tracks, Index: 0})
	a, err := app.New(app.Options{
		DataDir:  dirs.Data,
		CacheDir: dirs.Cache,
		Builtin:  builtin.FS,
		Version:  "test",
		Remote: &app.RemoteOptions{
			Identity: id,
			Name:     "Desktop",
			Timing:   remote.Timing{Ping: 100 * time.Millisecond, Silence: 2 * time.Second, StateEvery: 10 * time.Millisecond},
			Player:   func() *player.Player { return p },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	prefs := a.Services().Preferences
	if _, err := prefs.Update(func(s *settings.Settings) {
		s.DiscordPresence, s.Notifications = false, false
	}); err != nil {
		t.Fatal(err)
	}
	stopControl, err := control.Listen(dirs.Data, "desktop", control.Service{Player: p, Settings: prefs.Get})
	if err != nil {
		t.Fatal(err)
	}
	addr, err := a.StartLocalRemote()
	if err != nil {
		stopControl()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stopControl()
		p.Close()
		p.Flush()
		a.Close()
	})
	return &remoteDesktop{a: a, p: p, dirs: dirs, prefs: prefs, addr: addr}
}

// lockedScreen serializes Show and reading the simulation screen, whose
// GetContents returns a slice it later rewrites on Show.
type lockedScreen struct {
	tcell.SimulationScreen
	mu sync.Mutex
}

func (s *lockedScreen) Show() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SimulationScreen.Show()
}

func (s *lockedScreen) Sync() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SimulationScreen.Sync()
}

func remoteScreenText(s *lockedScreen) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	cells, w, h := s.SimulationScreen.GetContents()
	var b strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			if len(c.Runes) > 0 && c.Runes[0] != 0 {
				b.WriteRune(c.Runes[0])
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func waitUntil(t *testing.T, what string, timeout time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func lyricsSourcesOnly(key string) []settings.LyricsSource {
	out := make([]settings.LyricsSource, len(settings.LyricsSourceKeys))
	for i, k := range settings.LyricsSourceKeys {
		out[i] = settings.LyricsSource{Key: k, Off: k != key}
	}
	return out
}

// startRemoteTUI attaches a remote backend to the desktop and runs a
// simulation TUI on it, with its lyrics sources pointed at the stubs.
func startRemoteTUI(t *testing.T, d *remoteDesktop, lrclib, unison string, prepare func(*RemoteBackend)) (*RemoteBackend, *lockedScreen, context.CancelFunc) {
	t.Helper()
	rb, err := NewRemoteBackend(context.Background(), d.dirs, d.addr)
	if err != nil {
		t.Fatal(err)
	}
	rb.initLyrics()
	rb.lrclib.BaseURL = lrclib
	rb.unison.BaseURL = unison
	rb.betterLyrics.BaseURL = lrclib
	// Keep unrelated tests off the real NetEase service and credential store:
	// a native request gets no lyrics and falls through to the stubs below.
	neSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/weapi/song/lyric/v1" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"code":200,"lrc":{"lyric":""}}`))
	}))
	t.Cleanup(neSrv.Close)
	neClient := netease.New()
	neClient.BaseURL = neSrv.URL
	rb.neteaseOnce.Do(func() {})
	rb.netease = neClient
	if prepare != nil {
		prepare(rb)
	}

	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	sim.SetSize(80, 24)
	screen := &lockedScreen{SimulationScreen: sim}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	tapp := tui.New(tui.Options{Screen: screen, Backend: rb, Locale: "en"})
	go func() { done <- tapp.Run(ctx) }()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		_ = rb.Flush()
		sim.Fini()
	})
	t.Cleanup(stop)
	return rb, screen, stop
}

// TestRemoteTuiFollowsDesktopSettings changes the desktop's sources and
// lyrics sources while a remote TUI plays: the same track, the next track
// and a reconnected TUI all use the new settings, without touching the
// desktop queue or playback.
func TestRemoteTuiFollowsDesktopSettings(t *testing.T) {
	tracks := []media.Track{
		{ID: "ne:1", Source: media.SourceNetEase, Title: "Song One", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000},
		{ID: "ne:2", Source: media.SourceNetEase, Title: "Song Two", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000},
	}
	d := startRemoteDesktop(t, tracks)
	if _, err := d.prefs.Update(func(s *settings.Settings) {
		s.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsLRCLIB)
	}); err != nil {
		t.Fatal(err)
	}

	var lrcAsks, uniAsks, reads atomic.Int32
	lrcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lrcAsks.Add(1)
		title := r.URL.Query().Get("track_name")
		fmt.Fprintf(w, `{"syncedLyrics":"[00:01.00]LRCLIB %s\n[00:04.00]Second"}`, title)
	}))
	t.Cleanup(lrcSrv.Close)
	uniSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uniAsks.Add(1)
		title := r.URL.Query().Get("song")
		fmt.Fprintf(w, `{"success":true,"data":{"format":"plain","syncType":"plain","lyrics":"UNISON %s\nSecond"}}`, title)
	}))
	t.Cleanup(uniSrv.Close)

	rb, sim, _ := startRemoteTUI(t, d, lrcSrv.URL, uniSrv.URL, func(rb *RemoteBackend) {
		rb.readFile = func(path string) ([]byte, error) {
			reads.Add(1)
			return os.ReadFile(path)
		}
	})
	waitUntil(t, "initial LRCLIB lyrics for both tracks", 5*time.Second, func() bool {
		return lrcAsks.Load() >= 2 && strings.Contains(remoteScreenText(sim), "LRCLIB Song One")
	})
	waitUntil(t, "the initial settings read", 5*time.Second, func() bool { return reads.Load() >= 1 })

	// Playback progress and heartbeats send states, but the settings did not
	// change: no settings.json read and no lyrics ask.
	readsAtProgress := reads.Load()
	for i := 1; i <= 5; i++ {
		d.p.Time(time.Duration(i)*time.Second, 200*time.Second)
	}
	waitUntil(t, "progress to reach the player", 5*time.Second, func() bool {
		return d.p.State().Position == 5*time.Second
	})
	time.Sleep(250 * time.Millisecond)
	if got := reads.Load(); got != readsAtProgress {
		t.Errorf("settings.json read %d times across progress states, want %d", got, readsAtProgress)
	}
	if got := lrcAsks.Load(); got != 2 {
		t.Errorf("LRCLIB asked %d times across progress states, want 2", got)
	}
	if got := uniAsks.Load(); got != 0 {
		t.Errorf("Unison asked %d times across progress states, want 0", got)
	}

	// An unrelated setting change reloads settings once, but does not refetch
	// lyrics.
	readsBeforeTheme := reads.Load()
	if _, err := d.prefs.Update(func(s *settings.Settings) {
		s.Theme = "aurora"
	}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the unrelated setting reload", 5*time.Second, func() bool {
		return reads.Load() == readsBeforeTheme+1 && rb.Settings().Theme == "aurora"
	})
	time.Sleep(250 * time.Millisecond)
	if got := reads.Load(); got != readsBeforeTheme+1 {
		t.Errorf("settings.json read %d times after one unrelated setting change, want %d", got, readsBeforeTheme+1)
	}
	if got := lrcAsks.Load(); got != 2 {
		t.Errorf("LRCLIB asked %d times after an unrelated setting change, want 2", got)
	}
	if got := uniAsks.Load(); got != 0 {
		t.Errorf("Unison asked %d times after an unrelated setting change, want 0", got)
	}
	before := d.p.State()

	// Turning a music source off is a settings change too: the TUI reloads
	// the settings once and fetches the current and next tracks again.
	readsBeforeSource := reads.Load()
	if _, err := d.prefs.Update(func(s *settings.Settings) {
		s.SourcesOff = append(s.SourcesOff, settings.SourceNetEase)
	}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "lyrics refetched after NetEase was turned off", 5*time.Second, func() bool {
		return lrcAsks.Load() == 4 && reads.Load() == readsBeforeSource+1
	})
	time.Sleep(250 * time.Millisecond)
	if got := reads.Load(); got != readsBeforeSource+1 {
		t.Errorf("settings.json read %d times after the source switch, want %d", got, readsBeforeSource+1)
	}
	if rb.Settings().SourceOn(settings.SourceNetEase) {
		t.Error("remote TUI still sees NetEase on after the desktop turned it off")
	}

	// Changing the lyrics source order shows the new source's lyrics.
	if _, err := d.prefs.Update(func(s *settings.Settings) {
		s.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsUnison)
	}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "Unison lyrics on screen", 5*time.Second, func() bool {
		return uniAsks.Load() == 2 && strings.Contains(remoteScreenText(sim), "UNISON Song One")
	})
	if got := remoteScreenText(sim); strings.Contains(got, "LRCLIB Song One") {
		t.Fatalf("old LRCLIB lyrics remain on screen:\n%s", got)
	}
	if got := lrcAsks.Load(); got != 4 {
		t.Errorf("LRCLIB asked %d times after switching away, want 4", got)
	}

	afterSettings := d.p.State()
	if afterSettings.Index != before.Index || len(afterSettings.Queue) != len(before.Queue) ||
		afterSettings.Playing != before.Playing || afterSettings.Volume != before.Volume {
		t.Errorf("settings change touched the queue or playback: before %+v after %+v", before, afterSettings)
	}

	// Switching track uses the new settings, from the prefetched bundle.
	d.p.Next()
	waitUntil(t, "the next track with Unison lyrics", 5*time.Second, func() bool {
		return strings.Contains(remoteScreenText(sim), "UNISON Song Two")
	})
	if got := uniAsks.Load(); got != 2 {
		t.Errorf("Unison asked %d times after switching track, want 2", got)
	}
	if got := d.p.State(); got.Index != 1 || len(got.Queue) != len(tracks) {
		t.Errorf("switching track left the queue at %+v", got)
	}

	// A reconnected remote TUI starts with the desktop's current settings.
	rb2, err := NewRemoteBackend(context.Background(), d.dirs, d.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb2.Flush() })
	rb2.initLyrics()
	rb2.lrclib.BaseURL = lrcSrv.URL
	rb2.unison.BaseURL = uniSrv.URL
	rb2.betterLyrics.BaseURL = lrcSrv.URL
	waitUntil(t, "the reconnected snapshot", 5*time.Second, func() bool {
		snap := rb2.Snapshot()
		return snap.Track != nil && snap.Track.Title == "Song Two"
	})
	if rb2.Settings().SourceOn(settings.SourceNetEase) {
		t.Error("reconnected TUI sees NetEase on")
	}
	if got := rb2.Settings().Lyrics.SourceOrder(); len(got) != len(settings.LyricsSourceKeys) {
		t.Errorf("reconnected lyrics sources = %+v, want every source named", got)
	} else {
		for _, src := range got {
			if (src.Key == settings.LyricsUnison) == src.Off {
				t.Errorf("reconnected lyrics source %s off=%t", src.Key, src.Off)
			}
		}
	}
	snap := rb2.Snapshot()
	bundle, err := rb2.Lyrics(context.Background(), *snap.Track)
	if err != nil || bundle.Lyrics.Source != "Unison" {
		t.Fatalf("reconnected lyrics = %+v, %v", bundle, err)
	}
	if got := lrcAsks.Load(); got != 4 {
		t.Errorf("LRCLIB asked %d times by the reconnected TUI, want 4", got)
	}
	if got := uniAsks.Load(); got != 3 {
		t.Errorf("Unison asked %d times by the reconnected TUI, want 3", got)
	}
}

func onlyLyricsSourceOn(set settings.Settings, key string) bool {
	for _, src := range set.Lyrics.SourceOrder() {
		if (src.Key == key) == src.Off {
			return false
		}
	}
	return true
}

// TestRemoteBackendRetriesFailedSettingsReload retries a version whose
// read or decode failed, and stops rereading once it succeeded.
func TestRemoteBackendRetriesFailedSettingsReload(t *testing.T) {
	dirs := paths.Dirs{Data: t.TempDir()}
	write := func(set settings.Settings) {
		t.Helper()
		data, err := json.Marshal(set)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dirs.Data, "settings.json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	initial := settings.Default()
	initial.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsLRCLIB)
	write(initial)
	set, data := readRemoteSettings(dirs)
	if !onlyLyricsSourceOn(set, settings.LyricsLRCLIB) {
		t.Fatal("initial settings did not load LRCLIB alone")
	}
	rb := &RemoteBackend{dirs: dirs, set: set, setData: data}
	var reads atomic.Int32
	failRead := atomic.Bool{}
	rb.readFile = func(path string) ([]byte, error) {
		reads.Add(1)
		if failRead.Load() {
			return nil, errors.New("transient read error")
		}
		return os.ReadFile(path)
	}

	unison := settings.Default()
	unison.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsUnison)
	write(unison)
	failRead.Store(true)
	rb.reloadSettings(7)
	if reads.Load() != 1 || !onlyLyricsSourceOn(rb.Settings(), settings.LyricsLRCLIB) {
		t.Fatalf("failed read committed version 7: reads %d, settings %+v", reads.Load(), rb.Settings().Lyrics.SourceOrder())
	}
	failRead.Store(false)
	rb.reloadSettings(7)
	if reads.Load() != 2 || !onlyLyricsSourceOn(rb.Settings(), settings.LyricsUnison) {
		t.Fatalf("same version did not retry after read failure: reads %d, settings %+v", reads.Load(), rb.Settings().Lyrics.SourceOrder())
	}
	rb.reloadSettings(7)
	if reads.Load() != 2 {
		t.Fatalf("settled version 7 read settings again: reads %d", reads.Load())
	}

	// A malformed file does not commit the version either.
	if err := os.WriteFile(filepath.Join(dirs.Data, "settings.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	rb.reloadSettings(8)
	if reads.Load() != 3 || !onlyLyricsSourceOn(rb.Settings(), settings.LyricsUnison) {
		t.Fatalf("failed decode committed version 8: reads %d", reads.Load())
	}
	write(initial)
	rb.reloadSettings(8)
	if reads.Load() != 4 || !onlyLyricsSourceOn(rb.Settings(), settings.LyricsLRCLIB) {
		t.Fatalf("same version did not retry after decode failure: reads %d, settings %+v", reads.Load(), rb.Settings().Lyrics.SourceOrder())
	}

	// A desktop telling no version also retries a failed read before caching
	// the file's stat.
	write(unison)
	failRead.Store(true)
	before := reads.Load()
	rb.reloadSettings(0)
	if reads.Load() != before+1 || !onlyLyricsSourceOn(rb.Settings(), settings.LyricsLRCLIB) {
		t.Fatalf("legacy failed read committed stat: reads %d", reads.Load())
	}
	failRead.Store(false)
	rb.reloadSettings(0)
	if reads.Load() != before+2 || !onlyLyricsSourceOn(rb.Settings(), settings.LyricsUnison) {
		t.Fatalf("legacy same stat did not retry: reads %d, settings %+v", reads.Load(), rb.Settings().Lyrics.SourceOrder())
	}
	readsAfter := reads.Load()
	rb.reloadSettings(0)
	if reads.Load() != readsAfter {
		t.Fatalf("legacy unchanged stat read settings again: reads %d", reads.Load())
	}

	// A persistent failure retries once on the next state, then backs off so
	// progress states don't read the file over and over.
	clock := time.Unix(1_000, 0)
	rb.now = func() time.Time { return clock }
	write(initial)
	failRead.Store(true)
	before = reads.Load()
	rb.reloadSettings(9)
	rb.reloadSettings(9)
	if got := reads.Load() - before; got != 2 {
		t.Fatalf("failed version 9 read %d times before backoff, want 2", got)
	}
	rb.reloadSettings(9)
	rb.reloadSettings(9)
	if got := reads.Load() - before; got != 2 {
		t.Fatalf("backoff still read settings: %d reads", got)
	}
	clock = clock.Add(remoteSettingsRetry)
	rb.reloadSettings(9)
	if got := reads.Load() - before; got != 3 {
		t.Fatalf("after backoff read %d times, want 3", got)
	}
	rb.reloadSettings(9)
	if got := reads.Load() - before; got != 3 {
		t.Fatalf("second backoff read settings: %d reads", got)
	}
	failRead.Store(false)
	clock = clock.Add(remoteSettingsRetry)
	rb.reloadSettings(9)
	if got := reads.Load() - before; got != 4 || !onlyLyricsSourceOn(rb.Settings(), settings.LyricsLRCLIB) {
		t.Fatalf("after backoff recovery reads %d, settings %+v", got, rb.Settings().Lyrics.SourceOrder())
	}
	rb.reloadSettings(9)
	if got := reads.Load() - before; got != 4 {
		t.Fatalf("recovered version 9 read again: %d reads", got)
	}
}

// TestRemoteTuiDropsLateLyricsAfterSettingsChange holds the old source's
// answer open until the desktop changes the lyrics source, then lets it
// arrive: the TUI keeps the new answer, and asks each source once.
func TestRemoteTuiDropsLateLyricsAfterSettingsChange(t *testing.T) {
	track := media.Track{ID: "ne:1", Source: media.SourceNetEase, Title: "Song One", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000}
	d := startRemoteDesktop(t, []media.Track{track})
	if _, err := d.prefs.Update(func(s *settings.Settings) {
		s.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsLRCLIB)
	}); err != nil {
		t.Fatal(err)
	}

	var lrcAsks, uniAsks atomic.Int32
	oldStarted := make(chan struct{}, 1)
	oldRelease := make(chan struct{})
	releaseOld := sync.OnceFunc(func() { close(oldRelease) })
	lrcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lrcAsks.Add(1) == 1 {
			select {
			case oldStarted <- struct{}{}:
			default:
			}
			<-oldRelease
		}
		w.Write([]byte(`{"syncedLyrics":"[00:01.00]OLD LRCLIB LINE\n[00:04.00]Old two"}`))
	}))
	t.Cleanup(lrcSrv.Close)
	t.Cleanup(releaseOld)
	uniSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uniAsks.Add(1)
		w.Write([]byte(`{"success":true,"data":{"format":"plain","syncType":"plain","lyrics":"NEW UNISON LINE\nNew two"}}`))
	}))
	t.Cleanup(uniSrv.Close)

	_, sim, _ := startRemoteTUI(t, d, lrcSrv.URL, uniSrv.URL, nil)
	select {
	case <-oldStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the initial LRCLIB request did not start")
	}
	if _, err := d.prefs.Update(func(s *settings.Settings) {
		s.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsUnison)
	}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "new Unison lyrics on screen", 5*time.Second, func() bool {
		return strings.Contains(remoteScreenText(sim), "NEW UNISON LINE")
	})
	releaseOld()
	time.Sleep(150 * time.Millisecond)
	if got := remoteScreenText(sim); strings.Contains(got, "OLD LRCLIB LINE") {
		t.Fatalf("the late old LRCLIB answer was shown:\n%s", got)
	}
	if got := lrcAsks.Load(); got != 1 {
		t.Errorf("LRCLIB asked %d times, want 1", got)
	}
	if got := uniAsks.Load(); got != 1 {
		t.Errorf("Unison asked %d times, want 1", got)
	}
}
