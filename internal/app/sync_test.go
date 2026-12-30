package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mixyun/mixyun/builtin"
	"github.com/mixyun/mixyun/internal/gitsync"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/settings"
)

// openSyncing opens an app whose data folder syncs through octo/sync, the
// repository remote, with keep holding its token.
func openSyncing(t *testing.T, remote *gitsync.Memory, keep *fakeKeeper) *App {
	t.Helper()
	data := filepath.Join(t.TempDir(), "data")
	os.MkdirAll(data, 0o755)
	os.WriteFile(filepath.Join(data, syncFile), []byte(`{"repo": "octo/sync", "queue": true}`), 0o600)
	a, err := New(Options{DataDir: data, CacheDir: filepath.Join(t.TempDir(), "cache"), Builtin: builtin.FS, Version: "test",
		SyncRemote: func(string, string, string) gitsync.Remote { return remote }, SyncKeeper: keep})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a
}

// keeping is a credential store that keeps the sync's token.
func keeping() *fakeKeeper {
	keep := newKeeper()
	keep.kept[syncSecret] = []byte(`"token"`)
	return keep
}

// TestSyncBetweenTwoApps has two computers sync through a repository: the
// second takes the first's library as it starts, before the library
// opens, and while both run, what each likes reaches the other's library
// in memory, and the settings too.
func TestSyncBetweenTwoApps(t *testing.T) {
	remote, keep := gitsync.NewMemory(), keeping()
	ctx := context.Background()
	a := openSyncing(t, remote, keep)
	if err := a.library.SetLiked(media.Track{ID: "yt:aaaaaaaaaaa", Title: "Slow Ferry"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.syncOnce(ctx, syncLive); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(remote.File(gitsync.LibraryFile), "Slow Ferry") {
		t.Fatalf("the repository's library is %s", remote.File(gitsync.LibraryFile))
	}

	b := openSyncing(t, remote, keep)
	if !b.library.IsLiked("yt:aaaaaaaaaaa") {
		t.Fatal("the second computer didn't take the library in as it started")
	}
	if err := b.library.SetLiked(media.Track{ID: "yt:bbbbbbbbbbb", Title: "Harbour Lights"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Preferences{b}).Update(func(s *settings.Settings) { s.Theme = "aurora"; s.Volume = 0.2 }); err != nil {
		t.Fatal(err)
	}
	if _, err := b.syncOnce(ctx, syncLive); err != nil {
		t.Fatal(err)
	}
	volume := a.settings.Get().Volume
	if _, err := a.syncOnce(ctx, syncLive); err != nil {
		t.Fatal(err)
	}
	if !a.library.IsLiked("yt:bbbbbbbbbbb") || !a.library.IsLiked("yt:aaaaaaaaaaa") {
		t.Error("the first computer's library didn't take in what the second liked")
	}
	if got := a.settings.Get(); got.Theme != "aurora" || got.Volume != volume {
		t.Errorf("the first computer's theme is %q and volume %v, want aurora and its own %v", got.Theme, got.Volume, volume)
	}
	// The library goes on from what it took in.
	if err := a.library.SetLiked(media.Track{ID: "yt:ccccccccccc"}, true); err != nil {
		t.Fatal(err)
	}
	if !a.library.IsLiked("yt:bbbbbbbbbbb") {
		t.Error("a like after the sync lost what the sync took in")
	}
	if st := (&Sync{a}).Status(); st.Repo != "octo/sync" || st.Synced.IsZero() || st.Failure != SyncOK {
		t.Errorf("the status is %+v", st)
	}
}

// TestSyncHoldsTheQueueWhileRunning keeps the queue out of the syncs
// while MixYun runs, which loaded it, and syncs it as it quits.
func TestSyncHoldsTheQueueWhileRunning(t *testing.T) {
	a := openSyncing(t, gitsync.NewMemory(), keeping())
	remote := a.sync.remote("", "", "").(*gitsync.Memory)
	os.WriteFile(filepath.Join(a.opts.DataDir, gitsync.QueueFile), []byte(`{"tracks": []}`), 0o644)
	if _, err := a.syncOnce(context.Background(), syncLive); err != nil {
		t.Fatal(err)
	}
	if remote.File(gitsync.QueueFile) != "" {
		t.Error("the queue synced while MixYun runs")
	}
	a.syncOnQuit()
	if remote.File(gitsync.QueueFile) == "" {
		t.Error("the queue didn't sync as MixYun quits")
	}
}

func TestSyncTellsAFailure(t *testing.T) {
	a := openSyncing(t, gitsync.NewMemory(), newKeeper())
	if st := (&Sync{a}).Status(); st.Failure != SyncBadToken {
		t.Errorf("without a token, the status is %+v", st)
	}
	if err := (&Sync{a}).Begin(context.Background(), "https://github.com/octo/sync", "token"); err != nil {
		t.Fatal(err)
	}
	if st := (&Sync{a}).Status(); st.Failure != SyncOK || st.Synced.IsZero() {
		t.Errorf("after Begin, the status is %+v", st)
	}
	if err := (&Sync{a}).Stop(); err != nil {
		t.Fatal(err)
	}
	if st := (&Sync{a}).Status(); st.Repo != "" {
		t.Errorf("after Stop, the status is %+v", st)
	}
	if _, err := os.Stat(filepath.Join(a.opts.DataDir, gitsync.BaseDir)); !os.IsNotExist(err) {
		t.Error("Stop left the copy of the last sync")
	}
}

// TestSyncPartsCoverEveryPart checks that the parts the syncs while
// MixYun runs look at are those that sync.
func TestSyncPartsCoverEveryPart(t *testing.T) {
	seen := map[string]bool{}
	for _, list := range [][]string{syncHeld, syncRest} {
		for _, p := range list {
			if seen[p] {
				t.Errorf("%s is both held and not", p)
			}
			seen[p] = true
		}
	}
	for _, p := range gitsync.Parts {
		if !seen[p] {
			t.Errorf("no sync while MixYun runs looks at %s", p)
		}
	}
	for _, p := range syncTriggers {
		if !seen[p] || slices.Contains(syncHeld, p) {
			t.Errorf("%s starts a sync, but no such sync takes it", p)
		}
	}
}
