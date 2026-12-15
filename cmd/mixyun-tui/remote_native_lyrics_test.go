package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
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

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tui"
)

func startRemoteBackend(t *testing.T, d *remoteDesktop, prepare func(*RemoteBackend)) *RemoteBackend {
	t.Helper()
	rb, err := NewRemoteBackend(context.Background(), d.dirs, d.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Flush() })
	rb.initLyrics()
	if prepare != nil {
		prepare(rb)
	}
	return rb
}

func netEaseStub(t *testing.T, answer func(n int32) string) (*netease.Client, *atomic.Int32) {
	t.Helper()
	var asks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/weapi/song/lyric/v1" {
			http.NotFound(w, r)
			return
		}
		n := asks.Add(1)
		fmt.Fprint(w, answer(n))
	}))
	t.Cleanup(srv.Close)
	client := netease.New()
	client.BaseURL = srv.URL
	return client, &asks
}

func injectNetEase(rb *RemoteBackend, client *netease.Client) {
	rb.neteaseOnce.Do(func() {})
	rb.netease = client
}

func waitRemoteTrack(t *testing.T, rb *RemoteBackend, title string) tui.Snapshot {
	t.Helper()
	var snap tui.Snapshot
	waitUntil(t, "remote track "+title, 5*time.Second, func() bool {
		snap = rb.Snapshot()
		return snap.Track != nil && snap.Track.Title == title
	})
	return snap
}

