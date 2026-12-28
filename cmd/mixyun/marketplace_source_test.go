package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

type marketplaceSourceServer struct {
	server *httptest.Server
	mu     sync.Mutex
	hits   map[string]int
}

func newMarketplaceSourceServer(t *testing.T) *marketplaceSourceServer {
	t.Helper()
	s := &marketplaceSourceServer{hits: map[string]int{}}
	s.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.hits[r.URL.Path]++
		s.mu.Unlock()
		switch r.URL.Path {
		case "/a/registry.json":
			fmt.Fprint(w, `{"version":2,"themes":[{"id":"aurora","name":"Aurora","version":"1.0.0","author":"A","path":"themes/aurora","files":["theme.json"]}],"plugins":[]}`)
		case "/b/registry.json":
			fmt.Fprint(w, `{"version":2,"themes":[{"id":"paper-mint","name":"Paper Mint","version":"1.0.0","author":"B","path":"themes/paper-mint","files":["theme.json"]}],"plugins":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *marketplaceSourceServer) count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits[path]
}

func (s *marketplaceSourceServer) client() *http.Client { return s.server.Client() }

func marketplaceSourceShell(t *testing.T, client *http.Client) *shell {
	t.Helper()
	keeper := &memKeeper{kept: map[string][]byte{}}
	return newTestShellOf(t, func(o *app.Options) {
		o.AddonsHTTP = client
		o.SecretKeeper = keeper
	})
}

func TestMarketplaceSourceVerifySwitchAndDisableUI(t *testing.T) {
	srv := newMarketplaceSourceServer(t)
	s := marketplaceSourceShell(t, srv.client())
	tt := testerOf(t, s, 1280, 2600)
	show(s, tt, "/settings/plugins")
	for _, want := range []string{"community marketplace", locales.MarketplaceSource(), locales.MarketplaceRemote(), locales.MarketplaceRegistryURL()} {
		if !tt.HasText(want) {
			t.Fatalf("Settings › Plugins lacks %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText(settings.DefaultRegistryURL) {
		t.Fatalf("the independent marketplace isn't the default: %q", tt.Texts())
	}
	if tt.HasText("This is the legacy upstream default") {
		t.Fatalf("a fresh install still points at the upstream registry: %q", tt.Texts())
	}

	// An installed plugin and its stored values stay untouched by switching
	// the registry and turning the remote marketplace off.
	dir := filepath.Join(s.svc.System.Info().DataDir, "addons", "plugins", "keep")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"plugin.json": `{"id":"keep","name":"Keep","version":"1.0.0","author":"A","main":"index.js"}`,
		"index.js":    "export default () => {}",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.svc.Addons.StorageSet("keep", "key", "value"); err != nil {
		t.Fatal(err)
	}
	s.svc.Addons.Reload()
	s.refresh()

	urlA := srv.server.URL + "/a/registry.json"
	s.registryDraft().text = urlA
	s.refreshPageView()
	tt.Frame()
	s.drain()
	tt.Frame()
	click(t, s, tt, locales.MarketplaceRegistryVerify())
	until(t, s, tt, "registry verification", func() bool {
		return !s.registryBusy && srv.count("/a/registry.json") == 1
	})
	if got := s.svc.Preferences.Get().RegistryURL; got != settings.DefaultRegistryURL {
		t.Fatalf("verify changed the saved registry: %q", got)
	}

	click(t, s, tt, locales.MarketplaceRegistryUse())
	until(t, s, tt, "registry switch", func() bool {
		return !s.registryBusy && s.svc.Preferences.Get().RegistryURL == urlA
	})
	if s.svc.Addons.Marketplace().URL != urlA {
		t.Fatalf("marketplace source = %+v", s.svc.Addons.Marketplace())
	}
	if got := s.svc.Addons.List().Plugins; len(got) != 1 || got[0].ID != "keep" {
		t.Fatalf("installed plugin after source switch = %+v", got)
	}
	if values, err := s.svc.Addons.Storage("keep"); err != nil || values["key"] != "value" {
		t.Fatalf("plugin storage after source switch = %v, %v", values, err)
	}
	reg, err := s.svc.Addons.Registry(context.Background(), false)
	if err != nil || len(reg.Themes) != 1 || reg.Themes[0].ID != "aurora" {
		t.Fatalf("registry A = %+v, %v", reg, err)
	}

	// Switching to B changes the source and never returns A's cached themes.
	urlB := srv.server.URL + "/b/registry.json"
	s.registryDraft().text = urlB
	s.refreshPageView()
	tt.Frame()
	s.drain()
	tt.Frame()
	click(t, s, tt, locales.MarketplaceRegistryUse())
	until(t, s, tt, "registry switch to B", func() bool {
		return !s.registryBusy && s.svc.Preferences.Get().RegistryURL == urlB
	})
	reg, err = s.svc.Addons.Registry(context.Background(), false)
	if err != nil || len(reg.Themes) != 1 || reg.Themes[0].ID != "paper-mint" {
		t.Fatalf("registry B = %+v, %v", reg, err)
	}

	// Turning the remote marketplace off keeps the installed plugin, its
	// data and the saved registry address, and the marketplace makes no
	// further registry request.
	click(t, s, tt, locales.MarketplaceRemote())
	if !s.svc.Preferences.Get().RegistryOff {
		t.Fatal("the remote marketplace wasn't turned off")
	}
	before := srv.count("/b/registry.json")
	s.forget("registry")
	show(s, tt, "/marketplace/themes")
	until(t, s, tt, "disabled marketplace", func() bool {
		return tt.HasText(locales.MarketplaceOff())
	})
	if !tt.HasText(locales.MarketplaceManageSource()) {
		t.Fatalf("the disabled marketplace doesn't offer its source settings: %q", tt.Texts())
	}
	if got := srv.count("/b/registry.json"); got != before {
		t.Fatalf("a disabled marketplace fetched the registry (%d -> %d)", before, got)
	}
	if _, err := s.svc.Addons.Registry(context.Background(), false); !errors.Is(err, app.ErrMarketplaceOff) {
		t.Fatalf("registry with marketplace off = %v", err)
	}
	if got := s.svc.Addons.List().Plugins; len(got) != 1 || got[0].ID != "keep" {
		t.Fatalf("installed plugin after turning marketplace off = %+v", got)
	}
	if values, err := s.svc.Addons.Storage("keep"); err != nil || values["key"] != "value" {
		t.Fatalf("plugin storage after turning marketplace off = %v, %v", values, err)
	}
	if got := s.svc.Preferences.Get().RegistryURL; got != urlB {
		t.Fatalf("turning the marketplace off changed the registry URL: %q", got)
	}
}

func TestMarketplaceRegistryVerificationDoesNotFallBack(t *testing.T) {
	srv := newMarketplaceSourceServer(t)
	s := marketplaceSourceShell(t, srv.client())
	ctx := context.Background()
	urlA := srv.server.URL + "/a/registry.json"
	if _, err := s.svc.Addons.UseRegistry(ctx, urlA); err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Addons.UseRegistry(ctx, "http://insecure.example/registry.json"); err == nil {
		t.Fatal("a plain HTTP registry was accepted")
	}
	if got := s.svc.Preferences.Get().RegistryURL; got != urlA {
		t.Fatalf("a rejected registry changed the source to %q", got)
	}
	if _, err := s.svc.Addons.VerifyRegistry(ctx, srv.server.URL+"/missing.json"); err == nil {
		t.Fatal("a missing registry verified")
	}
	if got := s.svc.Preferences.Get().RegistryURL; got != urlA {
		t.Fatalf("a failed verification changed the source to %q", got)
	}
	// A source switch refuses an installation chosen from the old source.
	if _, err := s.svc.Addons.UseRegistry(ctx, srv.server.URL+"/b/registry.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Addons.InstallFrom(ctx, urlA, addons.KindTheme, addons.Entry{ID: "aurora"}); !errors.Is(err, app.ErrRegistryChanged) {
		t.Fatalf("old-source install = %v, want ErrRegistryChanged", err)
	}
}

// TestMarketplacePermissionUpdate checks that cancelling an update leaves the
// installed version in place. A refresh at the same URL cannot widen consent.
func TestMarketplacePermissionUpdate(t *testing.T) {
	var mu sync.Mutex
	version, perms := "1.0.0", `["storage"]`
	downloads := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/registry.json":
			fmt.Fprintf(w, `{"version":2,"plugins":[{"id":"hello","name":"Hello","version":%q,"author":"A","path":"plugins/hello","files":["plugin.json","index.js"],"permissions":%s,"api":2}]}`, version, perms)
		case "/plugins/hello/plugin.json":
			downloads++
			fmt.Fprintf(w, `{"id":"hello","name":"Hello","version":%q,"author":"A","main":"index.js","api":2,"permissions":%s}`, version, perms)
		case "/plugins/hello/index.js":
			fmt.Fprint(w, "export default () => {}")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := marketplaceSourceShell(t, srv.Client())
	ctx := context.Background()
	url := srv.URL + "/registry.json"
	r, err := s.svc.Addons.UseRegistry(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.svc.Addons.InstallFrom(ctx, url, addons.KindPlugin, r.Plugins[0]); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	mu.Lock()
	version, perms = "2.0.0", `["storage","network"]`
	mu.Unlock()
	r, err = s.svc.Addons.Registry(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	shown := r.Plugins[0]
	stale := shown
	stale.Permissions = []string{"storage"}
	if _, err = s.svc.Addons.InstallFrom(ctx, url, addons.KindPlugin, stale); !errors.Is(err, app.ErrRegistryChanged) {
		t.Fatalf("changed permissions: %v", err)
	}
	tt := tester(t, s)
	show(s, tt, "/marketplace/plugins")
	update := locales.MarketplaceUpdateTo(shown.Version)
	waitText(t, s, tt, update)
	if !tt.HasText(locales.MarketplaceByAuthor(locales.MarketplaceInstalled("1.0.0"), shown.Author)) {
		t.Errorf("the card should identify 1.0.0 as installed before the update: %q", tt.Texts())
	}
	click(t, s, tt, update)
	waitText(t, s, tt, warningOf(shown))
	click(t, s, tt, locales.ShortcutsCancel())
	mu.Lock()
	n := downloads
	mu.Unlock()
	if n != 1 || s.installingAddon != "" || s.confirmingPlugin {
		t.Fatalf("cancelled update: %d manifest downloads, installing %q", n, s.installingAddon)
	}
	click(t, s, tt, update)
	click(t, s, tt, locales.MarketplaceInstall())
	until(t, s, tt, "update completed", func() bool { return s.installingAddon == "" })
	p, ok := pluginOfInventory(s.svc.Addons.List(), shown.ID)
	if !ok || p.Version != shown.Version || !p.HasPermission("network") {
		t.Fatalf("confirmed update: %+v", p)
	}
	if tt.HasText(update) || !tt.HasText(locales.MarketplaceByAuthor(locales.MarketplaceInstalled(p.Version), shown.Author)) {
		t.Errorf("the card did not reflect the completed update: %q", tt.Texts())
	}

	// An older copy of the registry must not offer a downgrade as an update.
	mu.Lock()
	version = "1.9.0"
	mu.Unlock()
	click(t, s, tt, locales.MarketplaceRefresh())
	until(t, s, tt, "the older registry", func() bool {
		reg := s.loads["registry"].(*loaded[addons.Registry])
		return reg.done && !reg.refreshing && len(reg.value.Plugins) == 1 && reg.value.Plugins[0].Version == "1.9.0"
	})
	if tt.HasText(locales.MarketplaceUpdateTo("1.9.0")) || !tt.HasText(locales.MarketplaceRemove()) {
		t.Errorf("offered an older plugin as an update: %q", tt.Texts())
	}
}
