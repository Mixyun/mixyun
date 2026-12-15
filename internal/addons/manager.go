package addons

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// Problem is an add-on that could not be loaded, and why.
type Problem struct {
	Kind   Kind   `json:"kind"`
	Folder string `json:"folder"`
	Error  string `json:"error"`
}

// Inventory lists the add-ons available.
type Inventory struct {
	Themes   []Theme   `json:"themes"`
	Plugins  []Plugin  `json:"plugins"`
	Problems []Problem `json:"problems"`
}

// Manager finds add-ons and installs them.
type Manager struct {
	// Dir holds the add-ons the user installed: themes/<id> and
	// plugins/<id>.
	Dir string
	// Builtin holds the add-ons MixMusic ships with, laid out as Dir.
	Builtin fs.FS
	// HTTP fetches the community registry and the add-ons it lists.
	HTTP *http.Client

	// sourceWriteErr makes writeSources fail deterministically (tests),
	// instead of relying on file permissions that differ by platform.
	sourceWriteErr error
	// cleanupErr makes the staged folder removal fail deterministically (tests).
	cleanupErr error

	mu sync.Mutex
}

// NewManager returns a manager of the add-ons in dir and builtin.
func NewManager(dir string, builtin fs.FS) *Manager {
	return &Manager{Dir: dir, Builtin: builtin, HTTP: &http.Client{Timeout: time.Minute}}
}

// folder returns the folder of a kind of add-on: "themes" or "plugins".
func folder(kind Kind) string { return string(kind) + "s" }

// manifestName returns the manifest file of a kind of add-on.
func manifestName(kind Kind) string { return string(kind) + ".json" }

type source struct {
	fsys    fs.FS
	builtin bool
}

// sources returns where add-ons are found, the built-in ones first.
func (m *Manager) sources() []source {
	var out []source
	if m.Builtin != nil {
		out = append(out, source{m.Builtin, true})
	}
	if m.Dir != "" {
		out = append(out, source{os.DirFS(m.Dir), false})
	}
	return out
}

// List finds every add-on. Add-ons the user installed cannot replace those
// MixMusic ships with: they are listed as problems.
func (m *Manager) List() Inventory {
	c := Inventory{Themes: []Theme{}, Plugins: []Plugin{}, Problems: []Problem{}}
	for _, kind := range []Kind{KindTheme, KindPlugin} {
		seen := map[string]bool{}
		for _, src := range m.sources() {
			entries, err := fs.ReadDir(src.fsys, folder(kind))
			if err != nil {
				continue
			}
			for _, e := range entries {
				if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
					continue
				}
				problem := func(msg string) { c.Problems = append(c.Problems, Problem{kind, e.Name(), msg}) }
				data, err := fs.ReadFile(src.fsys, path.Join(folder(kind), e.Name(), manifestName(kind)))
				if err != nil {
					problem("no " + manifestName(kind))
					continue
				}
				switch kind {
				case KindTheme:
					t, err := ParseTheme(data)
					if msg := check(err, t.ID, e.Name(), seen); msg != "" {
						problem(msg)
						continue
					}
					t.Builtin = src.builtin
					if t.Options == nil {
						t.Options = []Option{}
					}
					c.Themes = append(c.Themes, t)
				case KindPlugin:
					p, err := ParsePlugin(data)
					if msg := check(err, p.ID, e.Name(), seen); msg != "" {
						problem(msg)
						continue
					}
					p.Builtin = src.builtin
					c.Plugins = append(c.Plugins, p)
				}
			}
		}
	}
	return c
}

// check returns what keeps an add-on, whose manifest parsed with err, from
// loading, or "" when nothing does, and marks its id seen.
func check(err error, id, dir string, seen map[string]bool) string {
	switch {
	case err != nil:
		return err.Error()
	case id != dir:
		return "the folder must be named after the id, " + id
	case seen[id]:
		return "an add-on Mixyun ships with has this id"
	}
	seen[id] = true
	return ""
}

func (m *Manager) isBuiltin(kindFolder, id string) bool {
	if m.Builtin == nil {
		return false
	}
	_, err := fs.Stat(m.Builtin, path.Join(kindFolder, id))
	return err == nil
}

// ErrBuiltin is returned when removing an add-on MixMusic ships with.
var ErrBuiltin = errors.New("addons: add-ons Mixyun ships with cannot be removed")

