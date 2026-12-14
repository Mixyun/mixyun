package qqmusic

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Song is a song QQ Music knows, from a search.
type Song struct {
	MID        string   `json:"mid"`
	Title      string   `json:"title"`
	Singers    []string `json:"singers"`
	Album      string   `json:"album,omitempty"`
	AlbumMID   string   `json:"album_mid,omitempty"`
	Artwork    string   `json:"artwork,omitempty"`
	URL        string   `json:"url"`
	DurationMS int64    `json:"duration_ms,omitempty"`
}

var validMID = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// ValidMID reports whether mid is a QQ Music song MID.
func ValidMID(mid string) bool { return len(mid) == 14 && validMID.MatchString(mid) }

// Search returns the songs QQ Music finds for query, at most limit of them,
// in QQ Music's order and without repeats. A blank query finds nothing. It
// returns ErrRefused when QQ Music withholds the answer.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Song, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	limit = clampLimit(limit)
	data, err := c.post(ctx, searchRequest(query, limit))
	if err != nil {
		return nil, err
	}
	songs, err := parseSearch(data)
	if err != nil {
		return nil, err
	}
	if len(songs) > limit {
		songs = songs[:limit]
	}
	return songs, nil
}

// clampLimit keeps a search's page to what the gateway takes.
func clampLimit(limit int) int {
	return min(max(limit, 1), maxPerPage)
}

type request struct {
	Comm comm `json:"comm"`
	Req  req  `json:"req"`
}

// comm names this client to QQ Music: the mobile web player, not signed in.
type comm struct {
	CT  string `json:"ct"`
	CV  string `json:"cv"`
	Uin string `json:"uin"`
}

type req struct {
	Module string `json:"module"`
	Method string `json:"method"`
	Param  param  `json:"param"`
}

type param struct {
	Query      string `json:"query"`
	NumPerPage int    `json:"num_per_page"`
	PageNum    int    `json:"page_num"`
	SearchType int    `json:"search_type"`
}

// searchRequest asks for the first page of songs only.
func searchRequest(query string, limit int) request {
	var r request
	r.Comm = comm{CT: "11", CV: "1003006", Uin: "0"}
	r.Req.Module = "music.search.SearchCgiService"
	r.Req.Method = "DoSearchForQQMusicMobile"
	r.Req.Param = param{Query: query, NumPerPage: limit, PageNum: 1, SearchType: 0}
	return r
}

// answer is the gateway's envelope: its own code, then the module's code and
// data.
type answer struct {
	Code *int `json:"code"`
	Req  struct {
		Code *int `json:"code"`
		Data struct {
			Body *struct {
				Songs []json.RawMessage `json:"item_song"`
			} `json:"body"`
		} `json:"data"`
	} `json:"req"`
}

// record is one song of the answer. Its album and singers are missing for
// some songs; those fields are then left empty.
type record struct {
	MID     string `json:"mid"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Album   album  `json:"album"`
	Singers []struct {
		Name string `json:"name"`
	} `json:"singer"`
	Interval flexInt `json:"interval"`
}

type album struct {
	MID  string `json:"mid"`
	Name string `json:"name"`
}

// parseSearch reads the songs out of the gateway's answer, dropping the
// records too malformed to use and the repeats of a MID.
func parseSearch(data []byte) ([]Song, error) {
	var a answer
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("qqmusic: reading the answer: %w", err)
	}
	if a.Code == nil {
		return nil, fmt.Errorf("qqmusic: missing response code")
	}
	if *a.Code != 0 {
		return nil, fmt.Errorf("qqmusic: QQ Music answered code %d", *a.Code)
	}
	if a.Req.Code == nil {
		return nil, fmt.Errorf("qqmusic: missing search code")
	}
	if *a.Req.Code == 2001 {
		return nil, ErrRefused
	}
	if *a.Req.Code != 0 {
		return nil, fmt.Errorf("qqmusic: QQ Music answered search code %d", *a.Req.Code)
	}
	if a.Req.Data.Body == nil {
		return nil, fmt.Errorf("qqmusic: missing search body")
	}
	songs := make([]Song, 0, len(a.Req.Data.Body.Songs))
	seen := make(map[string]bool, len(a.Req.Data.Body.Songs))
	for _, raw := range a.Req.Data.Body.Songs {
		var r record
		if err := json.Unmarshal(raw, &r); err != nil || r.MID == "" {
			continue
		}
		r.MID = strings.TrimSpace(r.MID)
		r.Name = strings.TrimSpace(r.Name)
		r.Title = strings.TrimSpace(r.Title)
		if !validMID.MatchString(r.MID) || (r.Name == "" && r.Title == "") || seen[r.MID] {
			continue
		}
		seen[r.MID] = true
		songs = append(songs, songOf(r))
	}
	return songs, nil
}

func songOf(r record) Song {
	s := Song{
		MID:        r.MID,
		Title:      r.Name,
		Album:      r.Album.Name,
		AlbumMID:   r.Album.MID,
		URL:        "https://y.qq.com/n/ryqq/songDetail/" + r.MID,
		DurationMS: int64(max(0, r.Interval)) * 1000,
		Singers:    []string{},
	}
	if s.Title == "" {
		s.Title = r.Title
	}
	for _, singer := range r.Singers {
		if name := strings.TrimSpace(singer.Name); name != "" {
			s.Singers = append(s.Singers, name)
		}
	}
	if validMID.MatchString(s.AlbumMID) {
		s.Artwork = "https://y.qq.com/music/photo_new/T002R300x300M000" + s.AlbumMID + ".jpg"
	}
	return s
}

// flexInt is an integer that QQ Music writes as a number or as a string, and
// that reads as 0 when it is neither.
type flexInt int

func (n *flexInt) UnmarshalJSON(data []byte) error {
	text := strings.Trim(string(data), `"`)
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
