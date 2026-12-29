package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

func TestAudioInspectorMenu(t *testing.T) {
	s := newTestShell(t)
	path, err := filepath.Abs("../../ogg/testdata/tone.ogg")
	if err != nil {
		t.Fatal(err)
	}
	track := media.Track{Source: media.SourceFile, ID: localfiles.TrackID(path), Title: "Stereo test signal"}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-x", Title: "Test", Source: media.SourceFile, Tracks: []media.Track{track}}}
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	if err := tt.RightClick(track.Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.AudioInspectorAction()); err != nil {
		t.Fatal(err, tt.Menu())
	}
	until(t, s, tt, "analysis", func() bool { return tt.HasText(locales.AudioInspectorPeak()) })
	if !hasAll(t, tt, "Spectrogram", "Integrated loudness", "RMS", "0 Hz", "2.00 s") {
		t.Fatal(tt.Texts())
	}
	if _, ok := s.st.Current(); ok {
		t.Fatal("inspection started playback")
	}
	tt.Advance(time.Second)
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		shot(t, tt, dir, "analysis")
	}
	click(t, s, tt, "Time zoom")
	if !tt.HasText("2×") || tt.HasText("2.00 s") {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, "Next section")
	if !tt.HasText("2.00 s") {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, "close")
	if s.inspector.request.Peek() != nil || s.inspector.cancel != nil || tt.HasText("Spectrogram") {
		t.Fatal("analysis retained after closing")
	}
}

func TestAudioInspectorStreamAndRetry(t *testing.T) {
	s := newTestShell(t)
	withTrackInfo(t, app.TrackInfo{Stream: &app.TrackStream{Codec: "Opus"}}, app.TrackInfo{Stream: &app.TrackStream{Codec: "Opus"}}, app.TrackInfo{File: &app.TrackFile{Kind: app.FileCache, Path: "../../flac/testdata/mono-24.flac"}})
	tt := testerOf(t, s, 440, 640)
	s.showTrackInfo(testTracks[1])
	until(t, s, tt, "track info", func() bool { return tt.HasText("Opus") })
	click(t, s, tt, "audio analysis")
	until(t, s, tt, "no file", func() bool { return tt.HasText(locales.AudioInspectorNoFile()) })
	if tt.HasText("Spectrogram") || tt.HasText(locales.AudioInspectorLive()) {
		t.Fatal("stream has no signal")
	}
	click(t, s, tt, "Check again")
	until(t, s, tt, "cached file", func() bool { return tt.HasText("48.0 kHz") })
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.inspector.request.Peek() != nil || s.inspector.open.Peek() {
		t.Fatal("Escape did not stop analysis")
	}
}

func TestAudioInspectorOnlineStream(t *testing.T) {
	s := newTestShell(t)
	format := audio.Format{Container: "FLAC", Codec: "FLAC", SampleRate: 44100, BitDepth: 24, Channels: 2, Duration: 2 * time.Second}
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, Engine: &audio.Loaded{Ready: true, Format: format}})
	analysis := &audio.FileAnalysis{Format: format, Frames: 4096, FramesPerColumn: 1024, Columns: make([]audio.AnalysisColumn, 4)}
	called := 0
	was := analyseStreamAudio
	analyseStreamAudio = func(_ *shell, _ context.Context, _ media.Track, now *player.Source, info app.TrackInfo) (*audio.FileAnalysis, error) {
		called++
		if info.File != nil || now != nil {
			t.Errorf("online analysis got file %+v, now %+v", info.File, now)
		}
		return analysis, nil
	}
	t.Cleanup(func() { analyseStreamAudio = was })
	tt := tester(t, s)
	s.inspectAudio(testTracks[0])
	until(t, s, tt, "online analysis", func() bool { return tt.HasText(locales.AudioInspectorPeak()) })
	if called != 1 || !hasAll(t, tt, locales.AudioInspectorStream(), "Spectrogram", "FLAC", "24-bit", "44.1 kHz", "Stereo") {
		t.Fatalf("online analysis (%d calls): %v", called, tt.Texts())
	}
	if s.inspector.request.Peek().info.File != nil {
		t.Fatal("online analysis was shown as a file")
	}
}

