package main

import (
	"context"
	"errors"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
)

// qqLookup asks QQ Music what anonymous listeners may play of a song, by
// its MID; tests replace it.
var qqLookup = qqmusic.Lookup

// qqLookupTimeout bounds the question a play asks QQ Music.
const qqLookupTimeout = 12 * time.Second

// errQQMusicOff is why a play of a QQ Music song asks nothing while the
// user turned the source off.
var errQQMusicOff = errors.New("source disabled")

// chosen notes that the user chose a track or moved to another: a check
// still asking QQ Music of an older choice is then stale, and its answer
// must not replace what they chose since.
func (s *shell) chosen() { s.qqPlayAsked++ }

// playTracks plays tracks from i, as the player's PlayTracks does, but for
// a QQ Music song whose access is asked first: a song anonymous listeners
// may not play is told of, and leaves the queue as it was, rather than
// replacing it with one that stops at its first entry. The question is
// asked off the window's thread; a play the user asks for meanwhile makes
// a late answer stale.
func (s *shell) playTracks(tracks []media.Track, i int) {
	s.playChosen(tracks, i, func() { s.p.PlayTracks(tracks, i) })
}

// playAll plays a collection, as the player's PlayAll does, asking QQ Music
// of the song it starts with first, when it is one of its recordings:
// unshuffled, that is the list's first; a shuffled list starts at random,
// which the player alone knows.
func (s *shell) playAll(tracks []media.Track, shuffled bool) {
	i := 0
	if shuffled {
		i = -1
	}
	s.playChosen(tracks, i, func() { s.p.PlayAll(tracks, shuffled) })
}

// playWithRadio plays a track and its radio, as the player does, asking QQ
// Music of the track first when it is one of its recordings.
func (s *shell) playWithRadio(t media.Track) {
	s.playChosen([]media.Track{t}, 0, func() { s.p.PlayWithRadio(t) })
}

// playEndless plays a roam's tracks, as the player does: its sources are
// not QQ Music, but the choice makes a check of an earlier one stale.
func (s *shell) playEndless(tracks []media.Track, more func(context.Context) ([]media.Track, error)) {
	s.chosen()
	s.p.PlayEndless(tracks, more)
}

// playAt plays the queue's entry at i, as the player's PlayAt does, asking
// QQ Music of that entry first when it is one of its recordings. The entry
// is named by its UID while the question is asked, as a queue edit meanwhile
// moves its index.
func (s *shell) playAt(i int) {
	st := s.p.State()
	if i < 0 || i >= len(st.Queue) {
		s.chosen()
		s.p.PlayAt(i)
		return
	}
	it := st.Queue[i]
	s.playChosen([]media.Track{it.Track}, 0, func() {
		if it.UID != "" {
			s.p.PlayEntry(it.UID)
			return
		}
		s.p.PlayAt(i)
	})
}

// nextTrack skips to the next track, as the user asks: a pending check of
// an earlier choice is stale.
func (s *shell) nextTrack() { s.chosen(); s.p.Next() }

// prevTrack goes back to the previous track, as the user asks: a pending
// check of an earlier choice is stale.
func (s *shell) prevTrack() { s.chosen(); s.p.Previous() }

// playChosen keys the play of tracks from i: it tells QQ Music of the
// choice, makes a check of an older one stale, and runs play once the song
// at i, a recording of QQ Music, is one anonymous listeners may play.
// i < 0 or past the end asks nothing and plays at once.
func (s *shell) playChosen(tracks []media.Track, i int, play func()) {
	s.chosen()
	if i < 0 || i >= len(tracks) {
		play()
		return
	}
	mid, ok := qqPlayMID(tracks[i])
	if !ok {
		play()
		return
	}
	if !s.set.MediaOn(media.SourceQQMusic) {
		s.notes = append(s.notes, noticeOf(errQQMusicOff))
		return
	}
	asked, lookup := s.qqPlayAsked, qqLookup
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), qqLookupTimeout)
		defer cancel()
		_, err := lookup(ctx, mid)
		s.update(func() {
			if asked != s.qqPlayAsked {
				return
			}
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			play()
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
