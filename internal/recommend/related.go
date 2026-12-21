package recommend

import (
	"math"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Listening is one existing history entry, newest first. No graph is persisted.
type Listening struct {
	Track media.Track
	At    time.Time
}

type relation struct {
	score  float64
	reason string
}

func primaryArtist(t media.Track) string {
	if len(t.Artists) == 0 {
		return ""
	}
	name := strings.TrimSpace(t.Artists[0].Name)
	if strings.EqualFold(name, "Unknown artist") {
		return ""
	}
	return name
}

// Project only links from preferred artists, avoiding an all-pairs graph
// for large playlists. A playlist casts at most one vote per artist.
func relatedArtists(opts RankOptions, snap Snapshot) map[string]relation {
	links := make(map[string]relation)
	if !opts.Personal {
		return links
	}
	blocked := make(map[string]bool)
	for _, t := range opts.Disliked {
		blocked[t.ID] = true
	}
	eligible := func(t media.Track) string {
		name := primaryArtist(t)
		pref := snap.Track(t)
		if blocked[t.ID] || pref.Disliked || pref.Skips > pref.Plays || snap.Artist(name) < 0 {
			return ""
		}
		return name
	}
	anchors := make(map[string]bool)
	for _, t := range opts.LibraryLikes {
		if name := eligible(t); name != "" {
			anchors[normalizeName(name)] = true
		}
	}
	for _, play := range opts.Listening {
		name := eligible(play.Track)
		if name != "" && snap.Track(play.Track).Plays >= 2 {
			anchors[normalizeName(name)] = true
		}
	}
	if len(anchors) == 0 {
		return links
	}
	for _, list := range opts.Playlists {
		artists := map[string]bool{}
		anchor := ""
		for _, track := range list {
			name := eligible(track)
			if name == "" {
				continue
			}
			key := normalizeName(name)
			artists[key] = true
			if anchor == "" && anchors[key] {
				anchor = name
			}
		}
		if anchor == "" || len(artists) < 2 {
			continue
		}
		weight := 1 / math.Sqrt(float64(len(artists)-1))
		for artist := range artists {
			if anchors[artist] {
				continue
			}
			link := links[artist]
			link.score += weight
			if link.reason == "" {
				link.reason = "shares a playlist with " + anchor
			}
			links[artist] = link
		}
	}
	// Require the same pair in separate listening sessions. A single run of
	// an album or an alternating queue should not manufacture a strong link.
	type pair struct{ anchor, other string }
	last := map[pair]time.Time{}
	for i := 1; i < len(opts.Listening); i++ {
		newer, older := opts.Listening[i-1], opts.Listening[i]
		gap := newer.At.Sub(older.At)
		if gap <= 0 || gap > 15*time.Minute {
			continue
		}
		a, b := eligible(newer.Track), eligible(older.Track)
		if a == "" || b == "" {
			continue
		}
		if !anchors[normalizeName(a)] {
			a, b = b, a
		}
		key := pair{normalizeName(a), normalizeName(b)}
		if !anchors[key.anchor] || anchors[key.other] {
			continue
		}
		prev, seen := last[key]
		if seen && prev.Sub(newer.At) < 30*time.Minute {
			continue
		}
		last[key] = newer.At
		if !seen {
			continue
		}
		link := links[key.other]
		link.score += 0.75
		link.reason = "you often listen to this artist alongside " + a
		links[key.other] = link
	}
	return links
}
