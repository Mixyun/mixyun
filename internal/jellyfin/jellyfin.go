// Package jellyfin reads a music library from a Jellyfin server, read-only:
// the server's name and version, its music libraries, and a page of its
// songs for a search. It plays nothing and changes nothing on the server.
//
// The token travels in the X-Emby-Token header of every request, never in
// the address, and calls stay on the server's own origin: a redirect to
// another origin is refused before the request, and its token, leaves.
package jellyfin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ErrSignedOut is returned while no server is set.
var ErrSignedOut = errors.New("not connected to Jellyfin")

// ErrUnauthorized is returned when the server refuses the token.
var ErrUnauthorized = errors.New("jellyfin: the server refused the token")

// ErrForbidden is returned when the token is accepted but lacks permission
// for the item or playlist asked for.
var ErrForbidden = errors.New("jellyfin: permission denied")

// ErrNoUser is returned by CurrentUser for a token that belongs to no user,
// such as a Dashboard API key.
var ErrNoUser = errors.New("jellyfin: the token belongs to no user")

// ErrEmptyQuery is returned by Search for a search of nothing.
var ErrEmptyQuery = errors.New("jellyfin: empty search")

// ErrNotFound is returned when the server has no such item.
var ErrNotFound = errors.New("jellyfin: no such item")

// ErrForeignItem is returned for an item that another server owns, so that
// an ID of one server never plays from the account of another.
var ErrForeignItem = errors.New("jellyfin: the item belongs to another server")

// ErrBadItemID is returned for an item ID that could name a path.
var ErrBadItemID = errors.New("jellyfin: malformed item id")

// maxBody bounds one answer: a library's page, not a whole library.
const maxBody = 8 << 20

// Client asks one Jellyfin server, with one token, read-only.
type Client struct {
	HTTP *http.Client

	mu       sync.Mutex
	base     *url.URL
	token    string
	origin   string // scheme://host of base, for redirects
	serverID string // the server's own Id, once read
}

// New returns a client of no server.
func New() *Client { return &Client{HTTP: &http.Client{Timeout: 20 * time.Second}} }

// SetLogin sets the server's address and the user's API token; an empty
// address signs out. The address may carry a path, as Jellyfin does when it
// is served under /jellyfin; it may not carry credentials, a query or a
// fragment.
func (c *Client) SetLogin(server, token string) error {
	server = strings.TrimSpace(server)
	token = strings.TrimSpace(token)
	c.mu.Lock()
	defer c.mu.Unlock()
	if server == "" {
		c.base, c.token, c.origin, c.serverID = nil, "", "", ""
		return nil
	}
	addr := server
	if !strings.Contains(addr, "://") {
		addr = "https://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("this isn't the address of a Jellyfin server: write it as https://media.example.com")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	c.base = u
	c.token = token
	c.origin = u.Scheme + "://" + u.Host
	c.serverID = ""
	return nil
}

// Login returns the server's address, "" while signed out, and whether a
// token is set.
func (c *Client) Login() (server string, signedIn bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.base == nil {
		return "", false
	}
	return c.base.String(), c.token != ""
}

// httpClient copies the client's HTTP client, if any, with redirects
// checked: the token may follow a redirect only within the origin captured
// when the request started, never an origin a later login changed to.
func (c *Client) httpClient(origin string) *http.Client {
	var hc http.Client
	if c.HTTP != nil {
		hc = *c.HTTP
	} else {
		hc.Timeout = 20 * time.Second
	}
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return errors.New("jellyfin: stopped after 3 redirects")
		}
		if strings.ToLower(req.URL.Scheme)+"://"+strings.ToLower(req.URL.Host) != origin {
			return errors.New("jellyfin: redirected off the server's origin")
		}
		return nil
	}
	return &hc
}

