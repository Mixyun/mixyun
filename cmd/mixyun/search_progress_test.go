package main

import (
	"context"
	"math"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

func TestProgressiveSearchPlayBeforeCompletion(t *testing.T) {
	for _, width := range []int{360, 1280} {
		shell := newTestShell(t)
		window := testerOf(t, shell, width, 1400)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		run := &interactiveSearch{query: "early", location: searchPath("early"), ctx: ctx, cancel: cancel, result: &loaded[app.SearchResponse]{}, sources: []media.Source{media.SourceNetEase, media.SourceYouTube}}
		shell.searchRun = run
		shell.loads["search:early"] = run.result
		first := media.Track{ID: "yt:early", Source: media.SourceYouTube, Title: "First track"}
		run.accept(catalog.SearchUpdate{Source: first.Source, Results: media.SearchResults{Tracks: []media.Track{first}}})
		show(shell, window, run.location)
		_, ok := window.Find(first.Title)
		if !ok {
			t.Fatalf("missing early result at %d: %v", width, window.Texts())
		}
		click(t, shell, window, locales.TracksPlay(first.Title))
		shell.settle(t, func(state player.State) bool {
			return state.Playing && len(state.Queue) > 0 && state.Queue[0].Track.ID == first.ID
		})
		window.Frame()
		before, ok := window.Find(locales.TracksPause(first.Title))
		if !ok {
			t.Fatal("missing active search row")
		}
		late := media.Track{ID: "ne:late", Source: media.SourceNetEase, Title: "Late track"}
		run.accept(catalog.SearchUpdate{Source: late.Source, Results: media.SearchResults{Tracks: []media.Track{late}}})
		run.result.value, run.result.done = run.partial, true
		window.Frame()
		after, ok := window.Find(locales.TracksPause(first.Title))
		moved := math.Abs(float64(before.Y-after.Y)) > 0.001 || math.Abs(float64(before.X-after.X)) > 0.001
		state := shell.p.State()
		if !ok || moved || !window.HasText(late.Title) || !state.Playing || len(state.Queue) == 0 || state.Queue[0].Track.ID != first.ID {
			t.Fatalf("late result moved first row or changed queue: %v %v", before, after)
		}
		show(shell, window, "/library/liked")
		if ctx.Err() == nil {
			t.Fatal("search still active after navigating away")
		}
	}
}
