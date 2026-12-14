package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

func TestDesktopTerminalControl(t *testing.T) {
	a := newQuietApp(t, nil)
	stop, err := a.StartTerminalControl()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	p := a.GoPlayer()
	p.PlayTracks([]media.Track{song("one", "First", "Band"), song("two", "Second", "Band")}, 0)
	waitPlayer(t, p, "playing", func(s player.State) bool { return s.Playing })
	call := func(cmd string, value float64) *control.Status {
		t.Helper()
		res, err := control.Call(t.Context(), a.opts.DataDir, control.Request{Command: cmd, Value: value})
		if err != nil || !res.OK || res.Instance != "desktop" || res.Status == nil {
			t.Fatalf("%s: %+v %v", cmd, res, err)
		}
		return res.Status
	}
	if call("pause", 0).Playing {
		t.Error("still playing")
	}
	if call("seek", 12).Position != 12000 {
		t.Error("wrong position")
	}
	if call("volume", 32).Volume != 32 {
		t.Error("wrong volume")
	}
	if call("next", 0).Track.ID != "yt:two" {
		t.Error("wrong next track")
	}
	if call("previous", 0).Track.ID != "yt:one" {
		t.Error("wrong previous track")
	}
}
