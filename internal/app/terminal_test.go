package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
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

// TestDesktopTerminalControlLyrics reads a QQ Music track's own lyrics through
// the desktop's terminal endpoint, as a desktop does: QQ Music's lyrics first,
// with the desktop's lyrics offset.
func TestDesktopTerminalControlLyrics(t *testing.T) {
	srv := newQQLyricsServer(t, func(string) (int, string) {
		return 0, "[00:01.00]From QQ Music\n[00:05.00]Second line\n[00:09.00]Third line"
	})
	a := newQuietApp(t, nil)
	a.qq = &qqmusic.Client{BaseURL: srv.srv.URL}
	stop, err := a.StartTerminalControl()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	// No current track is no_track, not an error.
	if res, err := control.Call(t.Context(), a.opts.DataDir, control.Request{Command: "lyrics"}); err != nil || !res.OK ||
		res.Instance != "desktop" || res.Lyrics == nil || res.Lyrics.State != control.LyricNoTrack {
		t.Fatalf("no track: %+v, %v", res, err)
	}
	p := a.GoPlayer()
	p.PlayTracks([]media.Track{qqTrack("qq:" + qqMIDOne)}, 0)
	waitPlayer(t, p, "QQ track", func(s player.State) bool {
		cur, ok := s.Current()
		return ok && cur.Track.ID == "qq:"+qqMIDOne
	})
	if res, err := control.Call(t.Context(), a.opts.DataDir, control.Request{Command: "seek", Value: 5.2}); err != nil || !res.OK || res.Status.Position != 5200 {
		t.Fatalf("seek: %+v, %v", res, err)
	}
	res, err := control.Call(t.Context(), a.opts.DataDir, control.Request{Command: "lyrics"})
	if err != nil || !res.OK || res.Instance != "desktop" || res.Lyrics == nil {
		t.Fatalf("lyrics: %+v, %v", res, err)
	}
	l := res.Lyrics
	if l.State != control.LyricSynced || l.TrackID != "qq:"+qqMIDOne || l.Source != "QQ Music" ||
		l.Line != "Second line" || l.LineIndex != 1 || l.LineTimeMs != 5000 || l.PositionMs != 5200 {
		t.Fatalf("lyrics = %+v", l)
	}
	if srv.asks.Load() != 1 {
		t.Fatalf("QQ Music asked %d times", srv.asks.Load())
	}
	if got := srv.mids.Load(); got != qqMIDOne {
		t.Fatalf("asked MID %v", got)
	}
}
