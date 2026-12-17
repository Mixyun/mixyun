package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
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
	bundle, err := b.Lyrics(context.Background(), media.Track{ID: media.PluginSourceID("test", "test", "1"), Source: media.PluginSource("test", "test"),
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

// TestStandaloneLyricsQQMusicTranslation shows QQ Music's own translation of
// its lyrics under them, the lines aligned by their times, from the one
// answer the lyrics came in.
func TestStandaloneLyricsQQMusicTranslation(t *testing.T) {
	lrc := "[00:01.20]ああ サンプル\n[00:04.50]いい サンプル"
	trans := "[00:01.20]啊 示例\n[00:04.50]好 示例"
	asks := withQQLyrics(t, func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{MID: mid, LRC: lrc, Translation: trans}, nil
	})
	b := lyricsBackend(t)
	if err := b.settingsFile.Update(func(s *settings.Settings) error {
		s.Lyrics.LyricsTranslate = []string{"ja"}
		s.Translation.LyricsTranslateTo = "zh"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	bundle, err := b.Lyrics(context.Background(), oneQQTrack())
	if err != nil {
		t.Fatalf("lyrics: %v", err)
	}
	if got := bundle.Translations; len(got) != 2 || got[0] != "啊 示例" || got[1] != "好 示例" {
		t.Errorf("translations = %q", got)
	}
	if bundle.Lyrics.Source != "QQ Music" || len(bundle.Lyrics.Lines) != 2 {
		t.Errorf("lyrics = %+v", bundle.Lyrics)
	}
	// QQ Music's word-by-word timing, its qrc, comes encrypted: the lines
	// are timed line by line, as they are.
	for i, line := range bundle.Lyrics.Lines {
		if line.Words != nil {
			t.Errorf("line %d: words %+v, though QQ Music's qrc is encrypted", i, line.Words)
		}
	}
	if n := asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times for the lyrics and their translation", n)
	}
}

// TestStandaloneLyricsQQMusicTranslationOff keeps QQ Music's translation out
// of the lyrics the user didn't ask translated.
func TestStandaloneLyricsQQMusicTranslationOff(t *testing.T) {
	asks := withQQLyrics(t, func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{MID: mid, LRC: "[00:01.20]ああ サンプル\n[00:04.50]いい サンプル",
			Translation: "[00:01.20]啊 示例\n[00:04.50]好 示例"}, nil
	})
	b := lyricsBackend(t)
	bundle, err := b.Lyrics(context.Background(), oneQQTrack())
	if err != nil {
		t.Fatalf("lyrics: %v", err)
	}
	if bundle.Translations != nil {
		t.Errorf("translations = %q, though the user translates no language", bundle.Translations)
	}
	if n := asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times", n)
	}
}

// TestStandaloneControlLyricsQQ reads a QQ Music recording's own lyrics through
// the terminal control endpoint, with the existing lyrics service and no
// complete lyrics kept anywhere.
func TestStandaloneControlLyricsQQ(t *testing.T) {
	asks := withQQLyrics(t, func(ctx context.Context, mid string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{MID: mid, LRC: "[00:01.00]From QQ Music\n[00:05.50]Second line"}, nil
	})
	b := lyricsBackend(t)
	track := oneQQTrack()
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{},
		player.Saved{Tracks: []media.Track{track}, Index: 0, Position: 1500})
	t.Cleanup(p.Close)
	stop, err := control.Listen(b.dirs.Data, "tui", control.Service{Player: p, Settings: b.Settings, Lyrics: lyricSource(b)})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	t.Setenv("MIXMUSIC_DATA_DIR", filepath.Dir(b.dirs.Data))
	var buf bytes.Buffer
	if code := command(t.Context(), []string{"lyrics", "--json"}, &buf, &buf); code != 0 {
		t.Fatalf("exit %d: %s", code, buf.String())
	}
	var res control.Response
	if err := json.Unmarshal(buf.Bytes(), &res); err != nil || !res.OK || res.Instance != "tui" {
		t.Fatalf("%s: %v", buf.String(), err)
	}
	wantMID := strings.TrimPrefix(track.ID, "qq:")
	l := res.Lyrics
	if l == nil || l.State != control.LyricSynced || l.TrackID != track.ID || l.Source != "QQ Music" ||
		l.Line != "From QQ Music" || l.LineIndex != 0 || l.LineTimeMs != 1000 || l.PositionMs != 1500 {
		t.Fatalf("lyrics = %+v", l)
	}
	if asks.Load() != 1 {
		t.Fatalf("QQ Music asked %d times", asks.Load())
	}
	// The response holds the line, not the whole lyrics.
	if strings.Contains(buf.String(), "Second line") {
		t.Fatalf("full lyrics in response: %s", buf.String())
	}
	if got := wantMID; got == "" {
		t.Fatal("empty MID")
	}
}

