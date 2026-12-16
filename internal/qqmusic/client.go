// Package qqmusic reads QQ Music (QQ 音乐) through the public musicu gateway:
// unauthenticated song search, with the songs' own MIDs, album artwork and
// public song pages.
package qqmusic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const searchURL = "https://u.y.qq.com/cgi-bin/musicu.fcg"

// Larger requests can return an empty page even for popular songs.
const maxPerPage = 50

var ErrRefused = errors.New("qqmusic: search refused (code 2001)")

// defaultHTTP is the client of a Client built without one.
var defaultHTTP = &http.Client{Timeout: 15 * time.Second}

// Client asks QQ Music.
type Client struct {
	// HTTP is the client used, with a timeout set to it; nil means the
	// default.
	HTTP *http.Client
	// BaseURL is where the gateway is asked; tests change it.
	BaseURL string
	// QRBaseURL is where the QR login endpoints are asked; tests change
	// it. Empty means QQ's ptlogin2 host.
	QRBaseURL string

	sessionMu sync.RWMutex
	session   Session
}

// New returns a client of the public gateway.
func New() *Client {
	return &Client{BaseURL: searchURL}
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return defaultHTTP
}

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	return searchURL
}

// post asks the gateway for body as the client's session and returns the
// response's raw bytes.
func (c *Client) post(ctx context.Context, body any) ([]byte, error) {
	return c.postAs(ctx, c.Session(), body)
}

// postAs asks the gateway for body as s and returns the response's raw
// bytes.
func (c *Client) postAs(ctx context.Context, s Session, body any) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("qqmusic: encoding the request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL(), bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("qqmusic: building the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mixyun/0.9.1")
	req.Header.Set("Accept", "application/json")
	if cookie := s.cookieHeader(); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("qqmusic: asking QQ Music: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("qqmusic: reading the answer: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qqmusic: QQ Music answered HTTP %d", resp.StatusCode)
	}
	return data, nil
}
