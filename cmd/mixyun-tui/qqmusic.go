package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
)

// qqSourceName is the public QQ Music metadata source. It is deliberately not
// a media.Source: Mixyun has no playback route for QQ Music, so the source
// never reaches control.Request.Validate, the player or the queue.
const qqSourceName = "qqmusic"

// qqSearchSongs is the single wiring point for internal/qqmusic. Only public,
// unauthenticated song metadata is read; Mixyun never plays QQ Music.
var qqSearchSongs = qqmusic.New().Search
var qqSuggestSongs = qqmusic.New().Suggest

type qqSearchResponse struct {
	Mode     string         `json:"mode"`
	OK       bool           `json:"ok"`
	Error    string         `json:"error,omitempty"`
	Source   string         `json:"source"`
	Playable bool           `json:"playable"`
	Songs    []qqmusic.Song `json:"songs"`
}

// validateQQSearch accepts only the metadata lookup form. A query is required,
// and the limit is optional; the parser already rejects explicit limits below 1.
func validateQQSearch(r control.Request) error {
	if r.ID != "" {
		return errors.New("qqmusic search does not accept --id")
	}
	if strings.TrimSpace(r.Query) == "" {
		return errors.New("provide a search query")
	}
	if r.Limit < 0 || r.Limit > 100 {
		return errors.New("search limit must be 1 to 100")
	}
	return nil
}

// qqCommand runs the public metadata lookup without resolving a data directory
// or contacting a running player.
func qqCommand(ctx context.Context, r control.Request, asJSON bool, out, errOut io.Writer) int {
	limit := r.Limit
	if limit == 0 {
		limit = 10
	}
	songs, err := qqSearchSongs(ctx, r.Query, limit)
	res := qqSearchResponse{Source: qqSourceName, Mode: "search", Songs: []qqmusic.Song{}}
	if errors.Is(err, qqmusic.ErrRefused) {
		res.Mode = "suggestions"
		songs, err = qqSuggestSongs(ctx, r.Query, limit)
		if err != nil {
			err = fmt.Errorf("%w; suggestions: %w", qqmusic.ErrRefused, err)
		} else if len(songs) == 0 {
			err = qqmusic.ErrRefused
		}
	}
	if err == nil {
		res.OK = true
		res.Songs = append(res.Songs, songs...)
	} else {
		res.Error = err.Error()
	}
	if asJSON {
		if err := json.NewEncoder(out).Encode(res); err != nil {
			return 1
		}
	} else if err != nil {
		fmt.Fprintln(errOut, "mixyun:", err)
	} else {
		if res.Mode == "suggestions" {
			fmt.Fprintln(errOut, "QQ Music search returned 2001. Showing song suggestions.")
		}
		for _, song := range res.Songs {
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", song.Title, strings.Join(song.Singers, ", "), song.Album, song.URL)
		}
	}
	if !res.OK {
		return 1
	}
	return 0
}
