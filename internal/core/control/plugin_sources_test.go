package control

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func registerTestPluginSource(
	t *testing.T,
	reg *pluginsources.Registry,
	plugin, id, name string,
	search pluginsources.SearchFunc,
) func() {
	t.Helper()
	remove, err := reg.Register(plugin, plugin, id, name, []string{"*.example.com"}, search,
		func(_ context.Context, track media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{
				URL:        "https://cdn.example.com/" + track.ID + ".mp3",
				MimeType:   "audio/mpeg",
				TrackID:    track.ID,
				Title:      track.Title,
				DurationMs: int64(track.DurationMs),
			}, nil
		},
		pluginsources.Options{SelectQuality: true},
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(remove)
	return remove
}

func TestRequestValidatePluginSource(t *testing.T) {
	// Valid plugin source shapes pass validation even without in-process registration
	// so the CLI can forward them to a running desktop or daemon over IPC.
	for _, r := range []Request{
		{Command: "sources"},
		{Command: "search", Query: "lofi", Source: media.PluginSource("kugou", "kugou")},
		{Command: "play", Query: "lofi", Source: media.PluginSource("kugou", "main")},
		{Command: "play", ID: "pl:kugou/kugou:song-1"},
		{Command: "queue-add", ID: "pl:kugou/kugou:song-1"},
	} {
		if err := r.Validate(); err != nil {
			t.Errorf("Validate(%+v) = %v, want nil", r, err)
		}
	}
	for _, r := range []Request{
		{Command: "sources", Query: "x"},
		{Command: "search", Query: "lofi", Source: media.Source("plugin:BAD/ID")},
		{Command: "search", Source: media.PluginSource("kugou", "kugou")},
	} {
		if err := r.Validate(); err == nil {
			t.Errorf("Validate(%+v) = nil, want error", r)
		}
	}
}

func TestControlPluginSourcesSearchPlayAndDisable(t *testing.T) {
	reg := pluginsources.New()
	goodSrc := media.PluginSource("mock", "good")
	badSrc := media.PluginSource("mock", "bad")

	removeGood := registerTestPluginSource(t, reg, "mock", "good", "Mock Good",
		func(_ context.Context, q string) ([]media.Track, error) {
			return []media.Track{{
				ID:         media.PluginSourceID("mock", "good", "track-1"),
				Source:     goodSrc,
				Title:      "Plugin Song " + q,
				Artists:    []media.Ref{{Name: "Plugin Artist"}},
				Album:      &media.Ref{Name: "Plugin Album"},
				DurationMs: 185000,
			}}, nil
		},
	)
	registerTestPluginSource(t, reg, "mock", "bad", "Mock Bad",
		func(context.Context, string) ([]media.Track, error) {
			return nil, errors.New("upstream 503")
		},
	)

	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{})
	t.Cleanup(p.Close)

	prefs := settings.Default()
	clients := Clients{Plugins: reg}
	svc := Service{
		Player:        p,
		Settings:      func() settings.Settings { return prefs },
		PluginSources: reg,
		Lookup:        clients.Lookup,
		Search: func(only media.Source) catalog.SearchFuncs {
			fn := catalog.SearchFuncs{Settings: prefs}
			for _, entry := range reg.List() {
				s := entry.Source
				if only != "" && only != s {
					continue
				}
				fn.Register(s, func(ctx context.Context, q string) (media.SearchResults, error) {
					tracks, err := reg.Search(ctx, s, q)
					res := catalog.EmptyResults()
					res.Tracks = tracks
					return res, err
				})
			}
			return fn
		},
	}

	ctx := context.Background()

	// 1. sources lists both enabled plugin sources with metadata.
	srcRes, err := svc.execute(ctx, Request{Command: "sources"})
	if err != nil {
		t.Fatalf("sources: %v", err)
	}
	if len(srcRes.Sources) != 2 || srcRes.Sources[0].ID != badSrc || srcRes.Sources[1].ID != goodSrc || !srcRes.Sources[1].SelectQuality {
		t.Fatalf("unexpected sources: %+v", srcRes.Sources)
	}

	// 2. Unified search succeeds with partial results and reports failing plugin source.
	allRes, err := svc.execute(ctx, Request{Command: "search", Query: "hello"})
	if err != nil {
		t.Fatalf("search all: %v", err)
	}
	if len(allRes.Tracks) != 1 || allRes.Tracks[0].ID != "pl:mock/good:track-1" || allRes.Tracks[0].Album != "Plugin Album" {
		t.Fatalf("tracks = %+v", allRes.Tracks)
	}
	if len(allRes.Failed) != 1 || allRes.Failed[0] != badSrc {
		t.Fatalf("failed = %+v, want [%s]", allRes.Failed, badSrc)
	}

	// 3. Filtered search on failing plugin source fails and reports failed_sources.
	failRes, err := svc.execute(ctx, Request{Command: "search", Query: "hello", Source: badSrc})
	if err == nil || len(failRes.Failed) != 1 || failRes.Failed[0] != badSrc {
		t.Fatalf("failing search = %+v, %v", failRes, err)
	}

	// 4. Filtered search on good plugin source returns its track.
	goodRes, err := svc.execute(ctx, Request{Command: "search", Query: "hello", Source: goodSrc})
	if err != nil || len(goodRes.Tracks) != 1 || len(goodRes.Failed) != 0 {
		t.Fatalf("good search = %+v, %v", goodRes, err)
	}

	// 5. Play by pl: ID uses cached track metadata and queues it.
	if _, err := svc.execute(ctx, Request{Command: "play", ID: "pl:mock/good:track-1"}); err != nil {
		t.Fatalf("play --id: %v", err)
	}
	if st := p.State(); len(st.Queue) != 1 || st.Queue[0].Track.Title != "Plugin Song hello" {
		t.Fatalf("queue after play --id = %+v", st.Queue)
	}

	// 6. Queue add with direct pl: ID (not in search cache) still works while source is enabled.
	if _, err := svc.execute(ctx, Request{Command: "queue-add", ID: "pl:mock/good:direct-2"}); err != nil {
		t.Fatalf("queue-add direct: %v", err)
	}
	if st := p.State(); len(st.Queue) != 2 || st.Queue[1].Track.ID != "pl:mock/good:direct-2" {
		t.Fatalf("queue after queue-add = %+v", st.Queue)
	}

	// 7. Disabling the plugin source hides it from sources, blocks search/play/queue/next.
	removeGood()
	afterDisableSources, err := svc.execute(ctx, Request{Command: "sources"})
	if err != nil || len(afterDisableSources.Sources) != 1 || afterDisableSources.Sources[0].ID != badSrc {
		t.Fatalf("sources after disable = %+v, %v", afterDisableSources.Sources, err)
	}
	if _, err := svc.execute(ctx, Request{Command: "search", Query: "hello", Source: goodSrc}); err == nil || !strings.Contains(err.Error(), "source disabled") {
		t.Fatalf("disabled search = %v, want source disabled", err)
	}
	if _, err := svc.execute(ctx, Request{Command: "play", ID: "pl:mock/good:track-1"}); err == nil || !strings.Contains(err.Error(), "source disabled") {
		t.Fatalf("disabled play --id = %v, want source disabled", err)
	}
	if _, err := svc.execute(ctx, Request{Command: "next"}); err == nil || !strings.Contains(err.Error(), "source disabled") {
		t.Fatalf("disabled next = %v, want source disabled", err)
	}
}

