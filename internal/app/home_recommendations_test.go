package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

func TestHomeRecommendations(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	reg := a.PluginSources()
	catalog := a.Services().Catalog
	var feeds [][]media.Track
	probes := 0
	for _, name := range []string{"first", "second"} {
		opts := pluginsources.Options{Home: func(ctx context.Context) ([]pluginsources.HomeShelf, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("unbounded home request")
			}
			return []pluginsources.HomeShelf{
				{Key: "chart", Title: "Chart", Tracks: []media.Track{{ID: "chart", Title: "Popular"}}},
				{Key: HomeForYou, Title: "Picks", Tracks: []media.Track{
					{ID: "same", Title: "One song", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 210000},
					{ID: "own", Title: name, Artists: []media.Ref{{Name: name}}},
					{ID: "trial", Title: "Trial"},
				}},
			}, nil
		}, AvailabilityBatch: func(ctx context.Context, ids []string) ([]pluginsources.Availability, error) {
			probes++
			if !slices.Equal(ids, []string{"same", "own", "trial"}) {
				t.Fatalf("checked %v", ids)
			}
			rows := []pluginsources.Availability{{ID: "trial", State: "preview"}}
			if name == "second" {
				rows = append(rows, pluginsources.Availability{ID: "same", State: "playable"})
			}
			return rows, nil
		}}
		remove, err := reg.Register(name, name, "src", name, []string{"example.org"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, opts)
		if err != nil {
			t.Fatal(err)
		}
		defer remove()
		e, _ := reg.Get(media.PluginSource(name, "src"))
		sh, err := catalog.PluginHome(t.Context(), e)
		if err != nil || len(sh) != 2 || len(sh[0].Items) != 1 || len(sh[1].Items) != 2 {
			t.Fatalf("%+v, %v", sh, err)
		}
		feeds = append(feeds, []media.Track{*sh[1].Items[0].Track, *sh[1].Items[1].Track})
	}
	first, second := feeds[0][0], feeds[1][0]
	if err := a.PreferRecording([]string{first.ID, second.ID}, first.ID); err != nil {
		t.Fatal(err)
	}
	got, err := catalog.HomeRecommendations(t.Context(), feeds)
	if err != nil || len(got) != 3 || !slices.Contains(roamTrackIDs(got), second.ID) || slices.Contains(roamTrackIDs(got), first.ID) {
		t.Fatalf("access/dedup: %v %v", roamTrackIDs(got), err)
	}
	if _, err := a.library.SetDisliked(first, true); err != nil {
		t.Fatal(err)
	}
	got, err = catalog.HomeRecommendations(t.Context(), feeds)
	if err != nil || len(got) != 2 || slices.Contains(roamTrackIDs(got), second.ID) {
		t.Fatalf("disliked: %v %v", roamTrackIDs(got), err)
	}
	if len(a.roamPushed) != 0 || len(a.roamChoices) != 0 || probes != 2 {
		t.Fatal("Home consumed roam or re-probed a source")
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := catalog.HomeRecommendations(ctx, feeds); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