// Uninstall removes an add-on the user installed.
func (m *Manager) Uninstall(kind Kind, id string) error {
	if !settings.ValidID(id) || (kind != KindTheme && kind != KindPlugin) {
		return errors.New("addons: bad add-on")
	}
	if m.isBuiltin(folder(kind), id) {
		return ErrBuiltin
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := folder(kind) + "/" + id
	dir := filepath.Join(m.Dir, folder(kind), id)
	sources, err := m.readSources()
	if err != nil {
		return err
	}
	uninstalls, err := m.readUninstalls()
	if err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	// Retry only a staging folder recorded by name in this data directory.
	// An absolute or escaping path could point into another copy of the
	// user's data after it was moved or duplicated.
	if name, ok := uninstalls[key]; ok {
		if !validStagingName(name, id) {
			return fmt.Errorf("addons: refusing an out-of-scope pending uninstall of %s", id)
		}
		if err := os.RemoveAll(filepath.Join(parent, name)); err != nil {
			return fmt.Errorf("addons: cleaning a previous uninstall of %s: %w", id, err)
		}
		delete(uninstalls, key)
		if err := m.writeUninstalls(uninstalls); err != nil {
			return err
		}
	}
	// Stage the folder in a directory of our own before dropping its source
	// record: a fixed sibling name might hold a user's backup. If the record
	// cannot be written, put the add-on back instead of leaving a stale
	// record for a folder that is gone.
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(parent, "."+id+"-uninstall-*")
	if err != nil {
		return err
	}
	staged := filepath.Join(staging, id)
	hadFolder := true
	if err := os.Rename(dir, staged); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			os.RemoveAll(staging)
			return err
		}
		hadFolder = false
	}
	_, hadSource := sources[key]
	if hadSource {
		delete(sources, key)
		if err := m.writeSources(sources); err != nil {
			if hadFolder {
				os.Rename(staged, dir)
			}
			os.RemoveAll(staging)
			return err
		}
	}
	// Record the exact staging path if cleanup fails, so a retry removes
	// only that folder and never a prefix of unrelated sibling directories.
	if err := m.removeStaged(staging); err != nil {
		uninstalls[key] = filepath.Base(staging)
		if we := m.writeUninstalls(uninstalls); we != nil {
			return we
		}
		return fmt.Errorf("addons: removing %s: %w", id, err)
	}
	return nil
}

// validStagingName accepts only the basename of a folder this manager made
// for id: one local component with the uninstall prefix and a suffix. An
// absolute path or one with parent escapes is refused.
func validStagingName(name, id string) bool {
	if name == "" || name != filepath.Base(name) || !filepath.IsLocal(name) {
		return false
	}
	prefix := "." + id + "-uninstall-"
	suffix, ok := strings.CutPrefix(name, prefix)
	if !ok || suffix == "" || !filepath.IsLocal(suffix) {
		return false
	}
	// os.MkdirTemp's random suffix is decimal digits; reject a name that
	// merely shares the prefix, such as a user's own backup folder.
	for _, c := range suffix {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// removeStaged removes the folder an uninstall staged; tests replace it to
// simulate a cleanup failure deterministically on every platform.
func (m *Manager) removeStaged(staging string) error {
	if m.cleanupErr != nil {
		return m.cleanupErr
	}
	return os.RemoveAll(staging)
}

// Files returns the files of an add-on, in its folder: that of the add-on
// MixMusic ships with, when there is one of the id, as List chooses, or
// the user's.
func (m *Manager) Files(kind Kind, id string) (fs.FS, error) {
	if !settings.ValidID(id) || (kind != KindTheme && kind != KindPlugin) {
		return nil, errors.New("addons: bad add-on")
	}
	if m.isBuiltin(folder(kind), id) {
		return fs.Sub(m.Builtin, path.Join(folder(kind), id))
	}
	if m.Dir == "" {
		return nil, errors.New("addons: no folder of add-ons")
	}
	return os.DirFS(filepath.Join(m.Dir, folder(kind), id)), nil
}

// FolderOf returns the folder the user's add-ons of a kind are in,
// creating it.
func (m *Manager) FolderOf(kind Kind) (string, error) {
	dir := filepath.Join(m.Dir, folder(kind))
	return dir, os.MkdirAll(dir, 0o755)
}
