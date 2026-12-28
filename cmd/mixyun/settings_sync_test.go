package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/gitsync"
	"github.com/fzn0x/mixmusic/locales"
)

// memKeeper is a credential store kept in memory.
type memKeeper struct {
	mu   sync.Mutex
	kept map[string][]byte
}

func (k *memKeeper) Get(key string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.kept[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return v, nil
}

func (k *memKeeper) Set(key string, v []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kept[key] = v
	return nil
}

func (k *memKeeper) Delete(key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.kept, key)
	return nil
}

// syncShell is a shell whose sync goes through remote, with the token in
// keep, and its data folder.
func syncShell(t *testing.T, remote *gitsync.Memory, keep *memKeeper) (*shell, string) {
	var data string
	s := newTestShellOf(t, func(o *app.Options) {
		o.SyncRemote = func(string, string, string) gitsync.Remote { return remote }
		o.SyncKeeper = keep
		data = o.DataDir
	})
	return s, data
}

// fillSync fills in the repository and the token in Settings › Cloud sync,
// as pasted.
func fillSync(s *shell) {
	s.syncDraft(syncRepoKey).text = "https://github.com/octo/sync"
	s.syncDraft(syncTokenKey).text = "github_pat_test"
}

func TestWebDAVSettings(t *testing.T) {
	for _, width := range []int{360, 1280} {
		shell := newTestShell(t)
		window := testerOf(t, shell, width, 2200)
		show(shell, window, "/settings/sync")
		fillSync(shell)
		click(t, shell, window, "webdav")
		if shell.syncDraft(syncTokenKey).text != "" || window.HasText(locales.SyncRepoLabel()) {
			t.Fatal("switching to WebDAV kept the GitHub token or form")
		}
		for _, label := range []string{locales.SyncDavFolder(), locales.SyncDavUser(), locales.SyncDavPassword(), locales.BackupExportTitle()} {
			if !window.HasText(label) {
				t.Errorf("%d: missing %q", width, label)
			}
		}
		shell.syncDraft(davPasswordKey).text = "private"
		click(t, shell, window, "github")
		if shell.syncDraft(davPasswordKey).text != "" || !window.HasText(locales.SyncRepoLabel()) {
			t.Fatal("switching to GitHub kept the WebDAV password or form")
		}
	}
}

// liked tells whether the library likes the song id.
func liked(s *shell, id string) bool { return slices.Contains(s.svc.Collection.LikedIDs(), id) }

// TestSyncSettings connects an empty repository in Settings › Cloud sync,
// syncs again, and stops: the token is kept in the credential store
// alone, and forgotten as the sync stops.
func TestSyncSettings(t *testing.T) {
	remote, keep := gitsync.NewMemory(), &memKeeper{kept: map[string][]byte{}}
	s, data := syncShell(t, remote, keep)
	s.settingsHelp().Set(true)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, settingsPath("sync", ""))
	if !tt.HasText("Paste both here, and connect.") {
		t.Fatalf("Settings › Cloud sync doesn't offer the sync: %q", tt.Texts())
	}
	fillSync(s)
	tt.Frame()
	click(t, s, tt, "connect")
	until(t, s, tt, "the sync", func() bool {
		button, ok := tt.AccessNamed("sync now")
		return ok && !button.Disabled && tt.HasText("Syncing with octo/sync")
	})
	if remote.File(gitsync.SettingsFile) == "" {
		t.Error("the repository didn't get the settings")
	}
	if string(keep.kept["github-sync"]) != `"github_pat_test"` {
		t.Errorf("the credential store keeps %q", keep.kept["github-sync"])
	}
	cfg, _ := os.ReadFile(filepath.Join(data, "sync.json"))
	if len(cfg) == 0 || strings.Contains(string(cfg), "github_pat_test") {
		t.Errorf("sync.json is %s", cfg)
	}
	click(t, s, tt, "sync now")
	until(t, s, tt, "the second sync", func() bool { return tt.HasText("Synced") })

	click(t, s, tt, "stop")
	until(t, s, tt, "the question", func() bool {
		return tt.HasText("Stop syncing with octo/sync? Changes made on this computer from now on stay here.")
	})
	click(t, s, tt, "Stop syncing with octo/sync? Changes made on this computer from now on stay here.")
	tt.Frame()
	if err := tt.Click("stop"); err != nil {
		t.Fatal(err)
	}
	until(t, s, tt, "the setup again", func() bool { return tt.HasText("Paste both here, and connect.") })
	if _, ok := keep.kept["github-sync"]; ok {
		t.Error("stopping kept the token")
	}
}

// TestSyncSettingsAsksBeforeMerging connects a repository that holds
// another computer's library: the window asks first, telling what each
// side gives, and merges once the user agrees.
func TestSyncSettingsAsksBeforeMerging(t *testing.T) {
	remote, keep := gitsync.NewMemory(), &memKeeper{kept: map[string][]byte{}}
	other := t.TempDir()
	os.WriteFile(filepath.Join(other, "library.json"), []byte(`{"liked": [{"id": "yt:aaaaaaaaaaa", "source": "youtube", "title": "Slow Ferry"}], "playlists": []}`), 0o644)
	if _, err := (&gitsync.Syncer{Dir: other, Remote: remote}).Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, _ := syncShell(t, remote, keep)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, settingsPath("sync", ""))
	fillSync(s)
	tt.Frame()
	click(t, s, tt, "connect")
	until(t, s, tt, "the question", func() bool { return tt.HasText("merge") })
	if liked(s, "yt:aaaaaaaaaaa") {
		t.Fatal("the library merged before the user agreed")
	}
	click(t, s, tt, "merge")
	until(t, s, tt, "the merge", func() bool { return liked(s, "yt:aaaaaaaaaaa") })
}
