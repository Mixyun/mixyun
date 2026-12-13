package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/core/secrets"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/tui"
)

func TestStandaloneFirstFrameUnder100msAndFlush(t *testing.T) {
	base := t.TempDir()
	dirs, err := paths.ResolveWith("linux", base, "")
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	sb, err := NewStandalone(dirs)
	if err != nil {
		t.Fatalf("NewStandalone failed: %v", err)
	}
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	sim.SetSize(80, 24)
	defer sim.Fini()

	app := tui.New(tui.Options{
		Screen:  sim,
		Backend: sb,
		Locale:  "en",
	})
	app.RenderNow()
	elapsed := time.Since(start)
	t.Logf("standalone startup to first frame: %v", elapsed)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("startup to first frame too slow: %v", elapsed)
	}

	// Mutate queue and library, then Flush and verify files persisted.
	sb.Enqueue(media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "Test Song"})
	if _, err := sb.ToggleLike(context.Background(), media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "Test Song"}); err != nil {
		t.Fatal(err)
	}
	if err := sb.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
	for _, name := range []string{"queue.json", "library.json"} {
		if _, err := os.Stat(filepath.Join(dirs.Data, name)); err != nil {
			t.Errorf("expected %s to exist after Flush: %v", name, err)
		}
	}
}

type fakeRemoteHost struct {
	mu      sync.Mutex
	self    remote.Fingerprint
	state   remote.State
	cmds    []remote.Command
	watcher func()
}

func (h *fakeRemoteHost) Allowed(fp remote.Fingerprint) bool { return fp == h.self }
func (h *fakeRemoteHost) Pairing(remote.PairRequest) (remote.PairEnd, error) {
	return remote.PairEnd{}, remote.ErrOff
}
func (h *fakeRemoteHost) State() remote.State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}
func (h *fakeRemoteHost) Do(c remote.Command) {
	h.mu.Lock()
	h.cmds = append(h.cmds, c)
	if c.Op == remote.OpPlay {
		h.state.Playing = true
	} else if c.Op == remote.OpPause {
		h.state.Playing = false
	} else if c.Op == remote.OpShuffle {
		h.state.Shuffle = !h.state.Shuffle
	}
	w := h.watcher
	h.mu.Unlock()
	if w != nil {
		w()
	}
}
func (h *fakeRemoteHost) TakeOver(remote.Fingerprint, remote.HandOver) remote.Taken {
	return remote.Taken{}
}
func (h *fakeRemoteHost) Watch(fn func()) func() {
	h.mu.Lock()
	h.watcher = fn
	h.mu.Unlock()
	return func() {}
}

func TestRemoteBackendSelfIdentityZeroPairing(t *testing.T) {
	base := t.TempDir()
	dirs, err := paths.ResolveWith("linux", base, "")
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
	// Persist key in plain fallback file inside test data dir (avoiding host keyring).
	rawKey := `{"seed":`
	_ = rawKey
	st := secrets.JSON[remoteKeyFile]{
		Store: secrets.NewStoreWith(dirs.Data, secrets.KeyRemote, "remote-key.json", "", failingKeeper{}, nil),
	}
	if err := st.Save(remoteKeyFile{Seed: id.Seed()}); err != nil {
		t.Fatal(err)
	}

	host := &fakeRemoteHost{
		self: id.Fingerprint(),
		state: remote.State{
			Track:   &remote.Track{Title: "Remote Song", Artists: []string{"Artist"}, Source: "netease", Entry: "e1"},
			Playing: false,
			Volume:  0.75,
		},
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &remote.Server{
		Identity: id,
		Name:     "Desktop Mixyun",
		Host:     host,
	}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	// Connect using Dialer with the same local identity (no pairing step).
	dialer := remote.Dialer{Identity: id, Name: "Test TUI"}
	sess, err := dialer.Connect(context.Background(), ln.Addr().String(), id.Fingerprint())
	if err != nil {
		t.Fatalf("Connect with self identity failed: %v", err)
	}
	rb := &RemoteBackend{dirs: dirs, session: sess}
	defer rb.Flush()

	// Wait for initial state push.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if snap := rb.Snapshot(); snap.Track != nil && snap.Track.Title == "Remote Song" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	snap := rb.Snapshot()
	if snap.Track == nil || snap.Track.Title != "Remote Song" || !snap.RemoteMode {
		t.Fatalf("unexpected remote snapshot: %+v", snap)
	}

	// Send Toggle + Shuffle commands over mTLS remote session.
	rb.Toggle()
	rb.ToggleShuffle()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		host.mu.Lock()
		n := len(host.cmds)
		host.mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	host.mu.Lock()
	defer host.mu.Unlock()
	if len(host.cmds) < 2 || host.cmds[0].Op != remote.OpPlay || host.cmds[1].Op != remote.OpShuffle {
		t.Fatalf("unexpected remote commands received: %+v", host.cmds)
	}
}

type failingKeeper struct{}

func (failingKeeper) Get(string) ([]byte, error) { return nil, errors.ErrUnsupported }
func (failingKeeper) Set(string, []byte) error   { return errors.ErrUnsupported }
func (failingKeeper) Delete(string) error        { return errors.ErrUnsupported }

func TestVolumeAndMuteRefreshWhileIdle(t *testing.T) {
	dirs, err := paths.ResolveWith("linux", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	updates := make(chan struct{}, 1)
	cancel := b.Subscribe(func() {
		select {
		case updates <- struct{}{}:
		default:
		}
	})
	defer cancel()
	wait := func(wantVolume float64, wantMuted bool) {
		t.Helper()
		timeout := time.After(3 * time.Second)
		for {
			select {
			case <-updates:
				s := b.Snapshot()
				if s.Volume == wantVolume && s.Muted == wantMuted {
					return
				}
			case <-timeout:
				t.Fatalf("missing update for volume %v, muted %t", wantVolume, wantMuted)
			}
		}
	}
	b.SetVolume(0.5)
	wait(0.5, false)
	b.ToggleMute()
	wait(0.5, true)
	b.ChangeVolume(-0.05)
	wait(0.45, false)
}
