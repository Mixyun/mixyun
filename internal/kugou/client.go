// Package kugou reads Kugou (酷狗音乐) through its public web endpoints:
// anonymous keyword search returning each recording's stable file hash, its
// singers, album, artwork and duration, and the legacy mobile song-info
// endpoint that hands an anonymous client the temporary address of a free
// recording's audio.
//
// The signed play gateway is not implemented, the word-timed lyrics are
// encrypted, and paid recordings are reported as restricted rather than
// guessed at.
package kugou

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	// searchURL is Kugou's public web search, no account needed.
	searchURL = "https://songsearch.kugou.com/song_search_v2"

	// maxPerPage is the largest page this package asks for: ten is the only
	// page size the endpoint was observed to serve.
	maxPerPage = 10

	// bodyCap bounds the answer kept in memory.
	bodyCap = 2 << 20

	// artworkSize fills the {size} placeholder of an artwork URL. Any other
	// value, and the bare template, answer 404.
	artworkSize = "480"

	// userAgent is the browser identity the endpoint was observed to serve.
	userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
		"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"
)

// defaultHTTP is the client of a Client built without one.
var defaultHTTP = &http.Client{Timeout: 12 * time.Second}

// Client asks Kugou's public search and song-info endpoints.
type Client struct {
	// HTTP is the client used; nil means the default, with a 12s timeout.
	HTTP *http.Client
	// BaseURL is where the search is asked; tests change it.
	BaseURL string
	// PlayURL is where a recording's audio is asked for; tests change it.
	PlayURL string

	// hosts are extra hosts redirects may go to in tests; production
	// allows only Kugou's own hosts.
	hosts []string
}

// New returns a client of the public search and song-info endpoints.
func New() *Client {
	return &Client{BaseURL: searchURL, PlayURL: playURL}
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

func (c *Client) playURL() string {
	if c.PlayURL != "" {
		return c.PlayURL
	}
	return playURL
}

// get asks the search for one page and returns the body. Kugou's own refusal
// is left to the caller to read: it arrives with HTTP 200 like a result.
func (c *Client) get(ctx context.Context, query string, page, limit int) ([]byte, error) {
	q := url.Values{}
	q.Set("keyword", query)
	q.Set("page", fmt.Sprint(page))
	q.Set("pagesize", fmt.Sprint(limit))
	q.Set("platform", "WebFilter")
	q.Set("userid", "0")
	q.Set("clientver", "2000")
	q.Set("iscorrection", "1")
	q.Set("privilege_filter", "0")
	q.Set("filter", "10")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("kugou: building the request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://www.kugou.com/")
	resp, err := c.doer().Do(req)
	if err != nil {
		return nil, fmt.Errorf("kugou: asking Kugou: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kugou: Kugou answered HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, bodyCap+1))
	if err != nil {
		return nil, fmt.Errorf("kugou: reading the answer: %w", err)
	}
	if len(data) > bodyCap {
		return nil, fmt.Errorf("kugou: Kugou's answer is larger than %d bytes", bodyCap)
	}
	return data, nil
}

// Error is Kugou's own refusal: the HTTP status was 200 and the body carried
// a business code instead. Errors of this kind keep the code and message so
// callers can tell a refusal from a transport failure.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("kugou: refused with code %d: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("kugou: refused with code %d", e.Code)
}

// answer is the envelope of a search: Kugou writes its success flag, code
// and message beside the results. The results are read only after the flag
// says they are there: a refusal carries its own shape (an empty array was
// observed), not a page.
type answer struct {
	Status    *int            `json:"status"`
	ErrorCode flexInt         `json:"error_code"`
	ErrorMsg  string          `json:"error_msg"`
	Data      json.RawMessage `json:"data"`
}

type searchPageBody struct {
	Total int               `json:"total"`
	Lists []json.RawMessage `json:"lists"`
}
