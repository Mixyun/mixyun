package main

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestColdStartCLIPlayPluginTrackBeforeSources(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	t.Setenv("MIXMUSIC_SILENT", "1")
	dirs, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	installMockJSPlugin(t, dirs.Data, "mockjs")

	b, err := NewStandalone(dirs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Flush()
	if err := b.settingsFile.Update(func(st *settings.Settings) error {
		st.SourcesOff = append([]string(nil), settings.MusicSources...)
		st.EnabledPlugins = []string{"mockjs"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	startStandaloneIPC(t, dirs, b)

	trackID := media.PluginSourceID("mockjs", "demo", "js-1")
	// No sources/search call first: the plugin host has not synced yet.
	var out, errOut bytes.Buffer
	if code := command(t.Context(), []string{"play", "--id", trackID, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("cold play --id exit %d: out=%s err=%s", code, out.String(), errOut.String())
	}
	var res control.Response
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || !res.OK || res.Status == nil || res.Status.Track == nil || res.Status.Track.ID != trackID {
		t.Fatalf("cold play --id response = %+v, %v", res, err)
	}
	// queue add / queue next must also sync before checking the plugin source.
	for _, args := range [][]string{
		{"queue", "add", media.PluginSourceID("mockjs", "demo", "js-2"), "--json"},
		{"queue", "next", media.PluginSourceID("mockjs", "demo", "js-3"), "--json"},
	} {
		out.Reset()
		errOut.Reset()
		if code := command(t.Context(), args, &out, &errOut); code != 0 {
			t.Fatalf("%v exit %d: out=%s err=%s", args, code, out.String(), errOut.String())
		}
	}
}

func TestRemoteSearchFuncsRecordsSourceFetchError(t *testing.T) {
	dirs := paths.Dirs{Data: t.TempDir()}
	stop, err := control.Listen(dirs.Data, "desktop", control.Service{})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	rb := &RemoteBackend{dirs: dirs, set: settings.Default(), canSearch: true}
	fn := rb.SearchFuncs("")
	if fn.Error == nil {
		t.Fatal("fetchSources failure was not recorded on SearchFuncs")
	}
	if len(fn.Sources()) != 0 {
		t.Fatalf("unexpected sources on failure: %v", fn.Sources())
	}
}

func TestRemotePluginTrackNativeLyrics(t *testing.T) {
	dirs := paths.Dirs{Data: t.TempDir()}
	pluginSrc := media.PluginSource("mock", "demo")
	trackID := media.PluginSourceID("mock", "demo", "t1")
	seen := make(chan media.Track, 1)
	stop, err := control.Listen(dirs.Data, "desktop", control.Service{
		Lyrics: func(_ context.Context, tr media.Track) (control.LyricSource, error) {
			seen <- tr
			return control.LyricSource{Lyrics: lyrics.Lyrics{
				Synced: true,
				Source: "Mock Demo",
				Lines:  []lyrics.Line{{TimeMs: 1000, Text: "plugin native lyric"}},
			}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	rb := &RemoteBackend{dirs: dirs, set: settings.Default()}
	rb.initLyrics()
	track := media.Track{
		ID:         trackID,
		Source:     pluginSrc,
		Title:      "Plugin Song",
		Artists:    []media.Ref{{Name: "Plugin Artist"}},
		Album:      &media.Ref{Name: "Plugin Album"},
		DurationMs: 123000,
	}
	bundle, err := rb.Lyrics(context.Background(), track)
	if err != nil || len(bundle.Lyrics.Lines) != 1 || bundle.Lyrics.Lines[0].Text != "plugin native lyric" {
		t.Fatalf("remote plugin lyrics = %+v, %v", bundle.Lyrics, err)
	}
	got := <-seen
	if got.ID != trackID || got.Title != "Plugin Song" || got.ArtistNames() != "Plugin Artist" || got.Album == nil || got.Album.Name != "Plugin Album" || got.DurationMs != 123000 {
		t.Fatalf("desktop got track %+v", got)
	}
}