func TestAudioInspectorStreamFailureRetriesOnline(t *testing.T) {
	s := newTestShell(t)
	format := audio.Format{Container: "FLAC", Codec: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2}
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine})
	analysis := &audio.FileAnalysis{Format: format, Frames: 4096, FramesPerColumn: 1024, Columns: make([]audio.AnalysisColumn, 4)}
	calls := 0
	was := analyseStreamAudio
	analyseStreamAudio = func(_ *shell, _ context.Context, _ media.Track, _ *player.Source, _ app.TrackInfo) (*audio.FileAnalysis, error) {
		calls++
		if calls == 1 {
			return nil, os.ErrDeadlineExceeded
		}
		return analysis, nil
	}
	t.Cleanup(func() { analyseStreamAudio = was })
	tt := tester(t, s)
	s.inspectAudio(testTracks[0])
	until(t, s, tt, "stream error", func() bool { return tt.HasText(locales.AudioInspectorFailed()) })
	if tt.HasText("Spectrogram") || calls != 1 {
		t.Fatalf("failed stream (%d calls): %v", calls, tt.Texts())
	}
	click(t, s, tt, "Check again")
	until(t, s, tt, "stream analysed", func() bool { return tt.HasText(locales.AudioInspectorPeak()) })
	if calls != 2 || !tt.HasText(locales.AudioInspectorStream()) {
		t.Fatalf("retried stream (%d calls): %v", calls, tt.Texts())
	}
}

func TestAudioInspectorMissingFile(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	s.inspectAudio(media.Track{Source: media.SourceFile, ID: localfiles.TrackID(filepath.Join(t.TempDir(), "missing.wav")), Title: "missing"})
	until(t, s, tt, "read error", func() bool { return tt.HasText(locales.AudioInspectorFailed()) })
	if tt.HasText("Spectrogram") {
		t.Fatal("unreadable source showed a chart")
	}
}

func TestAudioInspectorLiveFollowsSource(t *testing.T) {
	s := newTestShell(t)
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, Engine: &audio.Loaded{Ready: true, Rate: 48000, Format: audio.Format{Codec: "AAC", SampleRate: 44100}}})
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
	tt := tester(t, s)
	s.inspectAudio(testTracks[0])
	until(t, s, tt, "live spectrum", func() bool { return tt.HasText(locales.AudioInspectorLive()) })
	if !tt.HasText("24 kHz") || tt.HasText(locales.AudioInspectorPeak()) {
		t.Fatal(tt.Texts())
	}
	s.p.PlayTracks(testTracks, 1)
	s.settle(t, func(st player.State) bool { return st.Index == 1 && st.Playing })
	until(t, s, tt, "old spectrum removed", func() bool { return !tt.HasText(locales.AudioInspectorLive()) })
}

func TestAudioInspectorCue(t *testing.T) {
	s := newTestShell(t)
	path, err := filepath.Abs("../../flac/testdata/stereo-16.flac")
	if err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	s.inspectAudio(media.Track{Source: media.SourceFile, ID: localfiles.CueTrackID(path, 3, 9), Title: "Cue"})
	until(t, s, tt, "cue analysis", func() bool { return tt.HasText(locales.AudioInspectorPeak()) })
	if a := s.inspector.request.Peek().data; a.Frames != 3528 || !tt.HasText("0.08 s") {
		t.Fatal(a.Frames, tt.Texts())
	}
}

func TestAudioInspectorCancelPending(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	started, done := make(chan struct{}), make(chan struct{})
	old := trackInfoOf
	trackInfoOf = func(_ *shell, ctx context.Context, _ media.Track, _ *player.Source) (app.TrackInfo, error) {
		close(started)
		<-ctx.Done()
		close(done)
		return app.TrackInfo{}, ctx.Err()
	}
	t.Cleanup(func() { s.inspector.stop(); trackInfoOf = old })
	s.inspectAudio(testTracks[0])
	tt.Frame()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("scan did not start")
	}
	click(t, s, tt, "close")
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("scan still running")
	}
	if s.inspector.request.Peek() != nil {
		t.Fatal("retained scan after cancellation")
	}
}

func TestAudioInspectorRaster(t *testing.T) {
	a := &audio.FileAnalysis{Format: audio.Format{Channels: 2}, Columns: make([]audio.AnalysisColumn, 2048)}
	a.Columns[1].Spectrum[99] = 255
	a.Columns[1].Wave[0].Min = -1
	for _, tc := range []struct {
		pixels        float32
		width, height int
	}{{1, 720, 206}, {2, 1440, 412}, {3, 2048, 512}} {
		chart := drawAnalysis(a, timeView{zoom: 1}, 0, len(a.Columns), tc.pixels)
		if w, h := chart.spectrum.Size(); w != tc.width || h != tc.height {
			t.Fatalf("scale %.1f: got %dx%d", tc.pixels, w, h)
		}
	}
	if a.Columns[0].Spectrum[99] != 0 || a.Columns[0].Wave[0].Min != 0 {
		t.Fatal("overview changed data for zoom")
	}
}
