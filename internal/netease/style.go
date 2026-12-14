package netease

import (
	"context"
	"errors"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Style is a node in NetEase's genre directory. Names can also be playlist
// categories, so playback uses the numeric tag ID at every depth.
type Style struct {
	ID       int64   `json:"tagId"`
	Name     string  `json:"tagName"`
	Children []Style `json:"childrenTags"`
}

func (s Style) Tag() string { return "style:" + strconv.FormatInt(s.ID, 10) }

var ErrNoStyles = errors.New("netease: empty genre directory")

func (c *Client) Styles(ctx context.Context) ([]Style, error) {
	var result struct {
		Data []Style `json:"data"`
	}
	if err := c.call(ctx, "/tag/list/get", nil, &result); err != nil {
		return nil, err
	}
	styles := validStyles(result.Data)
	if len(styles) == 0 {
		return nil, ErrNoStyles
	}
	return styles, nil
}

func validStyles(styles []Style) []Style {
	seen := make(map[int64]bool)
	out := styles[:0]
	for _, style := range styles {
		style.Name = strings.TrimSpace(style.Name)
		if style.ID <= 0 || style.Name == "" || seen[style.ID] {
			continue
		}
		seen[style.ID] = true
		style.Children = validStyles(style.Children)
		out = append(out, style)
	}
	return out
}

func (c *Client) roamStyle(ctx context.Context, native string) ([]media.Track, error) {
	id, err := strconv.ParseInt(native, 10, 64)
	if err != nil || id <= 0 {
		return nil, errors.New("netease: invalid style ID")
	}
	// Ask for the total first. Always mixing in the first page makes
	// the same popular songs recur across independent starts.
	first, err := c.stylePage(ctx, id, 0, 1)
	if err != nil || len(first.Songs) == 0 {
		return nil, err
	}
	const size = 200
	cursor := rand.IntN(max(1, first.Page.Total-size+1))
	page, err := c.stylePage(ctx, id, cursor, size)
	if err != nil {
		return nil, err
	}
	var ids []int64
	seen := make(map[int64]bool)
	for _, song := range page.Songs {
		if song.ID > 0 && !seen[song.ID] {
			seen[song.ID] = true
			ids = append(ids, song.ID)
		}
	}
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	tracks, err := c.songDetails(ctx, ids, true)
	return tracks[:min(len(tracks), 100)], err
}

type stylePage struct {
	Songs []struct {
		ID int64 `json:"id"`
	} `json:"songs"`
	Page struct {
		Total int `json:"total"`
	} `json:"page"`
}

func (c *Client) stylePage(ctx context.Context, id int64, cursor, size int) (stylePage, error) {
	var result struct {
		Data stylePage `json:"data"`
	}
	params := map[string]any{"tagId": id, "cursor": cursor, "size": size, "sort": 0}
	err := c.call(ctx, "/style-tag/home/song", params, &result)
	return result.Data, err
}
