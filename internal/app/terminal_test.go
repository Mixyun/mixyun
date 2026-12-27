package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

func TestDesktopTerminalControl(t *testing.T) {
	a := newQuietApp(t, func(o *Options) {
		o.OutputDevices = func() ([]OutputDevice, error) { return []OutputDevice{{ID: "test", Name: "Speakers"}}, nil }
	})
	testProvider(t, a, "youtube-music", "yt")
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
	for _, r := range []control.Request{{Command: "like"}, {Command: "quality", Argument: "saver"}, {Command: "device", Argument: "test"}} {
		if res, err := control.Call(t.Context(), a.opts.DataDir, r); err != nil || !res.OK {
			t.Fatalf("%+v: %v %s", r, err, res.Error)
		}
	}
	if !a.IsLiked("yt:one") || a.resolver.Quality() != "saver" || a.settings.Get().OutputDevice.ID != "test" || p.State().Playing {
		t.Fatal("desktop controls did not apply or resumed playback")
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
