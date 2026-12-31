package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/browser"
)

// fakeBrowsers has a find the browsers found, and sign in with one as
// signIn says, in place of a browser.
func fakeBrowsers(a *App, found []browser.Browser, signIn func(ctx context.Context, b browser.Browser, opts browser.Options) ([]*http.Cookie, error)) {
	a.opts.Browsers = &BrowserSignIn{Find: func() []browser.Browser { return found }, SignIn: signIn}
}

var foundBrowsers = []browser.Browser{
	{ID: "firefox", Name: "Firefox", Engine: browser.Firefox, Path: "firefox"},
	{ID: "zen", Name: "Zen", Engine: browser.Firefox, Path: "zen"},
}

// TestYouTubeSignInBrowsers lists the browsers found, by their names.
func TestYouTubeSignInBrowsers(t *testing.T) {
	a, _ := cookieApp(t, signedIn(true))
	fakeBrowsers(a, foundBrowsers, nil)
	got := (&Accounts{a}).YouTubeSignInBrowsers()
	if want := []YouTubeSignInBrowser{{ID: "firefox", Name: "Firefox"}, {ID: "zen", Name: "Zen"}}; !slices.Equal(got, want) {
		t.Errorf("listed %v, want %v", got, want)
	}
}

func TestOpenYouTubeMusic(t *testing.T) {
	a, requests := cookieApp(t, signedIn(true))
	chrome := browser.Browser{ID: "chrome", Name: "Chrome", Engine: browser.External, Path: "google-chrome"}
	fakeBrowsers(a, []browser.Browser{foundBrowsers[0], chrome}, func(context.Context, browser.Browser, browser.Options) ([]*http.Cookie, error) {
		t.Fatal("ordinary tab started temporary sign-in")
		return nil, nil
	})
	var opened []browser.Browser
	a.opts.Browsers.Open = func(b browser.Browser) error { opened = append(opened, b); return nil }
	s := &Accounts{a}
	if !s.YouTubeSignInBrowsers()[1].External {
		t.Fatal("Chrome should need confirmation")
	}
	for _, id := range []string{"firefox", "edge", "/tmp/browser"} {
		if s.OpenYouTubeMusic(id) == nil {
			t.Errorf("allowed %q", id)
		}
	}
	if _, err := s.YouTubeBrowserLogin(t.Context(), "chrome"); err == nil {
		t.Fatal("temporary sign-in accepted Chrome")
	}
	if err := s.OpenYouTubeMusic("chrome"); err != nil || !slices.Equal(opened, []browser.Browser{chrome}) || requests.Load() != 0 {
		t.Fatalf("opened %v, error %v, requests %d", opened, err, requests.Load())
	}
}

// TestBrowserLogin signs in with the session of the browser's profile, at
// YouTube Music's sign-in, once it holds YouTube's signing cookies, of
// which MixYun keeps those YouTube Music sends: not Google's, those that
// expired, or of another path.
func TestBrowserLogin(t *testing.T) {
	a, _ := cookieApp(t, signedIn(true))
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	profile := []*http.Cookie{
		{Name: "SAPISID", Value: "google", Domain: ".google.com", Path: "/"},
		{Name: "SAPISID", Value: "yt-sapisid", Domain: ".youtube.com", Path: "/", Secure: true, Expires: future},
		{Name: "__Secure-3PAPISID", Value: "yt-3p", Domain: ".youtube.com", Path: "/", Secure: true, HttpOnly: true},
		{Name: "HOSTONLY", Value: "music-only", Domain: "music.youtube.com", Path: "/"},
		{Name: "WWW", Value: "www-only", Domain: "www.youtube.com", Path: "/"},
		{Name: "OLD", Value: "expired", Domain: ".youtube.com", Path: "/", Expires: past},
		{Name: "DEEP", Value: "a path", Domain: ".youtube.com", Path: "/youtubei"},
	}
	var opened browser.Browser
	fakeBrowsers(a, foundBrowsers, func(ctx context.Context, b browser.Browser, opts browser.Options) ([]*http.Cookie, error) {
		opened = b
		if opts.URL != youtubeSignInURL {
			t.Errorf("the browser opened at %q", opts.URL)
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > browserSignInTimeout {
			t.Errorf("the sign-in waits until %v", deadline)
		}
		// Google's session alone isn't YouTube Music's yet.
		if opts.SignedIn(profile[:1]) || !opts.SignedIn(profile) {
			t.Error("the sign-in isn't told by YouTube's signing cookies")
		}
		return profile, nil
	})
	status, err := (&Accounts{a}).YouTubeBrowserLogin(context.Background(), "zen")
	if err != nil {
		t.Fatal(err)
	}
	if opened.ID != "zen" || !status.YouTube.SignedIn || status.YouTube.Account == nil || status.YouTube.Account.Name != "Ada" {
		t.Errorf("signed in with %q as %+v", opened.ID, status.YouTube)
	}
	kept, err := a.youtubeStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"SAPISID=yt-sapisid", "__Secure-3PAPISID=yt-3p", "HOSTONLY=music-only", "SIDCC=changed"}
	if got := cookieNames(kept.cookies); !slices.Equal(got, want) {
		t.Errorf("kept %q, want %q", got, want)
	}
}

// TestBrowserLoginEnds says why a sign-in through a browser ended without
// signing in, in the words of the interface, and signs nothing in.
func TestBrowserLoginEnds(t *testing.T) {
	for _, c := range []struct {
		name, id string
		err      error
		cancel   bool
		want     string
	}{
		{name: "closed", id: "firefox", err: browser.ErrClosed, want: "Firefox closed before you signed in to YouTube Music"},
		{name: "time is up", id: "firefox", err: context.DeadlineExceeded, want: "signing in to YouTube Music took too long; try again"},
		{name: "doesn't open", id: "zen", err: errors.New("exec: no such file"), want: "MixYun couldn't open Zen: exec: no such file"},
		{name: "not found", id: "brave", want: `MixYun no longer finds "brave" on this computer`},
		{name: "cancelled", id: "firefox", cancel: true, want: context.Canceled.Error()},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, requests := cookieApp(t, signedIn(true))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			fakeBrowsers(a, foundBrowsers, func(ctx context.Context, b browser.Browser, opts browser.Options) ([]*http.Cookie, error) {
				if c.cancel {
					cancel()
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return nil, c.err
			})
			_, err := (&Accounts{a}).YouTubeBrowserLogin(ctx, c.id)
			if err == nil || err.Error() != c.want {
				t.Errorf("ended with %v, want %q", err, c.want)
			}
			if a.youtube.SignedIn() || requests.Load() != 0 {
				t.Errorf("signed in: %v, after %d requests", a.youtube.SignedIn(), requests.Load())
			}
		})
	}
}

// TestYouTubeMusicCookies keeps each cookie once, the first of its name.
func TestYouTubeMusicCookies(t *testing.T) {
	got := youtubeMusicCookies([]*http.Cookie{
		{Name: "SID", Value: "a", Domain: ".YouTube.com", Path: "/"},
		{Name: "SID", Value: "b", Domain: "music.youtube.com", Path: "/"},
	}, time.Now())
	if len(got) != 1 || got[0].Value != "a" || !strings.EqualFold(got[0].Domain, ".youtube.com") {
		t.Errorf("kept %+v", got)
	}
}
