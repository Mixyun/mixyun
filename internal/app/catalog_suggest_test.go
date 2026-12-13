package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestSuggestionSources(t *testing.T) {
	for _, test := range []struct {
		off              []string
		netease, youtube int
	}{
		{nil, 1, 1}, {[]string{settings.SourceNetEase}, 0, 1}, {[]string{settings.SourceYouTubeMusic}, 1, 0}, {[]string{settings.SourceYouTubeMusic, settings.SourceNetEase}, 0, 0},
	} {
		config := settings.Default()
		config.SourcesOff = test.off
		var neteaseCalls, youtubeCalls int
		netease := func(context.Context, string) (media.Suggestions, error) {
			neteaseCalls++
			return media.Suggestions{}, errors.New("unavailable")
		}
		youtubeMusic := func(context.Context, string) (media.Suggestions, error) {
			youtubeCalls++
			return media.Suggestions{Searches: []string{"snow"}}, nil
		}
		got, err := sourceSuggestions(t.Context(), "snow", config, netease, youtubeMusic)
		if neteaseCalls != test.netease || youtubeCalls != test.youtube || len(got.Searches) != test.youtube || (err != nil) != (test.netease == 1 && test.youtube == 0) {
			t.Errorf("off %v: calls %d/%d results %v err %v", test.off, neteaseCalls, youtubeCalls, got, err)
		}
	}
	history, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	history.AddSearch("snow")
	service := Catalog{&App{library: history}}
	got, err := service.Suggestions(t.Context(), "  ")
	if err != nil || !slices.Equal(got.Searches, []string{"snow"}) {
		t.Fatal(got, err)
	}
}

// TestMergeSuggestions takes NetEase's and YouTube Music's in turn,
// NetEase's first, and one of the searches that differ only in case.
func TestMergeSuggestions(t *testing.T) {
	a, b, c := media.Item{Kind: "a"}, media.Item{Kind: "b"}, media.Item{Kind: "c"}
	got := mergeSuggestions(
		media.Suggestions{Searches: []string{"周杰伦", "Jay Chou", "晴天"}, Items: []media.Item{a, c}},
		media.Suggestions{Searches: []string{"jay chou", "jay chou songs"}, Items: []media.Item{b}},
	)
	if want := []string{"周杰伦", "jay chou", "jay chou songs", "晴天"}; !slices.Equal(got.Searches, want) {
		t.Errorf("searches %q, want %q", got.Searches, want)
	}
	if kinds := []media.ItemKind{got.Items[0].Kind, got.Items[1].Kind, got.Items[2].Kind}; !slices.Equal(kinds, []media.ItemKind{"a", "b", "c"}) {
		t.Errorf("items %v", kinds)
	}
}
