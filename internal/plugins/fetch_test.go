package plugins

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestFetchRedirectsKeepSetCookie(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.SetCookie(w, &http.Cookie{Name: "a", Value: "1", Path: "/"})
			http.Redirect(w, r, "/end", http.StatusFound)
		case "/end":
			http.SetCookie(w, &http.Cookie{Name: "b", Value: "2", Path: "/"})
			fmt.Fprint(w, r.Header.Get("Cookie"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	h := newTestHost(t)
	h.install("redirect", manifest("redirect", "network"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  const res = await fetch(%q, { headers: { Cookie: "sid=abc" } });
  api.ui.toast(res.status + "|" + res.headers.getSetCookie().join(";") + "|" + (await res.text()));
}`, srv.URL+"/start")})
	h.enable("redirect")
	h.wait("the redirected response", func() bool {
		return h.ui.said("200|a=1; Path=/;b=2; Path=/|sid=abc")
	})
}

func TestFetchRedirectManualReturnsRedirectResponse(t *testing.T) {
	var ended atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.SetCookie(w, &http.Cookie{Name: "a", Value: "1", Path: "/"})
			http.Redirect(w, r, "/end", http.StatusMovedPermanently)
		case "/end":
			ended.Store(true)
			fmt.Fprint(w, "followed")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	h := newTestHost(t)
	h.install("manual", manifest("manual", "network"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  const res = await fetch(%q, { redirect: "manual", headers: { Cookie: "sid=abc" } });
  api.ui.toast(res.status + "|" + res.headers.getSetCookie().join(";") + "|" + res.url);
}`, srv.URL+"/start")})
	h.enable("manual")
	h.wait("the manual response", func() bool {
		return h.ui.said("301|a=1; Path=/|" + srv.URL + "/start")
	})
	if ended.Load() {
		t.Fatal("manual redirect followed the Location")
	}
}

func TestFetchRedirectRefusesWhenRedirectError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	defer srv.Close()
	h := newTestHost(t)
	h.install("redirect-error", manifest("redirect-error", "network"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  try {
    await fetch(%q, { redirect: "error" });
    api.ui.toast("followed");
  } catch (e) {
    api.ui.toast("refused: " + e.message);
  }
}`, srv.URL+"/start")})
	h.enable("redirect-error")
	h.wait("the redirect refusal", func() bool { return h.ui.said("refused:") && h.ui.said("redirect refused") })
}

func TestFetchRedirectStripsCookieAcrossOrigin(t *testing.T) {
	var cookieSeen atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			_, port, err := net.SplitHostPort(r.Host)
			if err != nil {
				http.Error(w, "bad host", http.StatusBadRequest)
				return
			}
			http.Redirect(w, r, "http://localhost:"+port+"/end", http.StatusFound)
		case "/end":
			cookieSeen.Store(r.Header.Get("Cookie"))
			fmt.Fprint(w, r.Header.Get("Cookie"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	h := newTestHost(t)
	h.install("redirect-host", manifest("redirect-host", "network"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  const res = await fetch(%q, { headers: { Cookie: "sid=abc" } });
  api.ui.toast("body=[" + (await res.text()) + "]");
}`, srv.URL+"/start")})
	h.enable("redirect-host")
	h.wait("the cross-host response", func() bool { return h.ui.said("body=[]") })
	if got, _ := cookieSeen.Load().(string); got != "" {
		t.Fatalf("Cookie forwarded across origins: %q", got)
	}
}

func TestSameOriginURL(t *testing.T) {
	cases := []struct {
		a, b string
		same bool
	}{
		{"https://example.com/a", "https://example.com/b", true},
		{"https://example.com", "https://example.com:443/b", true},
		{"https://example.com", "https://sub.example.com", false},
		{"https://example.com", "http://example.com", false},
		{"https://example.com", "https://example.com:8443", false},
		{"https://example.com", "https://example.org", false},
	}
	for _, tc := range cases {
		a, err := url.Parse(tc.a)
		if err != nil {
			t.Fatal(err)
		}
		b, err := url.Parse(tc.b)
		if err != nil {
			t.Fatal(err)
		}
		if got := sameOriginURL(a, b); got != tc.same {
			t.Errorf("sameOriginURL(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.same)
		}
	}
	// CheckRedirect drops headers when the origin changes.
	var cookies []string
	client := fetchHTTPClient("follow", &cookies)
	prev, _ := url.Parse("https://example.com/start")
	next, _ := url.Parse("https://sub.example.com/end")
	req := &http.Request{URL: next, Header: http.Header{"Cookie": {"sid=abc"}, "Authorization": {"Bearer x"}}}
	if err := client.CheckRedirect(req, []*http.Request{{URL: prev}}); err != nil {
		t.Fatal(err)
	}
	if req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
		t.Fatalf("credentials kept on cross-origin redirect: %v", req.Header)
	}
}
