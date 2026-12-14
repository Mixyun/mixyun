package main

import (
	"context"
	"errors"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
)

// qqPlayLookup asks QQ Music what anonymous listeners may play of a song,
// by its MID; tests replace it.
var qqPlayLookup = qqmusic.Lookup

// qqPlayTimeout bounds the question a play asks QQ Music.
const qqPlayTimeout = 12 * time.Second

// errQQMusicOff is why a play of a QQ Music song asks nothing while the
// user turned the source off.
var errQQMusicOff = errors.New("source disabled")

// chosen notes that the user chose a track or moved to another: a question
// still asked of QQ Music of an older choice is then stale.
func (b *StandaloneBackend) chosen() {
	b.qqMu.Lock()
	b.qqAsked++
	b.qqMu.Unlock()
}

// playTracks plays tracks from i, as the player's PlayTracks does, but for
// a QQ Music song whose access is asked first: a song anonymous listeners
// may not play is told of, and leaves the queue as it was, rather than
// replacing it with one that stops at its first entry, as the desktop does.
func (b *StandaloneBackend) playTracks(ts []media.Track, i int) {
	b.qqMu.Lock()
	b.qqAsked++
	asked := b.qqAsked
	b.qqMu.Unlock()
	play := func() { b.player.PlayTracks(ts, i) }
	if i < 0 || i >= len(ts) {
		play()
		return
	}
	mid, ok := qqPlayMID(ts[i])
	if !ok {
		play()
		return
	}
	if !b.Settings().MediaOn(media.SourceQQMusic) {
		b.player.Tell(player.Notice{Message: errQQMusicOff.Error(), Error: true})
		return
	}
	lookup := qqPlayLookup
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), qqPlayTimeout)
		defer cancel()
		_, err := lookup(ctx, mid)
		b.qqMu.Lock()
		defer b.qqMu.Unlock()
		if asked != b.qqAsked {
			return
		}
		if err != nil {
			b.player.Tell(player.Notice{Message: err.Error(), Error: true})
			return
		}
		play()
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
