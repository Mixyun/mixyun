package main

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

// The host owns the form and its drafts. No browser session is read until
// the user explicitly starts a sign-in or confirms an import.
type youtubeLoginForm struct {
	page, problem, waiting         string
	browsers                       []app.YouTubeSignInBrowser
	imports                        []app.YouTubeBrowser
	browser, profile, pasted       string
	checkedBrowsers, customProfile bool
	cancel                         context.CancelFunc
}

func (s *shell) youtubeFormOpen() bool {
	return s.providerForm == settings.SourceYouTubeMusic || s.providerForm == "youtube-music"
}

func (s *shell) youtubeLoginPage(page string) {
	f := &s.youtubeLogin
	f.page, f.problem, f.pasted = page, "", ""
	s.refreshDialogs()
}

func (s *shell) youtubeLoginButton(key, label string, primary bool) ui.Element {
	return s.dialogButton(key, label, primary).Style(style.AlignSelf(style.Stretch), style.Justify(style.Center))
}

func (s *shell) youtubeLoginNote(text string) {
	ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted))
}

func (s *shell) youtubeLoginBody() {
	f := &s.youtubeLogin
	if s.signingIn != "" {
		switch s.signingIn {
		case "youtube-browser":
			ui.Text(locales.YoutubeBrowserWaiting(f.waiting))
			s.youtubeLoginNote(locales.YoutubeBrowserHint())
		case "youtube-import":
			ui.Text(locales.AccountSettingsYouTubeImporting())
		case "youtube":
			ui.Text(locales.AccountSettingsWaitingWindow())
		default:
			ui.Text(locales.AccountSettingsYouTubeSigningIn())
		}
		if f.cancel != nil {
			s.dialogButton("youtube-cancel", locales.LibraryCancel(), false).OnClick(f.cancel)
		}
		return
	}
	if f.problem != "" {
		s.alert(locales.AccountSettingsYouTubeDidntSignIn(), f.problem, nil)
	}
	window := func(primary bool) {
		s.youtubeLoginButton("youtube-window", locales.AccountSettingsYouTubeWindow(), primary).OnClick(func() {
			s.youtubeSignIn("youtube", s.svc.Accounts.YouTubeLogin)
		})
	}
	if onPhone {
		s.youtubeLoginNote(locales.AccountSettingsYouTubeSession())
		window(true)
		return
	}
	// The same dialog can switch from account management to sign-in on logout.
	if !f.checkedBrowsers {
		f.browsers = s.svc.Accounts.YouTubeSignInBrowsers()
		f.checkedBrowsers = true
	}
	switch f.page {
	case "import":
		s.youtubeImportForm()
	case "more":
		if len(f.browsers) > 0 {
			window(false)
		}
		s.youtubeLoginButton("youtube-cookie-form", locales.AccountSettingsYouTubePasteTitle(), false).OnClick(func() { s.youtubeLoginPage("paste") })
	case "paste":
		s.youtubePasteForm()
	default:
		if len(f.browsers) == 0 {
			s.youtubeLoginNote(locales.YoutubeBrowserNone())
			window(true)
		} else {
			s.youtubeLoginNote(locales.YoutubeBrowserAbout())
			for _, b := range f.browsers {
				s.youtubeLoginButton("youtube-"+b.ID, locales.YoutubeBrowserSignInWith(b.Name), false).OnClick(func() {
					if b.External {
						s.youtubeChooseImport(b.Name)
						return
					}
					f.waiting = b.Name
					s.pushNote(notice(locales.YoutubeBrowserSignInNotice(b.Name)))
					s.youtubeSignIn("youtube-browser", func(ctx context.Context) (app.AccountsStatus, error) {
						return s.svc.Accounts.YouTubeBrowserLogin(ctx, b.ID)
					})
				})
			}
		}
		s.youtubeLoginButton("youtube-import-form", locales.AccountSettingsYouTubeImportTitle(), false).OnClick(func() {
			s.youtubeChooseImport("")
		})
		s.link("youtube-more", locales.AccountSettingsYouTubeMore()).OnClick(func() { s.youtubeLoginPage("more") })
	}
}

func (s *shell) youtubeChooseImport(name string) {
	f := &s.youtubeLogin
	if f.imports == nil {
		f.imports = s.svc.Accounts.YouTubeBrowsers()
	}
	f.browser, f.profile, f.customProfile = name, "", false
	s.youtubeLoginPage("import")
}