func TestControlColdStartSyncsPluginSources(t *testing.T) {
	reg := pluginsources.New()
	src := media.PluginSource("mock", "late")
	var remove func()
	t.Cleanup(func() {
		if remove != nil {
			remove()
		}
	})
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{})
	t.Cleanup(p.Close)
	prefs := settings.Default()
	clients := Clients{Plugins: reg}
	svc := Service{
		Player:        p,
		Settings:      func() settings.Settings { return prefs },
		PluginSources: reg,
		Lookup:        clients.Lookup,
		SyncPlugins: func() {
			if remove != nil {
				return
			}
			remove = registerTestPluginSource(t, reg, "mock", "late", "Mock Late",
				func(_ context.Context, q string) ([]media.Track, error) {
					return []media.Track{{
						ID:     media.PluginSourceID("mock", "late", "s1"),
						Source: src,
						Title:  "Cold Plugin Song " + q,
					}}, nil
				})
		},
		Search: func(only media.Source) catalog.SearchFuncs {
			fn := catalog.SearchFuncs{Settings: prefs}
			for _, entry := range reg.List() {
				s := entry.Source
				if only != "" && only != s {
					continue
				}
				fn.Register(s, func(ctx context.Context, q string) (media.SearchResults, error) {
					tracks, err := reg.Search(ctx, s, q)
					res := catalog.EmptyResults()
					res.Tracks = tracks
					return res, err
				})
			}
			return fn
		},
	}

	ctx := context.Background()
	// A cold control request with a pl: ID must sync plugins before the
	// sourceDisabled check.
	if _, err := svc.execute(ctx, Request{Command: "play", ID: "pl:mock/late:s1"}); err != nil {
		t.Fatalf("play --id after cold start: %v", err)
	}
	if st := p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != "pl:mock/late:s1" {
		t.Fatalf("queue = %+v", st.Queue)
	}
	if _, err := svc.execute(ctx, Request{Command: "queue-add", ID: "pl:mock/late:s2"}); err != nil {
		t.Fatalf("queue-add after cold start: %v", err)
	}
	if _, err := svc.execute(ctx, Request{Command: "next"}); err != nil {
		t.Fatalf("next after cold start: %v", err)
	}
}

func TestControlTrackLyrics(t *testing.T) {
	pluginSrc := media.PluginSource("mock", "demo")
	var asked media.Track
	svc := Service{
		Lyrics: func(_ context.Context, tr media.Track) (LyricSource, error) {
			asked = tr
			return LyricSource{Lyrics: lyrics.Lyrics{
				Synced: true,
				Source: "Mock Demo",
				Lines:  []lyrics.Line{{TimeMs: 1000, Text: "plugin native line"}},
			}}, nil
		},
	}
	res, err := svc.execute(context.Background(), Request{
		Command: "track-lyrics",
		Track: &Track{
			ID:       media.PluginSourceID("mock", "demo", "t1"),
			Source:   pluginSrc,
			Title:    "Plugin Song",
			Artist:   "Plugin Artist",
			Album:    "Plugin Album",
			Duration: 180000,
		},
	})
	if err != nil || res.TrackLyrics == nil || len(res.TrackLyrics.Lines) != 1 || res.TrackLyrics.Lines[0].Text != "plugin native line" {
		t.Fatalf("track lyrics = %+v, %v", res.TrackLyrics, err)
	}
	if asked.Title != "Plugin Song" || asked.Album == nil || asked.Album.Name != "Plugin Album" || asked.DurationMs != 180000 || asked.ArtistNames() != "Plugin Artist" {
		t.Fatalf("lyrics callback got %+v", asked)
	}
	if err := (Request{Command: "track-lyrics"}).Validate(); err == nil {
		t.Fatal("track-lyrics without track was accepted")
	}
	if err := (Request{Command: "lyrics", Track: &Track{ID: "sp:1"}}).Validate(); err == nil {
		t.Fatal("unexpected track on lyrics was accepted")
	}
}