func writeMatches(t *testing.T, dirs paths.Dirs, matches map[string]media.Track) {
	t.Helper()
	data, err := json.Marshal(matches)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Cache, "matches-netease.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRemoteNativeLyricsFromDesktopState(t *testing.T) {
	t.Run("NetEase own", func(t *testing.T) {
		track := media.Track{ID: "ne:123", Source: media.SourceNetEase, Title: "Song", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000}
		d := startRemoteDesktop(t, []media.Track{track})
		if _, err := d.prefs.Update(func(s *settings.Settings) {
			s.Lyrics.LyricsTranslate = []string{"en"}
			s.Translation.LyricsTranslateTo = "zh"
		}); err != nil {
			t.Fatal(err)
		}
		neClient, neAsks := netEaseStub(t, func(int32) string {
			return `{"code":200,"lrc":{"lyric":"[00:01.000]The first line\n[00:03.000]You and me"},"tlyric":{"lyric":"[00:01.000]国语一\n[00:03.000]国语二"}}`
		})
		var fallbackAsks atomic.Int32
		fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fallbackAsks.Add(1)
			http.NotFound(w, r)
		}))
		t.Cleanup(fallback.Close)

		rb := startRemoteBackend(t, d, func(rb *RemoteBackend) {
			injectNetEase(rb, neClient)
			rb.lrclib.BaseURL = fallback.URL
			rb.unison.BaseURL = fallback.URL
			rb.betterLyrics.BaseURL = fallback.URL
		})
		snap := waitRemoteTrack(t, rb, "Song")
		if snap.Track.ID != track.ID {
			t.Fatalf("remote media ID = %q, want %q (UID %q)", snap.Track.ID, track.ID, snap.Queue[0].UID)
		}
		if snap.Queue[0].UID == track.ID {
			t.Fatalf("queue entry UID was replaced by the media ID: %q", snap.Queue[0].UID)
		}
		bundle, err := rb.Lyrics(context.Background(), *snap.Track)
		if err != nil {
			t.Fatal(err)
		}
		if bundle.Lyrics.Source != lyricssources.NetEaseSource || len(bundle.Lyrics.Lines) != 2 || bundle.Lyrics.Lines[0].Text != "The first line" {
			t.Fatalf("remote lyrics = %+v", bundle.Lyrics)
		}
		if len(bundle.Translations) != 2 || bundle.Translations[0] != "国语一" {
			t.Errorf("remote translations = %q", bundle.Translations)
		}
		if neAsks.Load() != 1 || fallbackAsks.Load() != 0 {
			t.Errorf("asks: NetEase %d fallback %d, want 1 and 0", neAsks.Load(), fallbackAsks.Load())
		}
	})

	t.Run("Spotify matched to NetEase", func(t *testing.T) {
		track := media.Track{ID: "sp:x", Source: media.SourceSpotify, Title: "Song", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000}
		matched := media.Track{ID: "ne:456", Source: media.SourceNetEase, Title: "Song", DurationMs: 200000}
		d := startRemoteDesktopWith(t, []media.Track{track}, func(dirs paths.Dirs) {
			writeMatches(t, dirs, map[string]media.Track{track.ID: matched})
		})
		neClient, neAsks := netEaseStub(t, func(int32) string {
			return `{"code":200,"lrc":{"lyric":"[00:01.000]MATCHED LINE ONE\n[00:03.000]MATCHED LINE TWO"}}`
		})
		rb := startRemoteBackend(t, d, func(rb *RemoteBackend) {
			injectNetEase(rb, neClient)
		})
		snap := waitRemoteTrack(t, rb, "Song")
		if snap.Track.ID != track.ID {
			t.Fatalf("remote media ID = %q, want %q", snap.Track.ID, track.ID)
		}
		bundle, err := rb.Lyrics(context.Background(), *snap.Track)
		if err != nil {
			t.Fatal(err)
		}
		if bundle.Lyrics.Source != lyricssources.NetEaseSource || len(bundle.Lyrics.Lines) == 0 || bundle.Lyrics.Lines[0].Text != "MATCHED LINE ONE" {
			t.Fatalf("matched remote lyrics = %+v, %v", bundle.Lyrics, err)
		}
		if neAsks.Load() != 1 {
			t.Errorf("NetEase asked %d times, want 1", neAsks.Load())
		}
	})

	t.Run("QQ own", func(t *testing.T) {
		track := oneQQTrack()
		asked := ""
		var asks atomic.Int32
		withQQLyrics(t, func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
			asked = mid
			asks.Add(1)
			return qqmusic.SongLyrics{MID: mid, LRC: "[00:01.00]QQ LINE ONE\n[00:04.00]QQ LINE TWO"}, nil
		})
		d := startRemoteDesktop(t, []media.Track{track})
		rb := startRemoteBackend(t, d, nil)
		snap := waitRemoteTrack(t, rb, track.Title)
		if snap.Track.ID != track.ID {
			t.Fatalf("remote media ID = %q, want %q", snap.Track.ID, track.ID)
		}
		bundle, err := rb.Lyrics(context.Background(), *snap.Track)
		if err != nil {
			t.Fatal(err)
		}
		if bundle.Lyrics.Source != lyricssources.QQMusicSource || len(bundle.Lyrics.Lines) == 0 || bundle.Lyrics.Lines[0].Text != "QQ LINE ONE" {
			t.Fatalf("remote QQ lyrics = %+v", bundle.Lyrics)
		}
		_, wantMID, _ := media.ParseID(track.ID)
		if asked != wantMID || asks.Load() != 1 {
			t.Errorf("QQ asked %q %d times, want %q once", asked, asks.Load(), wantMID)
		}
	})
}

