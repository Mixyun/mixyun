package paths

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/datalock"
)

func TestResolvePortableAndLocale(t *testing.T) {
	base := t.TempDir()
	dirs, err := ResolveWith("linux", base, "")
	if err != nil {
		t.Fatal(err)
	}
	if dirs.Data != filepath.Join(base, "data") || dirs.Cache != filepath.Join(base, "cache") || dirs.Downloads != filepath.Join(base, "downloads") {
		t.Fatalf("unexpected portable dirs: %+v", dirs)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("MYGO_LOCALE", "")
	if err := os.WriteFile(filepath.Join(dirs.Data, "locale"), []byte("zh-Hans\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Locale(dirs.Data); got != "zh-Hans" {
		t.Fatalf("Locale() = %q, want zh-Hans", got)
	}
	if got := NormalizeLocale("zh_CN.UTF-8"); got != "zh-Hans" {
		t.Fatalf("NormalizeLocale(zh_CN.UTF-8) = %q, want zh-Hans", got)
	}
	if got := NormalizeLocale("en_US.UTF-8"); got != "en" {
		t.Fatalf("NormalizeLocale(en_US.UTF-8) = %q, want en", got)
	}
}

func TestProfileDiscovery(t *testing.T) {
	root := t.TempDir()
	check := func(want string) {
		t.Helper()
		got, err := profileName(root)
		if err != nil || got != want {
			t.Fatalf("profile %q, want %q: %v", got, want, err)
		}
	}
	check(AppName)
	for _, name := range []string{AppName, "混云"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		check(name)
	}
	lock, _, err := datalock.Acquire(filepath.Join(root, AppName), datalock.KindTUI)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	check(AppName)
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, AppName, "instance.json"), []byte(`{"kind":"tui"}`), 0600); err != nil {
		t.Fatal(err)
	}
	check("混云")
}
