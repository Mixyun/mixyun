package main

import (
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/addons"
	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/internal/youtube"
	"github.com/mixyun/mixyun/locales"
)

// TestMarketplacePluginLoginButton signs in to a loaded music-source plugin
// from its marketplace card, without opening Settings › Accounts.
func TestMarketplacePluginLoginButton(t *testing.T) {
	s := newTestShell(t)
	var signedIn atomic.Bool
	var attempts atomic.Int32
	reg := s.a.PluginSources()
	remove, err := reg.Register("authplug", "Auth Plug", "authsrc", "Auth Plug", []string{"example.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
		pluginsources.Options{Auth: pluginsources.AuthHooks{
			Status: func(context.Context) (pluginsources.AccountStatus, error) {
				return pluginsources.AccountStatus{SignedIn: signedIn.Load(), Name: "Test listener"}, nil
			},
			SignOut: func(context.Context) error {
				if attempts.Add(1) == 1 {
					return errors.New("sign-out failed")
				}
				signedIn.Store(false)
				return nil
			},
			Start: func(context.Context) (pluginsources.QRChallenge, error) {
				return pluginsources.QRChallenge{URL: "https://example.com/login?key=one", Key: "one"}, nil
			},
			Poll: func(context.Context, string) (pluginsources.QRResult, error) {
				signedIn.Store(true)
				return pluginsources.QRResult{Status: pluginsources.QRSignedIn}, nil
			},
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	defer s.cancelPluginQR()
	dir := filepath.Join(s.svc.System.Info().DataDir, "addons", "plugins", "authplug")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{"id":"authplug","name":"Auth Plug","version":"1.0.0","author":"A","main":"index.js","api":2,"source":"authsrc"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s.svc.Addons.Reload()
	s.refresh()
	s.loads["registry"] = &loaded[addons.Registry]{done: true, value: addons.Registry{
		BaseURL: "https://example.com/", SourceURL: "https://example.com/registry.json",
		Plugins: []addons.Entry{{
			ID: "authplug", Name: "Auth Plug", Version: "1.0.0", Author: "A", Source: "authsrc",
			Path: "plugins/authplug", Files: []string{"plugin.json", "index.js"}, API: 2,
		}, {
			ID: "other", Name: "Other", Version: "1.0.0", API: 2, Description: "Another plugin.",
		}},
	}}
	tt := tester(t, s)
	show(s, tt, "/marketplace/plugins")
	until(t, s, tt, "the login button", func() bool {
		login, ok := tt.AccessNamed(locales.AccountSettingsPluginQRSignIn())
		return ok && !login.Disabled && tt.HasText(locales.MarketplaceRemove())
	})
	click(t, s, tt, locales.AccountSettingsPluginQRSignIn())
	waitText(t, s, tt, locales.AccountSettingsPluginQRWaiting())
	if s.pluginQR == nil {
		t.Fatal("the marketplace login button did not open sign-in")
	}
	click(t, s, tt, locales.ShortcutsCancel())
	if signedIn.Load() || s.pluginQR != nil {
		t.Fatal("canceling left a login active")
	}
	click(t, s, tt, locales.AccountSettingsPluginQRSignIn())
	waitText(t, s, tt, locales.AccountSettingsSignedInAs("Test listener"))
	if !signedIn.Load() || tt.HasText(locales.AccountSettingsPluginQRSignIn()) {
		t.Fatal("the signed-in card still offered sign-in")
	}
	install, hasInstall := tt.Find(locales.MarketplaceInstall())
	removeButton, hasRemove := tt.Find(locales.MarketplaceRemove())
	if !hasInstall || !hasRemove || install.X <= removeButton.X || install.Y != removeButton.Y {
		t.Fatalf("expected aligned actions on adjacent cards, got install %v, remove %v", install, removeButton)
	}
	account, ok := tt.Find(locales.AccountSettingsSignedInAs("Test listener"))
	if !ok || account.Y+account.H > removeButton.Y {
		t.Fatalf("account %v should sit above the actions %v", account, removeButton)
	}
	click(t, s, tt, locales.AccountSettingsSignOut())
	if s.asking == nil || s.asking.title != "Auth Plug" || !signedIn.Load() {
		t.Fatal("sign-out must ask for confirmation for this plugin")
	}
	click(t, s, tt, locales.ShortcutsCancel())
	if attempts.Load() != 0 || !signedIn.Load() || !tt.HasText(locales.AccountSettingsSignOut()) {
		t.Fatal("canceling sign-out changed the account")
	}
	click(t, s, tt, locales.AccountSettingsSignOut())
	click(t, s, tt, locales.AccountSettingsSignOut())
	until(t, s, tt, "retry after sign-out failed", func() bool {
		button, ok := tt.AccessNamed(locales.AccountSettingsSignOut())
		return attempts.Load() == 1 && s.signingIn == "" && ok && !button.Disabled
	})
	click(t, s, tt, locales.AccountSettingsSignOut())
	click(t, s, tt, locales.AccountSettingsSignOut())
	until(t, s, tt, "sign-in restored on the same card", func() bool {
		login, ok := tt.AccessNamed(locales.AccountSettingsPluginQRSignIn())
		return ok && !login.Disabled && !signedIn.Load()
	})
	if tt.HasText(locales.AccountSettingsSignedInAs("Test listener")) || !tt.HasText(locales.MarketplaceRemove()) {
		t.Fatal("sign-out left stale account details or removed the plugin")
	}
}

func showProviderPlugin(s *shell, source string) {
	p := addons.Plugin{ID: source, Source: source, Name: source, Version: "1.0.0", Permissions: []string{"sources.provider"}}
	s.inv.Plugins = []addons.Plugin{p}
	s.set.EnabledPlugins = []string{p.ID}
	s.loads["registry"] = &loaded[addons.Registry]{done: true, value: addons.Registry{Plugins: []addons.Entry{{
		ID: p.ID, Source: p.Source, Name: p.Name, Version: p.Version, Permissions: p.Permissions, API: 2,
	}}}}
}

func TestYouTubeSignInFromPlugins(t *testing.T) {
	for _, path := range []string{"/marketplace/plugins", "/settings/plugins"} {
		t.Run(path, func(t *testing.T) {
			s := browserShell(t, testBrowsers, func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			})
			showProviderPlugin(s, "youtube-music")
			tt := testerOf(t, s, 1120, 720)
			show(s, tt, path)
			click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
			for _, label := range []string{locales.AccountSettingsYouTubeImportTitle(), locales.AccountSettingsYouTubeMore(), locales.YoutubeBrowserSignInWith("Firefox")} {
				if !tt.HasText(label) || s.router.Path() != path {
					t.Fatalf("missing %q on %s: %q", label, s.router.Path(), tt.Texts())
				}
			}
			if tt.HasText(locales.AccountSettingsYouTubePasteTitle()) || tt.HasText(locales.AccountSettingsYouTubeProfileTitle()) || s.youtubeLogin.imports != nil {
				t.Fatal("advanced fields opened on the first step")
			}
			click(t, s, tt, locales.YoutubeBrowserSignInWith("Firefox"))
			if !tt.HasText(locales.YoutubeBrowserWaiting("Firefox")) || !tt.HasText(locales.LibraryCancel()) {
				t.Fatalf("no live browser progress: %q", tt.Texts())
			}
			s.youtubeLogin.pasted = "discard this draft"
			click(t, s, tt, locales.TrackInfoClose())
			until(t, s, tt, "browser cancellation", func() bool { return s.signingIn == "" })
			if s.router.Path() != path || s.youtubeLogin.pasted != "" || tt.HasText(locales.AccountSettingsYouTubePasteTitle()) {
				t.Fatal("closing login left the page, kept a draft or left the form open")
			}
		})
	}
}

// A rejected sign-in should be retryable on the same card. The browser is
// simulated, so no webview, Google session or desktop profile is needed.
func TestYouTubePluginRetry(t *testing.T) {
	s := browserShell(t, testBrowsers, func(context.Context) error { return errors.New("fixture error") })
	showProviderPlugin(s, "youtube-music")
	tt := tester(t, s)
	show(s, tt, "/marketplace/plugins")
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	click(t, s, tt, locales.YoutubeBrowserSignInWith("Firefox"))
	waitText(t, s, tt, locales.AccountSettingsYouTubeDidntSignIn())
	if s.router.Path() != "/marketplace/plugins" || s.signingIn != "" {
		t.Fatal("a failed browser login left the plugin or blocked retry")
	}
	click(t, s, tt, locales.TrackInfoClose())
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	registry := s.loads["registry"]
	s.youtubeSignIn("youtube-import", func(context.Context) (app.AccountsStatus, error) {
		return app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true, Account: &youtube.Account{Name: "Ada"}}}, nil
	})
	until(t, s, tt, "the new account lookup", func() bool { return s.signingIn == "" && s.youtubePick })
	if s.loads["registry"] != registry || s.router.Path() != "/marketplace/plugins" {
		t.Fatal("sign-in discarded the plugin catalog")
	}
	if s.providerForm != "" || !tt.HasText(locales.AccountSettingsSignedInAs("Ada")) || tt.HasText(locales.AccountSettingsYouTubeMore()) {
		t.Fatalf("login did not return to the signed-in card: %q", tt.Texts())
	}
}

func TestYouTubePluginAccountDialog(t *testing.T) {
	s := browserShell(t, testBrowsers, func(context.Context) error { t.Error("unexpected browser"); return nil })
	showProviderPlugin(s, "youtube-music")
	s.loads["accounts"] = signedInTo(true, false)
	tt := tester(t, s)
	show(s, tt, "/marketplace/plugins")
	click(t, s, tt, locales.SettingsTabAccounts())
	waitText(t, s, tt, locales.AccountSettingsYouTubeHistoryTitle())
	click(t, s, tt, locales.AccountSettingsSignOut())
	if s.asking == nil || s.asking.title != locales.AccountSettingsYouTubeSignOutTitle() {
		t.Fatal("the account dialog did not ask before signing out")
	}
	click(t, s, tt, locales.ShortcutsCancel())
	if !s.accounts().YouTube.SignedIn || !tt.HasText(locales.AccountSettingsYouTubeHistoryTitle()) {
		t.Fatal("canceling sign-out should keep the current account open")
	}
	// Simulate a completed logout without invoking the native webview.
	s.loads["accounts"] = signedInTo(false, false)
	s.refreshDialogs()
	tt.Frame()
	if !tt.HasText(locales.YoutubeBrowserSignInWith("Firefox")) {
		t.Fatalf("no browser option after sign-out: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.providerForm != "" || s.router.Path() != "/marketplace/plugins" {
		t.Fatal("Escape did not return to the plugin card")
	}
}

func TestProviderFormsStayOnPluginCard(t *testing.T) {
	for _, tc := range []struct{ source, field string }{
		{"spotify", locales.AccountsClientID()}, {"navidrome", locales.AccountSettingsNavidromePassword()},
		{"jellyfin", locales.AccountSettingsJellyfinToken()}, {"nas", locales.SyncDavFolder()},
	} {
		t.Run(tc.source, func(t *testing.T) {
			s := newTestShell(t)
			showProviderPlugin(s, tc.source)
			s.loads["nas-account"] = &loaded[app.NASAccount]{done: true}
			tt := testerOf(t, s, 1280, 1400)
			show(s, tt, "/marketplace/plugins")
			click(t, s, tt, locales.SettingsTabAccounts())
			if s.router.Path() != "/marketplace/plugins" || !tt.HasText(tc.field) || tt.HasText(locales.AccountSettingsYouTubePasteTitle()) {
				t.Fatalf("wrong form on %s: %q", s.router.Path(), tt.Texts())
			}
			click(t, s, tt, locales.TrackInfoClose())
			if tt.HasText(tc.field) {
				t.Fatal("form remained open")
			}
		})
	}
}

func TestProviderSignOutFromPlugins(t *testing.T) {
	for _, tc := range []struct{ source, path, title string }{
		{"spotify", "/marketplace/plugins", locales.AccountSettingsSpotifySignOutTitle()},
		{"youtube-music", "/settings/plugins", locales.AccountSettingsYouTubeSignOutTitle()},
		{"navidrome", "/marketplace/plugins", "navidrome"},
		{"jellyfin", "/settings/plugins", "jellyfin"},
		{"nas", "/marketplace/plugins", "nas"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			s := newTestShell(t)
			showProviderPlugin(s, tc.source)
			accounts := signedInTo(true, true)
			accounts.value.Navidrome.SignedIn = true
			accounts.value.Jellyfin.SignedIn = true
			s.loads["accounts"] = accounts
			s.loads["nas-account"] = &loaded[app.NASAccount]{done: true, value: app.NASAccount{Folder: "https://nas.example/music/"}}
			tt := tester(t, s)
			show(s, tt, tc.path)
			label := locales.AccountSettingsSignOut()
			if tc.source != "spotify" && tc.source != "youtube-music" {
				label = locales.AccountSettingsDisconnect()
			}
			click(t, s, tt, label)
			if s.asking == nil || s.asking.title != tc.title {
				t.Fatalf("wrong confirmation: %+v", s.asking)
			}
			if tc.source == "youtube-music" {
				// Clearing the webview's cookies requires the native event loop.
				click(t, s, tt, locales.ShortcutsCancel())
				if s.asking != nil || !tt.HasText(label) || !s.accounts().YouTube.SignedIn {
					t.Fatal("canceling sign-out changed the YouTube account")
				}
				return
			}
			click(t, s, tt, label)
			until(t, s, tt, "the provider signed out", func() bool {
				return !tt.HasText(label) && tt.HasText(locales.SettingsTabAccounts())
			})
			if s.router.Path() != tc.path || !slices.Contains(s.set.EnabledPlugins, tc.source) {
				t.Fatal("signing out left the plugin page or disabled the provider")
			}
		})
	}
}

// TestMarketplaceInstallAndSignIn installs, enables and starts QR sign-in
// for a music-source plugin from the marketplace card in one flow.
func TestMarketplaceInstallAndSignIn(t *testing.T) {
	s := newTestShell(t)
	community := t.TempDir()
	if err := os.MkdirAll(filepath.Join(community, "plugins", "market-auth"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"market-auth","name":"Market Auth","version":"1.0.0","author":"A","description":"Login test","source":"netease","main":"index.js","api":2,"permissions":["network","playback","storage"],"files":["plugin.json","index.js"]}`
	script := `export default function activate(api) {
  api.sources.register({
    id: "netease",
    name: "Market Auth",
    hosts: ["example.com"],
    search: async () => [],
    resolve: async () => ({ url: "https://example.com/song.mp3", mimeType: "audio/mpeg" }),
    auth: {
      status: async () => ({ signedIn: (await api.storage.get("session")) === "saved", name: "Listener" }),
      signOut: () => api.storage.delete("session"),
      qr: {
        start: async () => ({ url: "https://example.com/login?key=one", key: "one" }),
        poll: async () => {
          if (!await api.storage.get("approved")) return { status: "waiting" };
          await api.storage.set("session", "saved");
          return { status: "signedIn" };
        },
      },
    },
  });
}`
	registry := `{"version":2,"themes":[],"plugins":[{"id":"market-auth","name":"Market Auth","version":"1.0.0","author":"A","description":"Login test","source":"netease","path":"plugins/market-auth","files":["plugin.json","index.js"],"permissions":["network","playback","storage"],"api":2}]}`
	for name, data := range map[string]string{
		"registry-2.json":                 registry,
		"plugins/market-auth/plugin.json": manifest,
		"plugins/market-auth/index.js":    script,
	} {
		if err := os.WriteFile(filepath.Join(community, filepath.FromSlash(name)), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.a.ReadCommunityFrom(community)
	s.plugins = pluginHost(s.a, s.p)
	s.plugins.SetUI(pluginUI{s})
	t.Cleanup(s.cancelPluginQR)
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, "/marketplace/plugins")
	until(t, s, tt, "the install and sign in button", func() bool {
		return tt.HasText(locales.MarketplaceInstallAndSignIn())
	})
	click(t, s, tt, locales.MarketplaceInstallAndSignIn())
	click(t, s, tt, locales.MarketplaceInstall())
	until(t, s, tt, "the plugin sign-in dialog", func() bool {
		return s.pluginQR != nil && tt.HasText(locales.AccountSettingsPluginQRWaiting())
	})
	if !slices.Contains(s.svc.Preferences.Get().EnabledPlugins, "market-auth") {
		t.Fatal("installing the plugin did not enable it")
	}
	click(t, s, tt, locales.ShortcutsCancel())
	until(t, s, tt, "the marketplace login button", func() bool {
		return s.pluginQR == nil && tt.HasText(locales.AccountSettingsPluginQRSignIn())
	})
	// The dialog builds its actions once, when it opens on the device.
	asDevice(t, "android", 320, 568)
	tt.Resize(320, 568)
	tt.SetInsets(24, 0, 40, 0)
	waitText(t, s, tt, locales.AccountSettingsPluginQRSignIn())
	click(t, s, tt, locales.AccountSettingsPluginQRSignIn())
	until(t, s, tt, "the phone sign-in dialog", func() bool {
		return s.pluginQR != nil && tt.HasText(locales.AccountSettingsPluginQRPhone()) && tt.HasText(locales.AccountSettingsPluginQRSave())
	})

	// The same challenge stays open when the phone's save picker is cancelled.
	tt.Advance(time.Second)
	challenge := s.pluginQR
	saved := make(chan int, 1)
	original := saveFileCopy
	t.Cleanup(func() { saveFileCopy = original })
	saveFileCopy = func(path, name string) (string, error) {
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			return "", err
		}
		saved <- img.Bounds().Dx()
		return "", nil
	}
	tapOn(t, s, tt, locales.AccountSettingsPluginQRSave())
	select {
	case size := <-saved:
		if size != (len(challenge.matrix)+2*qrQuiet)*8 {
			t.Errorf("saved QR width = %d", size)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the save picker did not receive a QR image")
	}
	tt.Frame()
	if s.pluginQR != challenge || !tt.HasText(locales.AccountSettingsPluginQRSave()) {
		t.Fatal("saving a QR code interrupted sign-in")
	}

	// Android suspends MixYun when the user switches to the scanner.
	source := challenge.entry.Source
	s.a.SavePending()
	if entry, ok := s.a.PluginSources().Get(source); !ok || entry.Generation != challenge.entry.Generation {
		t.Fatal("switching to the scanner removed or restarted the login source")
	}
	if err := s.svc.Addons.StorageSet("market-auth", "approved", "yes"); err != nil {
		t.Fatal(err)
	}
	until(t, s, tt, "the signed-in marketplace account", func() bool {
		return s.pluginQR == nil && tt.HasText(locales.AccountSettingsSignedInAs("Listener"))
	})
	if r, ok := tt.Find(locales.AccountSettingsSignOut()); !ok || r.X < 0 || r.X+r.W > 320 {
		t.Fatalf("sign-out not reachable on a narrow card: %v", r)
	}
	s.a.SavePending()
	if !s.a.PluginSources().Has(source) {
		t.Fatal("backgrounding after sign-in removed the source")
	}

	// Reopen from the same data directory, with a fresh plugin VM and storage.
	dir := s.svc.System.Info().DataDir
	s.a.Close()
	reopened := newTestShellOf(t, func(o *app.Options) { o.DataDir = dir })
	host := pluginHost(reopened.a, reopened.p)
	host.SyncAndWait(reopened.set.EnabledPlugins, reopened.svc.Addons.List().Plugins)
	account, err := reopened.a.PluginSources().Account(t.Context(), source)
	if err != nil || !account.SignedIn || account.Name != "Listener" {
		t.Fatalf("account after restart = %+v, %v", account, err)
	}
	reopened.plugins = host
	w := testerOf(t, reopened, 320, 568)
	show(reopened, w, "/settings/plugins")
	waitText(t, reopened, w, locales.AccountSettingsSignOut())
	click(t, reopened, w, locales.AccountSettingsSignOut())
	click(t, reopened, w, locales.AccountSettingsSignOut())
	until(t, reopened, w, "QR sign-in after signing out from Plugins", func() bool {
		button, ok := w.AccessNamed(locales.AccountSettingsPluginQRSignIn())
		return ok && !button.Disabled
	})
	account, err = reopened.a.PluginSources().Account(t.Context(), source)
	if err != nil || account.SignedIn || !slices.Contains(reopened.svc.Preferences.Get().EnabledPlugins, "market-auth") {
		t.Fatalf("sign-out should keep the plugin enabled: %+v, %v", account, err)
	}
}
