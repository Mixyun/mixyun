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
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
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

func waitRemoteTrack(t *testing.T, rb *RemoteBackend, title string) tui.Snapshot {
	t.Helper()
	var snap tui.Snapshot
	waitUntil(t, "remote track "+title, 5*time.Second, func() bool {
		snap = rb.Snapshot()
		return snap.Track != nil && snap.Track.Title == title
	})
	return snap
}

func TestRemoteDuplicateQueueEntryAndSecondPlay(t *testing.T) {
	track := media.Track{ID: "sp:dup", Source: media.SourceSpotify, Title: "Duplicate", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000}
	d := startRemoteDesktop(t, []media.Track{track, track})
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
		Track:  &remote.Track{Title: "Old Song", Artists: []string{"Artist"}, Source: "spotify", Entry: "old-entry"},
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
		Track:  &remote.Track{Title: "Mismatch", Entry: "e-mismatch", Source: "spotify", ID: "ne:42"},
		Volume: 1,
	}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &remote.Server{Identity: id, Name: "Desktop", Host: host}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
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
	rb.lrclib.BaseURL = lrcSrv.URL
	snap := waitRemoteTrack(t, rb, "Mismatch")
	bundle, err := rb.Lyrics(context.Background(), *snap.Track)
	if err != nil || bundle.Lyrics.Source != "LRCLIB" || bundle.Lyrics.Lines[0].Text != "FALLBACK LINE" {
		t.Fatalf("mismatched source lyrics = %+v, %v", bundle.Lyrics, err)
	}
}
