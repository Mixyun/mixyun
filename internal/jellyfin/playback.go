package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/stream"
)

// validID tells whether id names an item alone: Jellyfin's IDs are hex or
// GUIDs, so anything that could climb out of a path is refused.
// ValidID reports whether id is a Jellyfin item or library ID safe to use
// in an API path and query.
func ValidID(id string) bool { return validID(id) }

func validID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, r := range id {
		switch {
		case 'a' <= r && r <= 'z', 'A' <= r && r <= 'Z', '0' <= r && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// Lookup reads one song of a library, by its ID: its metadata, and the
// server that owns it. A song of another server, or one the library does
// not hold, is an error.
func (c *Client) Lookup(ctx context.Context, libraryID, itemID string) (Item, error) {
	if !validID(libraryID) || !validID(itemID) {
		return Item{}, ErrBadItemID
	}
	params := url.Values{
		"Ids":              {itemID},
		"ParentId":         {libraryID},
		"IncludeItemTypes": {"Audio"},
		"Recursive":        {"true"},
		"Limit":            {"1"},
		"Fields":           {"Album,AlbumId,AlbumArtist,Artists,RunTimeTicks,IndexNumber,ParentIndexNumber,Genres,ProductionYear,Container"},
	}
	var r struct {
		Items []Item `json:"Items"`
	}
	if err := c.call(ctx, "/Items", params, &r); err != nil {
		return Item{}, err
	}
	if len(r.Items) == 0 || r.Items[0].ID != itemID {
		return Item{}, ErrNotFound
	}
	item := r.Items[0]
	if err := c.checkServer(ctx, item.ServerID); err != nil {
		return Item{}, err
	}
	return item, nil
}

// LookupMany reads songs of one library by a bounded group of IDs in one
// request, with the library as ParentId and the audio filter. It returns the
// items by ID; IDs not in the library are absent from the map, and the
// caller keeps its own order and any duplicate occurrences.
func (c *Client) LookupMany(ctx context.Context, libraryID string, itemIDs []string) (map[string]Item, error) {
	if !validID(libraryID) {
		return nil, ErrBadItemID
	}
	if len(itemIDs) == 0 {
		return map[string]Item{}, nil
	}
	if len(itemIDs) > maxLimit {
		return nil, fmt.Errorf("jellyfin: too many item IDs (%d)", len(itemIDs))
	}
	ids := make([]string, 0, len(itemIDs))
	for _, id := range itemIDs {
		if !validID(id) {
			return nil, ErrBadItemID
		}
		ids = append(ids, id)
	}
	params := url.Values{
		"Ids":              {strings.Join(ids, ",")},
		"ParentId":         {libraryID},
		"IncludeItemTypes": {"Audio"},
		"Recursive":        {"true"},
		"Limit":            {strconv.Itoa(len(ids))},
		"Fields":           {"Album,AlbumId,AlbumArtist,Artists,RunTimeTicks,IndexNumber,ParentIndexNumber,Genres,ProductionYear,Container"},
	}
	var r struct {
		Items []Item `json:"Items"`
	}
	if err := c.call(ctx, "/Items", params, &r); err != nil {
		return nil, err
	}
	out := make(map[string]Item, len(r.Items))
	for _, item := range r.Items {
		if !validID(item.ID) {
			continue
		}
		if err := c.checkServer(ctx, item.ServerID); err != nil {
			return nil, err
		}
		out[item.ID] = item
	}
	return out, nil
}

// checkServer refuses an item whose ServerId is another server's, so that
// an ID carried over from one Jellyfin server never plays from another's
// account. An item without a ServerId is left to the caller, which reads
// it through this client anyway.
func (c *Client) checkServer(ctx context.Context, itemServer string) error {
	if itemServer == "" {
		return nil
	}
	c.mu.Lock()
	known := c.serverID
	c.mu.Unlock()
	if known == "" {
		info, err := c.ServerInfo(ctx)
		if err != nil {
			return err
		}
		known = info.ID
	}
	if known != "" && itemServer != known {
		return ErrForeignItem
	}
	return nil
}

// Stream plays a song's own file, as the server keeps it, a range at a
// time: a read reaches only the bytes it reads, and a seek asks for those
// bytes alone. The token travels in the header of every range request.
type Stream struct {
	ranges      *stream.Ranges
	contentType string

	mu          sync.Mutex
	cancel      context.CancelFunc
	interrupted func() bool
}

// Read reads the song's bytes from where the reader is.
func (s *Stream) Read(p []byte) (int, error) { return s.ranges.Read(p) }

// Seek moves where Read reads; the song's length is its end.
func (s *Stream) Seek(offset int64, whence int) (int64, error) {
	return s.ranges.Seek(offset, whence)
}

// Close stops the stream.
func (s *Stream) Close() error { return s.ranges.Close() }

// Wake stops a read waiting for bytes when the caller interrupted it, as a
// seek does, so the deck can ask for the bytes it seeks to at once.
func (s *Stream) Wake() {
	s.mu.Lock()
	cancel, interrupted := s.cancel, s.interrupted
	s.mu.Unlock()
	if cancel != nil && interrupted != nil && interrupted() {
		cancel()
	}
}

// ContentType is the file's media type, as the server named it.
func (s *Stream) ContentType() string { return s.contentType }

// Open plays item's own file from the server, with range requests, and
// returns once the first bytes came. item is normally one Lookup read: an
// item another server owns is refused before any request.
func (c *Client) Open(ctx context.Context, item Item) (*Stream, error) {
	return c.OpenWithInterrupt(ctx, item, nil)
}

// OpenWithInterrupt is Open, whose reads stop waiting for bytes when
// interrupted returns true, as the engine's seeks ask.
func (c *Client) OpenWithInterrupt(ctx context.Context, item Item, interrupted func() bool) (*Stream, error) {
	if !validID(item.ID) {
		return nil, ErrBadItemID
	}
	if err := c.checkServer(ctx, item.ServerID); err != nil {
		return nil, err
	}
	c.mu.Lock()
	base, token, origin := c.base, c.token, c.origin
	c.mu.Unlock()
	if base == nil {
		return nil, ErrSignedOut
	}
	hc := c.httpClient(origin)
	s := &Stream{interrupted: interrupted}
	readBlock := func(parent context.Context, offset, length int64) ([]byte, int64, error) {
		if interrupted != nil && interrupted() {
			return nil, 0, stream.ErrInterrupted
		}
		readCtx, cancel := context.WithCancel(parent)
		s.mu.Lock()
		s.cancel = cancel
		s.mu.Unlock()
		defer cancel()
		u := *base
		u.Path = strings.TrimRight(base.Path, "/") + "/Audio/" + item.ID + "/stream"
		u.RawQuery = url.Values{"static": {"true"}}.Encode()
		req, err := http.NewRequestWithContext(readCtx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, 0, errors.New("jellyfin: bad server address")
		}
		if token != "" {
			req.Header.Set("X-Emby-Token", token)
		}
		req.Header.Set("Accept", "*/*")
		req.Header.Set("Accept-Encoding", "identity")
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-"+strconv.FormatInt(offset+length-1, 10))
		resp, err := hc.Do(req)
		if err != nil {
			if parent.Err() != nil {
				return nil, 0, parent.Err()
			}
			if interrupted != nil && interrupted() {
				return nil, 0, stream.ErrInterrupted
			}
			if origin == "" {
				return nil, 0, err
			}
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return nil, 0, fmt.Errorf("Jellyfin doesn't answer: %w", err)
		}
		defer resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return nil, 0, ErrUnauthorized
		case http.StatusForbidden:
			return nil, 0, ErrForbidden
		case http.StatusNotFound:
			return nil, 0, ErrNotFound
		case http.StatusRequestedRangeNotSatisfiable:
			return nil, 0, io.EOF
		case http.StatusPartialContent:
		case http.StatusOK:
			// The server sent the whole file instead of the range: it
			// cannot seek, and playing it would read the song from its
			// start at every read.
			return nil, 0, ErrNoRange
		default:
			return nil, 0, fmt.Errorf("Jellyfin answered HTTP %d", resp.StatusCode)
		}
		var start, end, size int64
		header := resp.Header.Get("Content-Range")
		if _, err := fmt.Sscanf(header, "bytes %d-%d/%d", &start, &end, &size); err != nil ||
			start != offset || end < start || end >= size || end-start+1 > length ||
			header != fmt.Sprintf("bytes %d-%d/%d", start, end, size) {
			return nil, 0, ErrNoRange
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, end-start+2))
		if err != nil {
			if parent.Err() != nil {
				return nil, 0, parent.Err()
			}
			if interrupted != nil && interrupted() {
				return nil, 0, stream.ErrInterrupted
			}
			return nil, 0, fmt.Errorf("Jellyfin's answer broke off: %w", err)
		}
		if int64(len(data)) != end-start+1 {
			return nil, 0, errors.New("Jellyfin sent fewer bytes than it named")
		}
		if s.contentType == "" {
			s.contentType = resp.Header.Get("Content-Type")
		}
		return data, size, nil
	}
	ranges, err := stream.OpenRangeReader(ctx, readBlock)
	if err != nil {
		return nil, err
	}
	s.ranges = ranges
	return s, nil
}

// ErrNoRange is returned when the server answers a range request with the
// whole file: it can play from the start alone, not seek.
var ErrNoRange = errors.New("jellyfin: the server ignores range requests")
