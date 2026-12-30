package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/locales"
)

func TestPhoneBackupRoundTrip(t *testing.T) {
	asDevice(t, "android", 390, 2400)
	s := newTestShell(t)
	file := filepath.Join(t.TempDir(), "backup.zip")
	oldCopy, oldRestart := saveFileCopy, restartApp
	t.Cleanup(func() { saveFileCopy, restartApp = oldCopy, oldRestart })
	restartApp = func(*app.System) { t.Error("phone attempted to restart") }
	var temporary string
	saveFileCopy = func(path, name string) (string, error) {
		temporary = path
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		return "content://provider/backup.zip", os.WriteFile(file, data, 0o600)
	}
	if name, err := s.savePhoneBackup("backup.zip"); err != nil || name != "backup.zip" {
		t.Fatalf("export: %q, %v", name, err)
	}
	if _, err := os.Stat(temporary); !os.IsNotExist(err) {
		t.Fatal("temporary backup was not removed")
	}
	tt := testerOf(t, s, 390, 2400)
	show(s, tt, "/settings/sync")
	s.importBackup(file)
	until(t, s, tt, "restore pending", func() bool { return tt.HasText(locales.BackupImportPending()) })
}

// TestBackupSettings exports a backup from Settings › Cloud sync, imports it
// back, which asks first and starts MixYun again, and refuses a file that
// isn't one, without starting again.
func TestBackupSettings(t *testing.T) {
	var restarts atomic.Int32
	was := restartApp
	restartApp = func(*app.System) { restarts.Add(1) }
	t.Cleanup(func() { restartApp = was })
	dir := t.TempDir()
	file := filepath.Join(dir, "backup.zip")
	savesTo(t, file)
	chosen := file
	dialog := openFileDialog
	openFileDialog = func(mygo.OpenDialogOptions) ([]string, error) { return []string{chosen}, nil }
	t.Cleanup(func() { openFileDialog = dialog })

	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, settingsPath("sync", ""))
	click(t, s, tt, "export")
	until(t, s, tt, "the backup", func() bool { return tt.HasText("Saved the backup as backup.zip") })
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}

	click(t, s, tt, "import")
	until(t, s, tt, "the question", func() bool { return tt.HasText("import and restart") })
	click(t, s, tt, "import and restart")
	until(t, s, tt, "the restart", func() bool { return restarts.Load() == 1 })

	chosen = filepath.Join(dir, "notes.zip")
	os.WriteFile(chosen, []byte("not a zip"), 0o644)
	click(t, s, tt, "import")
	until(t, s, tt, "the question", func() bool { return tt.HasText("import and restart") })
	click(t, s, tt, "import and restart")
	until(t, s, tt, "the refusal", func() bool {
		return slices.ContainsFunc(tt.Texts(), func(text string) bool { return strings.Contains(text, "isn't a backup of MixYun") })
	})
	if restarts.Load() != 1 {
		t.Error("a bad file started MixYun again")
	}
}
