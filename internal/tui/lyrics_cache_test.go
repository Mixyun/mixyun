package tui

import (
	"testing"
	"time"
)

// askedLyrics is how many times the backend was asked for the lyrics of id.
func (f *fakeBackend) askedLyrics(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lyricsAsks[id]
}

// settleLyrics applies the lyrics answers the backends have posted, until
// the lyrics of id have one.
func settleLyrics(t *testing.T, app *App, id string) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		if e := app.lyricsCache[id]; e != nil && !e.loading {
			return
		}
		select {
		case msg := <-app.asyncCh:
			msg.fn(app)
		case <-timeout:
			t.Fatalf("the lyrics of %s did not arrive", id)
		}
	}
}

// TestLyricsAskedOnceForCurrentAndNext asks the lyrics of the track that
// plays and of the one after it once each, however many snapshots come in,
// and keeps none of a track played before.
func TestLyricsAskedOnceForCurrentAndNext(t *testing.T) {
	base := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	fb := newFakeBackend(base)
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb, Clock: newFakeClock(base)})

	app.syncLyricsForSnapshot()
	settleLyrics(t, app, "ne:100")
	settleLyrics(t, app, "yt:200")

	// The same snapshot again, as a second of the same track does: no ask.
	app.syncLyricsForSnapshot()
	if n := fb.askedLyrics("ne:100"); n != 1 {
		t.Errorf("the playing track's lyrics asked %d times", n)
	}
	if n := fb.askedLyrics("yt:200"); n != 1 {
		t.Errorf("the next track's lyrics asked %d times", n)
	}

	// The next track plays: its lyrics are kept, and the one played before
	// is gone, asked again only when it plays again.
	next := app.snap.Queue[1].Track
	app.snap.Track = &next
	app.snap.Index = 0
	app.snap.Queue = app.snap.Queue[1:]
	app.syncLyricsForSnapshot()
	if _, kept := app.lyricsCache["ne:100"]; kept {
		t.Error("the lyrics of the track played before are still kept")
	}
	if n := fb.askedLyrics("yt:200"); n != 1 {
		t.Errorf("the playing track's lyrics asked %d times", n)
	}
}

// TestLateLyricsOfTheTrackBeforeAreDropped keeps the lyrics of a track that
// stopped playing from showing once their answer arrives.
func TestLateLyricsOfTheTrackBeforeAreDropped(t *testing.T) {
	base := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	fb := newFakeBackend(base)
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb, Clock: newFakeClock(base)})

	// Start the ask for ne:100, then switch to yt:200 before its answer
	// comes back.
	app.syncLyricsForSnapshot()
	next := app.snap.Queue[1].Track
	app.snap.Track = &next
	app.snap.Index = 0
	app.snap.Queue = app.snap.Queue[1:]
	app.syncLyricsForSnapshot()
	settleLyrics(t, app, "yt:200")

	if _, kept := app.lyricsCache["ne:100"]; kept {
		t.Error("the late answer of the track before is kept")
	}
	if e := app.lyricsCache["yt:200"]; e == nil || e.loading {
		t.Errorf("the playing track's lyrics = %+v", e)
	}
}
