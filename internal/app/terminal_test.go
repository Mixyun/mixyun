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

// TestDesktopTerminalControlPlaylists reads local playlists over the desktop
// control endpoint, and checks browsing leaves the running queue as it was.
func TestDesktopTerminalControlPlaylists(t *testing.T) {
	a := newQuietApp(t, nil)
	pl, err := a.library.CreatePlaylist("Night", "synthetic", []media.Track{song("one", "First", "Band"), song("two", "Second", "Band")})
	if err != nil {
		t.Fatal(err)
	}
	stop, err := a.StartTerminalControl()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	p := a.GoPlayer()
	queue := []media.Track{song("one", "First", "Band")}
	p.PlayTracks(queue, 0)
	waitPlayer(t, p, "playing", func(s player.State) bool { return s.Playing })
	before := p.State()

	call := func(r control.Request) control.Response {
		t.Helper()
		res, err := control.Call(t.Context(), a.opts.DataDir, r)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := call(control.Request{Command: "playlists"})
	if !res.OK || res.Instance != "desktop" || res.Page == nil || res.Page.Total != 1 ||
		len(res.Playlists) != 1 || res.Playlists[0].ID != pl.ID || res.Playlists[0].TrackCount != 2 {
		t.Fatalf("playlists: %+v", res)
	}
	res = call(control.Request{Command: "playlist", ID: pl.ID, Limit: 1, Offset: 1})
	if !res.OK || len(res.Tracks) != 1 || res.Tracks[0].Title != "Second" ||
		res.Playlist == nil || res.Playlist.TrackCount != 2 || res.Page == nil || res.Page.HasMore {
		t.Fatalf("second page: %+v", res)
	}
	res = call(control.Request{Command: "playlist", ID: pl.ID, Offset: 9})
	if !res.OK || len(res.Tracks) != 0 || res.Page == nil || res.Page.Offset != 2 {
		t.Fatalf("past the end: %+v", res)
	}
	if res := call(control.Request{Command: "playlist", ID: "yt:PLprivate"}); res.OK || res.Error == "" {
		t.Fatalf("a cloud playlist was read: %+v", res)
	}

	after := p.State()
	if len(after.Queue) != len(before.Queue) || after.Index != before.Index ||
		after.Position != before.Position || after.Playing != before.Playing ||
		after.Queue[0].Track.ID != before.Queue[0].Track.ID {
		t.Fatalf("browsing changed playback: %+v -> %+v", before, after)
	}
}

// TestDesktopTerminalControlLyricsSpeed moves the settings' timing of every
// song with the speed the desktop plays at, positive and negative, keeping a
// track's own timing where it is, and returns the status of the snapshot
// the line was chosen in.
func TestDesktopTerminalControlLyricsSpeed(t *testing.T) {
	srv := newQQLyricsServer(t, func(string) (int, string) {
		return 0, "[00:01.00]First\n[00:05.00]Second\n[00:09.00]Third"
	})
	for _, tc := range []struct {
		name  string
		speed float64
		every int
		pos   float64
		line  string
		index int
		shift int
	}{
		{"2x positive", 2, 1000, 3.5, "Second", 1, 2000},
		{"2x negative", 2, -1000, 6.5, "First", 0, -2000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newQuietApp(t, nil)
			a.qq = &qqmusic.Client{BaseURL: srv.srv.URL}
			st := a.settings.Get()
			st.SongSpeed = tc.speed
			st.LyricsOffset = tc.every
			if err := a.settings.Set(st); err != nil {
				t.Fatal(err)
			}
			stop, err := a.StartTerminalControl()
			if err != nil {
				t.Fatal(err)
			}
			defer stop()
			p := a.GoPlayer()
			p.PlayTracks([]media.Track{qqTrack("qq:" + qqMIDOne)}, 0)
			waitPlayer(t, p, "QQ track", func(s player.State) bool {
				cur, ok := s.Current()
				return ok && cur.Track.ID == "qq:"+qqMIDOne
			})
			p.SettingsChanged(st)
			waitPlayer(t, p, "speed", func(s player.State) bool { return s.Speed == tc.speed })
			if res, err := control.Call(t.Context(), a.opts.DataDir, control.Request{Command: "seek", Value: tc.pos}); err != nil || !res.OK {
				t.Fatalf("seek: %+v, %v", res, err)
			}
			res, err := control.Call(t.Context(), a.opts.DataDir, control.Request{Command: "lyrics"})
			if err != nil || !res.OK || res.Lyrics == nil || res.Status == nil {
				t.Fatalf("lyrics: %+v, %v", res, err)
			}
			l := res.Lyrics
			if l.State != control.LyricSynced || l.Line != tc.line || l.LineIndex != tc.index ||
				l.OffsetMs != tc.shift || l.PositionMs != int64(tc.pos*1000) {
				t.Fatalf("lyrics = %+v", l)
			}
			if res.Status.Position != l.PositionMs || res.Status.Track == nil || res.Status.Track.ID != l.TrackID {
				t.Fatalf("status = %+v, lyrics = %+v", res.Status, l)
			}
		})
	}
}
