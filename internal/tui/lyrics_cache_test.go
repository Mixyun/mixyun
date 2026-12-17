package tui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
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

// TestLyricsCacheInvalidatedBySettingsChange refetches a track's bundle
// when a setting that affects lyrics changes, and keeps it for settings
// that don't.
func TestLyricsCacheInvalidatedBySettingsChange(t *testing.T) {
	base := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	fb := newFakeBackend(base)
	fb.lyricsByID["ne:100"] = LyricsBundle{Lyrics: lyrics.Lyrics{Synced: true, Source: "NetEase Cloud Music",
		Lines: []lyrics.Line{{TimeMs: 1000, Text: "old line"}}}}
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb, Clock: newFakeClock(base)})
	app.syncLyricsForSnapshot()
	settleLyrics(t, app, "ne:100")
	settleLyrics(t, app, "yt:200")

	fb.mu.Lock()
	fb.set.SourcesOff = []string{settings.SourceNetEase}
	fb.lyricsByID["ne:100"] = LyricsBundle{Lyrics: lyrics.Lyrics{Synced: true, Source: "LRCLIB",
		Lines: []lyrics.Line{{TimeMs: 1000, Text: "new line"}}}}
	fb.mu.Unlock()
	app.syncLyricsForSnapshot()
	settleLyrics(t, app, "ne:100")
	if n := fb.askedLyrics("ne:100"); n != 2 {
		t.Errorf("lyrics asked %d times after the source switch, want 2", n)
	}
	if got := app.lyricsCache["ne:100"].bundle.Lyrics.Lines[0].Text; got != "new line" {
		t.Errorf("kept lyric line = %q, want new line", got)
	}

	fb.mu.Lock()
	fb.set.Volume = 0.3
	fb.mu.Unlock()
	app.syncLyricsForSnapshot()
	if n := fb.askedLyrics("ne:100"); n != 2 {
		t.Errorf("lyrics asked %d times after an unrelated setting change, want 2", n)
	}
}

func onlyLyricsSource(key string) []settings.LyricsSource {
	out := make([]settings.LyricsSource, len(settings.LyricsSourceKeys))
	for i, k := range settings.LyricsSourceKeys {
		out[i] = settings.LyricsSource{Key: k, Off: k != key}
	}
	return out
}

// delayedLyricsBackend holds the first ask of ne:100 open, so a settings
// change can start a new ask before the first answers.
type delayedLyricsBackend struct {
	*fakeBackend
	mu           sync.Mutex
	calls        map[string]int
	firstStarted chan struct{}
	releaseFirst chan struct{}
}

func (b *delayedLyricsBackend) Lyrics(ctx context.Context, t media.Track) (LyricsBundle, error) {
	if t.ID != "ne:100" {
		return b.fakeBackend.Lyrics(ctx, t)
	}
	b.mu.Lock()
	b.calls[t.ID]++
	n := b.calls[t.ID]
	b.mu.Unlock()
	if n == 1 {
		close(b.firstStarted)
		select {
		case <-b.releaseFirst:
		case <-ctx.Done():
			return LyricsBundle{}, ctx.Err()
		}
		return LyricsBundle{Lyrics: lyrics.Lyrics{Synced: true, Source: "LRCLIB",
			Lines: []lyrics.Line{{TimeMs: 1000, Text: "old line"}}}}, nil
	}
	return LyricsBundle{Lyrics: lyrics.Lyrics{Synced: true, Source: "Unison",
		Lines: []lyrics.Line{{TimeMs: 1000, Text: "new line"}}}}, nil
}

// TestLateLyricsDroppedAfterSettingsChange keeps an answer begun under the
// old settings from replacing the answer of the new ones.
func TestLateLyricsDroppedAfterSettingsChange(t *testing.T) {
	base := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	fb := newFakeBackend(base)
	b := &delayedLyricsBackend{fakeBackend: fb, calls: map[string]int{},
		firstStarted: make(chan struct{}), releaseFirst: make(chan struct{})}
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: b, Clock: newFakeClock(base)})
	app.syncLyricsForSnapshot()
	select {
	case <-b.firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the first lyrics ask did not start")
	}
	settleLyrics(t, app, "yt:200")

	fb.mu.Lock()
	fb.set.LyricsSources = onlyLyricsSource(settings.LyricsUnison)
	fb.mu.Unlock()
	app.syncLyricsForSnapshot()
	settleLyrics(t, app, "ne:100")
	settleLyrics(t, app, "yt:200")
	if got := app.lyricsCache["ne:100"].bundle.Lyrics.Source; got != "Unison" {
		t.Fatalf("lyrics source after the settings change = %q, want Unison", got)
	}

	close(b.releaseFirst)
	select {
	case msg := <-app.asyncCh:
		msg.fn(app)
	case <-time.After(2 * time.Second):
		t.Fatal("the old lyrics answer did not arrive")
	}
	if got := app.lyricsCache["ne:100"].bundle.Lyrics.Source; got != "Unison" {
		t.Errorf("the late old answer replaced the new lyrics: source %q", got)
	}
}

