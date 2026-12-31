package addons

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mixyun/mixyun/internal/settings"
)

const (
	// maxFileSize bounds each file of an add-on downloaded.
	maxFileSize = 8 << 20
	// maxFiles bounds how many files an add-on downloaded has.
	maxFiles = 64
)

// Entry is an add-on of the community registry.
type Entry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	Description string `json:"description,omitempty"`
	// Path is the add-on's folder, relative to the registry's base URL.
	Path  string   `json:"path"`
	Files []string `json:"files"`
	// Source is the music source a plugin provides, as its manifest says;
	// empty for plugins that are not music sources and for old entries.
	Source string `json:"source,omitempty"`
	// Icon is an optional image relative to the plugin directory.
	Icon string `json:"icon,omitempty"`
	// Preview is an image of the add-on, relative to its folder.
	Preview string `json:"preview,omitempty"`
	// Colors are a theme's colors, which the app shows as swatches.
	Colors map[string]string `json:"colors,omitempty"`
	// Permissions are those a plugin declares, and API the version of the
	// plugin API it was written for.
	Permissions []string `json:"permissions,omitempty"`
	API         int      `json:"api,omitempty"`
	// APIMin and APIMax bound the plugin API versions the plugin can run
	// on, when they differ from API. An old registry has neither, and its
	// plugins run on API only.
	APIMin int `json:"apiMin,omitempty"`
	APIMax int `json:"apiMax,omitempty"`
	// Checksums are the SHA-256 digests of the add-on's files, as lowercase
	// hex, keyed by their name in the folder. They are optional for old
	// registries; when present they must cover every file in Files.
	Checksums map[string]string `json:"checksums,omitempty"`
}

// CommunityFilesURL serves the packaged community assets.
const CommunityFilesURL = settings.MarketplaceBaseURL

// Registry is the community registry of themes and plugins.
type Registry struct {
	Version int `json:"version"`
	// BaseURL is the address add-on paths are relative to.
	BaseURL string  `json:"baseUrl"`
	Themes  []Entry `json:"themes"`
	Plugins []Entry `json:"plugins"`
	// SourceURL is the registry address it was read from, which names the
	// source that installed add-ons keep. It is not part of the JSON format.
	SourceURL string `json:"-"`
}

// APIRange returns the plugin API versions the entry can run on. Without
// apiMin and apiMax, that is the API it was written for; an old entry
// without api is API 1, which MixYun no longer runs.
func (e Entry) APIRange() (min, max int) {
	api := e.API
	if api == 0 {
		api = 1
	}
	min, max = e.APIMin, e.APIMax
	if min == 0 {
		min = api
	}
	if max == 0 {
		max = api
	}
	return min, max
}

// APICompatible reports whether a host of plugin API version host can run
// the entry, as Plugin.APICompatible decides for a manifest.
func (e Entry) APICompatible(host int) bool {
	min, max := e.APIRange()
	return apiRangeCompatible(host, min, max)
}

func (e Entry) validateAPI() error {
	if e.APIMin == 0 && e.APIMax == 0 {
		return nil
	}
	if e.APIMin < 0 || e.APIMax < 0 {
		return errors.New("apiMin and apiMax must be 0 or greater")
	}
	if e.API == 0 {
		return errors.New("api is required with apiMin or apiMax")
	}
	min, max := e.APIRange()
	if min > max {
		return errors.New("apiMin must not be above apiMax")
	}
	if e.API < min || e.API > max {
		return errors.New("api must be between apiMin and apiMax")
	}
	return nil
}

// AddsPermissions reports whether any requested permission was absent from
// the permissions already reviewed. Order and repeated entries do not matter.
func (e Entry) AddsPermissions(reviewed []string) bool {
	for _, p := range e.Permissions {
		if !slices.Contains(reviewed, p) {
			return true
		}
	}
	return false
}

