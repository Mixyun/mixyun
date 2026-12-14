package control

import (
	"errors"
	"fmt"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Default and maximum page sizes of a playlists or playlist response. The
// maximum keeps one response well under the 64 KiB an IPC message may be.
const (
	defaultPlaylistPage = 50
	maxPlaylistPage     = 100
)

// Playlist is a summary of a local playlist: no tracks cross the connection
// here, only a page of them does, in Response.Tracks.
type Playlist struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	TrackCount  int    `json:"track_count"`
}

// Page says which slice of a list a response holds, so a caller can read on
// without guessing, and stops at HasMore false.
type Page struct {
	Offset  int  `json:"offset"`
	Limit   int  `json:"limit"`
	Total   int  `json:"total"`
	HasMore bool `json:"has_more"`
}

// summarize describes a playlist without its tracks. The ID stays in the
// form the library gave, mx:ID, which Request.Validate accepts.
func summarize(p media.Playlist) Playlist {
	return Playlist{ID: p.ID, Title: p.Title, Description: p.Description, TrackCount: p.TrackCount}
}

// playlistKey turns a local playlist ID into the library's own ID. It accepts
// both mx:ID and the bare ID older callers use, and refuses any other
// source: browsing stays on local playlists, never a service's private
// collection.
func playlistKey(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", errors.New("provide a local playlist ID")
	}
	if source, native, err := media.ParseID(id); err == nil {
		if source != media.SourceLocal {
			return "", errors.New("only local playlists can be read")
		}
		return native, nil
	}
	if strings.Contains(id, ":") {
		return "", errors.New("invalid playlist ID")
	}
	return id, nil
}

// pageBounds clamps an offset past the end to an empty page, and returns the
// half-open range a response holds.
func pageBounds(offset, limit, total int) (start, end int) {
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end = offset + limit
	if end > total {
		end = total
	}
	return offset, end
}

func pageOf(r Request, total int) (int, int, Page) {
	limit := r.Limit
	if limit == 0 {
		limit = defaultPlaylistPage
	}
	start, end := pageBounds(r.Offset, limit, total)
	return start, end, Page{Offset: start, Limit: limit, Total: total, HasMore: end < total}
}

func (svc Service) playlistsPage(r Request) ([]Playlist, Page, error) {
	if svc.Playlists == nil {
		return nil, Page{}, errors.New("playlists are unavailable")
	}
	all := svc.Playlists()
	start, end, page := pageOf(r, len(all))
	out := make([]Playlist, 0, end-start)
	for _, p := range all[start:end] {
		out = append(out, summarize(p))
	}
	return out, page, nil
}

// playlistPage reads one page of a local playlist's tracks, with its summary.
func (svc Service) playlistPage(r Request) (*Playlist, []Track, Page, error) {
	key, err := playlistKey(r.ID)
	if err != nil {
		return nil, nil, Page{}, err
	}
	if svc.Playlist == nil {
		return nil, nil, Page{}, errors.New("playlists are unavailable")
	}
	p, err := svc.Playlist(key)
	if err != nil {
		return nil, nil, Page{}, fmt.Errorf("no such local playlist %q", key)
	}
	start, end, page := pageOf(r, len(p.Tracks))
	out := make([]Track, 0, end-start)
	for _, t := range p.Tracks[start:end] {
		out = append(out, describe(t))
	}
	summary := summarize(p)
	if p.TrackCount != len(p.Tracks) {
		summary.TrackCount = len(p.Tracks)
	}
	return &summary, out, page, nil
}

// browse answers a playlists or playlist request. It only reads the library;
// the player, when one exists, is read for status and never changed.
func (svc Service) browse(r Request) (Response, error) {
	out := Response{Tracks: []Track{}}
	switch r.Command {
	case "playlists":
		playlists, page, err := svc.playlistsPage(r)
		if err != nil {
			return out, err
		}
		out.Playlists = playlists
		out.Page = &page
	case "playlist":
		playlist, tracks, page, err := svc.playlistPage(r)
		if err != nil {
			return out, err
		}
		out.Playlist = playlist
		out.Tracks = tracks
		out.Page = &page
	}
	if svc.Player != nil {
		out.Status = statusOf(svc.Player.State())
	}
	return out, nil
}
