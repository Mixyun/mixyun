package tui

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/media"
)

func biliTUITracks() []media.Track {
	return []media.Track{
		{ID: "bv:BV1Yiz3YxEJM.101", Source: media.SourceBilibili, Title: "P1 One", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=1"},
		{ID: "bv:BV1Yiz3YxEJM.202", Source: media.SourceBilibili, Title: "P2 Two", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=2"},
		{ID: "bv:BV1Yiz3YxEJM.303", Source: media.SourceBilibili, Title: "P3 Three", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=3"},
	}
}

func biliSearchApp(t *testing.T, remote bool) (*App, *fakeBackend) {
	t.Helper()
	fb := newFakeBackend(time.Now())
	if remote {
		fb.snap.RemoteMode = true
		fb.snap.RemoteName = "Desktop"
	}
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb})
	app.view = ViewSearch
	app.searchQuery = "BV1Yiz3YxEJM"
	app.searchRes.Tracks = biliTUITracks()
	return app, fb
}

// TestBilibiliEnterPlaysSinglePage keeps Enter on a Bilibili search row
// playing that page alone, not the video.
func TestBilibiliEnterPlaysSinglePage(t *testing.T) {
	app, fb := biliSearchApp(t, false)
	app.searchCursor = 1
	app.HandleEvent(t.Context(), tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	st := fb.Snapshot()
	if len(st.Queue) != 1 || st.Track == nil || st.Track.ID != "bv:BV1Yiz3YxEJM.202" {
		t.Fatalf("Enter played %+v", st.Queue)
	}
	if len(fb.partsFrom) != 0 {
		t.Fatalf("Enter asked for parts: %+v", fb.partsFrom)
	}
}

// TestBilibiliPlayPartKeyPlaysFromSelected presses P on a Bilibili row: the
// backend is asked to play the video from that part on.
func TestBilibiliPlayPartKeyPlaysFromSelected(t *testing.T) {
	app, fb := biliSearchApp(t, false)
	app.searchCursor = 1
	app.HandleEvent(t.Context(), tcell.NewEventKey(tcell.KeyRune, 'P', tcell.ModNone))
	if len(fb.partsFrom) != 1 || fb.partsFrom[0].ID != "bv:BV1Yiz3YxEJM.202" {
		t.Fatalf("P asked for %+v", fb.partsFrom)
	}
	if app.toast != app.msg.T("toast.parts") {
		t.Fatalf("toast %q", app.toast)
	}
}

// TestBilibiliPlayPartKeyOnlyForBilibili tells the user when the selected row
// isn't a Bilibili page.
func TestBilibiliPlayPartKeyOnlyForBilibili(t *testing.T) {
	app, fb := biliSearchApp(t, false)
	app.searchRes.Tracks = []media.Track{{ID: "ne:1", Source: media.SourceNetEase, Title: "Song"}}
	app.searchCursor = 0
	app.HandleEvent(t.Context(), tcell.NewEventKey(tcell.KeyRune, 'P', tcell.ModNone))
	if len(fb.partsFrom) != 0 || app.toast != app.msg.T("part.select") {
		t.Fatalf("parts %+v toast %q", fb.partsFrom, app.toast)
	}
}

// TestBilibiliPlayPartKeyRemoteMode leaves the desktop alone: a remote
// terminal never lists its search results and tells why.
func TestBilibiliPlayPartKeyRemoteMode(t *testing.T) {
	app, fb := biliSearchApp(t, true)
	app.searchCursor = 1
	app.HandleEvent(t.Context(), tcell.NewEventKey(tcell.KeyRune, 'P', tcell.ModNone))
	if len(fb.partsFrom) != 0 || app.toast != app.msg.T("part.remote") {
		t.Fatalf("parts %+v toast %q", fb.partsFrom, app.toast)
	}
}
