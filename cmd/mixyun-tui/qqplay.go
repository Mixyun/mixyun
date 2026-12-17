package main

import (
	"context"
	"errors"
	"slices"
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

// nextChoice counts a choice of the user and returns its number: a question
// still asked of QQ Music of an older choice is then stale.
func (b *StandaloneBackend) nextChoice() int {
	b.qqMu.Lock()
	defer b.qqMu.Unlock()
	b.qqAsked++
	return b.qqAsked
}

// chosen notes that the user chose a track or moved to another: a question
// still asked of QQ Music of an older choice is then stale.
func (b *StandaloneBackend) chosen() { b.nextChoice() }

// currentUID is the UID of the queue's entry that plays, "" for none.
func currentUID(st player.State) string {
	if cur, ok := st.Current(); ok {
		return cur.UID
	}
	return ""
}

// refuse tells the user why a play of QQ Music's didn't happen, as the
// player tells of its own notices.
func (b *StandaloneBackend) refuse(err error) {
	b.player.Tell(player.Notice{Message: err.Error(), Error: true})
}

// playTracks plays tracks from i, as the player's PlayTracks does, but for
// a QQ Music song whose access is asked first: a song anonymous listeners
// may not play is told of, and leaves the queue as it was, rather than
// replacing it with one that stops at its first entry, as the desktop does.
func (b *StandaloneBackend) playTracks(ts []media.Track, i int) {
	asked := b.nextChoice()
	play := func() { b.player.PlayTracks(ts, i) }
	if i < 0 || i >= len(ts) {
		play()
		return
	}
	if ts[i].RecordingSource() == media.SourceBilibili && !b.Settings().MediaOn(media.SourceBilibili) {
		b.refuse(errBilibiliOff)
		return
	}
	if b.jellyfinOff(ts[i]) {
		b.refuse(errJellyfinOff)
		return
	}
	if b.pluginSourceOff(ts[i]) {
		b.refuse(errPluginSourceOff)
		return
	}
	mid, ok := qqPlayMID(ts[i])
	if !ok {
		play()
		return
	}
	if !b.Settings().MediaOn(media.SourceQQMusic) {
		b.refuse(errQQMusicOff)
		return
	}
	cur := currentUID(b.player.State())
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
		// The source may have been turned off while QQ Music was asked.
		if !b.Settings().MediaOn(media.SourceQQMusic) {
			b.refuse(errQQMusicOff)
			return
		}
		if err != nil {
			b.refuse(err)
			return
		}
		b.player.PlayTracksWhen(cur, ts, i)
	}()
}

// PlayEntry plays the queue's entry uid from its start, as the player does,
// but for a recording of QQ Music whose access is asked first, as
// PlayTracks asks it: one anonymous listeners may not play tells why, and
// leaves the entry as it was, still in the queue, and what plays current.
func (b *StandaloneBackend) PlayEntry(uid string) {
	st := b.player.State()
	i := slices.IndexFunc(st.Queue, func(it player.Item) bool { return it.UID == uid })
	if i < 0 {
		b.chosen()
		b.player.PlayEntry(uid)
		return
	}
	if i >= 0 && st.Queue[i].Track.RecordingSource() == media.SourceBilibili && !b.Settings().MediaOn(media.SourceBilibili) {
		b.refuse(errBilibiliOff)
		return
	}
	if i >= 0 && b.jellyfinOff(st.Queue[i].Track) {
		b.refuse(errJellyfinOff)
		return
	}
	if i >= 0 && b.pluginSourceOff(st.Queue[i].Track) {
		b.refuse(errPluginSourceOff)
		return
	}
	mid, ok := qqPlayMID(st.Queue[i].Track)
	if !ok {
		b.chosen()
		b.player.PlayEntry(uid)
		return
	}
	if !b.Settings().MediaOn(media.SourceQQMusic) {
		b.refuse(errQQMusicOff)
		return
	}
	asked, cur := b.nextChoice(), currentUID(st)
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
		if !b.Settings().MediaOn(media.SourceQQMusic) {
			b.refuse(errQQMusicOff)
			return
		}
		if err != nil {
			b.refuse(err)
			return
		}
		b.player.PlayEntryWhen(cur, uid)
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
