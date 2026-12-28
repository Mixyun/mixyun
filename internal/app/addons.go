package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// registryTTL is how long a fetched registry is reused.
const registryTTL = 10 * time.Minute

var registryCache struct {
	sync.Mutex
	url     string
	at      time.Time
	content addons.Registry
	// gen changes whenever the cache is cleared, so a fetch in flight can
	// tell its answer was invalidated before writing it back.
	gen uint64
}

// ErrMarketplaceOff is returned when the remote marketplace is turned off:
// no registry is fetched and installed add-ons stay in use.
var ErrMarketplaceOff = errors.New("marketplace: the remote marketplace is turned off")

// ErrRegistryChanged is returned when an installation was chosen on a
// registry that is no longer the current source.
var ErrRegistryChanged = errors.New("marketplace: the registry changed; refresh and try again")

func clearRegistryCache() {
	registryCache.Lock()
	registryCache.url, registryCache.at, registryCache.content = "", time.Time{}, addons.Registry{}
	registryCache.gen++
	registryCache.Unlock()
}

// MarketplaceStatus is the current remote marketplace source.
type MarketplaceStatus struct {
	URL        string `json:"url"`
	DefaultURL string `json:"defaultUrl"`
	Off        bool   `json:"off"`
	Custom     bool   `json:"custom"`
}

// Marketplace returns the current marketplace source without fetching it.
func (s *Addons) Marketplace() MarketplaceStatus {
	st := s.a.settings.Get().Clean()
	return MarketplaceStatus{
		URL: st.RegistryURL, DefaultURL: settings.DefaultRegistryURL, Off: st.RegistryOff,
		Custom: st.RegistryURL != settings.DefaultRegistryURL && st.RegistryURL != settings.LegacyRegistryURL,
	}
}

// VerifyRegistry checks an HTTPS registry address without saving it or
// changing the marketplace source. Its result is the registry parsed and
// filtered by the existing registry format.
func (s *Addons) VerifyRegistry(ctx context.Context, rawURL string) (addons.Registry, error) {
	url := strings.TrimSpace(rawURL)
	if url == "" {
		return addons.Registry{}, errors.New("enter the HTTPS address of a registry")
	}
	return s.a.addons.FetchRegistry(ctx, url)
}

// UseRegistry verifies an HTTPS registry and makes it the marketplace
// source. Installed add-ons, their storage and the user's settings besides
// the registry address are left alone.
func (s *Addons) UseRegistry(ctx context.Context, rawURL string) (addons.Registry, error) {
	url := strings.TrimSpace(rawURL)
	r, err := s.VerifyRegistry(ctx, url)
	if err != nil {
		return addons.Registry{}, err
	}
	if _, err := (&Preferences{s.a}).Update(func(st *settings.Settings) {
		st.RegistryURL = url
		st.RegistryOff = false
	}); err != nil {
		return addons.Registry{}, err
	}
	clearRegistryCache()
	return r, nil
}

// SetRegistryEnabled turns the remote marketplace on or off without
// removing installed add-ons or their stored values.
func (s *Addons) SetRegistryEnabled(on bool) error {
	if _, err := (&Preferences{s.a}).Update(func(st *settings.Settings) {
		st.RegistryOff = !on
	}); err != nil {
		return err
	}
	clearRegistryCache()
	return nil
}

// Addons lists, installs and removes themes and plugins, and keeps what
// plugins store.
type Addons struct{ a *App }

// List returns the themes and plugins available, and those that could not
// load.
func (s *Addons) List() addons.Inventory { return s.a.addons.List() }

// Reload finds the add-ons again, after the user changed the add-ons
// folder, reads the colour file again, and tells every window.
func (s *Addons) Reload() addons.Inventory {
	inv := s.a.addons.List()
	s.a.rereadColorFile()
	notify()
	return inv
}

// Registry returns the community registry of themes and plugins. The
// network request runs outside the cache lock: a slow registry must not
// block the UI thread when the user turns the marketplace off, which clears
// the cache. A fetch invalidated while in flight does not write its stale
// answer back.
func (s *Addons) Registry(ctx context.Context, refresh bool) (addons.Registry, error) {
	st := s.a.settings.Get().Clean()
	if st.RegistryOff {
		return addons.Registry{}, ErrMarketplaceOff
	}
	url := st.RegistryURL
	registryCache.Lock()
	if !refresh && registryCache.url == url && time.Since(registryCache.at) < registryTTL {
		content := registryCache.content
		registryCache.Unlock()
		return content, nil
	}
	gen := registryCache.gen
	registryCache.Unlock()

	r, err := s.a.addons.FetchRegistry(ctx, url)
	if err != nil {
		return addons.Registry{}, err
	}

	// The source may have changed or been turned off while we waited: give
	// the caller its answer, but don't cache one that no longer applies.
	now := s.a.settings.Get().Clean()
	if now.RegistryOff || now.RegistryURL != url {
		return r, nil
	}
	registryCache.Lock()
	if registryCache.gen == gen {
		registryCache.url, registryCache.at, registryCache.content = url, time.Now(), r
	}
	registryCache.Unlock()
	return r, nil
}

// Install installs a theme or a plugin requiring no permissions by ID.
// For a plugin with permissions, pass its reviewed card to InstallFrom.
func (s *Addons) Install(ctx context.Context, kind addons.Kind, id string) (addons.Inventory, error) {
	st := s.a.settings.Get().Clean()
	if st.RegistryOff {
		return addons.Inventory{}, ErrMarketplaceOff
	}
	return s.InstallFrom(ctx, st.RegistryURL, kind, addons.Entry{ID: id})
}

