package qqmusic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// suggestURL is the public completion gateway, which needs no signature and
// answers with the songs whose titles start like the key.
const suggestURL = "https://c.y.qq.com/splcloud/fcgi-bin/smartbox_new.fcg"

// Suggest returns the songs QQ Music completes query to, at most limit of
// them, in QQ Music's order and without repeats. A blank query finds nothing.
func (c *Client) Suggest(ctx context.Context, query string, limit int) ([]Song, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	limit = clampLimit(limit)
	u := suggestURL + "?" + url.Values{"key": {query}, "format": {"json"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("qqmusic: building the suggest request: %w", err)
	}
	req.Header.Set("User-Agent", "Mixyun/0.9.2")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("qqmusic: asking QQ Music: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("qqmusic: reading the suggest answer: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qqmusic: QQ Music answered HTTP %d", resp.StatusCode)
	}
	songs, err := parseSuggest(data)
	if err != nil {
		return nil, err
	}
	if len(songs) > limit {
		songs = songs[:limit]
	}
	return songs, nil
}

// suggestAnswer is the completion gateway's envelope: its own code, then the
// song items.
type suggestAnswer struct {
	Code *int `json:"code"`
	Data struct {
		Song struct {
			ItemList []suggestItem `json:"itemlist"`
		} `json:"song"`
	} `json:"data"`
}

// suggestItem is one completed song. Its singer is written as a string by the
// gateway, but an array of names is taken too.
type suggestItem struct {
	MID    string        `json:"mid"`
	Name   string        `json:"name"`
	Singer suggestSinger `json:"singer"`
}

// suggestSinger reads the singer field as a name, a list of names or a list
// of named records.
type suggestSinger []string

func (s *suggestSinger) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	*s = nil
	if text == "" || text == "null" {
		return nil
	}
	if strings.HasPrefix(text, `"`) {
		var name string
		if err := json.Unmarshal(data, &name); err != nil {
			return nil
		}
		if name = strings.TrimSpace(name); name != "" {
			*s = []string{name}
		}
		return nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	for _, item := range raw {
		var name string
		if err := json.Unmarshal(item, &name); err == nil {
			if name = strings.TrimSpace(name); name != "" {
				*s = append(*s, name)
			}
			continue
		}
		var named struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(item, &named); err == nil {
			if name = strings.TrimSpace(named.Name); name != "" {
				*s = append(*s, name)
			}
		}
	}
	return nil
}

// suggestRecordSinger is record's singer element, named so a record can be
// built from a completion.
type suggestRecordSinger = struct {
	Name string `json:"name"`
}

// parseSuggest reads the songs out of the completion answer, dropping the
// records too malformed to use and the repeats of a MID.
func parseSuggest(data []byte) ([]Song, error) {
	var a suggestAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("qqmusic: reading the suggest answer: %w", err)
	}
	if a.Code == nil {
		return nil, fmt.Errorf("qqmusic: missing suggest code")
	}
	if *a.Code != 0 {
		return nil, fmt.Errorf("qqmusic: QQ Music answered suggest code %d", *a.Code)
	}
	items := a.Data.Song.ItemList
	songs := make([]Song, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		mid := strings.TrimSpace(item.MID)
		name := strings.TrimSpace(item.Name)
		if !validMID.MatchString(mid) || name == "" || seen[mid] {
			continue
		}
		seen[mid] = true
		r := record{MID: mid, Name: name}
		for _, singer := range item.Singer {
			r.Singers = append(r.Singers, suggestRecordSinger{singer})
		}
		songs = append(songs, songOf(r))
	}
	return songs, nil
}
