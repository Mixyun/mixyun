package main

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

func TestProgressiveSearchMostPlayedInteraction(t *testing.T) {
	for _, width := range []int{360, 1280} {
		for _, input := range []string{"keyboard", "pointer"} {
			t.Run(fmt.Sprintf("%d/%s", width, input), func(t *testing.T) {
				shell := newTestShell(t)
				window := testerOf(t, shell, width, 1400)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				run := &interactiveSearch{query: "order", location: searchPath("order"), ctx: ctx, cancel: cancel, result: &loaded[app.SearchResponse]{}, sources: []media.Source{media.SourceSpotify, media.SourceYouTube}}
				shell.searchRun = run
				shell.loads["search:order"] = run.result
				shell.searchSort = searchSorting{query: run.query, general: sortMostPlayed}
				first := media.Track{ID: "sp:early", Source: media.SourceSpotify, Title: "First result"}
				late := media.Track{ID: "yt:late", Source: media.SourceYouTube, Title: "Popular result", Plays: 1000}
				publish := func(track media.Track) {
					run.accept(catalog.SearchUpdate{Source: track.Source, Results: media.SearchResults{Tracks: []media.Track{track}}})
				}
				publish(first)
				show(shell, window, run.location)
				label := locales.TracksPlay(first.Title)
				button, ok := window.Find(label)
				if !ok || shell.searchSort.general != sortMostPlayed {
					t.Fatal("missing first result in most played order")
				}
				centerX, centerY := button.X+button.W/2, button.Y+button.H/2
				if input == "keyboard" {
					tabTo(t, window, label, first.Title)
				} else {
					window.Press(ui.Point{X: centerX, Y: centerY}, 0)
				}
				publish(late)
				run.result.value, run.result.done = run.partial, true
				window.Frame()
				after, found := window.Find(label)
				if !found || math.Abs(float64(after.Y-button.Y)) > 0.001 {
					t.Fatalf("active button moved from %v to %v", button, after)
				}
				if input == "keyboard" {
					if !window.Focused(label) || window.Focused(first.Title) {
						t.Fatal("late result took keyboard focus")
					}
					window.Key(0, ui.KeyEnter)
				} else {
					window.Release(ui.Point{X: centerX, Y: centerY})
				}
				window.Frame()
				shell.settle(t, func(state player.State) bool {
					return state.Playing
				})
				current, ok := shell.p.State().Current()
				if !ok || current.Track.ID != first.ID {
					t.Fatalf("activated %q, want %q", current.Track.ID, first.ID)
				}
				if input == "keyboard" {
					window.Key(0, ui.KeyTab)
				}
				window.Frame()
				popular, hasPopular := window.Find(locales.TracksPlay(late.Title))
				playing, hasPlaying := window.Find(locales.TracksPause(first.Title))
				if !hasPopular || !hasPlaying || popular.Y >= playing.Y {
					t.Fatalf("play count order after interaction: popular %v, playing %v, target %v", popular, playing, run.activePlay)
				}
			})
		}
	}
}

func TestProgressiveSearchPlayBeforeCompletion(t *testing.T) {
	for _, width := range []int{360, 1280} {
		shell := newTestShell(t)
		window := testerOf(t, shell, width, 1400)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		run := &interactiveSearch{query: "early", location: searchPath("early"), ctx: ctx, cancel: cancel, result: &loaded[app.SearchResponse]{}, sources: []media.Source{media.SourceJellyfin, media.SourceYouTube}}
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
		late := media.Track{ID: "jf:late", Source: media.SourceJellyfin, Title: "Late track"}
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

func TestProgressiveSearchAdditionalSource(t *testing.T) {
	var run interactiveSearch
	for _, source := range []media.Source{media.SourceNAS, media.SourceYouTube} {
		track := media.Track{Source: source, ID: media.ID(source, "1")}
		run.accept(catalog.SearchUpdate{Source: source, Results: media.SearchResults{Tracks: []media.Track{track}}})
	}
	tracks := run.ordered(run.partial).Tracks
	if len(tracks) != 2 || tracks[0].Source != media.SourceNAS || tracks[1].Source != media.SourceYouTube {
		t.Fatalf("wrong progressive order: %v", tracks)
	}
}