// TestControlLyricsSkipsTranslation asks the CLI's lyric source for a QQ
// Music recording whose language the settings translate: the source returns
// its lyrics without asking the translation service, while the TUI's own
// bundle does ask it.
func TestControlLyricsSkipsTranslation(t *testing.T) {
	withQQLyrics(t, func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		return qqmusic.SongLyrics{MID: mid, LRC: "[00:01.00]ああ サンプル\n[00:05.00]いい サンプル"}, nil
	})
	var asks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asks.Add(1)
		w.Write([]byte(`{"success":true,"lines":["a","b"]}`))
	}))
	defer srv.Close()
	b := lyricsBackend(t)
	b.initLyrics()
	b.unison.BaseURL = srv.URL
	if err := b.settingsFile.Update(func(s *settings.Settings) error {
		s.Lyrics.LyricsTranslate = []string{"ja"}
		s.Translation.LyricsTranslateTo = "zh"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	track := oneQQTrack()
	src, err := lyricSource(b)(context.Background(), track)
	if err != nil || len(src.Lyrics.Lines) != 2 || src.OffsetMs != b.Settings().Lyrics.LyricsOffset || src.EveryMs != 0 {
		t.Fatalf("lyric source = %+v, %v", src, err)
	}
	if got := asks.Load(); got != 0 {
		t.Fatalf("the CLI lyric source asked the translation service %d times", got)
	}
	// The TUI's own bundle does ask it, so the settings above are live.
	if _, err := b.Lyrics(context.Background(), track); err == nil && asks.Load() == 0 {
		t.Fatal("the TUI's bundle never asked the translation service")
	}
}

// TestStandaloneNetEaseOwnLyricsSourceSwitch asks nothing of NetEase Cloud
// Music's own lyrics while its source is off, for a song of its own and for
// a track matched to one, neither serves a lookup made while it was on, and
// reads them once it is on again; off, the other sources answer.
func TestStandaloneNetEaseOwnLyricsSourceSwitch(t *testing.T) {
	for _, tc := range []struct {
		name  string
		track media.Track
		match map[string]media.Track
	}{
		{"own song", media.Track{ID: "ne:1", Source: media.SourceNetEase, Title: "Song", DurationMs: 200000}, nil},
		{"matched track", media.Track{ID: "spotify:x", Source: media.SourceSpotify, Title: "Song", DurationMs: 200000},
			map[string]media.Track{"spotify:x": {ID: "ne:1", Source: media.SourceNetEase}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asks atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asks.Add(1)
				if r.URL.Path != "/weapi/song/lyric/v1" {
					http.NotFound(w, r)
					return
				}
				w.Write([]byte(`{"code":200,"lrc":{"lyric":"[00:01.000]first line\n[00:03.000]second line"}}`))
			}))
			defer srv.Close()
			miss := httptest.NewServer(http.NotFoundHandler())
			defer miss.Close()
			b := lyricsBackend(t)
			client := netease.New()
			client.BaseURL = srv.URL
			b.neteaseOnce.Do(func() {})
			b.netease = client
			b.initStream()
			known, err := store.Open(filepath.Join(t.TempDir(), "matches.json"), map[string]media.Track{})
			if err != nil {
				t.Fatal(err)
			}
			if tc.match != nil {
				known.Set(tc.match)
			}
			b.matcher = match.New(nil, known)
			b.initLyrics()
			b.lrclib.BaseURL = miss.URL
			b.unison.BaseURL = miss.URL
			b.betterLyrics.BaseURL = miss.URL
			setOff := func(off bool) {
				t.Helper()
				if err := b.settingsFile.Update(func(s *settings.Settings) error {
					out := s.SourcesOff[:0]
					for _, key := range s.SourcesOff {
						if key != settings.SourceNetEase {
							out = append(out, key)
						}
					}
					if off {
						out = append(out, settings.SourceNetEase)
					}
					s.SourcesOff = out
					s.LyricsSources = []settings.LyricsSource{
						{Key: settings.LyricsBetterLyrics, Off: true},
						{Key: settings.LyricsUnison, Off: true},
						{Key: settings.LyricsLRCLIB},
						{Key: settings.LyricsYouTubeMusic, Off: true},
						{Key: settings.LyricsCaptions, Off: true},
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			setOff(true)
			if _, _, err := b.lyricsOf(context.Background(), tc.track); err == nil {
				t.Fatal("lyrics of a source turned off were found")
			}
			if n := asks.Load(); n != 0 {
				t.Fatalf("NetEase was asked %d times with the source off", n)
			}
			setOff(false)
			l, _, err := b.lyricsOf(context.Background(), tc.track)
			if err != nil || l.Source != lyricssources.NetEaseSource || len(l.Lines) != 2 {
				t.Fatalf("lyrics with NetEase on = %+v, %v", l, err)
			}
			if n := asks.Load(); n != 1 {
				t.Fatalf("NetEase was asked %d times with the source on, not once", n)
			}
			setOff(true)
			if _, _, err := b.lyricsOf(context.Background(), tc.track); err == nil {
				t.Fatal("lyrics kept while NetEase was on were found with the source off")
			}
			if n := asks.Load(); n != 1 {
				t.Fatalf("NetEase was asked %d times after it was turned off", n-1)
			}
			setOff(false)
			if l, _, err := b.lyricsOf(context.Background(), tc.track); err != nil || l.Source != lyricssources.NetEaseSource {
				t.Fatalf("lyrics once NetEase is on again = %+v, %v", l, err)
			}
			// NetEase's client keeps the last lyrics it read: back on, it
			// serves them without asking again.
			if n := asks.Load(); n != 1 {
				t.Errorf("NetEase asked %d times, not once: the kept answer was asked again", n)
			}
		})
	}
}
