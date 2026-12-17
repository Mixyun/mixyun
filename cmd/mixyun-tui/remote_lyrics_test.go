package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// remoteLyricsBackend is a remote backend of a session that is never
// dialed: only its settings and its lyrics sources matter here.
func remoteLyricsBackend(t *testing.T, set settings.Settings) *RemoteBackend {
	t.Helper()
	r := &RemoteBackend{set: set}
	r.initLyrics()
	return r
}

// lrclibAnswers is an LRCLIB of two synced lines, asked from the backend's
// LRCLIB client.
func lrclibAnswers(t *testing.T, r *RemoteBackend, asks *atomic.Int32) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asks != nil {
			asks.Add(1)
		}
		w.Write([]byte(`{"syncedLyrics":"[00:01.00]From LRCLIB\n[00:04.00]Again"}`))
	}))
	t.Cleanup(srv.Close)
	r.lrclib.BaseURL = srv.URL
}

// lrclibOnly asks LRCLIB alone, so a test sees which source answered.
func lrclibOnly(set *settings.Settings) {
	set.Lyrics.LyricsSources = []settings.LyricsSource{{Key: settings.LyricsLRCLIB}}
}

// TestRemoteLyricsQQMusicOwn shows a QQ Music track's own lyrics in the
// remote TUI, as the standalone TUI of the same machine shows them: they are
// of that recording, not of a match elsewhere. The one answer is asked once.
func TestRemoteLyricsQQMusicOwn(t *testing.T) {
	asked := ""
	asks := withQQLyrics(t, func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		asked = mid
		return qqmusic.SongLyrics{MID: mid, LRC: "[00:01.00]From QQ Music\n[00:05.50]Second line"}, nil
	})
	var lrclibAsks atomic.Int32

	set := settings.Default()
	lrclibOnly(&set)
	r := remoteLyricsBackend(t, set)
	lrclibAnswers(t, r, &lrclibAsks)

	bundle, err := r.Lyrics(context.Background(), oneQQTrack())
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
	if n := lrclibAsks.Load(); n != 0 {
		t.Errorf("LRCLIB asked %d times for lyrics QQ Music has", n)
	}

	// The standalone TUI of the same machine shows the same lyrics of the
	// same track, from the same one answer.
	standalone := lyricsBackend(t)
	want, err := standalone.Lyrics(context.Background(), oneQQTrack())
	if err != nil {
		t.Fatalf("standalone lyrics: %v", err)
	}
	if want.Lyrics.Source != bundle.Lyrics.Source || len(want.Lyrics.Lines) != len(bundle.Lyrics.Lines) ||
		want.Lyrics.Lines[1].Text != bundle.Lyrics.Lines[1].Text {
		t.Errorf("remote %+v, standalone %+v", bundle.Lyrics, want.Lyrics)
	}
}

// TestRemoteLyricsQQMusicOff asks QQ Music nothing while its source is off,
// and shows what the other sources have.
func TestRemoteLyricsQQMusicOff(t *testing.T) {
	asks := withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{LRC: "[00:01.00]From QQ Music\n[00:05.50]Second line"}, nil
	})

	set := settings.Default()
	lrclibOnly(&set)
	set.Customize.SourcesOff = append(set.Customize.SourcesOff, settings.SourceQQMusic)
	r := remoteLyricsBackend(t, set)
	lrclibAnswers(t, r, nil)

	bundle, err := r.Lyrics(context.Background(), oneQQTrack())
	if err != nil || bundle.Lyrics.Source != "LRCLIB" || bundle.Lyrics.Lines[0].Text != "From LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if n := asks.Load(); n != 0 {
		t.Errorf("QQ Music, switched off, asked %d times", n)
	}
}

// TestRemoteLyricsQQMusicNoLyrics falls back to the other sources for a
// recording QQ Music has no lyrics of.
func TestRemoteLyricsQQMusicNoLyrics(t *testing.T) {
	asks := withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{}, qqmusic.ErrNoLyrics
	})

	set := settings.Default()
	lrclibOnly(&set)
	r := remoteLyricsBackend(t, set)
	lrclibAnswers(t, r, nil)

	bundle, err := r.Lyrics(context.Background(), oneQQTrack())
	if err != nil || bundle.Lyrics.Source != "LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if n := asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times", n)
	}
}

