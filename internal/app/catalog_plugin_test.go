package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestCatalogSearchBuiltinExcludesPluginSources(t *testing.T) {
	dir := t.TempDir()
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"),
		LogsDir: filepath.Join(dir, "logs"), Builtin: builtin.FS, Version: "0.5.0"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	// No built-in service is asked in this test.
	if err := a.settings.Update(func(st *settings.Settings) error {
		st.SourcesOff = append([]string(nil), settings.MusicSources...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var calls int
	source := media.PluginSource("kugou", "kugou")
	remove, err := a.PluginSources().Register("kugou", "Kugou", "kugou", "Kugou Music", []string{"*.kugou.com"},
		func(ctx context.Context, q string) ([]media.Track, error) {
			calls++
			// A source callback may call api.catalog.search: the catalog
			// binding uses SearchBuiltin and must never recurse here.
			if _, err := (&Catalog{a: a}).SearchBuiltin(ctx, q); err != nil {
				return nil, err
			}
			return []media.Track{{ID: media.PluginSourceID("kugou", "kugou", "ABC"), Source: source, Title: "Song", DurationMs: 1000}}, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg"}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()

	ctx := context.Background()
	builtinRes, err := (&Catalog{a: a}).SearchBuiltin(ctx, "晴天")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 || len(builtinRes.Additional[source].Tracks) != 0 {
		t.Fatalf("SearchBuiltin asked the plugin: calls=%d, res=%+v", calls, builtinRes.Additional)
	}
	res, err := (&Catalog{a: a}).search(ctx, "晴天")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("the source callback ran %d times", calls)
	}
	if tracks := res.Additional[source].Tracks; len(tracks) != 1 || tracks[0].ID != "pl:kugou/kugou:ABC" {
		t.Fatalf("plugin results missing from a normal search: %+v", res.Additional)
	}

	service := playerServices{a}
	for _, private := range []media.Source{media.SourceFile, media.SourceNAS, media.SourceJellyfin, media.SourceNavidrome, source} {
		service.FallbackTracks(ctx, media.Track{Title: "Private", Source: private}, false)
	}
	if calls != 1 {
		t.Fatal("fallback sent a private query or retried the failed provider")
	}
	tracks := service.FallbackTracks(ctx, media.Track{Title: "Song", Source: media.SourceYouTube}, false)
	if calls != 2 || len(tracks) != 1 || tracks[0].Source != source {
		t.Fatalf("fallback plugin results: %v, calls %d", tracks, calls)
	}
	if len(a.library.Searches()) != 0 {
		t.Fatal("automatic lookup wrote search history")
	}
}
