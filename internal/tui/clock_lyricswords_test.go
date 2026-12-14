package tui

import (
	"testing"

	"github.com/fzn0x/mixmusic/lyrics"
)

// TestActiveLyricIndexQQMusic follows lyrics of QQ Music's, timed line by
// line, through a seek: before the song starts, at a line, between lines,
// exactly at a line's time, and after a line sung twice at one time.
func TestActiveLyricIndexQQMusic(t *testing.T) {
	l := lyrics.ParseLRC("[00:00.00]\n[00:01.20]First\n[00:04.123]Second\n[00:04.123]Second again\n[00:09.25]Last")
	if len(l) != 5 {
		t.Fatalf("lines = %+v", l)
	}
	for _, c := range []struct {
		ms   int64
		want int
	}{
		{-500, -1},
		{0, 0}, // the blank line before the song
		{1199, 0},
		{1200, 1}, // exactly at the line, as a seek to it lands
		{4000, 1},
		{4122, 1},
		{4123, 3}, // two lines at one time: the last of them
		{9250, 4},
		{60000, 4}, // past the last line, it stays
	} {
		if got := ActiveLyricIndex(l, c.ms); got != c.want {
			t.Errorf("at %d ms: line %d, want %d", c.ms, got, c.want)
		}
	}
	// Another song, switched to, is followed by its own lines: the index of
	// the one before doesn't carry over.
	other := lyrics.ParseLRC("[00:30.00]One\n[00:45.00]Two")
	if got := ActiveLyricIndex(other, 9250); got != -1 {
		t.Errorf("another song at 9250 ms: line %d, want none", got)
	}
	if got := ActiveLyricIndex(other, 30000); got != 0 {
		t.Errorf("another song at 30000 ms: line %d, want 0", got)
	}
}