type identityLyricsBackend struct {
	*fakeBackend
	mu       sync.Mutex
	identity string
}

func (b *identityLyricsBackend) LyricsIdentity(t media.Track) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.identity != "" {
		return b.identity
	}
	return t.ID
}

func (b *identityLyricsBackend) setIdentity(identity string) {
	b.mu.Lock()
	b.identity = identity
	b.mu.Unlock()
}

// TestLyricsCacheInvalidatedByIdentityChange refetches a Spotify track when
// the desktop matches it to another NetEase recording.
func TestLyricsCacheInvalidatedByIdentityChange(t *testing.T) {
	base := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	fb := newFakeBackend(base)
	fb.lyricsByID["sp:x"] = LyricsBundle{Lyrics: lyrics.Lyrics{Synced: true, Source: "NetEase Cloud Music",
		Lines: []lyrics.Line{{TimeMs: 1000, Text: "first recording"}}}}
	b := &identityLyricsBackend{fakeBackend: fb, identity: "sp:x|ne:1"}
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: b, Clock: newFakeClock(base)})
	track := media.Track{ID: "sp:x", Source: media.SourceSpotify, Title: "Song", DurationMs: 200000}
	app.snap.Track = &track
	app.snap.Index = 0
	app.snap.Queue = []QueueItem{{UID: "e1", Track: track}}
	app.syncLyricsForSnapshot()
	settleLyrics(t, app, "sp:x")
	if got := app.lyricsCache["sp:x"].bundle.Lyrics.Lines[0].Text; got != "first recording" {
		t.Fatalf("first lyric = %q", got)
	}

	fb.mu.Lock()
	fb.lyricsByID["sp:x"] = LyricsBundle{Lyrics: lyrics.Lyrics{Synced: true, Source: "NetEase Cloud Music",
		Lines: []lyrics.Line{{TimeMs: 1000, Text: "second recording"}}}}
	fb.mu.Unlock()
	b.setIdentity("sp:x|ne:2")
	app.syncLyricsForSnapshot()
	settleLyrics(t, app, "sp:x")
	if n := fb.askedLyrics("sp:x"); n != 2 {
		t.Errorf("lyrics asked %d times after rematch, want 2", n)
	}
	if got := app.lyricsCache["sp:x"].bundle.Lyrics.Lines[0].Text; got != "second recording" {
		t.Errorf("lyric after rematch = %q, want second recording", got)
	}
}

type delayedTrackBackend struct {
	*fakeBackend
	trackID  string
	started  chan struct{}
	release  chan struct{}
	once     sync.Once
	oldLines []lyrics.Line
}

func (b *delayedTrackBackend) Lyrics(ctx context.Context, t media.Track) (LyricsBundle, error) {
	if t.ID == b.trackID {
		b.once.Do(func() { close(b.started) })
		select {
		case <-b.release:
		case <-ctx.Done():
			return LyricsBundle{}, ctx.Err()
		}
		return LyricsBundle{Lyrics: lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: b.oldLines}}, nil
	}
	return b.fakeBackend.Lyrics(ctx, t)
}

// TestLateLyricsOfTrackBeforeDroppedOnSwitch keeps an answer from the track
// before from replacing later state after the track changed.
func TestLateLyricsOfTrackBeforeDroppedOnSwitch(t *testing.T) {
	base := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	fb := newFakeBackend(base)
	fb.lyricsByID["yt:200"] = LyricsBundle{Lyrics: lyrics.Lyrics{Synced: true, Source: "Unison",
		Lines: []lyrics.Line{{TimeMs: 1000, Text: "next track lyric"}}}}
	b := &delayedTrackBackend{fakeBackend: fb, trackID: "ne:100",
		started: make(chan struct{}), release: make(chan struct{}),
		oldLines: []lyrics.Line{{TimeMs: 1000, Text: "old track lyric"}}}
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: b, Clock: newFakeClock(base)})
	app.syncLyricsForSnapshot()
	select {
	case <-b.started:
	case <-time.After(2 * time.Second):
		t.Fatal("old track lyrics ask did not start")
	}
	next := app.snap.Queue[1].Track
	app.snap.Track = &next
	app.snap.Index = 0
	app.snap.Queue = app.snap.Queue[1:]
	app.syncLyricsForSnapshot()
	settleLyrics(t, app, "yt:200")
	if got := app.lyricsCache["yt:200"].bundle.Lyrics.Lines[0].Text; got != "next track lyric" {
		t.Fatalf("next track lyric = %q", got)
	}
	close(b.release)
	select {
	case msg := <-app.asyncCh:
		msg.fn(app)
	case <-time.After(2 * time.Second):
		t.Fatal("late old track answer did not arrive")
	}
	if _, kept := app.lyricsCache["ne:100"]; kept {
		t.Error("late old track answer was kept")
	}
	if got := app.lyricsCache["yt:200"].bundle.Lyrics.Lines[0].Text; got != "next track lyric" {
		t.Errorf("next track lyric changed to %q", got)
	}
}
