package main

import (
	"context"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
)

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