// call reads one method of the API and decodes its answer into out. It
// sends the token in a header alone; its errors never quote the address or
// the token.
func (c *Client) call(ctx context.Context, path string, params url.Values, out any) error {
	c.mu.Lock()
	base, token, origin := c.base, c.token, c.origin
	c.mu.Unlock()
	if base == nil {
		return ErrSignedOut
	}
	u := *base
	u.Path = strings.TrimRight(base.Path, "/") + path
	if params != nil {
		u.RawQuery = params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return errors.New("jellyfin: bad server address")
	}
	if token != "" {
		req.Header.Set("X-Emby-Token", token)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient(origin).Do(req)
	if err != nil {
		if origin == "" {
			return err
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("Jellyfin doesn't answer: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusOK:
	default:
		return &statusError{code: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return fmt.Errorf("Jellyfin's answer broke off: %w", err)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return errors.New("this isn't Jellyfin's JSON")
	}
	return nil
}

// statusError is an HTTP status the client doesn't map to a named error.
type statusError struct{ code int }

func (e *statusError) Error() string {
	return fmt.Sprintf("Jellyfin answered HTTP %d", e.code)
}

// User is the Jellyfin user a token belongs to.
type User struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

// CurrentUser confirms the token's user identity by GET /Users/Me. A token
// that belongs to no user, such as a Dashboard API key, returns ErrNoUser;
// the caller keeps the connection for library search and playback alone.
func (c *Client) CurrentUser(ctx context.Context) (User, error) {
	var out User
	if err := c.call(ctx, "/Users/Me", nil, &out); err != nil {
		var se *statusError
		if errors.As(err, &se) && se.code == http.StatusBadRequest {
			return User{}, ErrNoUser
		}
		return User{}, err
	}
	if !validID(out.ID) {
		return User{}, ErrNoUser
	}
	return out, nil
}

// ServerInfo is what a server says of itself, without signing in.
type ServerInfo struct {
	Name    string `json:"ServerName"`
	Version string `json:"Version"`
	ID      string `json:"Id"`
}

// ServerInfo reads the server's public information.
func (c *Client) ServerInfo(ctx context.Context) (ServerInfo, error) {
	var out ServerInfo
	err := c.call(ctx, "/System/Info/Public", nil, &out)
	if err != nil {
		return ServerInfo{}, err
	}
	if out.Name == "" && out.ID == "" {
		return ServerInfo{}, errors.New("this isn't a Jellyfin server")
	}
	if out.ID != "" {
		c.mu.Lock()
		// The server the login belongs to is the first one it answered:
		// a later answer naming another server is a changed server, and
		// items of that other server stay foreign.
		if c.serverID == "" {
			c.serverID = out.ID
		}
		c.mu.Unlock()
	}
	return out, nil
}

// Ping checks that the server takes the token.
func (c *Client) Ping(ctx context.Context) error {
	return c.call(ctx, "/System/Info", nil, nil)
}

// Library is one library of the server.
type Library struct {
	ID             string `json:"Id"`
	Name           string `json:"Name"`
	CollectionType string `json:"CollectionType"`
}

// MusicLibraries returns the server's music libraries alone.
func (c *Client) MusicLibraries(ctx context.Context) ([]Library, error) {
	var r struct {
		Items []Library `json:"Items"`
	}
	if err := c.call(ctx, "/Library/MediaFolders", nil, &r); err != nil {
		return nil, err
	}
	out := []Library{}
	for _, l := range r.Items {
		if l.CollectionType == "music" {
			out = append(out, l)
		}
	}
	return out, nil
}

// Item is a song as a search lists it.
type Item struct {
	Genres      []string `json:"Genres"`
	ID          string   `json:"Id"`
	Name        string   `json:"Name"`
	Album       string   `json:"Album"`
	AlbumID     string   `json:"AlbumId"`
	AlbumArtist string   `json:"AlbumArtist"`
	Artists     []string `json:"Artists"`
	Ticks       int64    `json:"RunTimeTicks"`
	Track       int      `json:"IndexNumber"`
	Disc        int      `json:"ParentIndexNumber"`
	Year        int      `json:"ProductionYear"`
	ServerID    string   `json:"ServerId"`
	Container   string   `json:"Container"`
}

// DurationMs is the song's length in milliseconds.
func (i Item) DurationMs() int64 { return i.Ticks / 10_000 }

// Page is one page of search results.
type Page struct {
	Items []Item
	Total int
	Start int
	Limit int
}

// maxLimit is the largest page Search asks for: a page to show, not the
// library.
const maxLimit = 200

// defaultLimit is the page's size when limit is 0.
const defaultLimit = 50

// Search asks the server for songs whose name, album or artist matches
// query, limit at a time from offset. It returns the page and the total
// number of matches, so that a caller can page through them.
func (c *Client) Search(ctx context.Context, query string, limit, offset int) (Page, error) {
	return c.search(ctx, "", query, limit, offset)
}

// SearchLibrary asks the server for songs of one music library alone, so
// that a selected library's search never returns another library's songs.
func (c *Client) SearchLibrary(ctx context.Context, libraryID, query string, limit, offset int) (Page, error) {
	if !validID(libraryID) {
		return Page{}, ErrBadItemID
	}
	return c.search(ctx, libraryID, query, limit, offset)
}

func (c *Client) search(ctx context.Context, libraryID, query string, limit, offset int) (Page, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Page{}, ErrEmptyQuery
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		offset = 0
	}
	params := url.Values{
		"searchTerm":       {query},
		"IncludeItemTypes": {"Audio"},
		"Recursive":        {"true"},
		"Limit":            {fmt.Sprint(limit)},
		"StartIndex":       {fmt.Sprint(offset)},
		"Fields":           {"Album,AlbumId,AlbumArtist,Artists,RunTimeTicks,IndexNumber,ParentIndexNumber,Genres,ProductionYear"},
	}
	if libraryID != "" {
		params.Set("ParentId", libraryID)
	}
	var r struct {
		Items            []Item `json:"Items"`
		TotalRecordCount int    `json:"TotalRecordCount"`
		StartIndex       int    `json:"StartIndex"`
	}
	if err := c.call(ctx, "/Items", params, &r); err != nil {
		return Page{}, err
	}
	if r.Items == nil {
		r.Items = []Item{}
	}
	for _, item := range r.Items {
		if err := c.checkServer(ctx, item.ServerID); err != nil {
			return Page{}, err
		}
	}
	return Page{Items: r.Items, Total: r.TotalRecordCount, Start: offset, Limit: limit}, nil
}

// Playlist is one playlist in a user's Jellyfin library.
type Playlist struct {
	ID         string `json:"Id"`
	Name       string `json:"Name"`
	Overview   string `json:"Overview,omitempty"`
	ChildCount int    `json:"ChildCount,omitempty"`
	OwnerID    string `json:"OwnerUserId,omitempty"`
	OpenAccess bool   `json:"OpenAccess,omitempty"`
	ServerID   string `json:"ServerId,omitempty"`
}

// PlaylistPage is one page of a user's playlists.
type PlaylistPage struct {
	Items []Playlist
	Total int
	Start int
	Limit int
}

// UserPlaylists lists the playlists of userID, a page at a time. The user ID
// is sent with the request, so a token serving several users never lists
// another user's playlists.
func (c *Client) UserPlaylists(ctx context.Context, userID string, limit, offset int) (PlaylistPage, error) {
	if !validID(userID) {
		return PlaylistPage{}, ErrBadItemID
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		offset = 0
	}
	params := url.Values{
		"IncludeItemTypes": {"Playlist"},
		"Recursive":        {"true"},
		"userId":           {userID},
		"StartIndex":       {fmt.Sprint(offset)},
		"Limit":            {fmt.Sprint(limit)},
		"Fields":           {"ChildCount,Overview"},
	}
	var r struct {
		Items            []Playlist `json:"Items"`
		TotalRecordCount int        `json:"TotalRecordCount"`
		StartIndex       int        `json:"StartIndex"`
	}
	if err := c.call(ctx, "/Items", params, &r); err != nil {
		return PlaylistPage{}, err
	}
	if r.Items == nil {
		r.Items = []Playlist{}
	}
	for _, p := range r.Items {
		if p.ServerID != "" {
			if err := c.checkServer(ctx, p.ServerID); err != nil {
				return PlaylistPage{}, err
			}
		}
	}
	return PlaylistPage{Items: r.Items, Total: r.TotalRecordCount, Start: offset, Limit: limit}, nil
}

// PlaylistInfo reads one playlist's name and ownership. The server checks
// whether the signed-in user may open it.
func (c *Client) PlaylistInfo(ctx context.Context, playlistID string) (Playlist, error) {
	if !validID(playlistID) {
		return Playlist{}, ErrBadItemID
	}
	var out Playlist
	if err := c.call(ctx, "/Playlists/"+url.PathEscape(playlistID), nil, &out); err != nil {
		return Playlist{}, err
	}
	if out.ID == "" {
		out.ID = playlistID
	}
	if out.ServerID != "" {
		if err := c.checkServer(ctx, out.ServerID); err != nil {
			return Playlist{}, err
		}
	}
	return out, nil
}

// PlaylistItems reads one page of a playlist's tracks for userID. The server
// enforces whether userID owns the playlist, has a share for it, or it is
// open; a refusal is ErrForbidden and a missing playlist ErrNotFound.
func (c *Client) PlaylistItems(ctx context.Context, playlistID, userID string, limit, offset int) (Page, error) {
	if !validID(playlistID) || !validID(userID) {
		return Page{}, ErrBadItemID
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		offset = 0
	}
	params := url.Values{
		"userId":     {userID},
		"StartIndex": {fmt.Sprint(offset)},
		"Limit":      {fmt.Sprint(limit)},
		"Fields":     {"Album,AlbumId,AlbumArtist,Artists,RunTimeTicks,IndexNumber,ParentIndexNumber,Genres,ProductionYear,Container"},
	}
	var r struct {
		Items            []Item `json:"Items"`
		TotalRecordCount int    `json:"TotalRecordCount"`
		StartIndex       int    `json:"StartIndex"`
	}
	if err := c.call(ctx, "/Playlists/"+url.PathEscape(playlistID)+"/Items", params, &r); err != nil {
		return Page{}, err
	}
	if r.Items == nil {
		r.Items = []Item{}
	}
	for _, item := range r.Items {
		if err := c.checkServer(ctx, item.ServerID); err != nil {
			return Page{}, err
		}
	}
	return Page{Items: r.Items, Total: r.TotalRecordCount, Start: offset, Limit: limit}, nil
}
