package qqmusic

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// searchLimit is how many songs a media search asks QQ Music for.
const searchLimit = 30

var (
	// ErrUnavailable is returned when QQ Music has no audio of a song.
	ErrUnavailable = errors.New("qqmusic: no playable audio available")
	// ErrRestricted is returned for a song only paying listeners may play.
	ErrRestricted = errors.New("QQ Music: playback restricted for anonymous listeners")
	// ErrPreview is returned when QQ Music offers only a preview of a song.
	ErrPreview = errors.New("qqmusic: only a preview is available")
)

// client is the gateway the media adapter asks; tests replace it.
var client = New()

// Search returns the songs QQ Music finds for query. When QQ Music refuses the
// search, it returns the songs its completion suggests instead, and also
// ErrRefused when there are none. A blank query finds nothing.
func Search(ctx context.Context, query string) (media.SearchResults, error) {
	out := media.SearchResults{Tracks: []media.Track{}}
	query = strings.TrimSpace(query)
	if query == "" {
		return out, nil
	}
	songs, err := client.Search(ctx, query, searchLimit)
	if errors.Is(err, ErrRefused) {
		songs, err = client.Suggest(ctx, query, searchLimit)
		if err != nil {
			return out, fmt.Errorf("%w; suggestions: %w", ErrRefused, err)
		}
		if len(songs) == 0 {
			return out, ErrRefused
		}
	}
	if err != nil {
		return out, err
	}
	for _, song := range songs {
		if track, ok := trackOf(song); ok {
			out.Tracks = append(out.Tracks, track)
		}
	}
	return out, nil
}

// Lookup checks access before a terminal command changes the queue.
func Lookup(ctx context.Context, id string) (media.Track, error) {
	if !ValidMID(id) {
		return media.Track{}, media.ErrBadID
	}
	p, err := client.Playback(ctx, id)
	if err != nil {
		return media.Track{}, err
	}
	if _, err := playableURL(p); err != nil {
		return media.Track{}, err
	}
	track, ok := trackOf(p.Song)
	if !ok {
		return media.Track{}, ErrUnavailable
	}
	return track, nil
}

// Resolve returns the address of a song's full audio, or why QQ Music offers
// none. The address is signed and expires; callers must not keep it.
func Resolve(ctx context.Context, mid string) (string, error) {
	if !ValidMID(mid) {
		return "", fmt.Errorf("qqmusic: %q is not a song MID", mid)
	}
	p, err := client.Playback(ctx, mid)
	if err != nil {
		return "", err
	}
	return playableURL(p)
}

func playableURL(p Playback) (string, error) {
	if p.URL == "" {
		switch {
		case p.Paid && p.Code == 104003:
			return "", fmt.Errorf("%w (code %d)", ErrRestricted, p.Code)
		case p.Code != 0:
			return "", fmt.Errorf("%w (code %d)", ErrUnavailable, p.Code)
		default:
			return "", ErrUnavailable
		}
	}
	if p.Preview || previewName(p.URL) {
		return "", fmt.Errorf("%w (code %d)", ErrPreview, p.Code)
	}
	return p.URL, nil
}

// trackOf maps a song to the catalog's track. It reports false for a song
// without a usable MID or title.
func trackOf(song Song) (media.Track, bool) {
	if !ValidMID(song.MID) || strings.TrimSpace(song.Title) == "" {
		return media.Track{}, false
	}
	track := media.Track{
		ID:         media.ID(media.SourceQQMusic, song.MID),
		Source:     media.SourceQQMusic,
		Title:      song.Title,
		Artists:    make([]media.Ref, 0, len(song.Singers)),
		DurationMs: int(max(0, song.DurationMS)),
		Artwork:    artwork(song.Artwork),
		// The song's public page, never a signed audio address.
		URL: song.URL,
	}
	for _, name := range song.Singers {
		if name = strings.TrimSpace(name); name != "" {
			track.Artists = append(track.Artists, media.Ref{Name: name})
		}
	}
	if song.Album != "" {
		track.Album = &media.Ref{Name: song.Album}
	}
	return track, true
}

// artwork returns the cover at the size its address names, if it is QQ
// Music's.
func artwork(raw string) []media.Image {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(u.Hostname(), ".qq.com") {
		return []media.Image{}
	}
	return []media.Image{{URL: u.String(), Width: 300, Height: 300}}
}

// previewName reports whether the file name of a playback address is one QQ
// Music gives previews.
func previewName(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return true // an address that cannot be read is not trusted
	}
	name := path.Base(u.Path)
	return strings.HasPrefix(name, "RS") || strings.HasPrefix(name, "AU")
}
