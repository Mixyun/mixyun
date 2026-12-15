package kugou

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Song is one recording Kugou knows, from a search. Hash is the identity:
// the same song at another bitrate carries a different hash, while the same
// title by another singer or in another album is another recording.
type Song struct {
	// Hash is the 32-hex file hash, upper-cased: the stable identity of this
	// recording.
	Hash string `json:"hash"`
	// MixID and AudioID are Kugou's numeric identifiers, kept as strings
	// because Kugou writes them as either a number or a string.
	MixID   string   `json:"mix_id,omitempty"`
	AudioID string   `json:"audio_id,omitempty"`
	Title   string   `json:"title"`
	Singers []string `json:"singers"`
	Album   string   `json:"album,omitempty"`
	AlbumID string   `json:"album_id,omitempty"`
	// DurationMS is the recording's length in milliseconds.
	DurationMS int64 `json:"duration_ms,omitempty"`
	// Artwork is a 480-pixel cover URL, empty when Kugou gave none.
	Artwork string `json:"artwork,omitempty"`
	// Privilege is Kugou's rights flag as returned. It is not a promise that
	// the recording plays: restricted and unrestricted songs were observed
	// with the same flag.
	Privilege int `json:"privilege,omitempty"`
}

// Page is one page of a search: its songs in Kugou's order, the page and
// size that were asked for, and the number of recordings Kugou says the query
// has, so a caller can walk the pages without guessing.
type Page struct {
	Songs    []Song
	Page     int
	PageSize int
	Total    int
}

// Search returns the songs Kugou finds for query, at most limit of them, in
// Kugou's order and without repeats of a hash. A blank query finds nothing.
// Kugou's own refusal is an *Error. It is the first page of SearchPage.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Song, error) {
	p, err := c.SearchPage(ctx, query, 1, limit)
	return p.Songs, err
}

// SearchPage returns one page of the songs Kugou finds for query. Pages are
// one-based and clamped to at least 1; limit is clamped to what the endpoint
// was observed to serve. A page past the end is an empty page, not an error:
// Kugou answered page 999 of a 480-result query with total=0 and no lists, so
// walkers should stop on an empty page rather than trust Total there. A blank
// query asks nothing. Repeats of a hash within the page are dropped, but
// hashes are not carried across pages: a caller walking pages must do that
// itself (Kugou's order is stable for an unchanged query).
func (c *Client) SearchPage(ctx context.Context, query string, page, limit int) (Page, error) {
	query = strings.TrimSpace(query)
	page = max(page, 1)
	limit = clampLimit(limit)
	if query == "" {
		return Page{Page: page, PageSize: limit}, nil
	}
	data, err := c.get(ctx, query, page, limit)
	if err != nil {
		return Page{}, err
	}
	return parseSearch(data, page, limit)
}

// clampLimit keeps a search's page to what the endpoint was observed to take.
func clampLimit(limit int) int {
	return min(max(limit, 1), maxPerPage)
}

// record is one song of the answer. Its identifiers are written as a number
// or as a string depending on the field and the answer, so they are read
// flexibly.
type record struct {
	SongName   string     `json:"SongName"`
	SingerName string     `json:"SingerName"`
	Singers    []singer   `json:"Singers"`
	AlbumName  string     `json:"AlbumName"`
	AlbumID    flexString `json:"AlbumID"`
	FileHash   string     `json:"FileHash"`
	MixSongID  flexString `json:"MixSongID"`
	AudioID    flexString `json:"Audioid"`
	Duration   flexInt    `json:"Duration"`
	Image      string     `json:"Image"`
	Privilege  flexInt    `json:"Privilege"`
}

type singer struct {
	Name string `json:"name"`
}

// parseSearch reads one page out of the answer, dropping the records too
// malformed to identify and the repeats of a hash.
func parseSearch(data []byte, page, limit int) (Page, error) {
	var a answer
	if err := json.Unmarshal(data, &a); err != nil {
		return Page{}, fmt.Errorf("kugou: reading the answer: %w", err)
	}
	if a.Status == nil {
		return Page{}, fmt.Errorf("kugou: missing response status")
	}
	if *a.Status != 1 {
		return Page{}, &Error{Code: int(a.ErrorCode), Message: a.ErrorMsg}
	}
	if len(a.Data) == 0 || string(a.Data) == "null" {
		return Page{}, fmt.Errorf("kugou: missing search body")
	}
	var body searchPageBody
	if err := json.Unmarshal(a.Data, &body); err != nil {
		return Page{}, fmt.Errorf("kugou: reading the search page: %w", err)
	}
	songs := make([]Song, 0, min(limit, len(body.Lists)))
	seen := make(map[string]bool, len(body.Lists))
	for _, raw := range body.Lists {
		var r record
		if err := json.Unmarshal(raw, &r); err != nil {
			continue
		}
		s := songOf(r)
		if s.Hash == "" || s.Title == "" || seen[s.Hash] {
			continue
		}
		seen[s.Hash] = true
		songs = append(songs, s)
		if len(songs) == limit {
			break
		}
	}
	return Page{Songs: songs, Page: page, PageSize: limit, Total: body.Total}, nil
}

func songOf(r record) Song {
	s := Song{
		Hash:       normalizeHash(r.FileHash),
		MixID:      r.MixSongID.text(),
		AudioID:    r.AudioID.text(),
		Title:      strings.TrimSpace(r.SongName),
		Album:      strings.TrimSpace(r.AlbumName),
		AlbumID:    r.AlbumID.text(),
		DurationMS: int64(max(0, int(r.Duration))) * 1000,
		Artwork:    artworkURL(r.Image),
		Privilege:  int(r.Privilege),
		Singers:    singersOf(r),
	}
	return s
}

// singersOf prefers the structured singers and falls back to the joined
// "SingerName", which separates names with a wide comma.
func singersOf(r record) []string {
	names := make([]string, 0, len(r.Singers)+1)
	seen := make(map[string]bool, len(r.Singers)+1)
	for _, s := range r.Singers {
		name := strings.TrimSpace(s.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if len(names) == 0 {
		return splitSingers(r.SingerName)
	}
	return names
}

// splitSingers splits a joined singer name, which separates names with a wide
// comma, dropping blanks and repeats.
func splitSingers(joined string) []string {
	names := make([]string, 0, 2)
	seen := make(map[string]bool, 2)
	for _, name := range strings.Split(joined, "、") {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// artworkURL fills Kugou's size placeholder and asks for the secure scheme;
// the bare template is a 404.
func artworkURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	raw = strings.ReplaceAll(raw, "{size}", artworkSize)
	return strings.Replace(raw, "http://", "https://", 1)
}

// normalizeHash returns the 32-hex file hash upper-cased, or "" when text is
// not one. A lowercase hash names the same recording.
func normalizeHash(text string) string {
	text = strings.TrimSpace(text)
	if len(text) != 32 {
		return ""
	}
	for _, c := range text {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return ""
		}
	}
	return strings.ToUpper(text)
}

// flexString is an identifier Kugou writes as a string or as a number.
type flexString string

func (s *flexString) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "null" {
		*s = ""
		return nil
	}
	text = strings.Trim(text, `"`)
	*s = flexString(strings.TrimSpace(text))
	return nil
}

func (s flexString) text() string { return string(s) }

// flexInt is an integer Kugou writes as a number or as a string, and that
// reads as 0 when it is neither.
type flexInt int

func (n *flexInt) UnmarshalJSON(data []byte) error {
	text := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if text == "" || text == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.Atoi(text)
	if err != nil {
		*n = 0
		return nil
	}
	*n = flexInt(v)
	return nil
}
