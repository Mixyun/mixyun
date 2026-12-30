package main

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/browser"
	"github.com/mixyun/mixyun/locales"
)

// browserShell is a test shell whose computer has the browsers found, and
// whose sign-in in one ends as signIn says: no browser opens.
func browserShell(t *testing.T, found []browser.Browser, signIn func(ctx context.Context) error) *shell {
	t.Helper()
	return newTestShellOf(t, func(o *app.Options) {
		o.Browsers = &app.BrowserSignIn{
			Find: func() []browser.Browser { return found },
			SignIn: func(ctx context.Context, b browser.Browser, opts browser.Options) ([]*http.Cookie, error) {
				return nil, signIn(ctx)
			},
		}
	})
}

var testBrowsers = []browser.Browser{
	{ID: "firefox", Name: "Firefox", Engine: browser.Firefox, Path: "firefox"},
	{ID: "zen", Name: "Zen", Engine: browser.Firefox, Path: "zen"},
}

func TestBrowserSignIn(t *testing.T) {
	closed := false
	s := browserShell(t, testBrowsers, func(ctx context.Context) error {
		if closed {
			return browser.ErrClosed
		}
		<-ctx.Done()
		return ctx.Err()
	})
	tt := testerOf(t, s, 1280, 2600)
	show(s, tt, "/settings/accounts")
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	for _, want := range []string{locales.YoutubeBrowserAbout(), locales.YoutubeBrowserSignInWith("Firefox"), locales.YoutubeBrowserSignInWith("Zen")} {
		if !tt.HasText(want) {
			t.Errorf("the accounts don't show %q: %q", want, tt.Texts())
		}
	}

	click(t, s, tt, "sign in with Firefox")
	if !tt.HasText("waiting for Firefox…") || !tt.HasText("cancel") || s.signingIn != "youtube-browser" {
		t.Fatalf("a sign-in in Firefox waits as %q: %q", s.signingIn, tt.Texts())
	}
	click(t, s, tt, "cancel")
	until(t, s, tt, "the sign-in to end", func() bool { return s.signingIn == "" })
	if tt.HasText("MixYun didn't sign in to YouTube Music") || tt.HasText("waiting for Firefox…") {
		t.Errorf("a cancelled sign-in shows %q", tt.Texts())
	}

	closed = true
	click(t, s, tt, "sign in with Firefox")
	waitText(t, s, tt, "Firefox closed before you signed in to YouTube Music")
	if !tt.HasText("MixYun didn't sign in to YouTube Music") || s.signingIn != "" {
		t.Errorf("the closed browser isn't told: %q", tt.Texts())
	}
}

// A machine without Firefox or Zen still offers Google and import.
func TestBrowserSignInNone(t *testing.T) {
	s := browserShell(t, nil, func(context.Context) error { t.Error("a browser opened"); return nil })
	showProviderPlugin(s, "youtube-music")
	tt := tester(t, s)
	show(s, tt, "/marketplace/plugins")
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	if !tt.HasText(locales.YoutubeBrowserNone()) || !tt.HasText(locales.AccountSettingsYouTubeWindow()) || tt.HasText(locales.YoutubeBrowserSignInWith("Firefox")) {
		t.Errorf("no browser shows %q", tt.Texts())
	}
	click(t, s, tt, locales.AccountSettingsYouTubeImportTitle())
	if !tt.HasText(locales.YoutubeBrowserChoose()) || tt.HasText(locales.AccountSettingsYouTubeImportButton()) {
		t.Fatal("import must wait for an explicit browser choice")
	}
	click(t, s, tt, locales.AccountSettingsYouTubeBrowser())
	click(t, s, tt, "Chrome")
	if !tt.HasText(locales.AccountSettingsYouTubeImportButton()) || tt.HasText(locales.AccountSettingsYouTubeProfileDesc()) {
		t.Fatal("import should start with the default profile")
	}
	click(t, s, tt, locales.AccountSettingsYouTubeProfileTitle())
	if !tt.HasText(locales.AccountSettingsYouTubeProfileDesc()) {
		t.Fatal("profile field did not open")
	}
	click(t, s, tt, locales.WelcomeBack())
	if !tt.HasText(locales.AccountSettingsYouTubeWindow()) {
		t.Fatal("import did not return to sign-in options")
	}
}

