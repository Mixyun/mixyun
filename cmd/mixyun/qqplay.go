package main

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
)

// qqLookup asks QQ Music what anonymous listeners may play of a song, by
// its MID; tests replace it.
var qqLookup = qqmusic.Lookup

// qqLookupTimeout bounds the question a play asks QQ Music.
const qqLookupTimeout = 12 * time.Second

// playTracks plays tracks from i, as the player's PlayTracks does, but for
// a QQ Music song whose access is asked first: a song anonymous listeners
// may not play is told of, and leaves the queue as it was, rather than
// replacing it with one that stops at its first entry. The question is
// asked off the window's thread; a play the user asks for meanwhile makes
// a late answer stale.
func (s *shell) playTracks(tracks []media.Track, i int) {
	if i < 0 || i >= len(tracks) {
		s.p.PlayTracks(tracks, i)
		return
	}
	mid, ok := qqPlayMID(tracks[i])
	if !ok {
		s.p.PlayTracks(tracks, i)
		return
	}
	s.qqPlayAsked++
	asked := s.qqPlayAsked
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), qqLookupTimeout)
		defer cancel()
		_, err := qqLookup(ctx, mid)
		s.update(func() {
			if asked != s.qqPlayAsked {
				return
			}
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.p.PlayTracks(tracks, i)
		})
	}()
}

// qqPlayMID is the MID of a track QQ Music plays, when it is one: a
// recording of QQ Music's, by the current source of its ID, or a record
// that only keeps the track's "qq:" ID.
func qqPlayMID(t media.Track) (string, bool) {
	if t.RecordingSource() != media.SourceQQMusic {
		return "", false
	}
	source, id, err := media.ParseID(t.ID)
	if err != nil || source != media.SourceQQMusic || !qqmusic.ValidMID(id) {
		return "", false
	}
	return id, true
}
