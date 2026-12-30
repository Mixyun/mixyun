// Package paths resolves MixYun's data, cache, logs, and downloads directories
// and language preference without depending on MyGo.
package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mixyun/mixyun/internal/core/datalock"
)

const (
	// AppName matches mygo.config.ts ("MixYun").
	AppName = "MixYun"
	// AppIdentifier matches mygo.config.ts ("app.mixyun.desktop"), used as
	// the credential store service name by mygo.Secrets.
	AppIdentifier = "app.mixyun.desktop"
)

// Dirs holds the resolved per-user directories shared between desktop and TUI.
type Dirs struct {
	Data      string
	Cache     string
	Logs      string
	Downloads string
}

// Resolve returns MixYun's data, cache, logs, and downloads directories,
// matching cmd/mixyun and mygo.App.Path.
func Resolve() (Dirs, error) {
	return ResolveWith(runtime.GOOS, os.Getenv("MIXYUN_DATA_DIR"), os.Getenv("XDG_DATA_HOME"))
}

// ResolveWith resolves directories with explicit parameters (useful for tests).
func ResolveWith(goos, portable, xdgDataHome string) (Dirs, error) {
	home, _ := os.UserHomeDir()
	var d Dirs
	if portable != "" {
		d.Data = filepath.Join(portable, "data")
		d.Cache = filepath.Join(portable, "cache")
		d.Logs = filepath.Join(portable, "logs")
		d.Downloads = filepath.Join(portable, "downloads")
	} else {
		cfgDir, err := os.UserConfigDir()
		if err != nil {
			return Dirs{}, err
		}
		cacheDir, err := os.UserCacheDir()
		if err != nil {
			return Dirs{}, err
		}
		name, err := profileName(cfgDir)
		if err != nil {
			return Dirs{}, err
		}
		d.Data = filepath.Join(cfgDir, name)
		d.Cache = filepath.Join(cacheDir, name)
		if goos == "darwin" && home != "" {
			d.Logs = filepath.Join(home, "Library", "Logs", name)
		} else {
			d.Logs = filepath.Join(d.Data, "logs")
		}
		d.Downloads = DefaultDownloadsDir(goos, "", d.Data, d.Cache, home, xdgDataHome)
	}
	return d, nil
}

// DefaultDownloadsDir matches cmd/mixyun's defaultDownloadsDir.
func DefaultDownloadsDir(goos, portable, dataDir, cacheDir, home, xdgDataHome string) string {
	switch {
	case portable != "":
		return filepath.Join(portable, "downloads")
	case goos == "windows":
		return filepath.Join(cacheDir, "downloads")
	case goos == "darwin", goos == "ios", goos == "android":
		return filepath.Join(dataDir, "downloads")
	}
	base := xdgDataHome
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, filepath.Base(dataDir), "downloads")
}

// Ensure creates the directories if they do not exist.
func (d Dirs) Ensure() error {
	for _, dir := range []string{d.Data, d.Cache, d.Logs} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// Locale resolves the active UI language ("en" or "zh-Hans"), following MyGo's
// precedence: MYGO_LOCALE env -> <dataDir>/locale file -> LC_ALL/LC_MESSAGES/LANG.
func Locale(dataDir string) string {
	if env := strings.TrimSpace(os.Getenv("MYGO_LOCALE")); env != "" {
		return NormalizeLocale(env)
	}
	if dataDir != "" {
		if b, err := os.ReadFile(filepath.Join(dataDir, "locale")); err == nil {
			if tag := strings.TrimSpace(string(b)); tag != "" {
				return NormalizeLocale(tag)
			}
		}
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" && v != "C" && v != "POSIX" {
			return NormalizeLocale(v)
		}
	}
	return "en"
}

// NormalizeLocale maps a locale tag or POSIX LANG value to a supported MixYun
// locale ("zh-Hans" or "en").
func NormalizeLocale(tag string) string {
	tag = strings.TrimSpace(tag)
	if i := strings.IndexByte(tag, '.'); i >= 0 {
		tag = tag[:i]
	}
	if i := strings.IndexByte(tag, '@'); i >= 0 {
		tag = tag[:i]
	}
	tag = strings.ReplaceAll(tag, "_", "-")
	lower := strings.ToLower(tag)
	if strings.HasPrefix(lower, "zh") {
		return "zh-Hans"
	}
	return "en"
}

// Older desktop builds used the translated app name for their storage.
// Follow a live owner first. When both profiles exist prefer the Chinese
// desktop library, leaving the older terminal profile intact.
func profileName(root string) (string, error) {
	const chinese = "混云"
	const oldName = "Mixyun"
	// On case-insensitive filesystems Mixyun and MixYun are the same folder;
	// only use oldName when its exact directory entry exists.
	hasOld := false
	if entries, err := os.ReadDir(root); err == nil {
		for _, entry := range entries {
			if entry.IsDir() && entry.Name() == oldName {
				hasOld = true
				break
			}
		}
	}
	names := []string{chinese, AppName}
	if hasOld {
		names = append(names, oldName)
	}
	for _, name := range names {
		active, err := datalock.Active(filepath.Join(root, name))
		if err != nil {
			return "", err
		}
		if active {
			return name, nil
		}
	}
	for _, name := range names {
		for _, file := range []string{"library.json", "settings.json", "queue.json", "local-files.json", "plays.jsonl", "downloads", "locale"} {
			_, err := os.Stat(filepath.Join(root, name, file))
			if err == nil {
				return name, nil
			}
			if !os.IsNotExist(err) {
				return "", err
			}
		}
	}
	return AppName, nil
}
