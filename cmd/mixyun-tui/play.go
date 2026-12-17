package main

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// nextChoice counts a choice of the user and returns its number.
func (b *StandaloneBackend) nextChoice() int {
	b.choiceMu.Lock()
	defer b.choiceMu.Unlock()
	b.choice++
	return b.choice
}

// chosen notes that the user chose a track or moved to another.
func (b *StandaloneBackend) chosen() { b.nextChoice() }

// currentUID is the UID of the queue's entry that plays, "" for none.
func currentUID(st player.State) string {
	if cur, ok := st.Current(); ok {
		return cur.UID
	}
	return ""
}

// refuse tells the user why a play didn't happen, as the player tells of
// its own notices.
func (b *StandaloneBackend) refuse(err error) {
	b.player.Tell(player.Notice{Message: err.Error(), Error: true})
}

// playTracks plays tracks from i, refusing a track of a disabled source.
func (b *StandaloneBackend) playTracks(ts []media.Track, i int) {
	if i < 0 || i >= len(ts) {
		b.player.PlayTracks(ts, i)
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
	b.player.PlayTracks(ts, i)
}

// PlayEntry plays the queue's entry uid from its start, refusing a track of
// a disabled source.
func (b *StandaloneBackend) PlayEntry(uid string) {
	st := b.player.State()
	i := slices.IndexFunc(st.Queue, func(it player.Item) bool { return it.UID == uid })
	if i < 0 {
		b.chosen()
		b.player.PlayEntry(uid)
		return
	}
	if b.jellyfinOff(st.Queue[i].Track) {
		b.refuse(errJellyfinOff)
		return
	}
	if b.pluginSourceOff(st.Queue[i].Track) {
		b.refuse(errPluginSourceOff)
		return
	}
	b.chosen()
	b.player.PlayEntry(uid)
}