func (s *shell) youtubeImportForm() {
	f := &s.youtubeLogin
	names := make([]string, len(f.imports))
	for i, b := range f.imports {
		names[i] = b.Name
	}
	selected := f.browser
	if selected == "" {
		selected = locales.YoutubeBrowserChoose()
	}
	browser := ui.NewSignal(selected)
	s.selectOf(browser, names).Label(locales.AccountSettingsYouTubeBrowser()).Style(style.Width(style.Fill)).OnChange(func() {
		f.browser, f.profile, f.customProfile, f.problem = browser.Peek(), "", false, ""
		s.refreshDialogs()
	})
	i := slices.Index(names, f.browser)
	if i < 0 {
		return
	}
	b := f.imports[i]
	if runtime.GOOS == "windows" && b.ID == "chrome" {
		s.youtubeLoginNote(locales.YoutubeBrowserChromeWindows())
	}
	if slices.ContainsFunc(f.browsers, func(found app.YouTubeSignInBrowser) bool { return found.ID == b.ID && found.External }) {
		s.youtubeLoginButton("youtube-open", locales.YoutubeBrowserOpen(b.Name), false).OnClick(func() {
			if err := s.svc.Accounts.OpenYouTubeMusic(b.ID); err != nil {
				f.problem = locales.YoutubeBrowserOpenFailed(b.Name)
			} else {
				f.problem = ""
			}
			s.refreshDialogs()
		})
	}
	s.youtubeLoginNote(locales.AccountSettingsYouTubeImportDesc())
	if f.customProfile {
		profile := ui.NewSignal(f.profile)
		s.youtubeLoginNote(locales.AccountSettingsYouTubeProfileDesc())
		keyboard(ui.TextInput(profile), fieldCode).Key("youtube-profile").Label(locales.AccountSettingsYouTubeProfileTitle()).Placeholder(locales.AccountSettingsYouTubeProfilePlaceholder()).OnChange(func() {
			f.profile = profile.Peek()
		})
	} else if b.ID != "safari" {
		s.link("youtube-custom-profile", locales.AccountSettingsYouTubeProfileTitle()).OnClick(func() {
			f.customProfile = true
			s.refreshDialogs()
		})
	}
	s.youtubeLoginNote(locales.AccountSettingsYouTubeImportHint())
	s.youtubeLoginButton("youtube-import", locales.AccountSettingsYouTubeImportButton(), true).OnClick(func() {
		profile := f.profile
		s.youtubeSignIn("youtube-import", func(ctx context.Context) (app.AccountsStatus, error) {
			return s.svc.Accounts.YouTubeImportCookies(ctx, b.ID, profile)
		})
	})
}

func (s *shell) youtubePasteForm() {
	f := &s.youtubeLogin
	s.youtubeLoginNote(locales.AccountSettingsYouTubePasteDesc())
	pasted := ui.NewSignal(f.pasted)
	keyboard(ui.TextArea(pasted), fieldCode).Key("youtube-cookies").Placeholder("SAPISID=…; SID=…").Style(style.Height(88)).Label(locales.AccountSettingsYouTubeCookieLabel()).OnChange(func() {
		f.pasted = pasted.Peek()
	}).OnScroll(s.scrollsInside)
	s.youtubeLoginNote(locales.AccountSettingsYouTubePasteHint())
	s.youtubeLoginButton("youtube-paste", locales.AccountSettingsYouTubePasteButton(), true).Disabled(func() bool {
		return strings.TrimSpace(pasted.Get()) == ""
	}).OnClick(func() {
		text := pasted.Peek()
		pasted.Set("")
		f.pasted = ""
		s.youtubeSignIn("youtube-paste", func(ctx context.Context) (app.AccountsStatus, error) {
			return s.svc.Accounts.YouTubePasteCookies(ctx, text)
		})
	})
}

// All four paths finish in the same place. Keep the form on errors and
// let the user retry without losing their browser or profile selection.
func (s *shell) youtubeSignIn(kind string, do func(context.Context) (app.AccountsStatus, error)) {
	if s.signingIn != "" {
		return
	}
	// The browser and embedded window enforce their own sign-in deadlines.
	var ctx context.Context
	var cancel context.CancelFunc
	if kind == "youtube-import" || kind == "youtube-paste" {
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Minute)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	s.signingIn, s.youtubePick = kind, false
	s.youtubeLogin.cancel, s.youtubeLogin.problem = cancel, ""
	s.refreshDialogs()
	go func() {
		defer cancel()
		status, err := do(ctx)
		canceled := errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled)
		s.update(func() {
			if s.signingIn == kind {
				s.signingIn = ""
			}
			s.youtubeLogin.cancel = nil
			if err != nil {
				if !canceled {
					if s.youtubeFormOpen() {
						s.youtubeLogin.problem = err.Error()
					} else {
						s.pushNote(noticeOf(err))
					}
				}
				return
			}
			s.youtubePick = true
			s.invalidateAccountViews()
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: status}
			if s.youtubeFormOpen() {
				s.closeProviderAccount()
			}
			s.pushNote(notice(locales.AccountSettingsYouTubeSignedIn()))
		})
	}()
}
