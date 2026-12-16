package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/media"
)

// TestFreeMemory forgets the results MixMusic keeps of what it asked for,
// as the system runs short of memory (#907).
func TestFreeMemory(t *testing.T) {
	a := &App{related: newMemo[[]media.Shelf](100), episodeDetails: newMemo[media.EpisodeDetails](100), colors: newMemo[string](500), palettes: newMemo[artwork.Palette](500)}
	a.related.put("r", []media.Shelf{{Title: "More"}})
	a.episodeDetails.put("e", media.EpisodeDetails{})
	a.colors.put("c", "#ffffff")
	a.palettes.put("p", artwork.Palette{})
	a.freeMemory()
	if _, ok := a.related.get("r"); ok {
		t.Error("the related shelves stay")
	}
	if _, ok := a.episodeDetails.get("e"); ok {
		t.Error("the episodes' details stay")
	}
	if _, ok := a.colors.get("c"); ok {
		t.Error("the artwork's colours stay")
	}
	if _, ok := a.palettes.get("p"); ok {
		t.Error("the cover palettes stay")
	}
	a.colors.put("d", "#000000")
	if v, ok := a.colors.get("d"); !ok || v != "#000000" {
		t.Error("a memo cleared keeps nothing new")
	}
}
