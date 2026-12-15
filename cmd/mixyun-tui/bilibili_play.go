package main

import (
	"context"
	"errors"
	"time"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// bilibiliParts reads a video's pages; tests replace it.
var bilibiliParts = bilibili.Parts

// bilibiliTimeout bounds the pages a play of a Bilibili video reads.
const bilibiliTimeout = 30 * time.Second

// errBilibiliOff is why a play of a Bilibili page reads nothing while the
// user turned the source off.
var errBilibiliOff = errors.New("source disabled")

// bilibiliOff reports whether t is a Bilibili track while the user turned
// the source off, as a restored queue's entry or its next page may be.
func (b *StandaloneBackend) bilibiliOff(t media.Track) bool {
	return t.RecordingSource() == media.SourceBilibili && !b.Settings().MediaOn(media.SourceBilibili)
}

// PlayPartsFrom plays the Bilibili video t is a page of from t's part on,
// through the video's pages in order, while Enter still plays that page
// alone. The pages come from the shared Bilibili reader; a choice or a
// source turned off meanwhile drops the late answer, and the player plays
// the pages only while what played when they were asked for still is, in
// page order though shuffle would mix them.
func (b *StandaloneBackend) PlayPartsFrom(t media.Track) {
	if t.RecordingSource() != media.SourceBilibili {
		return
	}
	_, native, err := media.ParseID(t.ID)
	if err != nil {
		b.refuse(err)
		return
	}
	if !b.Settings().MediaOn(media.SourceBilibili) {
		b.refuse(errBilibiliOff)
		return
	}
	asked, cur := b.nextChoice(), currentUID(b.player.State())
	lookup := bilibiliParts
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), bilibiliTimeout)
		defer cancel()
		tracks, err := lookup(ctx, native)
		b.qqMu.Lock()
		defer b.qqMu.Unlock()
		if asked != b.qqAsked {
			return
		}
		if !b.Settings().MediaOn(media.SourceBilibili) {
			b.refuse(errBilibiliOff)
			return
		}
		if err != nil {
			b.refuse(err)
			return
		}
		start, err := bilibili.Start(tracks, native)
		if err != nil {
			b.refuse(err)
			return
		}
		b.player.PlayTracksOrderedWhen(cur, tracks, start)
	}()
}

// previousTrack is what Previous plays, as the player's previous picks it:
// the current track again once it played past its restart point, else the
// one before, or the last on repeat all.
func previousTrack(st player.State) (media.Track, bool) {
	cur, ok := st.Current()
	if !ok {
		return media.Track{}, false
	}
	speed := st.Speed
	if speed <= 0 {
		speed = 1
	}
	if time.Duration(float64(st.Position)/speed) > 3*time.Second {
		return cur.Track, true
	}
	for i := st.Index - 1; i >= 0; i-- {
		if st.Queue[i].Skip == "" {
			return st.Queue[i].Track, true
		}
	}
	if st.Repeat == player.RepeatAll && len(st.Queue) > 1 {
		for i := len(st.Queue) - 1; i >= 0; i-- {
			if st.Queue[i].Skip == "" {
				return st.Queue[i].Track, true
			}
		}
	}
	return cur.Track, true
}