// InstallFrom installs or updates an add-on from the registry source that
// the card was shown from. A registry switch before the install is refused
// instead of downloading the add-on from the new source.
func (s *Addons) InstallFrom(ctx context.Context, sourceURL string, kind addons.Kind, shown addons.Entry) (addons.Inventory, error) {
	id := shown.ID
	st := s.a.settings.Get().Clean()
	if st.RegistryOff {
		return addons.Inventory{}, ErrMarketplaceOff
	}
	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		sourceURL = st.RegistryURL
	}
	if sourceURL != st.RegistryURL {
		return addons.Inventory{}, ErrRegistryChanged
	}
	r, err := s.Registry(ctx, false)
	if err != nil {
		return addons.Inventory{}, err
	}
	if r.SourceURL == "" {
		r.SourceURL = sourceURL
	}
	if r.SourceURL != sourceURL {
		return addons.Inventory{}, ErrRegistryChanged
	}
	// A refresh can replace the card while its confirmation is open.
	if kind == addons.KindPlugin {
		current, ok := r.Find(kind, id)
		if !ok || current.AddsPermissions(shown.Permissions) || (shown.Version != "" && current.Version != shown.Version) {
			return addons.Inventory{}, ErrRegistryChanged
		}
	}
	if err := s.a.addons.Install(ctx, r, kind, id); err != nil {
		return addons.Inventory{}, err
	}
	inv := s.Reload()
	if kind == addons.KindPlugin && slices.ContainsFunc(inv.Plugins, func(p addons.Plugin) bool { return p.ID == id && p.Source != "" }) {
		_, err = (&Preferences{s.a}).Update(func(st *settings.Settings) {
			if !slices.Contains(st.EnabledPlugins, id) {
				st.EnabledPlugins = append(slices.Clone(st.EnabledPlugins), id)
			}
		})
	}
	return inv, err
}

// Uninstall removes an add-on the user installed.
func (s *Addons) Uninstall(kind addons.Kind, id string) (addons.Inventory, error) {
	if err := s.a.addons.Uninstall(kind, id); err != nil {
		return addons.Inventory{}, err
	}
	inv := s.Reload()
	if kind == addons.KindPlugin && slices.Contains(s.a.settings.Get().EnabledPlugins, id) {
		_, err := (&Preferences{s.a}).Update(func(st *settings.Settings) {
			st.EnabledPlugins = slices.DeleteFunc(slices.Clone(st.EnabledPlugins), func(key string) bool { return key == id })
		})
		return inv, err
	}
	return inv, nil
}

// OpenFolder opens the folder of the user's add-ons of a kind, where they
// can put add-ons they make.
func (s *Addons) OpenFolder(kind addons.Kind) error {
	dir, err := s.a.addons.FolderOf(kind)
	if err != nil {
		return err
	}
	return mygo.Shell.OpenPath(dir)
}

// AddonFiles returns the files of an add-on, for the native interface's
// plugins.
func (a *App) AddonFiles(kind addons.Kind, id string) (fs.FS, error) { return a.addons.Files(kind, id) }

// ReadCommunityFrom has the marketplace read the community registry, and
// the files of the add-ons it lists, from dir, a copy of the repository's
// community folder, instead of from GitHub: for screenshots of add-ons not
// published yet. Call it before the marketplace opens.
func (a *App) ReadCommunityFrom(dir string) {
	a.addons.HTTP.Transport = communityDir(dir)
}

// communityDir answers the requests for the community folder on GitHub,
// and for the add-ons the registry branch publishes from it, from a folder
// on disk, and passes the others on. The folder's plugins must be compiled
// (`bun run build:plugins`), as the registry branch's are.
type communityDir string

func (d communityDir) RoundTrip(r *http.Request) (*http.Response, error) {
	base := settings.DefaultRegistryURL[:strings.LastIndex(settings.DefaultRegistryURL, "/")+1]
	name, ok := strings.CutPrefix(r.URL.String(), base)
	if !ok {
		name, ok = strings.CutPrefix(r.URL.String(), addons.CommunityFilesURL)
	}
	if !ok {
		return http.DefaultTransport.RoundTrip(r)
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return nil, fmt.Errorf("not a file of the community folder: %s", name)
	}
	// The repository keeps both the frozen web-interface registry.json and
	// the native registry-2.json. The marketplace shows the native v2
	// entries, so prefer registry-2.json when the local copy holds both;
	// fall back to registry.json only when the old one is alone.
	file := filepath.Join(string(d), filepath.FromSlash(name))
	var data []byte
	var err error
	if name == "registry.json" {
		native := filepath.Join(string(d), "registry-2.json")
		if b, e := os.ReadFile(native); e == nil {
			file, data, err = native, b, nil
		} else {
			data, err = os.ReadFile(file)
		}
	} else {
		data, err = os.ReadFile(file)
	}
	status := http.StatusOK
	if err != nil {
		status, data = http.StatusNotFound, nil
	}
	return &http.Response{
		Status:        http.StatusText(status),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{},
		Body:          io.NopCloser(bytes.NewReader(data)),
		ContentLength: int64(len(data)),
		Request:       r,
	}, nil
}

// Storage returns every value a plugin keeps.
func (s *Addons) Storage(plugin string) (map[string]string, error) { return s.a.storage.All(plugin) }

// StorageSet keeps a value of a plugin.
func (s *Addons) StorageSet(plugin, key, value string) error {
	return s.a.storage.Set(plugin, key, value)
}

// StorageDelete removes a value of a plugin.
func (s *Addons) StorageDelete(plugin, key string) error { return s.a.storage.Delete(plugin, key) }