func TestRemoteNativeLyricsNetEaseOffAsksNothing(t *testing.T) {
	track := media.Track{ID: "ne:123", Source: media.SourceNetEase, Title: "Song", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000}
	d := startRemoteDesktop(t, []media.Track{track})
	if _, err := d.prefs.Update(func(s *settings.Settings) {
		s.SourcesOff = append(s.SourcesOff, settings.SourceNetEase)
		s.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsLRCLIB)
	}); err != nil {
		t.Fatal(err)
	}
	neClient, neAsks := netEaseStub(t, func(int32) string { return `{"code":200,"lrc":{"lyric":""}}` })
	lrcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"syncedLyrics":"[00:01.00]LRCLIB FALLBACK\n[00:04.00]Again"}`)
	}))
	t.Cleanup(lrcSrv.Close)
	rb := startRemoteBackend(t, d, func(rb *RemoteBackend) {
		injectNetEase(rb, neClient)
		rb.lrclib.BaseURL = lrcSrv.URL
	})
	snap := waitRemoteTrack(t, rb, "Song")
	bundle, err := rb.Lyrics(context.Background(), *snap.Track)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Lyrics.Source != "LRCLIB" || len(bundle.Lyrics.Lines) == 0 || bundle.Lyrics.Lines[0].Text != "LRCLIB FALLBACK" {
		t.Fatalf("lyrics with NetEase off = %+v", bundle.Lyrics)
	}
	if neAsks.Load() != 0 {
		t.Errorf("NetEase asked %d times with its source off, want 0", neAsks.Load())
	}
}

func TestRemoteDuplicateQueueEntryAndSecondPlay(t *testing.T) {
	track := media.Track{ID: "sp:dup", Source: media.SourceSpotify, Title: "Duplicate", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000}
	matched := media.Track{ID: "ne:10", Source: media.SourceNetEase, Title: "Duplicate", DurationMs: 200000}
	d := startRemoteDesktopWith(t, []media.Track{track, track}, func(dirs paths.Dirs) {
		writeMatches(t, dirs, map[string]media.Track{track.ID: matched})
	})
	rb := startRemoteBackend(t, d, nil)
	snap := waitRemoteTrack(t, rb, "Duplicate")
	if len(snap.Queue) != 2 {
		t.Fatalf("queue = %+v, want two entries", snap.Queue)
	}
	first, second := snap.Queue[0].UID, snap.Queue[1].UID
	if first == "" || second == "" || first == second {
		t.Fatalf("queue entry UIDs are not unique: %q, %q", first, second)
	}
	if snap.Queue[0].Track.ID != track.ID || snap.Queue[1].Track.ID != track.ID {
		t.Fatalf("duplicate media IDs = %q, %q", snap.Queue[0].Track.ID, snap.Queue[1].Track.ID)
	}
	rb.PlayEntry(second)
	waitUntil(t, "the second duplicate entry playing", 5*time.Second, func() bool {
		st := d.p.State()
		return st.Index == 1 && st.Queue[1].UID == second
	})
	waitUntil(t, "the remote state current entry", 5*time.Second, func() bool {
		s := rb.Snapshot()
		return s.Track != nil && len(s.Queue) > 0 && s.Queue[0].UID == second && s.Queue[0].Track.ID == track.ID
	})
}

func TestRemoteNativeLyricsOldClientState(t *testing.T) {
	base := t.TempDir()
	dirs, err := paths.ResolveWith("linux", base, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	set := settings.Default()
	set.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsLRCLIB)
	data, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Data, "settings.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	stopControl, err := control.Listen(dirs.Data, "desktop", control.Service{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stopControl)
	id, err := control.LocalIdentity(dirs.Data)
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeRemoteHost{self: id.Fingerprint(), state: remote.State{
		Track:  &remote.Track{Title: "Old Song", Artists: []string{"Artist"}, Source: "netease", Entry: "old-entry"},
		Volume: 1,
	}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &remote.Server{Identity: id, Name: "Desktop", Host: host}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	rb, err := NewRemoteBackend(context.Background(), dirs, ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Flush() })
	rb.initLyrics()
	neClient, neAsks := netEaseStub(t, func(int32) string { return `{"code":200,"lrc":{"lyric":""}}` })
	injectNetEase(rb, neClient)
	lrcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"syncedLyrics":"[00:01.00]OLD FALLBACK\n[00:04.00]Again"}`)
	}))
	t.Cleanup(lrcSrv.Close)
	rb.lrclib.BaseURL = lrcSrv.URL
	snap := waitRemoteTrack(t, rb, "Old Song")
	if snap.Track.ID != "old-entry" || snap.Queue[0].UID != "old-entry" {
		t.Fatalf("old state track = %+v", snap.Track)
	}
	bundle, err := rb.Lyrics(context.Background(), *snap.Track)
	if err != nil || bundle.Lyrics.Source != "LRCLIB" || bundle.Lyrics.Lines[0].Text != "OLD FALLBACK" {
		t.Fatalf("old state lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if neAsks.Load() != 0 {
		t.Errorf("old state asked NetEase %d times", neAsks.Load())
	}
}

