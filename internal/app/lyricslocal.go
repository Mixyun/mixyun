package app

import (
	"context"
	"slices"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// maxLRC bounds the bytes of a .lrc file that is read.
const maxLRC = lyricssources.MaxLRC

// Lyrics returns the lyrics of a track. The candidate the listener picked
// for the track (pickedLyrics) comes first. Then those a file of this
// computer holds (localLyrics), then those of the .lrc beside a NAS track
// (nasLyrics): synced, they are final; plain, they give way only to
// synced lyrics of the sources, and stay when the sources have none or
// can't be reached. Other tracks' come from the sources of lyrics that
// are on (onlineLyrics).
func (c *Catalog) Lyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
	if l, ok, err := c.pickedLyrics(ctx, track); ok {
		return l, err
	}
	local, ok := c.localLyrics(track)
	if !ok {
		local, ok = c.nasLyrics(ctx, track)
	}
	if !ok {
		return c.onlineLyrics(ctx, track)
	}
	if local.Synced {
		return local, nil
	}
	if l, err := c.onlineLyrics(ctx, track); err == nil && l.Synced {
		return l, nil
	}
	return local, nil
}

// localLyrics delegates to internal/core/lyricssources.LocalLyrics.
func (c *Catalog) localLyrics(track media.Track) (lyrics.Lyrics, bool) {
	info := track.Source.Info()
	if !info.NativeLyrics || info.Playback != media.LocalFile || c.a.localFiles == nil {
		return lyrics.Lyrics{}, false
	}
	return lyricssources.LocalLyrics(c.lyricsFiles(track.ID))
}

// lyricsFiles returns the paths of the files of a local track whose
// lyrics are read: the one that plays it first, then its song's other
// copies.
func (c *Catalog) lyricsFiles(id string) []string {
	x := c.a.localFiles
	var paths []string
	if p, ok := x.FileOf(id); ok {
		paths = append(paths, p)
	}
	if s, ok := x.Song(id); ok {
		for _, cp := range s.Copies {
			if !slices.Contains(paths, cp.Path) {
				paths = append(paths, cp.Path)
			}
		}
	}
	return paths
}
