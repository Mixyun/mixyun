package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/addons"
)

func TestPluginEntryKeepsSource(t *testing.T) {
	dir := t.TempDir()
	manifest := `{"id":"netease","name":"NetEase","version":"1.0.0","author":"A","description":"Music source","main":"index.js","files":["plugin.json","index.js","icon.png"],"icon":"icon.png","api":2,"source":"netease"}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte("export default function activate() {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icon.png"), []byte("icon"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := entry(dir, addons.KindPlugin, "netease")
	if err != nil {
		t.Fatal(err)
	}
	if got.Icon != "icon.png" {
		t.Errorf("icon = %q", got.Icon)
	}
	if got.Source != "netease" {
		t.Errorf("source = %q, want netease", got.Source)
	}
}