func (h *fakeRemoteHost) updateState(fn func(*remote.State)) {
	h.mu.Lock()
	fn(&h.state)
	w := h.watcher
	h.mu.Unlock()
	if w != nil {
		w()
	}
}

// TestRemoteTuiRematchRefetchesLyrics changes the desktop's known NetEase
// match for the same Spotify track and checks the remote TUI fetches again.
func TestRemoteTuiRematchRefetchesLyrics(t *testing.T) {
	base := t.TempDir()
	dirs, err := paths.ResolveWith("linux", base, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	stopControl, err := control.Listen(dirs.Data, "desktop", control.Service{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stopControl)
	id, err := control.LocalIdentity(dirs.Data)
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeRemoteHost{self: id.Fingerprint(), state: remote.State{
		Track:  &remote.Track{Title: "Song", Artists: []string{"Artist"}, Source: "spotify", ID: "sp:x", NeteaseID: "ne:1", Entry: "entry-1"},
		Volume: 1,
	}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &remote.Server{Identity: id, Name: "Desktop", Host: host}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	rb, err := NewRemoteBackend(context.Background(), dirs, ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	rb.initLyrics()
	neClient, neAsks := netEaseStub(t, func(n int32) string {
		if n == 1 {
			return `{"code":200,"lrc":{"lyric":"[00:01.000]FIRST RECORDING LINE\n[00:03.000]First two"}}`
		}
		return `{"code":200,"lrc":{"lyric":"[00:01.000]SECOND RECORDING LINE\n[00:03.000]Second two"}}`
	})
	injectNetEase(rb, neClient)
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	sim.SetSize(80, 24)
	screen := &lockedScreen{SimulationScreen: sim}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	app := tui.New(tui.Options{Screen: screen, Backend: rb, Locale: "en"})
	go func() { done <- app.Run(ctx) }()
	stop := stopTUI(t, cancel, done, rb, sim)
	t.Cleanup(stop)

	waitUntil(t, "first recording lyric", 5*time.Second, func() bool {
		return strings.Contains(remoteScreenText(screen), "FIRST RECORDING LINE")
	})
	if neAsks.Load() != 1 {
		t.Fatalf("NetEase asked %d times, want 1", neAsks.Load())
	}
	host.updateState(func(st *remote.State) {
		st.Track.NeteaseID = "ne:2"
	})
	waitUntil(t, "second recording lyric", 5*time.Second, func() bool {
		return strings.Contains(remoteScreenText(screen), "SECOND RECORDING LINE")
	})
	if got := remoteScreenText(screen); strings.Contains(got, "FIRST RECORDING LINE") {
		t.Fatalf("first recording lyric remained:\n%s", got)
	}
	if neAsks.Load() != 2 {
		t.Errorf("NetEase asked %d times after rematch, want 2", neAsks.Load())
	}
}

func stopTUI(t *testing.T, cancel context.CancelFunc, done chan error, rb *RemoteBackend, sim tcell.SimulationScreen) func() {
	t.Helper()
	return sync.OnceFunc(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		_ = rb.Flush()
		sim.Fini()
	})
}

func TestRemoteNativeLyricsOldQueueQQIDOnly(t *testing.T) {
	base := t.TempDir()
	dirs, err := paths.ResolveWith("linux", base, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	stopControl, err := control.Listen(dirs.Data, "desktop", control.Service{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stopControl)
	id, err := control.LocalIdentity(dirs.Data)
	if err != nil {
		t.Fatal(err)
	}
	qqTrack := oneQQTrack()
	host := &fakeRemoteHost{self: id.Fingerprint(), state: remote.State{
		Track:  &remote.Track{Title: "Old QQ", Entry: "old-qq", ID: qqTrack.ID},
		Volume: 1,
	}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &remote.Server{Identity: id, Name: "Desktop", Host: host}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	var asked atomic.Value
	withQQLyrics(t, func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		asked.Store(mid)
		return qqmusic.SongLyrics{MID: mid, LRC: "[00:01.00]OLD QQ LINE\n[00:04.00]Old QQ two"}, nil
	})
	rb, err := NewRemoteBackend(context.Background(), dirs, ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Flush() })
	rb.initLyrics()
	snap := waitRemoteTrack(t, rb, "Old QQ")
	if snap.Track.ID != qqTrack.ID || snap.Queue[0].UID != "old-qq" {
		t.Fatalf("ID-only QQ remote track = %+v (UID %q)", snap.Track, snap.Queue[0].UID)
	}
	bundle, err := rb.Lyrics(context.Background(), *snap.Track)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Lyrics.Source != lyricssources.QQMusicSource || len(bundle.Lyrics.Lines) == 0 || bundle.Lyrics.Lines[0].Text != "OLD QQ LINE" {
		t.Fatalf("ID-only QQ lyrics = %+v", bundle.Lyrics)
	}
	_, wantMID, _ := media.ParseID(qqTrack.ID)
	if got, _ := asked.Load().(string); got != wantMID {
		t.Errorf("QQ asked MID %q, want %q", got, wantMID)
	}
}

func TestRemoteMismatchedSourceIDRejected(t *testing.T) {
	base := t.TempDir()
	dirs, err := paths.ResolveWith("linux", base, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	set := settings.Default()
	set.Lyrics.LyricsSources = lyricsSourcesOnly(settings.LyricsLRCLIB)
	data, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Data, "settings.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	stopControl, err := control.Listen(dirs.Data, "desktop", control.Service{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stopControl)
	id, err := control.LocalIdentity(dirs.Data)
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeRemoteHost{self: id.Fingerprint(), state: remote.State{
		Track:  &remote.Track{Title: "Mismatch", Entry: "e-mismatch", Source: "qqmusic", ID: "ne:42"},
		Volume: 1,
	}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &remote.Server{Identity: id, Name: "Desktop", Host: host}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	var qqAsks atomic.Int32
	withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		qqAsks.Add(1)
		return qqmusic.SongLyrics{LRC: "[00:01.00]QQ SHOULD NOT APPEAR\n[00:04.00]Two"}, nil
	})
	neClient, neAsks := netEaseStub(t, func(int32) string { return `{"code":200,"lrc":{"lyric":""}}` })
	lrcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"syncedLyrics":"[00:01.00]FALLBACK LINE\n[00:04.00]Again"}`))
	}))
	t.Cleanup(lrcSrv.Close)
	rb, err := NewRemoteBackend(context.Background(), dirs, ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Flush() })
	rb.initLyrics()
	injectNetEase(rb, neClient)
	rb.lrclib.BaseURL = lrcSrv.URL
	snap := waitRemoteTrack(t, rb, "Mismatch")
	bundle, err := rb.Lyrics(context.Background(), *snap.Track)
	if err != nil || bundle.Lyrics.Source != "LRCLIB" || bundle.Lyrics.Lines[0].Text != "FALLBACK LINE" {
		t.Fatalf("mismatched source lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if qqAsks.Load() != 0 || neAsks.Load() != 0 {
		t.Errorf("mismatched source asked QQ %d, NetEase %d times", qqAsks.Load(), neAsks.Load())
	}
}
