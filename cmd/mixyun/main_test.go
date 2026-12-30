package main

import (
	"path/filepath"
	"testing"
)

// TestDefaultDownloadsDir keeps the downloads where each system keeps an
// app's data, phones too, never in the cache, and with a portable copy in
// its own folder.
func TestDefaultDownloadsDir(t *testing.T) {
	root := t.TempDir()
	at := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	for _, c := range []struct {
		name, goos, portable, data, cache, xdg, want string
	}{
		{"windows", "windows", "", at("Roaming", "MixYun"), at("Local", "MixYun"), "", at("Local", "MixYun", "downloads")},
		{"macOS", "darwin", "", at("Library", "Application Support", "MixYun"), at("Library", "Caches", "MixYun"), "",
			at("Library", "Application Support", "MixYun", "downloads")},
		{"linux", "linux", "", at(".config", "MixYun"), at(".cache", "MixYun"), "", at(".local", "share", "MixYun", "downloads")},
		{"XDG_DATA_HOME", "linux", "", at(".config", "MixYun"), at(".cache", "MixYun"), at("data"), at("data", "MixYun", "downloads")},
		{"a relative XDG_DATA_HOME", "linux", "", at(".config", "MixYun"), at(".cache", "MixYun"), "data",
			at(".local", "share", "MixYun", "downloads")},
		{"iOS", "ios", "", at("Library", "Application Support", "MixYun"), at("Library", "Caches", "MixYun"), "",
			at("Library", "Application Support", "MixYun", "downloads")},
		{"android", "android", "", at("files", "MixYun"), at("cache", "MixYun"), "", at("files", "MixYun", "downloads")},
		{"android with XDG_DATA_HOME", "android", "", at("files", "MixYun"), at("cache", "MixYun"), at("data"),
			at("files", "MixYun", "downloads")},
		{"portable", "windows", at("portable"), at("portable", "data"), at("portable", "cache"), "", at("portable", "downloads")},
	} {
		if got := defaultDownloadsDir(c.goos, c.portable, c.data, c.cache, root, c.xdg); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