// Validate checks the entries of a registry.
func (r Registry) Validate() error {
	var errs []error
	for kind, entries := range map[Kind][]Entry{KindTheme: r.Themes, KindPlugin: r.Plugins} {
		for _, e := range entries {
			if err := e.validate(kind); err != nil {
				errs = append(errs, fmt.Errorf("%s %q: %w", kind, e.ID, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (e Entry) validate(kind Kind) error {
	var errs []error
	errs = append(errs, validateCommon(e.ID, e.Name, e.Version, e.Author))
	if e.Path != folder(kind)+"/"+e.ID {
		errs = append(errs, fmt.Errorf("path must be %s/%s", folder(kind), e.ID))
	}
	if len(e.Files) == 0 || len(e.Files) > maxFiles {
		errs = append(errs, fmt.Errorf("an add-on has 1 to %d files", maxFiles))
	}
	hasManifest := false
	for _, f := range e.Files {
		if !ValidFile(f) {
			errs = append(errs, fmt.Errorf("%q is not a file of the add-on", f))
		}
		hasManifest = hasManifest || f == manifestName(kind)
	}
	if !hasManifest {
		errs = append(errs, fmt.Errorf("files must list %s", manifestName(kind)))
	}
	if kind == KindPlugin {
		errs = append(errs, validatePluginIcon(e.Icon, e.Files))
		if err := e.validateAPI(); err != nil {
			errs = append(errs, err)
		}
	}
	if err := e.validateChecksums(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// validateChecksums checks the optional per-file SHA-256 digests. An empty
// list is an old registry and is left alone; a non-empty one must name
// every file of Files and no others.
func (e Entry) validateChecksums() error {
	if len(e.Checksums) == 0 {
		return nil
	}
	var errs []error
	inFiles := make(map[string]bool, len(e.Files))
	for _, f := range e.Files {
		inFiles[f] = true
	}
	for name, sum := range e.Checksums {
		if !ValidFile(name) || !inFiles[name] {
			errs = append(errs, fmt.Errorf("checksums: %q is not a file of the add-on", name))
			continue
		}
		if !validSHA256(sum) {
			errs = append(errs, fmt.Errorf("checksums: %q is not a lowercase SHA-256 hex digest", name))
		}
	}
	for _, f := range e.Files {
		if _, ok := e.Checksums[f]; !ok {
			errs = append(errs, fmt.Errorf("checksums must list %s", f))
		}
	}
	return errors.Join(errs...)
}

func validSHA256(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// verifyFile checks a downloaded file against the entry's checksums, when
// the registry provides them.
func (e Entry) verifyFile(name string, data []byte) error {
	if len(e.Checksums) == 0 {
		return nil
	}
	want, ok := e.Checksums[name]
	if !ok {
		return fmt.Errorf("addons: %s has no checksum", name)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("addons: %s does not match its SHA-256 checksum", name)
	}
	return nil
}

// Find returns the entry of an add-on.
func (r Registry) Find(kind Kind, id string) (Entry, bool) {
	entries := r.Themes
	if kind == KindPlugin {
		entries = r.Plugins
	}
	for _, e := range entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// FetchRegistry downloads the registry at url. Its add-ons are relative to
// its base URL, by default the registry's folder.
func (m *Manager) FetchRegistry(ctx context.Context, url string) (Registry, error) {
	if !strings.HasPrefix(url, "https://") {
		return Registry{}, errors.New("addons: the registry must be served over HTTPS")
	}
	data, err := m.download(ctx, url)
	if err != nil {
		return Registry{}, fmt.Errorf("addons: fetching the registry: %w", err)
	}
	var r Registry
	if err := json.Unmarshal(data, &r); err != nil {
		return Registry{}, fmt.Errorf("addons: the registry is not valid JSON: %w", err)
	}
	if r.BaseURL == "" {
		r.BaseURL = url[:strings.LastIndex(url, "/")+1]
	}
	if !strings.HasPrefix(r.BaseURL, "https://") {
		return Registry{}, errors.New("addons: the registry's add-ons must be served over HTTPS")
	}
	if !strings.HasSuffix(r.BaseURL, "/") {
		r.BaseURL += "/"
	}
	r.SourceURL = url
	// Leave out invalid entries rather than the whole registry.
	keep := func(kind Kind, in []Entry) []Entry {
		out := []Entry{}
		for _, e := range in {
			if e.validate(kind) == nil {
				out = append(out, e)
			}
		}
		return out
	}
	r.Themes, r.Plugins = keep(KindTheme, r.Themes), keep(KindPlugin, r.Plugins)
	return r, nil
}

// ErrAlreadyInstalled is returned when an add-on with the same ID is
// already in the user's folder and wasn't installed from a registry.
var ErrAlreadyInstalled = errors.New("addons: an add-on with this ID is already installed; remove it first")

// ErrOtherSource is returned when an add-on with the same ID is installed
// from another registry: installing from a new source never silently
// replaces it.
var ErrOtherSource = errors.New("addons: this add-on is installed from another registry; remove it first")

// checkInstallable reports whether an add-on of key may be installed from
// sourceKey: it must be absent, or installed from that same source, never
// placed in the folder by hand or installed from another registry.
func (m *Manager) checkInstallable(final string, sources map[string]string, key, sourceKey string) error {
	if _, err := os.Stat(final); err == nil {
		installed := sources[key]
		if installed == "" {
			return ErrAlreadyInstalled
		}
		// Only exact previous official sources can move to the current default.
		if sourceKey == settings.DefaultRegistryURL {
			switch installed {
			case settings.GitHubRegistryURL, settings.PersonalRegistryURL, settings.WorkersRegistryURL:
				return nil
			}
		}
		if installed != sourceKey {
			return ErrOtherSource
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Install downloads an add-on of the registry into the user's add-ons,
// replacing the version installed from the same registry. The add-on's
// manifest must be valid and of the id the registry lists, or nothing
// changes. An add-on installed from another source, or placed in the folder
// by hand, is never silently overwritten. The download runs without the
// manager's lock, so a slow registry cannot block an uninstall on the UI
// thread; the lock is taken again to commit, rechecking what changed.
func (m *Manager) Install(ctx context.Context, r Registry, kind Kind, id string) error {
	if !settings.ValidID(id) {
		return errors.New("addons: bad add-on id")
	}
	e, ok := r.Find(kind, id)
	if !ok {
		return fmt.Errorf("addons: the registry has no %s %q", kind, id)
	}
	if err := e.validate(kind); err != nil {
		return err
	}
	if m.isBuiltin(folder(kind), id) {
		return ErrBuiltin
	}
	sourceKey := r.SourceURL
	if sourceKey == "" {
		sourceKey = r.BaseURL
	}
	key := folder(kind) + "/" + id
	final := filepath.Join(m.Dir, folder(kind), id)

	// A quick check under the lock fails early for a hand-placed or foreign
	// add-on, before any slow download.
	m.mu.Lock()
	sources, err := m.readSources()
	if err == nil {
		err = m.checkInstallable(final, sources, key, sourceKey)
	}
	m.mu.Unlock()
	if err != nil {
		return err
	}

	parent, err := m.FolderOf(kind)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, "."+id+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, f := range e.Files {
		data, err := m.download(ctx, r.BaseURL+e.Path+"/"+f)
		if err != nil {
			return fmt.Errorf("addons: downloading %s: %w", f, err)
		}
		if err := e.verifyFile(f, data); err != nil {
			return err
		}
		if f == manifestName(kind) {
			if err := checkManifest(kind, e, data); err != nil {
				return err
			}
		}
		dst := filepath.Join(tmp, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}

	// Commit under the lock, rechecking the folder and the source record:
	// they may have changed while the files were downloading.
	m.mu.Lock()
	defer m.mu.Unlock()
	sources, err = m.readSources()
	if err != nil {
		return err
	}
	if err := m.checkInstallable(final, sources, key, sourceKey); err != nil {
		return err
	}
	old := final + ".old"
	os.RemoveAll(old)
	hadOld := false
	if err := os.Rename(final, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := os.Stat(old); err == nil {
		hadOld = true
	}
	prev, hadPrev := sources[key]
	sources[key] = sourceKey
	// Keep the installed version until the source record is written
	// atomically: if that fails, the add-on and its record stay as they were.
	if err := m.writeSources(sources); err != nil {
		if hadOld {
			os.Rename(old, final)
		}
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		os.RemoveAll(final)
		if hadOld {
			os.Rename(old, final)
		}
		if hadPrev {
			sources[key] = prev
		} else {
			delete(sources, key)
		}
		m.writeSources(sources)
		return err
	}
	os.RemoveAll(old)
	return nil
}

func (m *Manager) readSources() (map[string]string, error) {
	sources := map[string]string{}
	data, err := os.ReadFile(filepath.Join(m.Dir, ".registry-sources.json"))
	if errors.Is(err, os.ErrNotExist) {
		return sources, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &sources); err != nil {
		return nil, fmt.Errorf("addons: reading registry sources: %w", err)
	}
	if sources == nil {
		sources = map[string]string{}
	}
	return sources, nil
}

// writeJSON writes v to path via a temporary file and rename, so a shared
// record is never left truncated if a write fails partway through.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".registry-tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (m *Manager) writeSources(sources map[string]string) error {
	if m.sourceWriteErr != nil {
		return m.sourceWriteErr
	}
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	return writeJSON(filepath.Join(m.Dir, ".registry-sources.json"), sources)
}

// readUninstalls and writeUninstalls keep the exact staging folders of
// uninstalls that were committed but whose cleanup failed. Only these
// recorded paths are retried, never a prefix of sibling folders.
func (m *Manager) readUninstalls() (map[string]string, error) {
	staged := map[string]string{}
	data, err := os.ReadFile(filepath.Join(m.Dir, ".registry-uninstalls.json"))
	if errors.Is(err, os.ErrNotExist) {
		return staged, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &staged); err != nil {
		return nil, fmt.Errorf("addons: reading pending uninstalls: %w", err)
	}
	if staged == nil {
		staged = map[string]string{}
	}
	return staged, nil
}

func (m *Manager) writeUninstalls(staged map[string]string) error {
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	return writeJSON(filepath.Join(m.Dir, ".registry-uninstalls.json"), staged)
}

// checkManifest checks a downloaded manifest matches the listing, and for a
// plugin that MixYun's plugin API can run it.
func checkManifest(kind Kind, e Entry, data []byte) error {
	id := e.ID
	var gotID string
	var err error
	if kind == KindTheme {
		var t Theme
		t, err = ParseTheme(data)
		gotID = t.ID
	} else {
		var p Plugin
		p, err = ParsePlugin(data)
		gotID = p.ID
		if err == nil {
			for _, permission := range p.Permissions {
				if !slices.Contains(e.Permissions, permission) {
					return fmt.Errorf("addons: plugin %q requests permission %q missing from its marketplace listing", id, permission)
				}
			}
			if p.API < 2 {
				err = errors.New("it was made for the web interface MixYun had before: its author can update it for MixYun's own interface (\"api\": 2)")
			} else {
				err = p.APICompatible(PluginAPI)
			}
		}
	}
	switch {
	case err != nil:
		return fmt.Errorf("addons: the %s's manifest is invalid: %w", kind, err)
	case gotID != id:
		return fmt.Errorf("addons: the manifest is of %q, not %q", gotID, id)
	}
	return nil
}

func (m *Manager) download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := m.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	var buf bytes.Buffer
	n, err := io.Copy(&buf, io.LimitReader(res.Body, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if n > maxFileSize {
		return nil, fmt.Errorf("larger than %d MB", maxFileSize>>20)
	}
	return buf.Bytes(), nil
}
