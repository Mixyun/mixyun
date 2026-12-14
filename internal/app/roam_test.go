package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

func TestRoamDisabledAndSignedOut(t *testing.T) {
	config := settings.Default()
	config.SourcesOff = []string{settings.SourceNetEase}
	preferences, err := store.Open(filepath.Join(t.TempDir(), "settings.json"), config)
	if err != nil {
		t.Fatal(err)
	}
	application := &App{settings: preferences}
	catalog := &Catalog{a: application}
	if _, err := catalog.RoamStyles(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("disabled directory: %v", err)
	}
	for _, tag := range []string{"摇滚", "style:1000", netease.RoamLiked} {
		if _, err := catalog.Roam(t.Context(), tag); !errors.Is(err, context.Canceled) {
			t.Fatalf("disabled %s: %v", tag, err)
		}
	}
	application.netease = netease.New()
	if err := preferences.Set(settings.Default()); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Roam(t.Context(), netease.RoamLiked); !errors.Is(err, netease.ErrSignedOut) {
		t.Fatalf("signed out: %v", err)
	}
}

func TestRoamThreeBatches(t *testing.T) {
	var candidates []media.Track
	for artist := range 20 {
		for song := range 3 {
			track := media.Track{
				ID: fmt.Sprintf("ne:%d", 3*artist+song+1), Source: media.SourceNetEase,
				Title: fmt.Sprintf("Song %d", song), Artists: []media.Ref{{Name: fmt.Sprintf("Artist %d", artist)}},
			}
			candidates = append(candidates, track)
		}
	}
	duplicate := candidates[0]
	duplicate.ID = "ne:99"
	duplicate.Title += " (Lyrics)"
	candidates = slices.Insert(candidates, 1, duplicate, candidates[0])
	ordered := orderRoam(candidates)
	if len(ordered) != 60 || ordered[0].ID != "ne:1" || candidates[1].ID != duplicate.ID {
		t.Fatalf("unexpected candidates: %d after ordering", len(ordered))
	}
	seen := make(map[string]bool)
	for batch := range 3 {
		artists := make(map[string]bool)
		for _, track := range ordered[batch*20 : (batch+1)*20] {
			key := player.SongKey(track)
			if seen[key] {
				t.Fatalf("batch %d repeated %s", batch, key)
			}
			seen[key] = true
			artists[track.Artists[0].Name] = true
		}
		if len(artists) != 20 {
			t.Fatalf("batch %d has %d artists", batch, len(artists))
		}
	}
}

func TestRoamLimitedArtists(t *testing.T) {
	for _, names := range []string{"", "a", "aaaa", "abccc", "aaabbc", "aaabbccc"} {
		var candidates []media.Track
		for index, name := range names {
			id := fmt.Sprintf("ne:%d", index+1)
			candidates = append(candidates, media.Track{ID: id, Title: id, Artists: []media.Ref{{Name: string(name)}}})
		}
		ordered := orderRoam(candidates)
		if len(ordered) != len(candidates) {
			t.Fatalf("%q lost tracks", names)
		}
		for index := 1; index < len(ordered) && names != "aaaa"; index++ {
			if ordered[index].ArtistNames() == ordered[index-1].ArtistNames() {
				t.Errorf("%q repeats %s at %d", names, ordered[index].ArtistNames(), index)
			}
		}
	}
}