func TestYouTubeBrowserChoice(t *testing.T) {
	found := []browser.Browser{
		{ID: "chrome", Name: "Chrome", Engine: browser.External, Path: "google-chrome"},
		testBrowsers[0],
	}
	var opened []string
	s := newTestShellOf(t, func(o *app.Options) {
		o.Browsers = &app.BrowserSignIn{
			Find: func() []browser.Browser { return found },
			Open: func(b browser.Browser) error {
				opened = append(opened, b.ID)
				return errors.New("fixture browser unavailable")
			},
			SignIn: func(context.Context, browser.Browser, browser.Options) ([]*http.Cookie, error) {
				t.Error("unexpected temporary sign-in")
				return nil, context.Canceled
			},
		}
	})
	showProviderPlugin(s, "youtube-music")
	tt := testerOf(t, s, 1120, 720)
	show(s, tt, "/marketplace/plugins")
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	if !tt.HasText(locales.YoutubeBrowserSignInWith("Firefox")) || s.youtubeLogin.browser != "" {
		t.Fatal("expected browser choices without a default")
	}
	click(t, s, tt, locales.YoutubeBrowserSignInWith("Chrome"))
	if len(opened) != 0 || s.signingIn != "" || s.youtubeLogin.browser != "Chrome" || !tt.HasText(locales.AccountSettingsYouTubeImportButton()) {
		t.Fatal("choosing Chrome should offer import without opening or reading it")
	}
	click(t, s, tt, locales.YoutubeBrowserOpen("Chrome"))
	if len(opened) != 1 || opened[0] != "chrome" || !tt.HasText(locales.YoutubeBrowserOpenFailed("Chrome")) || s.signingIn != "" {
		t.Fatal("opening Chrome should leave import available on failure")
	}
	click(t, s, tt, locales.AccountSettingsYouTubeProfileTitle())
	click(t, s, tt, locales.AccountSettingsYouTubeProfileTitle())
	tt.Type("Profile 2")
	tt.Frame()
	click(t, s, tt, locales.AccountSettingsYouTubeBrowser())
	click(t, s, tt, "Firefox")
	if s.youtubeLogin.browser != "Firefox" || s.youtubeLogin.profile != "" || s.youtubeLogin.problem != "" || tt.HasText(locales.YoutubeBrowserOpen("Chrome")) {
		t.Fatal("switching browsers kept the old profile, error or launch target")
	}
	click(t, s, tt, locales.WelcomeBack())
	if !tt.HasText(locales.YoutubeBrowserSignInWith("Chrome")) || s.router.Path() != "/marketplace/plugins" {
		t.Fatal("back did not return to browser choices on the plugin page")
	}
}

func TestYouTubeAdvancedSignIn(t *testing.T) {
	s := browserShell(t, testBrowsers[:1], func(context.Context) error { t.Error("unexpected browser"); return nil })
	showProviderPlugin(s, "youtube-music")
	tt := tester(t, s)
	show(s, tt, "/marketplace/plugins")
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	click(t, s, tt, locales.AccountSettingsYouTubeMore())
	if !tt.HasText(locales.AccountSettingsYouTubeWindow()) || tt.HasText(locales.AccountSettingsYouTubePasteHint()) {
		t.Fatal("expected window and paste choices only")
	}
	click(t, s, tt, locales.AccountSettingsYouTubePasteTitle())
	if !tt.HasText(locales.AccountSettingsYouTubePasteHint()) {
		t.Fatal("missing privacy warning")
	}
	click(t, s, tt, locales.AccountSettingsYouTubeCookieLabel())
	tt.Type("PREF=invalid")
	tt.Frame()
	click(t, s, tt, locales.AccountSettingsYouTubePasteButton())
	waitText(t, s, tt, locales.AccountSettingsYouTubeDidntSignIn())
	if s.youtubeLogin.pasted != "" || s.signingIn != "" {
		t.Fatal("a rejected header must be cleared before retry")
	}
	click(t, s, tt, locales.AccountSettingsYouTubeCookieLabel())
	tt.Type("discard on back")
	tt.Frame()
	if s.youtubeLogin.pasted == "" {
		t.Fatal("missing draft")
	}
	click(t, s, tt, locales.WelcomeBack())
	if s.youtubeLogin.pasted != "" || !tt.HasText(locales.AccountSettingsYouTubeWindow()) || tt.HasText(locales.AccountSettingsYouTubeDidntSignIn()) {
		t.Fatal("back did not return to more options with a clean form")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.providerForm != "" || s.youtubeLogin.page != "" {
		t.Fatal("escape kept the form open")
	}
}

func TestYouTubeImportRetry(t *testing.T) {
	s := browserShell(t, testBrowsers, func(context.Context) error { t.Error("unexpected browser"); return nil })
	showProviderPlugin(s, "youtube-music")
	tt := tester(t, s)
	show(s, tt, "/marketplace/plugins")
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	click(t, s, tt, locales.AccountSettingsYouTubeImportTitle())
	click(t, s, tt, locales.AccountSettingsYouTubeBrowser())
	click(t, s, tt, "Chrome")
	browser := s.youtubeLogin.browser
	click(t, s, tt, locales.AccountSettingsYouTubeProfileTitle())
	click(t, s, tt, locales.AccountSettingsYouTubeProfileTitle())
	tt.Type("Profile 2")
	tt.Frame()
	// Exercise the import callback without accessing a desktop browser.
	s.youtubeSignIn("youtube-import", func(context.Context) (app.AccountsStatus, error) {
		return app.AccountsStatus{}, errors.New("fixture import failed")
	})
	waitText(t, s, tt, "fixture import failed")
	if s.youtubeLogin.browser != browser || s.youtubeLogin.profile != "Profile 2" || !tt.HasText(locales.AccountSettingsYouTubeImportButton()) {
		t.Fatalf("import retry lost the selection: %q", tt.Texts())
	}
}

func TestYouTubePhoneSignIn(t *testing.T) {
	asDevice(t, "android", 360, 720)
	s := browserShell(t, testBrowsers, func(context.Context) error { t.Error("unexpected desktop login"); return nil })
	showProviderPlugin(s, "youtube-music")
	tt := testerOf(t, s, 360, 720)
	show(s, tt, "/marketplace/plugins")
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	if !tt.HasText(locales.AccountSettingsYouTubeWindow()) || tt.HasText(locales.AccountSettingsYouTubeImportTitle()) || tt.HasText(locales.AccountSettingsYouTubeMore()) || s.youtubeLogin.checkedBrowsers {
		t.Fatalf("unexpected phone sign-in: %q", tt.Texts())
	}
}
