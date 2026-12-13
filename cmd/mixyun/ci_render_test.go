package main

import (
	"os"
	"testing"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestCIViews(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("visual review only")
	}
	for _, theme := range []string{"mix", "daylight"} {
		for _, size := range [][2]int{{360, 800}, {820, 1100}, {1280, 820}} {
			shell := newTestShell(t)
			prefs := shell.svc.Preferences.Get()
			prefs.FollowSystem, prefs.DynamicAccent, prefs.Theme = false, false, theme
			if _, err := shell.svc.Preferences.Set(prefs); err != nil {
				t.Fatal(err)
			}
			shell.refresh()
			shell.panel = ""
			window := testerOf(t, shell, size[0], size[1])
			shell.loads["lyrics:"+testTracks[1].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{
				Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{{Text: "Stones remember every tide"}, {TimeMs: 4000, Text: "Sand keeps the shape of it"}},
			}}
			shell.p.PlayTracks(testTracks, 1)
			shell.settle(t, func(state player.State) bool { return state.Playing })
			for _, page := range []string{"home", "settings", "stats", "now-playing", "lyrics"} {
				route := "/" + page
				if page == "home" {
					route = "/"
				}
				if page == "lyrics" {
					shell.open(route)
				} else {
					show(shell, window, route)
				}
				renderTo(t, shell, window, dir, theme+"-"+count(size[0])+"-"+page)
				if window.HasText("nothing lives here") || page == "lyrics" && !window.HasText("Stones remember every tide") {
					t.Fatalf("unexpected %s at %d: %v", page, size[0], window.Texts())
				}
			}
		}
	}
}
