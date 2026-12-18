package plugins

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/grafana/sobek"
)

// fetchLimit bounds the body of a response plugins read.
const fetchLimit = 10 << 20

var fetchClient = &http.Client{Timeout: 30 * time.Second}

// fetchHTTPClient returns a client for one fetch with its redirect policy.
// Automatic redirects collect the Set-Cookie headers of every intermediate
// response and drop credentials when leaving the request's origin.
func fetchHTTPClient(redirect string, cookies *[]string) *http.Client {
	c := *fetchClient
	switch redirect {
	case "manual":
		c.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	case "error":
		c.CheckRedirect = func(*http.Request, []*http.Request) error {
			return errors.New("fetch: redirect refused")
		}
	default:
		leftOrigin := false
		c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("fetch: stopped after 10 redirects")
			}
			if req.Response != nil {
				*cookies = append(*cookies, req.Response.Header.Values("Set-Cookie")...)
			}
			if len(via) > 0 {
				// Compare with the initial request, not just the previous hop:
				// net/http copies headers such as Cookie and Authorization from
				// the initial request on every redirect, so credentials must stay
				// stripped once any hop has left the initial origin.
				if !sameOriginURL(via[0].URL, req.URL) {
					leftOrigin = true
				}
				if leftOrigin {
					req.Header.Del("Cookie")
					req.Header.Del("Authorization")
				}
			}
			return nil
		}
	}
	return &c
}

// sameOriginURL tells whether two URLs share scheme, hostname and effective
// port. Redirection to another origin, including a subdomain or an
// https-to-http downgrade, must not carry a plugin's Cookie header.
func sameOriginURL(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	if !strings.EqualFold(a.Scheme, b.Scheme) || !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	return effectivePort(a) == effectivePort(b)
}

func effectivePort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return "443"
	case "http":
		return "80"
	}
	return ""
}

// fetchResult is a response, as fetch reads it beside the loop.
type fetchResult struct {
	status     int
	statusText string
	url        string
	headers    map[string]string
	setCookies []string
	body       []byte
}

// fetch is the web's fetch, for what plugins need of it: a request of a
// method, headers and a text body, whose response gives its status, its
// headers and its body, as text, JSON or bytes.
func (pl *plugin) fetch(call sobek.FunctionCall) sobek.Value {
	pl.requirePermission("network")
	method, body, redirect := http.MethodGet, "", "follow"
	headers := map[string]string{}
	if opts, ok := call.Argument(1).(*sobek.Object); ok {
		if m := opts.Get("method"); m != nil && !sobek.IsUndefined(m) {
			method = strings.ToUpper(m.String())
		}
		if hs, ok := opts.Get("headers").(*sobek.Object); ok {
			for _, k := range hs.Keys() {
				headers[k] = hs.Get(k).String()
			}
		}
		if b := opts.Get("body"); b != nil && !sobek.IsUndefined(b) && !sobek.IsNull(b) {
			body = b.String()
		}
		if r := opts.Get("redirect"); r != nil && !sobek.IsUndefined(r) && !sobek.IsNull(r) {
			redirect = strings.ToLower(strings.TrimSpace(r.String()))
		}
	}
	u, err := url.Parse(call.Argument(0).String())
	if err == nil && u.Scheme != "https" && u.Scheme != "http" {
		err = errors.New("fetch reads http and https addresses only")
	}
	if err == nil && redirect != "follow" && redirect != "manual" && redirect != "error" {
		err = errors.New("fetch: redirect must be follow, manual or error")
	}
	// A fetch belongs to the source callback running on the loop now,
	// including when it starts from a promise continuation after an await.
	// A fetch started outside a source callback stays independent.
	owner := pl.currentSourceCall
	return pl.async(func(ctx context.Context) (any, error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		var entry *cancelEntry
		if owner != nil {
			entry = owner.addCancel(cancel)
		}
		defer func() {
			entry.release()
			if owner != nil {
				pl.loop.post(func() { pl.trimSourceCall(owner) })
			}
		}()
		if err != nil {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var reader io.Reader
		if body != "" {
			reader = strings.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, u.String(), reader)
		if err != nil {
			return nil, err
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		var redirectCookies []string
		client := fetchHTTPClient(redirect, &redirectCookies)
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		data, err := io.ReadAll(io.LimitReader(res.Body, fetchLimit+1))
		if err != nil {
			return nil, err
		}
		if len(data) > fetchLimit {
			return nil, fmt.Errorf("the response is larger than %d MB", fetchLimit>>20)
		}
		setCookies := append([]string(nil), redirectCookies...)
		setCookies = append(setCookies, res.Header.Values("Set-Cookie")...)
		r := fetchResult{status: res.StatusCode, statusText: http.StatusText(res.StatusCode), url: res.Request.URL.String(),
			headers: map[string]string{}, setCookies: setCookies, body: data}
		for k, vs := range res.Header {
			r.headers[strings.ToLower(k)] = strings.Join(vs, ", ")
		}
		return r, nil
	}, func(v any) sobek.Value { return pl.response(v.(fetchResult)) })
}

// response is a fetch's response, as JavaScript sees it.
func (pl *plugin) response(r fetchResult) sobek.Value {
	vm := pl.vm
	settled := func(v sobek.Value, err error) sobek.Value {
		p, resolve, reject := vm.NewPromise()
		if err != nil {
			reject(vm.NewGoError(jsError(err)))
		} else {
			resolve(v)
		}
		return vm.ToValue(p)
	}
	o := vm.NewObject()
	o.Set("ok", r.status >= 200 && r.status < 300)
	o.Set("status", r.status)
	o.Set("statusText", r.statusText)
	o.Set("url", r.url)
	headers := vm.NewObject()
	headers.Set("get", func(name string) sobek.Value {
		if v, ok := r.headers[strings.ToLower(name)]; ok {
			return vm.ToValue(v)
		}
		return sobek.Null()
	})
	headers.Set("getSetCookie", func() sobek.Value {
		items := make([]interface{}, len(r.setCookies))
		for i, c := range r.setCookies {
			items[i] = c
		}
		return vm.NewArray(items...)
	})
	o.Set("headers", headers)
	o.Set("text", func() sobek.Value { return settled(vm.ToValue(string(r.body)), nil) })
	o.Set("json", func() sobek.Value {
		v, err := pl.parse(sobek.Undefined(), vm.ToValue(string(r.body)))
		return settled(v, err)
	})
	o.Set("arrayBuffer", func() sobek.Value { return settled(vm.ToValue(vm.NewArrayBuffer(r.body)), nil) })
	return o
}
