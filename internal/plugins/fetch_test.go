package plugins

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestFetchRedirectStripsCredentialsOnLaterHops(t *testing.T) {
	cases := []struct {
		name      string
		start     string
		locations []string
	}{
		{
			name:      "two-hop downgrade",
			start:     "https://a.example/1",
			locations: []string{"http://a.example/2", "http://a.example/3"},
		},
		{
			name:      "two-hop subdomain",
			start:     "https://a.example/1",
			locations: []string{"https://sub.a.example/2", "https://sub.a.example/3"},
		},
		{
			name:      "rebound to initial origin",
			start:     "https://a.example/1",
			locations: []string{"https://b.example/2", "https://a.example/3"},
		},
		{
			name:      "same-origin chain keeps credentials",
			start:     "https://a.example/1",
			locations: []string{"https://a.example/2", "https://a.example/3"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cookies []string
			client := fetchHTTPClient("follow", &cookies)
			type seenRequest struct {
				url, cookie, auth string
			}
			var seen []seenRequest
			hop := 0
			client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				seen = append(seen, seenRequest{
					url:    req.URL.String(),
					cookie: req.Header.Get("Cookie"),
					auth:   req.Header.Get("Authorization"),
				})
				header := make(http.Header)
				status := http.StatusOK
				if hop < len(tc.locations) {
					header.Set("Location", tc.locations[hop])
					header.Add("Set-Cookie", fmt.Sprintf("hop%d=1; Path=/", hop))
					status = http.StatusFound
				}
				hop++
				return &http.Response{
					StatusCode: status,
					Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
					Header:     header,
					Body:       io.NopCloser(strings.NewReader("")),
					Request:    req,
					ProtoMajor: 1,
					ProtoMinor: 1,
				}, nil
			})
			req, err := http.NewRequest(http.MethodGet, tc.start, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Cookie", "sid=abc")
			req.Header.Set("Authorization", "Bearer secret")
			res, err := client.Do(req)
			if err != nil {
				t.Fatalf("client.Do: %v", err)
			}
			res.Body.Close()
			if len(seen) != len(tc.locations)+1 {
				t.Fatalf("made %d requests, want %d: %+v", len(seen), len(tc.locations)+1, seen)
			}
			if seen[0].cookie != "sid=abc" || seen[0].auth != "Bearer secret" {
				t.Fatalf("initial request lost credentials: %+v", seen[0])
			}
			sameOrigin := tc.name == "same-origin chain keeps credentials"
			for i, got := range seen[1:] {
				wantCookie, wantAuth := "", ""
				if sameOrigin {
					wantCookie, wantAuth = "sid=abc", "Bearer secret"
				}
				if got.cookie != wantCookie || got.auth != wantAuth {
					t.Fatalf("request %d to %s carried Cookie=%q Authorization=%q, want Cookie=%q Authorization=%q", i+1, got.url, got.cookie, got.auth, wantCookie, wantAuth)
				}
			}
			if len(cookies) != len(tc.locations) {
				t.Fatalf("collected %d redirect Set-Cookie headers, want %d", len(cookies), len(tc.locations))
			}
		})
	}
}
