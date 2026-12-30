package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

func TestAnalysePluginStream(t *testing.T) {
	flac, err := os.ReadFile("../../flac/testdata/stereo-16.flac")
	if err != nil {
		t.Fatal(err)
	}
	old := pluginAudioClient
	pluginAudioClient = func([]string) *http.Client {
		return &http.Client{Transport: &pluginRangeTransport{data: flac, contentType: "audio/flac"}}
	}
	t.Cleanup(func() { pluginAudioClient = old })

	a := newQuietApp(t, nil)
	calls := 0
	remove, err := a.PluginSources().Register("kugou", "Kugou", "kugou", "Kugou", []string{"*.kugou.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(_ context.Context, tr media.Track) (pluginsources.Audio, error) {
			calls++
			return pluginsources.Audio{URL: "https://audio.kugou.com/track.flac", MimeType: "audio/flac", TrackID: tr.ID}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	track := media.Track{ID: media.PluginSourceID("kugou", "kugou", "ABC"), Source: media.PluginSource("kugou", "kugou"), Title: "Song"}
	p := &Player{a: a}
	data, err := p.AnalyseTrackAudio(t.Context(), track, nil, TrackInfo{Plays: PlaysEngine})
	if err != nil {
		t.Fatal(err)
	}
	if data.Format.Container != "FLAC" || data.Format.Codec != "FLAC" || data.Format.BitDepth != 16 ||
		data.Format.SampleRate != 44100 || data.Format.Channels != 2 || data.Frames == 0 || len(data.Columns) == 0 {
		t.Fatalf("plugin analysis: %+v", data)
	}
	if calls != 1 {
		t.Fatalf("source resolved %d times, want 1", calls)
	}

	// While playing, the analysis reads the same held address without
	// resolving the track again.
	src, err := p.PrepareStream(t.Context(), track)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("prepare resolved %d times, want 2", calls)
	}
	now := &player.Source{Mode: player.ModeStream, URL: src.URL, Track: track}
	data, err = p.AnalyseTrackAudio(t.Context(), track, now, TrackInfo{Plays: PlaysEngine, Playing: true})
	if err != nil || data.Format.Codec != "FLAC" || data.Frames == 0 {
		t.Fatalf("held plugin analysis: %+v, %v", data, err)
	}
	if calls != 2 {
		t.Fatalf("held analysis resolved again: %d calls", calls)
	}
}

func TestAnalyseYouTubeStream(t *testing.T) {
	webm, err := os.ReadFile("../../webm/testdata/stereo-cues-front.webm")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "audio.webm", time.Time{}, bytes.NewReader(webm))
	}))
	t.Cleanup(srv.Close)

	a := newQuietApp(t, nil)
	a.resolver.Direct = nil
	a.resolver.Run = func(context.Context, ...string) ([]byte, error) {
		return fmt.Appendf(nil, `{"url": "%s/audio?expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d, "duration": 3}`,
			srv.URL, time.Now().Add(6*time.Hour).Unix(), len(webm)), nil
	}
	tr := ytTrack("aaaaaaaaaaa")
	data, err := (&Player{a: a}).AnalyseTrackAudio(t.Context(), tr, nil, TrackInfo{Plays: PlaysEngine})
	if err != nil {
		t.Fatal(err)
	}
	if data.Format.Container != "WebM" || data.Format.Codec != "Opus" || data.Format.SampleRate != 48000 ||
		data.Format.Channels != 2 || data.Frames == 0 || len(data.Columns) == 0 {
		t.Fatalf("stream analysis: %+v", data)
	}
}

func TestAnalyseStreamUnavailable(t *testing.T) {
	a := newQuietApp(t, nil)
	p := &Player{a: a}
	spotify := media.Track{ID: "sp:teardrop", Source: media.SourceSpotify, Title: "Teardrop"}
	if _, err := p.AnalyseTrackAudio(t.Context(), spotify, nil, TrackInfo{Plays: PlaysConnect}); !errors.Is(err, ErrAnalysisUnavailable) {
		t.Fatalf("Spotify Connect: %v", err)
	}
	live := ytTrack("bbbbbbbbbbb")
	if _, err := p.AnalyseTrackAudio(t.Context(), live, nil, TrackInfo{Plays: PlaysEngine, Stream: &TrackStream{Codec: "AAC", Container: "ADTS", Live: true}}); !errors.Is(err, ErrAnalysisUnavailable) {
		t.Fatalf("live stream: %v", err)
	}
}
