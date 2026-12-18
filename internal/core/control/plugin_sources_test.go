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
