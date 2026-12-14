package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestQQMusicSearchScope shows QQ Music's results under All and its own
// scope, and leaves them out once the source is turned off, without
// changing the cached response.
func TestQQMusicSearchScope(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1400)
	track := media.Track{ID: "qq:0039MnYb0qxYhV", Source: media.SourceQQMusic, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}}
	response := app.SearchResponse{Additional: map[media.Source]media.SearchResults{media.SourceQQMusic: {Tracks: []media.Track{track}}}}
	s.loads["search:qingtian"] = &loaded[app.SearchResponse]{done: true, value: response}
	s.searchScope = qqmusicScope
	show(s, tt, searchPath("qingtian"))
	if !tt.HasText(track.Title) || !tt.HasText("QQ 音乐") {
		t.Fatalf("missing QQ Music result: %q", tt.Texts())
	}
	if got := playedResults(response, allScope, s.shownResults); len(got.Tracks) != 1 || got.Tracks[0].ID != track.ID {
		t.Fatal(got)
	}
	s.set.SourcesOff = []string{settings.SourceQQMusic}
	if slices.Contains(s.searchScopes(), qqmusicScope) || len(mergeResults(s.ofSourcesOn(response), allScope).Tracks) != 0 {
		t.Error("disabled QQ Music result visible")
	}
	if len(response.Additional[media.SourceQQMusic].Tracks) != 1 {
		t.Error("cached results mutated")
	}
}

// TestQQMusicSourceSettings keeps QQ Music a music source the user may
// turn off, shown by its Chinese name.
func TestQQMusicSourceSettings(t *testing.T) {
	if !slices.Contains(settings.MusicSources, settings.SourceQQMusic) {
		t.Fatal("QQ Music is not a music source")
	}
	if sourceLabel(settings.SourceQQMusic) != "QQ 音乐" || sourceName(media.SourceQQMusic) != "QQ 音乐" {
		t.Errorf("labels = %q, %q", sourceLabel(settings.SourceQQMusic), sourceName(media.SourceQQMusic))
	}
	s := newTestShell(t)
	if !s.sourceOn(media.SourceQQMusic) {
		t.Error("QQ Music is off by default")
	}
}
