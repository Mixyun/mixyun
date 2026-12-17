package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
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