// TestRemoteLyricsQQMusicDown goes on to the other sources rather than show
// nothing when QQ Music fails, as the standalone TUI does.
func TestRemoteLyricsQQMusicDown(t *testing.T) {
	asks := withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{}, errors.New("qqmusic: QQ Music answered HTTP 429")
	})

	set := settings.Default()
	lrclibOnly(&set)
	r := remoteLyricsBackend(t, set)
	lrclibAnswers(t, r, nil)

	bundle, err := r.Lyrics(context.Background(), oneQQTrack())
	if err != nil || bundle.Lyrics.Source != "LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if n := asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times", n)
	}
}

// TestRemoteLyricsQQMusicTranslation shows QQ Music's own translation of its
// lyrics under them, from the one answer the lyrics came in.
func TestRemoteLyricsQQMusicTranslation(t *testing.T) {
	lrc := "[00:01.20]ああ サンプル\n[00:04.50]いい サンプル"
	trans := "[00:01.20]啊 示例\n[00:04.50]好 示例"
	withQQLyrics(t, func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{MID: mid, LRC: lrc, Translation: trans}, nil
	})

	set := settings.Default()
	lrclibOnly(&set)
	set.Lyrics.LyricsTranslate = []string{"ja"}
	r := remoteLyricsBackend(t, set)

	bundle, err := r.Lyrics(context.Background(), oneQQTrack())
	if err != nil {
		t.Fatalf("lyrics: %v", err)
	}
	if len(bundle.Translations) != 2 || bundle.Translations[0] != "啊 示例" || bundle.Translations[1] != "好 示例" {
		t.Errorf("translations = %q, lyrics %+v", bundle.Translations, bundle.Lyrics)
	}
}

// TestRemoteLyricsOtherSourceNeverAsksQQMusic keeps QQ Music's request count
// at zero for a track of another source.
func TestRemoteLyricsOtherSourceNeverAsksQQMusic(t *testing.T) {
	asks := withQQLyrics(t, func(context.Context, string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{LRC: "[00:01.00]From QQ Music\n[00:05.50]Second line"}, nil
	})

	set := settings.Default()
	lrclibOnly(&set)
	r := remoteLyricsBackend(t, set)
	lrclibAnswers(t, r, nil)

	track := media.Track{ID: media.PluginSourceID("test", "test", "1"), Source: media.PluginSource("test", "test"), Title: "Same Title",
		Artists: []media.Ref{{Name: "Artist"}}, Album: &media.Ref{Name: "Album"}, DurationMs: 200400}
	bundle, err := r.Lyrics(context.Background(), track)
	if err != nil || bundle.Lyrics.Source != "LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", bundle.Lyrics, err)
	}
	if n := asks.Load(); n != 0 {
		t.Errorf("QQ Music asked %d times for a track of another source", n)
	}
}

// TestRemoteLyricsCanceled keeps a canceled ask an error, never the lyrics of
// the track played before.
func TestRemoteLyricsCanceled(t *testing.T) {
	withQQLyrics(t, func(ctx context.Context, _ string) (qqmusic.SongLyrics, error) {
		<-ctx.Done()
		return qqmusic.SongLyrics{}, ctx.Err()
	})

	set := settings.Default()
	lrclibOnly(&set)
	r := remoteLyricsBackend(t, set)
	// Every source is a local address: a canceled ask reaches none of them.
	for _, base := range []*string{&r.lrclib.BaseURL, &r.unison.BaseURL, &r.betterLyrics.BaseURL} {
		*base = "http://127.0.0.1:1"
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	bundle, err := r.Lyrics(ctx, oneQQTrack())
	if err == nil {
		t.Fatalf("canceled ask returned lyrics %+v", bundle.Lyrics)
	}
	if bundle.Lyrics.Source != "" || len(bundle.Lyrics.Lines) != 0 {
		t.Errorf("canceled ask returned %+v", bundle.Lyrics)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("canceled ask took %v", time.Since(start))
	}
}
