package kugou

// Redirect control for Kugou's public endpoints and temporary audio
// addresses. A redirect may only stay on Kugou's own https hosts; an answer
// can never send the client to another host.

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const redirectLimit = 4

// isKugouHost reports whether host is kugou.com or one of its subdomains.
func isKugouHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "kugou.com" || strings.HasSuffix(host, ".kugou.com")
}

// IsAudioAddress reports whether rawURL is an https Kugou audio address.
func IsAudioAddress(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && validAudioURL(u)
}

// redirectError is why a redirect was refused.
func redirectError(req *http.Request, via []*http.Request, extra []string) error {
	if len(via) >= redirectLimit {
		return errors.New("kugou: too many redirects")
	}
	if req == nil || req.URL == nil {
		return errors.New("kugou: redirect has no URL")
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("kugou: refusing redirect to a non-https address")
	}
	host := strings.ToLower(req.URL.Hostname())
	if isKugouHost(host) {
		return nil
	}
	for _, allowed := range extra {
		if strings.EqualFold(host, allowed) {
			return nil
		}
	}
	return fmt.Errorf("kugou: refusing redirect off Kugou")
}

// RedirectPolicy keeps redirected requests on Kugou's https hosts. The
// stream proxy uses it while fetching a Kugou audio address.
func RedirectPolicy(req *http.Request, via []*http.Request) error {
	return redirectError(req, via, nil)
}

// doer returns a copy of the client's HTTP client whose redirects stay on
// Kugou hosts (or the test hosts this client allows).
func (c *Client) doer() *http.Client {
	base := c.http()
	cp := *base
	cp.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return redirectError(req, via, c.hosts)
	}
	return &cp
}
