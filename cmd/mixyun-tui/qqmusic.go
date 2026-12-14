package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
)

const qqSourceName = "qqmusic"

var qqSearchSongs = qqmusic.New().Search
var qqSuggestSongs = qqmusic.New().Suggest

// qqGetLyrics asks QQ Music for the lyrics of a song, by its MID; tests
// change it.
var qqGetLyrics = qqmusic.New().Lyrics

type qqSearchResponse struct {
	Tracks   []control.Track `json:"tracks"`
	Mode     string          `json:"mode"`
	OK       bool            `json:"ok"`
	Error    string          `json:"error,omitempty"`
	Source   string          `json:"source"`
	Playable bool            `json:"playable"`
	Songs    []qqmusic.Song  `json:"songs"`
}

// The standalone search also honors the desktop source preference.
func qqEnabled() error {
	dirs, err := paths.Resolve()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dirs.Data, "settings.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	prefs, err := settings.Decode(data)
	if err != nil {
		return err
	}
	if !prefs.MediaOn(media.SourceQQMusic) {
		return errors.New("source disabled")
	}
	return nil
}

func qqCommand(ctx context.Context, r control.Request, asJSON bool, out, errOut io.Writer) int {
	limit := r.Limit
	if limit == 0 {
		limit = 10
	}
	var songs []qqmusic.Song
	err := qqEnabled()
	if err == nil {
		songs, err = qqSearchSongs(ctx, r.Query, limit)
	}
	res := qqSearchResponse{Source: qqSourceName, Mode: "search", Songs: []qqmusic.Song{}, Tracks: []control.Track{}}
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
		res.Playable = true
		res.Songs = append(res.Songs, songs...)
		for _, song := range songs {
			if qqmusic.ValidMID(song.MID) {
				res.Tracks = append(res.Tracks, control.Track{ID: media.ID(media.SourceQQMusic, song.MID), Source: media.SourceQQMusic, Title: song.Title, Artist: strings.Join(song.Singers, ", "), Duration: int(song.DurationMS)})
			}
		}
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
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\n", song.Title, strings.Join(song.Singers, ", "), song.Album, song.URL, media.ID(media.SourceQQMusic, song.MID))
		}
	}
	if !res.OK {
		return 1
	}
	return 0
}
