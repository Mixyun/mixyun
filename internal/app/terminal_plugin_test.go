package app

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestDesktopTerminalControlPluginSourcesAndRemoteState(t *testing.T) {
	audioData := append([]byte("ID3"), bytes.Repeat([]byte{0x55}, 4096)...)
	oldClient := pluginAudioClient
	pluginAudioClient = func([]string) *http.Client {
		return &http.Client{Transport: &pluginRangeTransport{data: audioData, contentType: "audio/mpeg"}}
	}
	t.Cleanup(func() { pluginAudioClient = oldClient })

	a := newQuietApp(t, nil)
	if err := a.settings.Update(func(st *settings.Settings) error {
		st.SourcesOff = append([]string(nil), settings.MusicSources...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	source := media.PluginSource("mock", "demo")
	track := media.Track{
		ID:         media.PluginSourceID("mock", "demo", "song-1"),
		Source:     source,
		Title:      "Desktop Plugin Song",
		Artists:    []media.Ref{{Name: "Plugin Band"}},
		Album:      &media.Ref{Name: "Plugin LP"},
		DurationMs: 180000,
	}
	remove, err := a.PluginSources().Register("mock", "Mock", "demo", "Mock Demo", []string{"*.example.com"},
		func(_ context.Context, q string) ([]media.Track, error) {
			if strings.Contains(q, "empty") {
				return nil, nil
			}
			return []media.Track{track}, nil
		},
		func(_ context.Context, tr media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{
				URL:        "https://audio.example.com/" + tr.ID + ".mp3",
				MimeType:   "audio/mpeg",
				TrackID:    tr.ID,
				Title:      tr.Title,
				DurationMs: int64(tr.DurationMs),
			}, nil
		},
		pluginsources.Options{SelectQuality: true},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer remove()

	stop, err := a.StartTerminalControl()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	// 1. sources IPC exposes the enabled plugin source.
	srcRes, err := control.Call(t.Context(), a.opts.DataDir, control.Request{Command: "sources"})
	if err != nil || !srcRes.OK {
		t.Fatalf("sources: %+v, %v", srcRes, err)
	}
	if !slices.ContainsFunc(srcRes.Sources, func(s control.Source) bool {
		return s.ID == source && s.Name == "Mock Demo" && s.SelectQuality
	}) {
		t.Fatalf("plugin source missing from IPC sources: %+v", srcRes.Sources)
	}

	// 2. search IPC filtered to the plugin source returns its track.
	searchRes, err := control.Call(t.Context(), a.opts.DataDir, control.Request{
		Command: "search",
		Query:   "hello",
		Source:  source,
	})
	if err != nil || !searchRes.OK || len(searchRes.Tracks) != 1 || searchRes.Tracks[0].ID != track.ID {
		t.Fatalf("plugin search = %+v, %v", searchRes, err)
	}

	// 3. play --id pl:... plays on desktop player and remoteStateOf preserves pl: ID.
	playRes, err := control.Call(t.Context(), a.opts.DataDir, control.Request{
		Command: "play",
		ID:      track.ID,
	})
	if err != nil || !playRes.OK || playRes.Status == nil || playRes.Status.Track == nil || playRes.Status.Track.ID != track.ID {
		t.Fatalf("play --id = %+v, %v", playRes, err)
	}
	waitPlayer(t, a.GoPlayer(), "plugin playing", func(s player.State) bool {
		cur, ok := s.Current()
		return ok && cur.Track.ID == track.ID && s.Playing
	})
	rs := (remoteHost{a: a}).State()
	if rs.Track == nil || rs.Track.ID != track.ID || rs.Track.Source != string(source) {
		t.Fatalf("remote state dropped plugin identity: %+v", rs.Track)
	}

	// 4. Disabling the plugin removes it from IPC sources and refuses search/play.
	remove()
	srcAfter, err := control.Call(t.Context(), a.opts.DataDir, control.Request{Command: "sources"})
	if err != nil || !srcAfter.OK {
		t.Fatalf("sources after disable: %+v, %v", srcAfter, err)
	}
	if slices.ContainsFunc(srcAfter.Sources, func(s control.Source) bool { return s.ID == source }) {
		t.Fatalf("disabled plugin source still listed: %+v", srcAfter.Sources)
	}
	if res, err := control.Call(t.Context(), a.opts.DataDir, control.Request{
		Command: "search", Query: "hello", Source: source,
	}); err != nil || res.OK || !strings.Contains(res.Error, "source disabled") {
		t.Fatalf("disabled search = %+v, %v", res, err)
	}
	if res, err := control.Call(t.Context(), a.opts.DataDir, control.Request{
		Command: "play", ID: track.ID,
	}); err != nil || res.OK || !strings.Contains(res.Error, "source disabled") {
		t.Fatalf("disabled play --id = %+v, %v", res, err)
	}
}
