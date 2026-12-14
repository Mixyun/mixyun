package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

// TestNASSourceSwitchBlocksNewPlayback checks that turning NAS off refuses
// a new playback request before reading the saved account or opening a
// stream, and that turning it on again allows it.
func TestNASSourceSwitchBlocksNewPlayback(t *testing.T) {
	prefs, err := store.Open(filepath.Join(t.TempDir(), "settings.json"), settings.Default())
	if err != nil {
		t.Fatal(err)
	}
	application := &App{
		settings:     prefs,
		nasStore:     jsonSecret[nasCredential]{testSecret(t, newKeeper(), nil)},
		nasTransport: nil,
	}
	account := NASAccount{Folder: "https://nas.example/music/", Username: "user"}
	if err := application.nasStore.Save(nasCredential{Folder: account.Folder, Username: account.Username, Password: "secret"}); err != nil {
		t.Fatal(err)
	}
	track := account.Track("Albums", "Snowfall.flac")
	if err := prefs.Update(func(s *settings.Settings) error {
		s.SourcesOff = []string{settings.SourceNAS}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Player{application}).Prepare(t.Context(), track); err == nil || !strings.Contains(err.Error(), "source disabled") {
		t.Fatalf("disabled NAS Prepare = %v, want source disabled", err)
	}
	if err := prefs.Update(func(s *settings.Settings) error {
		s.SourcesOff = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if src, err := (&Player{application}).Prepare(t.Context(), track); err != nil || !strings.Contains(src.URL, "/nas/") {
		t.Fatalf("enabled NAS Prepare = %+v, %v", src, err)
	}
}
