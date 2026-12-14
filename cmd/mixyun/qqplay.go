package main

import (
	"context"
	"errors"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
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

// chosen notes that the user chose a track or moved to another, and
// returns the number of that choice: a check still asking QQ Music of an
// older one, or a collection prepared for it, is then stale, and must not
// replace what they chose since.
func (s *shell) chosen() int {
	s.qqPlayAsked++
	return s.qqPlayAsked
}

// playTracks plays tracks from i, as the player's PlayTracks does, but for
// a QQ Music song whose access is asked first: a song anonymous listeners
// may not play is told of, and leaves the queue as it was, rather than
// replacing it with one that stops at its first entry. The question is
// asked off the window's thread; a play the user asks for meanwhile makes
// a late answer stale.
func (s *shell) playTracks(tracks []media.Track, i int) {
	s.playChosen(tracks, i, func(uid string, checked bool) {
		if checked {
			s.p.PlayTracksWhen(uid, tracks, i)
			return
		}
		s.p.PlayTracks(tracks, i)
	})
}

// playAll plays a collection, as the player's PlayAll does. One of no QQ
// Music recording plays at once, as the player plays it; one of a recording
// is prepared off the window's thread, which resolves the songs ahead that
// YouTube may label as made with AI, and the song it starts at is asked of
// QQ Music before the collection replaces the queue.
func (s *shell) playAll(tracks []media.Track, shuffled bool) {
	asked := s.chosen()
	if len(tracks) == 0 || !qqAmong(tracks) {
		s.p.PlayAll(tracks, shuffled)
		return
	}
	s.p.PlayAllPrepare(tracks, shuffled, func(no, start int) {
		s.update(func() {
			if asked != s.qqPlayAsked {
				return // the user chose another play meanwhile
			}
			s.playPrepared(tracks, no, start)
		})
	})
}

// playPrepared plays a collection prepared from tracks, once the song it
// starts at, a recording of QQ Music, is one anonymous listeners may play.
func (s *shell) playPrepared(tracks []media.Track, no, start int) {
	if start < 0 || start >= len(tracks) {
		return
	}
	mid, ok := qqPlayMID(tracks[start])
	if !ok {
		s.p.PlayAllPlay(no)
		return
	}
	if !s.set.MediaOn(media.SourceQQMusic) {
		s.notes = append(s.notes, noticeOf(errQQMusicOff))
		return
	}
	s.checkQQ(mid, func() { s.p.PlayAllPlay(no) })
}

// qqAmong reports whether any of tracks is a recording of QQ Music's.
func qqAmong(tracks []media.Track) bool {
	for _, t := range tracks {
		if _, ok := qqPlayMID(t); ok {
			return true
		}
	}
	return false
}

// playWithRadio plays a track and its radio, as the player does, asking QQ
// Music of the track first when it is one of its recordings.
func (s *shell) playWithRadio(t media.Track) {
	s.playChosen([]media.Track{t}, 0, func(uid string, checked bool) {
		if checked {
			s.p.PlayWithRadioWhen(uid, t)
			return
		}
		s.p.PlayWithRadio(t)
	})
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
	s.playChosen([]media.Track{it.Track}, 0, func(uid string, checked bool) {
		if it.UID == "" {
			s.p.PlayAt(i)
			return
		}
		if checked {
			s.p.PlayEntryWhen(uid, it.UID)
			return
		}
		s.p.PlayEntry(it.UID)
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
// i < 0 or past the end asks nothing and plays at once. play is handed the
// UID of the entry that plays, and checked, which has it play only when
// that entry is still the current one: remote control or an assistant may
// have played another meanwhile.
func (s *shell) playChosen(tracks []media.Track, i int, play func(uid string, checked bool)) {
	s.chosen()
	uid := currentUID(s.p.State())
	if i < 0 || i >= len(tracks) {
		play(uid, false)
		return
	}
	mid, ok := qqPlayMID(tracks[i])
	if !ok {
		play(uid, false)
		return
	}
	if !s.set.MediaOn(media.SourceQQMusic) {
		s.notes = append(s.notes, noticeOf(errQQMusicOff))
		return
	}
	s.checkQQ(mid, func() { play(uid, true) })
}

// checkQQ asks QQ Music whether anonymous listeners may play mid, and runs
// play on the window's thread when they may, the source is still on, and
// the user asked no other play meanwhile.
func (s *shell) checkQQ(mid string, play func()) {
	asked, lookup := s.qqPlayAsked, qqLookup
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), qqLookupTimeout)
		defer cancel()
		_, err := lookup(ctx, mid)
		s.update(func() {
			if asked != s.qqPlayAsked {
				return
			}
			// The source may have been turned off while QQ Music was asked:
			// its answer doesn't play a source the user disabled.
			if !s.set.MediaOn(media.SourceQQMusic) {
				s.notes = append(s.notes, noticeOf(errQQMusicOff))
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

// currentUID is the UID of the queue's entry that plays, "" for none.
func currentUID(st player.State) string {
	if cur, ok := st.Current(); ok {
		return cur.UID
	}
	return ""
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
