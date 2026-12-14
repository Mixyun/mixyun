package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// withQQLyrics has the backend ask QQ Music the lyrics stub answers, and
// returns the number of asks.
func withQQLyrics(t *testing.T, stub func(context.Context, string) (qqmusic.SongLyrics, error)) *atomic.Int32 {
	t.Helper()
	var asks atomic.Int32
	old := qqGetLyrics
	t.Cleanup(func() { qqGetLyrics = old })
	qqGetLyrics = func(ctx context.Context, mid string) (qqmusic.SongLyrics, error) {
		asks.Add(1)
		return stub(ctx, mid)
	}
	return &asks
}

// lyricsBackend is a standalone backend of a data folder of its own.
func lyricsBackend(t *testing.T) *StandaloneBackend {
	t.Helper()
	dirs, err := paths.ResolveWith("linux", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Flush() })
	return b
}

// oneQQTrack is a QQ Music track with the lyrics only its own recording has.
func oneQQTrack() media.Track {
	return media.Track{ID: "qq:003OUlho2HcRHA", Source: media.SourceQQMusic, Title: "Same Title",
		Artists: []media.Ref{{Name: "Artist"}}, Album: &media.Ref{Name: "Album"}, DurationMs: 200400}
}

// TestStandaloneLyricsQQMusic shows a QQ Music track's own lyrics in the TUI,
// asked of QQ Music by the MID of the recording.
func TestStandaloneLyricsQQMusic(t *testing.T) {
	asked := ""
	asks := withQQLyrics(t, func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		asked = mid
		return qqmusic.SongLyrics{MID: mid, LRC: "[00:01.00]From QQ Music\n[00:05.50]Second line"}, nil
	})
	b := lyricsBackend(t)
	bundle, err := b.Lyrics(context.Background(), oneQQTrack())
	if err != nil {
		t.Fatalf("lyrics: %v", err)
	}
	if !bundle.Lyrics.Synced || bundle.Lyrics.Source != "QQ Music" || len(bundle.Lyrics.Lines) != 2 ||
		bundle.Lyrics.Lines[0].Text != "From QQ Music" {
		t.Errorf("lyrics = %+v", bundle.Lyrics)
	}
	if asked != "003OUlho2HcRHA" || asks.Load() != 1 {
		t.Errorf("asked %q %d times", asked, asks.Load())
	}
}

// TestStandaloneLyricsQQMusicOff asks QQ Music nothing while its source is
// off, and shows what the other sources have.
func TestStandaloneLyricsQQMusicOff(t *testing.T) {
	asks := withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{LRC: "[00:01.00]From QQ Music\n[00:05.50]Second line"}, nil
	})
	lrclib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"syncedLyrics":"[00:01.00]From LRCLIB\n[00:04.00]Again"}`))
	}))
	defer lrclib.Close()

	b := lyricsBackend(t)
	if err := b.settingsFile.Update(func(s *settings.Settings) error {
		s.SourcesOff = append(s.SourcesOff, settings.SourceQQMusic)
		s.LyricsSources = []settings.LyricsSource{{Key: settings.LyricsLRCLIB}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b.initLyrics()
	b.lrclib.BaseURL = lrclib.URL
	bundle, err := b.Lyrics(context.Background(), oneQQTrack())
	if err != nil || bundle.Lyrics.Source != "LRCLIB" || bundle.Lyrics.Lines[0].Text != "From LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if n := asks.Load(); n != 0 {
		t.Errorf("QQ Music, switched off, asked %d times", n)
	}
}

// TestStandaloneLyricsQQMusicNoLyrics falls back to the other sources for a
// recording QQ Music has no lyrics of.
func TestStandaloneLyricsQQMusicNoLyrics(t *testing.T) {
	asks := withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{}, qqmusic.ErrNoLyrics
	})
	lrclib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"syncedLyrics":"[00:01.00]From LRCLIB\n[00:04.00]Again"}`))
	}))
	defer lrclib.Close()

	b := lyricsBackend(t)
	if err := b.settingsFile.Update(func(s *settings.Settings) error {
		s.LyricsSources = []settings.LyricsSource{{Key: settings.LyricsLRCLIB}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b.initLyrics()
	b.lrclib.BaseURL = lrclib.URL
	bundle, err := b.Lyrics(context.Background(), oneQQTrack())
	if err != nil || bundle.Lyrics.Source != "LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if asks.Load() != 1 {
		t.Errorf("QQ Music asked %d times", asks.Load())
	}
}

// TestStandaloneLyricsOtherSourcesNeverAskQQMusic keeps QQ Music's request
// count at zero for a track of another source.
func TestStandaloneLyricsOtherSourcesNeverAskQQMusic(t *testing.T) {
	asks := withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{LRC: "[00:01.00]From QQ Music\n[00:05.50]Second line"}, nil
	})
	lrclib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"syncedLyrics":"[00:01.00]From LRCLIB\n[00:04.00]Again"}`))
	}))
	defer lrclib.Close()

	b := lyricsBackend(t)
	if err := b.settingsFile.Update(func(s *settings.Settings) error {
		s.LyricsSources = []settings.LyricsSource{{Key: settings.LyricsLRCLIB}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b.initLyrics()
	b.lrclib.BaseURL = lrclib.URL
	bundle, err := b.Lyrics(context.Background(), media.Track{ID: "bv:1", Source: media.SourceBilibili,
		Title: "Same Title", Artists: []media.Ref{{Name: "Artist"}}, Album: &media.Ref{Name: "Album"}, DurationMs: 200400})
	if err != nil || bundle.Lyrics.Source != "LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if n := asks.Load(); n != 0 {
		t.Errorf("QQ Music asked %d times for a track of another source", n)
	}
}

// TestStandaloneLyricsQQMusicDown logs QQ Music's failure and goes on to the
// other sources rather than show nothing.
func TestStandaloneLyricsQQMusicDown(t *testing.T) {
	withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{}, errors.New("qqmusic: QQ Music answered HTTP 429")
	})
	lrclib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"syncedLyrics":"[00:01.00]From LRCLIB\n[00:04.00]Again"}`))
	}))
	defer lrclib.Close()

	b := lyricsBackend(t)
	if err := b.settingsFile.Update(func(s *settings.Settings) error {
		s.LyricsSources = []settings.LyricsSource{{Key: settings.LyricsLRCLIB}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b.initLyrics()
	b.lrclib.BaseURL = lrclib.URL
	bundle, err := b.Lyrics(context.Background(), oneQQTrack())
	if err != nil || bundle.Lyrics.Source != "LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", bundle.Lyrics, err)
	}
}
