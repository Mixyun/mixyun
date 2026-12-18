package main

import (
	"os"
	"testing"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func TestStatsSources(t *testing.T) {
	stats := library.Stats{Plays: 20, Spotify: 10, Files: 3, Navidrome: 4}
	rows := sourceCounts(stats)
	if len(rows) != 4 || rows[0].Plays != 10 || rows[1].Label != "Navidrome" || rows[2].Label != locales.SourcesFiles() || rows[3].Plays != 3 {
		t.Fatalf("unexpected source breakdown: %+v", rows)
	}
	if len(sourceCounts(library.Stats{})) != 0 {
		t.Fatal("empty history has listening sources")
	}
}

func TestStatsHeatLevels(t *testing.T) {
	for plays, want := range map[int]int{0: 0, 1: 1, 2: 2, 4: 3, 8: 4, 16: 4} {
		if got := heatLevel(plays, 16); got != want {
			t.Errorf("%d plays: level %d, want %d", plays, got, want)
		}
	}
}

func TestStatsOverview(t *testing.T) {
	for _, width := range []int{360, 1280} {
		shell := newTestShell(t)
		shell.panel = ""
		for index, source := range []media.Source{media.SourceYouTube, media.SourceSpotify, media.SourceFile, media.SourceNavidrome} {
			track := testTrack(media.ID(source, count(index)), "Test", "Long artist name for a narrow screen "+count(index), "Album", source)
			for range index + 1 {
				if err := shell.svc.Collection.RecordPlay(track); err != nil {
					t.Fatal(err)
				}
			}
		}
		window := testerOf(t, shell, width, 2450)
		show(shell, window, "/stats")
		for _, label := range []string{"Navidrome", "40.0%", locales.SourcesFiles(), "30.0%"} {
			bounds, ok := window.Find(label)
			if !ok || bounds.W <= 0 || bounds.X+bounds.W > float32(width) {
				t.Errorf("%d: %s outside viewport: %v", width, label, bounds)
			}
		}
		if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
			renderTo(t, shell, window, dir, "stats-overview-"+count(width))
		}
	}
}
