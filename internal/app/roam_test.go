package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/gitsync"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

func TestRoamCatalogLocalWithoutPlugins(t *testing.T) {
	dir := t.TempDir()
	a := openTestRoamApp(t, dir)
	// Turn every network source off: only local files remain.
	if err := a.settings.Update(func(st *settings.Settings) error {
		st.SourcesOff = nil
		for _, src := range settings.MusicSources {
			if src != settings.SourceFiles {
				st.SourcesOff = append(st.SourcesOff, src)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := len(a.PluginSources().List()); got != 0 {
		t.Fatalf("plugin sources = %d, want none", got)
	}
	song := media.Track{ID: "file:roam-1", Source: media.SourceFile, Title: "Local Roam", Artists: []media.Ref{{Name: "Local Artist"}}, Genre: "rock"}
	if err := a.Services().Collection.SetLiked(t.Context(), song, true); err != nil {
		t.Fatal(err)
	}
	legacy := media.Track{ID: "qq:old", Source: "qqmusic", Title: "Legacy song"}
	if a.trackSourceEnabled(legacy) {
		t.Fatal("legacy source without a playback route entered roam")
	}
	catalog := &Catalog{a: a}
	likedChoices, err := catalog.RoamChoices(t.Context(), RoamLiked)
	if err != nil {
		t.Fatalf("RoamChoices(liked) without plugins: %v", err)
	}
	if len(likedChoices) != 1 || likedChoices[0].Track.ID != song.ID {
		t.Fatalf("local liked choices = %+v, want the liked local song", likedChoices)
	}
	rockChoices, err := catalog.RoamChoices(t.Context(), "摇滚")
	if err != nil {
		t.Fatalf("RoamChoices(摇滚) without plugins: %v", err)
	}
	if len(rockChoices) != 1 || rockChoices[0].Track.ID != song.ID {
		t.Fatalf("local tag choices = %+v, want the local song", rockChoices)
	}
	preview, err := catalog.RoamPreview(t.Context())
	if err != nil || len(preview) != 1 || !preview[0].Replay || len(a.roamPushed[RoamPersonal]) != 0 {
		t.Fatalf("unexpected preview %v, %v", preview, err)
	}

}

func TestRoamCrossSourceCandidatesDedupeAndModes(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	familiar := media.Track{ID: "yt:familiar", Source: media.SourceYouTube, Title: "Familiar Song", Artists: []media.Ref{{Name: "Known Artist"}}, Genre: "pop"}
	duplicate := media.Track{ID: "sp:familiar", Source: media.SourceSpotify, Title: "Familiar Song", Artists: []media.Ref{{Name: "Known Artist"}}, Genre: "pop"}
	fresh := media.Track{ID: "file:fresh", Source: media.SourceFile, Title: "Fresh Song", Artists: []media.Ref{{Name: "New Artist"}}, Genre: "jazz"}
	candidates, err := (&App{}).collectRoamCandidates(t.Context(), "pop",
		roamCandidateFetcher{name: "youtube", fetch: func(context.Context, string) ([]media.Track, error) {
			return []media.Track{familiar}, nil
		}},
		roamCandidateFetcher{name: "spotify", fetch: func(context.Context, string) ([]media.Track, error) {
			return []media.Track{duplicate}, nil
		}},
		roamCandidateFetcher{name: "local", fetch: func(context.Context, string) ([]media.Track, error) {
			return []media.Track{fresh}, nil
		}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 3 {
		t.Fatalf("collected %d candidates, want 3", len(candidates))
	}
	p := recommend.NewProfile()
	if err := p.Record(familiar, recommend.SignalLike, now); err != nil {
		t.Fatal(err)
	}
	prefs, err := store.Open(filepath.Join(t.TempDir(), "roam.json"), roamPrefs{Mode: recommend.RoamBalanced.String()})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{roamPrefs: prefs, taste: p, clock: func() time.Time { return now }}
	if err := a.Services().Roam.SetMode(recommend.RoamFamiliar); err != nil {
		t.Fatal(err)
	}
	familiarChoices, err := a.orderRoamChoices(t.Context(), "pop-familiar", candidates)
	if err != nil {
		t.Fatal(err)
	}
	if len(familiarChoices) != 2 {
		t.Fatalf("cross-source dedupe yielded %d choices, want 2: %+v", len(familiarChoices), familiarChoices)
	}
	if familiarChoices[0].Track.Title != familiar.Title || familiarChoices[0].Track.ID != familiar.ID {
		t.Fatalf("familiar order = %+v, want known song first and deduplicated", familiarChoices)
	}
	if err := a.Services().Roam.SetMode(recommend.RoamBalanced); err != nil {
		t.Fatal(err)
	}
	balancedChoices, err := a.orderRoamChoices(t.Context(), "pop-balanced", candidates)
	if err != nil {
		t.Fatal(err)
	}
	if len(balancedChoices) != 2 {
		t.Fatalf("balanced choices = %+v, want the deduplicated pair", balancedChoices)
	}
	if err := a.Services().Roam.SetMode(recommend.RoamExplore); err != nil {
		t.Fatal(err)
	}
	exploreChoices, err := a.orderRoamChoices(t.Context(), "pop-explore", candidates)
	if err != nil {
		t.Fatal(err)
	}
	if len(exploreChoices) != 2 || exploreChoices[0].Track.ID != fresh.ID {
		t.Fatalf("explore order = %+v, want fresh song first", exploreChoices)
	}
}

func TestRoamThreeBatches(t *testing.T) {
	var candidates []media.Track
	for artist := range 20 {
		for song := range 3 {
			track := media.Track{
				ID: fmt.Sprintf("file:%d", 3*artist+song+1), Source: media.SourceFile,
				Title: fmt.Sprintf("Song %d", song), Artists: []media.Ref{{Name: fmt.Sprintf("Artist %d", artist)}},
			}
			candidates = append(candidates, track)
		}
	}
	duplicate := candidates[0]
	duplicate.ID = "file:99"
	duplicate.Title += " (Lyrics)"
	candidates = slices.Insert(candidates, 1, duplicate, candidates[0])
	ordered := orderRoam(candidates)
	if len(ordered) != 60 || ordered[0].ID != "file:1" || candidates[1].ID != duplicate.ID {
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
			id := fmt.Sprintf("file:%d", index+1)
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

// roamLibrary makes count songs of artists, each with four.
func roamLibrary(count, artists int) []media.Track {
	tracks := make([]media.Track, count)
	for index := range tracks {
		tracks[index] = media.Track{
			ID: fmt.Sprintf("file:%d", index+1), Source: media.SourceFile,
			Title:   fmt.Sprintf("Song %d", index),
			Artists: []media.Ref{{Name: fmt.Sprintf("Artist %d", index%artists)}},
		}
	}
	return tracks
}

// roamFetch draws at random, as RoamLiked's mix of heart songs and liked
// ones does, size candidates of a library.
func roamFetch(random *rand.Rand, library []media.Track, size int) []media.Track {
	picked := slices.Clone(library)
	random.Shuffle(len(picked), func(i, j int) { picked[i], picked[j] = picked[j], picked[i] })
	return picked[:size]
}

// roamBatchMetrics plays three batches of a roam, 20 songs each, with the
// ordering before (orderRoam) and after (orderRoamBatch), and measures how
// they repeat, how many artists they cover and how long they take.
func roamBatchMetrics(t *testing.T, library []media.Track, seed uint64, size int) {
	t.Helper()
	const batches, batch = 3, 20
	for _, after := range []bool{false, true} {
		random := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
		var recent []string
		seen := make([]map[string]bool, batches)
		var previous []string
		for index := range batches {
			start := time.Now()
			candidates := roamFetch(random, library, size)
			var ordered []media.Track
			if after {
				ordered = orderRoamBatch(candidates, recent, func(media.Track) bool { return false })
			} else {
				ordered = orderRoam(candidates)
			}
			elapsed := time.Since(start)
			keys := make([]string, 0, batch)
			artists := make(map[string]bool)
			for _, track := range ordered[:min(batch, len(ordered))] {
				keys = append(keys, player.SongKey(track))
				artists[track.Artists[0].Name] = true
			}
			repeated, anywhere := 0, 0
			for _, key := range keys {
				if slices.Contains(previous, key) {
					repeated++
				}
				for earlier := range index {
					if seen[earlier][key] {
						anywhere++
						break
					}
				}
			}
			seen[index] = map[string]bool{}
			for _, key := range keys {
				seen[index][key] = true
			}
			previous = keys
			if after {
				recent = recent[:0]
				for _, track := range ordered[:min(roamRemembered, len(ordered))] {
					recent = append(recent, player.SongKey(track))
				}
			}
			t.Logf("after=%v batch=%d repeated=%d/%d anywhere=%d/%d artists=%d usable=%d took=%s",
				after, index+1, repeated, len(keys), anywhere, len(keys), len(artists), len(ordered), elapsed)
			if after && index > 0 && repeated != 0 {
				t.Errorf("after batch %d repeated %d of %d from the batch before", index+1, repeated, len(keys))
			}
			if after && len(artists) != len(keys) {
				t.Errorf("after batch %d has %d artists for %d songs", index+1, len(artists), len(keys))
			}
		}
	}
}

// TestRoamCrossBatch measures My Likes' three batches before and after the
// roam remembers what it pushed.
func TestRoamCrossBatch(t *testing.T) {
	roamBatchMetrics(t, roamLibrary(240, 60), 48, 100)
}

// TestRoamCrossBatchSmall measures the same for a library only twice the
// songs a roam fetches, as a small My Likes is.
func TestRoamCrossBatchSmall(t *testing.T) {
	roamBatchMetrics(t, roamLibrary(120, 30), 48, 100)
}

// TestRoamBatchFreshFirst plays the songs the last roam did not push
// before those it did, and the least recent of those first, so that a small
// library loses nothing.
func TestRoamBatchFreshFirst(t *testing.T) {
	library := roamLibrary(6, 3)
	recent := []string{player.SongKey(library[0]), player.SongKey(library[1]), player.SongKey(library[2])}
	ordered := orderRoamBatch(library, recent, func(media.Track) bool { return false })
	if len(ordered) != len(library) {
		t.Fatalf("ordered %d of %d", len(ordered), len(library))
	}
	for _, track := range ordered[:3] {
		if slices.Contains(recent, player.SongKey(track)) {
			t.Errorf("%s comes before the fresh songs", track.ID)
		}
	}
	last := ordered[3:]
	// The least recently pushed comes first of the pushed ones.
	if last[0].ID != library[0].ID || last[2].ID != library[2].ID {
		t.Errorf("pushed songs out of order: %v %v %v", last[0].ID, last[1].ID, last[2].ID)
	}
}

// TestRoamBatchDiscovery plays a song the user never played before one they
// did, when the last roam pushed neither.
func TestRoamBatchDiscovery(t *testing.T) {
	library := roamLibrary(4, 4)
	played := func(track media.Track) bool { return track.ID != library[0].ID && track.ID != library[3].ID }
	ordered := orderRoamBatch(library, nil, played)
	if ordered[0].ID != library[0].ID && ordered[0].ID != library[3].ID {
		t.Errorf("played %s before the discoveries", ordered[0].ID)
	}
	if ordered[2].ID == library[0].ID || ordered[2].ID == library[3].ID {
		t.Errorf("discoveries not both first: %v %v %v %v", ordered[0].ID, ordered[1].ID, ordered[2].ID, ordered[3].ID)
	}
}

// TestRoamFreshTierBeforeArtistPlays keeps four fresh songs of two artists
// ahead of a pushed song of a third artist, rather than choosing the pushed
// artist because it has played fewer times.
func TestRoamFreshTierBeforeArtistPlays(t *testing.T) {
	candidate := func(id, artist string) media.Track {
		return media.Track{ID: id, Source: media.SourceFile, Title: id, Artists: []media.Ref{{Name: artist}}}
	}
	library := []media.Track{
		candidate("file:a1", "A"), candidate("file:b1", "B"),
		candidate("file:a2", "A"), candidate("file:b2", "B"),
		candidate("file:c1", "C"),
	}
	recent := []string{player.SongKey(library[4])}
	ordered := orderRoamBatch(library, recent, func(media.Track) bool { return false })
	want := []string{"file:a1", "file:b1", "file:a2", "file:b2", "file:c1"}
	if got := roamTrackIDs(ordered); !slices.Equal(got, want) {
		t.Errorf("fresh tier order = %v, want %v", got, want)
	}
}

// TestRoamMajorityArtistBeforeFreshTier keeps the strict majority-artist
// safeguard ahead of freshness: two fresh songs by B and C cannot leave the
// three previously pushed A songs adjacent at the end.
func TestRoamMajorityArtistBeforeFreshTier(t *testing.T) {
	candidate := func(id, artist string) media.Track {
		return media.Track{ID: id, Source: media.SourceFile, Title: id, Artists: []media.Ref{{Name: artist}}}
	}
	library := []media.Track{
		candidate("file:a1", "A"), candidate("file:a2", "A"), candidate("file:a3", "A"),
		candidate("file:b1", "B"), candidate("file:c1", "C"),
	}
	recent := []string{player.SongKey(library[0]), player.SongKey(library[1]), player.SongKey(library[2])}
	ordered := orderRoamBatch(library, recent, func(media.Track) bool { return false })
	want := []string{"file:a1", "file:b1", "file:a2", "file:c1", "file:a3"}
	if got := roamTrackIDs(ordered); !slices.Equal(got, want) {
		t.Errorf("majority artist order = %v, want %v", got, want)
	}
}

// TestRoamSpacingShortSequencesNoAdjacent exhaustively checks short
// artist/tier sequences: when a no-adjacent arrangement exists (the largest
// artist count is at most ceil(n/2)), artist spacing must find one, and every
// song must stay in the result.
func TestRoamSpacingShortSequencesNoAdjacent(t *testing.T) {
	pow := func(base, exp int) int {
		n := 1
		for range exp {
			n *= base
		}
		return n
	}
	for _, spec := range []struct {
		name    string
		artists int
		n       int
	}{
		{"one artist", 1, 4},
		{"two artists", 2, 5},
		{"three artists", 3, 4},
	} {
		t.Run(spec.name, func(t *testing.T) {
			artistCases := pow(spec.artists, spec.n)
			tierCases := pow(3, spec.n)
			for artistCode := 0; artistCode < artistCases; artistCode++ {
				artists := make([]int, spec.n)
				code := artistCode
				counts := make([]int, spec.artists)
				for i := range artists {
					artists[i] = code % spec.artists
					code /= spec.artists
					counts[artists[i]]++
				}
				maxCount := 0
				for _, count := range counts {
					maxCount = max(maxCount, count)
				}
				feasible := maxCount*2 <= spec.n+1
				for tierCode := 0; tierCode < tierCases; tierCode++ {
					tiersAt := make([]int, spec.n)
					code = tierCode
					for i := range tiersAt {
						tiersAt[i] = code % 3
						code /= 3
					}
					tracks := make([]media.Track, 0, spec.n)
					tiers := make([]int, 0, spec.n)
					for _, tier := range []int{0, 1, 2} {
						for i := range artists {
							if tiersAt[i] != tier {
								continue
							}
							tracks = append(tracks, media.Track{
								ID: fmt.Sprintf("file:%d", i), Source: media.SourceFile,
								Title:   fmt.Sprintf("track %d", i),
								Artists: []media.Ref{{Name: fmt.Sprintf("Artist %d", artists[i])}},
							})
							tiers = append(tiers, tier)
						}
					}
					ordered := spaceRoamArtists(slices.Clone(tracks), slices.Clone(tiers))
					if len(ordered) != spec.n {
						t.Fatalf("artists=%v tiers=%v: kept %d of %d", artists, tiersAt, len(ordered), spec.n)
					}
					seen := map[string]bool{}
					for _, track := range ordered {
						if seen[track.ID] {
							t.Fatalf("artists=%v tiers=%v: repeated %s", artists, tiersAt, track.ID)
						}
						seen[track.ID] = true
					}
					for i := range spec.n {
						if !seen[fmt.Sprintf("file:%d", i)] {
							t.Fatalf("artists=%v tiers=%v: lost file:%d", artists, tiersAt, i)
						}
					}
					if !feasible {
						continue
					}
					for i := 1; i < len(ordered); i++ {
						if ordered[i].ArtistNames() == ordered[i-1].ArtistNames() {
							t.Fatalf("artists=%v tiers=%v: adjacent %s at %d (ordered=%v)",
								artists, tiersAt, ordered[i].ArtistNames(), i, roamTrackIDs(ordered))
						}
					}
				}
			}
		})
	}
}

// TestRoamSingleArtistFallback keeps every song when one artist holds the
// whole candidate pool, where no artist spacing is possible.
func TestRoamSingleArtistFallback(t *testing.T) {
	var library []media.Track
	for index := range 4 {
		id := fmt.Sprintf("file:%d", index+1)
		library = append(library, media.Track{ID: id, Source: media.SourceFile, Title: id,
			Artists: []media.Ref{{Name: "Only"}}})
	}
	recent := []string{player.SongKey(library[0]), player.SongKey(library[1])}
	ordered := orderRoamBatch(library, recent, func(media.Track) bool { return false })
	if got, want := len(ordered), len(library); got != want {
		t.Fatalf("single artist kept %d of %d songs", got, want)
	}
	seen := map[string]bool{}
	for _, track := range ordered {
		if seen[track.ID] {
			t.Errorf("single artist repeated %s", track.ID)
		}
		seen[track.ID] = true
	}
	for _, track := range library {
		if !seen[track.ID] {
			t.Errorf("single artist lost %s", track.ID)
		}
	}
}

// TestRoamRememberedUpload keeps another upload of a pushed song from
// leading the next roam: the song, not the upload, is what was pushed.
func TestRoamRememberedUpload(t *testing.T) {
	library := roamLibrary(4, 4)
	other := library[0]
	other.ID = "file:99"
	other.Title += " (Lyrics)"
	recent := []string{player.SongKey(library[0])}
	ordered := orderRoamBatch([]media.Track{other, library[1], library[2], library[3]}, recent, func(media.Track) bool { return false })
	if slices.Contains(recent, player.SongKey(ordered[0])) {
		t.Errorf("another upload %s leads after the song was pushed", ordered[0].ID)
	}
}

// TestRoamRememberedConcurrent checks concurrent roams of different tags
// remember each tag at a time, without losing the map or racing.
func TestRoamRememberedConcurrent(t *testing.T) {
	application := &App{}
	library := roamLibrary(100, 50)
	tags := []string{"liked", "摇滚"}
	var wg sync.WaitGroup
	for _, tag := range tags {
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 10 {
					if got, err := application.orderRoam(t.Context(), tag, library); err != nil || len(got) != len(library) {
						t.Errorf("ordered %d of %d: %v", len(got), len(library), err)
						return
					}
				}
			}()
		}
	}
	wg.Wait()
	for _, tag := range tags {
		if got := len(application.roamPushed[tag]); got != roamRemembered {
			t.Errorf("tag %q remembered %d songs, want %d", tag, got, roamRemembered)
		}
	}
}

func roamTrackIDs(tracks []media.Track) []string {
	ids := make([]string, len(tracks))
	for index, track := range tracks {
		ids[index] = track.ID
	}
	return ids
}

// TestRoamSmallLibraryVaries checks a library entirely inside the remembered
// window still follows each fresh draw instead of freezing the last order.
func TestRoamSmallLibraryVaries(t *testing.T) {
	application := &App{}
	library := roamLibrary(30, 10)
	first, err := application.orderRoam(t.Context(), "liked", library)
	if err != nil {
		t.Fatal(err)
	}
	reversed := slices.Clone(library)
	slices.Reverse(reversed)
	second, err := application.orderRoam(t.Context(), "liked", reversed)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(library) || len(second) != len(library) {
		t.Fatalf("ordered %d and %d of %d", len(first), len(second), len(library))
	}
	if slices.Equal(roamTrackIDs(first), roamTrackIDs(second)) {
		t.Error("a 30-song library inside the remembered window kept the same order")
	}
	keys := map[string]bool{}
	for _, track := range second {
		key := player.SongKey(track)
		if keys[key] {
			t.Errorf("second roam repeated %s", key)
		}
		keys[key] = true
	}
	if len(keys) != len(library) {
		t.Errorf("second roam has %d songs, want %d", len(keys), len(library))
	}
}

// TestRoamEmptyResultKeepsMemory keeps an empty or filtered-out response
// from forgetting what the tag pushed last.
func TestRoamEmptyResultKeepsMemory(t *testing.T) {
	application := &App{}
	library := roamLibrary(100, 100)
	if _, err := application.orderRoam(t.Context(), "liked", library); err != nil {
		t.Fatal(err)
	}
	pushed := slices.Clone(application.roamPushed["liked"])
	if len(pushed) != roamRemembered {
		t.Fatalf("remembered %d songs, want %d", len(pushed), roamRemembered)
	}
	if got, err := application.orderRoam(t.Context(), "liked", nil); err != nil || len(got) != 0 {
		t.Fatalf("empty candidates gave %d songs: %v", len(got), err)
	}
	if got := application.roamPushed["liked"]; !slices.Equal(roamTrackIDs(got), roamTrackIDs(pushed)) {
		t.Fatalf("empty result changed remembered songs: %d, want %d", len(got), len(pushed))
	}
	again, err := application.orderRoam(t.Context(), "liked", library)
	if err != nil {
		t.Fatal(err)
	}
	for _, track := range again[:20] {
		if slices.Contains(roamTrackIDs(pushed), track.ID) {
			t.Errorf("%s led again after its pushed memory was kept", track.ID)
		}
	}
}

// TestRoamCanceledKeepsMemory keeps a canceled request's late answer from
// replacing what the request that won remembered, as another tile cancels
// the previous one while its answer is on the way.
func TestRoamCanceledKeepsMemory(t *testing.T) {
	application := &App{}
	library := roamLibrary(6, 3)
	if _, err := application.orderRoam(t.Context(), "liked", library); err != nil {
		t.Fatal(err)
	}
	pushed := slices.Clone(application.roamPushed["liked"])
	reversed := slices.Clone(library)
	slices.Reverse(reversed)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := application.orderRoam(ctx, "liked", reversed); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled roam error = %v, want context.Canceled", err)
	}
	if got := application.roamPushed["liked"]; !slices.Equal(roamTrackIDs(got), roamTrackIDs(pushed)) {
		t.Errorf("a canceled answer replaced the remembered songs: %v, want %v", got, pushed)
	}
}

// TestRoamCatalogLocalEndToEnd exercises Catalog.Roam through the local
// library and files, with no plugin installed and every network source off.
func TestRoamCatalogLocalEndToEnd(t *testing.T) {
	dir := t.TempDir()
	a := openTestRoamApp(t, dir)
	if err := a.settings.Update(func(st *settings.Settings) error {
		st.SourcesOff = nil
		for _, src := range settings.MusicSources {
			if src != settings.SourceFiles {
				st.SourcesOff = append(st.SourcesOff, src)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.Services().Roam.SetLearning(true); err != nil {
		t.Fatal(err)
	}
	var tracks []media.Track
	for i := range 12 {
		tracks = append(tracks, media.Track{
			ID: fmt.Sprintf("file:%d", i+1), Source: media.SourceFile,
			Title: "Local Song", Artists: []media.Ref{{Name: fmt.Sprintf("Artist %d", i)}}, Genre: "rock",
		})
	}
	for _, track := range tracks {
		if err := a.Services().Collection.SetLiked(t.Context(), track, true); err != nil {
			t.Fatal(err)
		}
	}
	catalog := &Catalog{a: a}
	first, err := catalog.Roam(t.Context(), "摇滚")
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(tracks) {
		t.Fatalf("first roam has %d songs, want %d", len(first), len(tracks))
	}
	if ch, ok := a.Services().Roam.Reason(first[0].ID); !ok || ch.Reason == "" {
		t.Fatalf("first track has no cached recommendation reason: %+v (%v)", ch, ok)
	}
	if err := a.Services().Roam.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Services().Roam.Reason(first[0].ID); ok {
		t.Fatal("Clear kept a stale recommendation reason")
	}
}

func openTestRoamApp(t *testing.T, dir string) *App {
	a := localRoamHost(t, dir)
	testFileProvider(t, a)
	return a
}

func localRoamHost(t *testing.T, dir string) *App {
	t.Helper()
	a, err := New(Options{
		DataDir:      filepath.Join(dir, "data"),
		CacheDir:     filepath.Join(dir, "cache"),
		LogsDir:      filepath.Join(dir, "logs"),
		Builtin:      builtin.FS,
		Version:      "test",
		ProblemWait:  -1,
		SecretKeeper: newKeeper(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a
}

func TestRoamModeLearningPersistenceAndPrivacy(t *testing.T) {
	dir := t.TempDir()
	a := openTestRoamApp(t, dir)
	r := a.Services().Roam

	if r.Mode() != recommend.RoamBalanced {
		t.Fatalf("default mode = %q, want balanced", r.Mode())
	}
	if r.Learning() {
		t.Fatal("learning enabled by default, want false")
	}

	if err := r.SetMode(recommend.RoamFamiliar); err != nil {
		t.Fatal(err)
	}
	if r.Mode() != recommend.RoamFamiliar {
		t.Fatalf("mode = %q, want familiar", r.Mode())
	}
	if err := r.SetMode(recommend.RoamExplore); err != nil {
		t.Fatal(err)
	}
	if err := r.SetLearning(true); err != nil {
		t.Fatal(err)
	}
	a.Close()

	// Reopen on the same DataDir to verify local persistence across restart.
	b := openTestRoamApp(t, dir)
	rb := b.Services().Roam
	if rb.Mode() != recommend.RoamExplore {
		t.Fatalf("persisted mode = %q, want explore", rb.Mode())
	}
	if !rb.Learning() {
		t.Fatal("persisted learning = false, want true")
	}

	// Strictly local: roam.json and recommend.json must never be in sync/backup parts.
	for _, forbidden := range []string{"roam.json", "recommend.json"} {
		if slices.Contains(gitsync.Parts, forbidden) || slices.Contains(backupParts, forbidden) {
			t.Fatalf("%s must remain strictly local and never uploaded/synced", forbidden)
		}
	}
}

func TestRoamEventIngestionAndLearningGuard(t *testing.T) {
	dir := t.TempDir()
	a := openTestRoamApp(t, dir)
	svc := a.Services()
	ctx := t.Context()

	liked := media.Track{ID: "file:10", Source: media.SourceFile, Title: "Liked Song", Artists: []media.Ref{{Name: "Artist A"}}, Genre: "pop", DurationMs: 200000}
	fresh := media.Track{ID: "file:20", Source: media.SourceFile, Title: "Fresh Song", Artists: []media.Ref{{Name: "Artist B"}}, Genre: "jazz", DurationMs: 200000}
	skipped := media.Track{ID: "file:30", Source: media.SourceFile, Title: "Skipped Song", Artists: []media.Ref{{Name: "Artist C"}}, Genre: "rock", DurationMs: 200000}
	saved := media.Track{ID: "file:40", Source: media.SourceFile, Title: "Saved Song", Artists: []media.Ref{{Name: "Artist D"}}, Genre: "folk", DurationMs: 200000}

	// Learning is OFF by default: events and ratings must record nothing in taste profile.
	a.RecordListening(recommend.Event{Track: liked, Origin: recommend.Roam, Reason: recommend.NaturalEnd, Duration: 100 * time.Second, Covered: 95 * time.Second})
	a.RecordListening(recommend.Event{Track: skipped, Origin: recommend.Roam, Reason: recommend.UserSkip, Duration: 100 * time.Second, Covered: 10 * time.Second})
	if err := svc.Collection.SetLiked(ctx, liked, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.Collection.SetDisliked(ctx, fresh, true); err != nil {
		t.Fatal(err)
	}
	pl, err := svc.Collection.CreatePlaylist("My Mix", "", []media.Track{saved})
	if err != nil {
		t.Fatal(err)
	}
	if got := svc.Roam.Summary(); len(got) != 0 {
		t.Fatalf("learning off recorded taste preferences: %+v", got)
	}
	if err := svc.Collection.SetLiked(ctx, liked, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.Collection.SetDisliked(ctx, fresh, false); err != nil {
		t.Fatal(err)
	}

	// Turn learning ON.
	if err := svc.Roam.SetLearning(true); err != nil {
		t.Fatal(err)
	}

	// Playback errors, remote skips, interruptions, and late skips must NOT record skips or plays.
	a.RecordListening(recommend.Event{Track: skipped, Origin: recommend.Roam, Reason: recommend.PlaybackError, Duration: 100 * time.Second, Covered: 5 * time.Second})
	a.RecordListening(recommend.Event{Track: skipped, Origin: recommend.Roam, Reason: recommend.RemoteSkip, Duration: 100 * time.Second, Covered: 5 * time.Second})
	a.RecordListening(recommend.Event{Track: skipped, Origin: recommend.Roam, Reason: recommend.Interrupted, Duration: 100 * time.Second, Covered: 5 * time.Second})
	a.RecordListening(recommend.Event{Track: skipped, Origin: recommend.Roam, Reason: recommend.UserSkip, Duration: 100 * time.Second, Covered: 60 * time.Second})
	if got := svc.Roam.Summary(); len(got) != 0 {
		t.Fatalf("non-skip/error events recorded preferences: %+v", got)
	}

	// Completion, quick skip, like, favorite, dislike, and dislike undo.
	a.RecordListening(recommend.Event{Track: liked, Origin: recommend.Roam, Reason: recommend.NaturalEnd, Duration: 100 * time.Second, Covered: 95 * time.Second})
	a.RecordListening(recommend.Event{Track: skipped, Origin: recommend.Roam, Reason: recommend.UserSkip, Duration: 100 * time.Second, Covered: 10 * time.Second})
	if err := svc.Collection.SetLiked(ctx, liked, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.Collection.AddToPlaylist(ctx, pl.ID, []media.Track{saved}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Collection.SetDisliked(ctx, fresh, true); err != nil {
		t.Fatal(err)
	}

	if !a.taste.IsDisliked(fresh.ID) {
		t.Fatal("fresh track not marked disliked in taste profile")
	}
	// Disliked track is excluded from ranked roam choices.
	if err := svc.Roam.SetMode(recommend.RoamFamiliar); err != nil {
		t.Fatal(err)
	}
	choices, err := a.orderRoamChoices(ctx, "摇滚", []media.Track{fresh, skipped, liked})
	if err != nil {
		t.Fatal(err)
	}
	if len(choices) != 2 || choices[0].Track.ID != liked.ID || choices[1].Track.ID != skipped.ID {
		t.Fatalf("familiar choices = %+v, want [liked, skipped] without disliked", choices)
	}
	if ch, ok := svc.Roam.Reason(liked.ID); !ok || ch.Reason != "you liked this song" {
		t.Fatalf("stored reason for liked = %+v (%v)", ch, ok)
	}

	// Undo dislike and switch to Explore: fresh discovery leads.
	if err := svc.Collection.SetDisliked(ctx, fresh, false); err != nil {
		t.Fatal(err)
	}
	if a.taste.IsDisliked(fresh.ID) {
		t.Fatal("dislike was not undone in taste profile")
	}
	if err := svc.Roam.SetMode(recommend.RoamExplore); err != nil {
		t.Fatal(err)
	}
	explore, err := a.orderRoamChoices(ctx, "jazz", []media.Track{liked, fresh})
	if err != nil {
		t.Fatal(err)
	}
	if len(explore) != 2 || explore[0].Track.ID != fresh.ID {
		t.Fatalf("explore choices = %+v, want fresh first", explore)
	}
	a.Close()

	// Reopen and verify summary + labels survive restart.
	b := openTestRoamApp(t, dir)
	rb := b.Services().Roam
	tracks, artists, genres := rb.Counts()
	if tracks < 3 || artists < 3 || genres < 3 {
		t.Fatalf("counts after restart = (%d, %d, %d), want >= 3 each", tracks, artists, genres)
	}
	var foundLiked bool
	for _, item := range rb.Summary() {
		if item.Kind == "track" && item.Key == liked.ID {
			foundLiked = true
			if !item.Liked || item.Plays != 1 || item.Label != "Liked Song - Artist A" {
				t.Fatalf("persisted summary item = %+v", item)
			}
		}
	}
	if !foundLiked {
		t.Fatal("liked track missing from summary after restart")
	}
}

func TestRoamExportForgetAndClear(t *testing.T) {
	dir := t.TempDir()
	a := openTestRoamApp(t, dir)
	r := a.Services().Roam
	if err := r.SetMode(recommend.RoamFamiliar); err != nil {
		t.Fatal(err)
	}
	if err := r.SetLearning(true); err != nil {
		t.Fatal(err)
	}
	song := media.Track{ID: "file:99", Source: media.SourceFile, Title: "Night Drive", Artists: []media.Ref{{Name: "Synth"}}, Genre: "electronic"}
	if err := a.Services().Collection.SetLiked(t.Context(), song, true); err != nil {
		t.Fatal(err)
	}

	exportPath := filepath.Join(dir, "export.json")
	if err := r.Export(exportPath); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc RoamExport
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Mode != "familiar" || !doc.Learning || len(doc.Preferences) == 0 {
		t.Fatalf("unexpected exported doc: %+v", doc)
	}

	if err := r.ForgetTrack(song.ID); err != nil {
		t.Fatal(err)
	}
	if tracks, _, _ := r.Counts(); tracks != 0 {
		t.Fatalf("tracks after ForgetTrack = %d, want 0", tracks)
	}

	if err := a.Services().Collection.SetLiked(t.Context(), song, true); err != nil {
		t.Fatal(err)
	}
	if err := r.Clear(); err != nil {
		t.Fatal(err)
	}
	if got := r.Summary(); len(got) != 0 {
		t.Fatalf("summary after Clear = %+v, want empty", got)
	}
	a.Close()

	b := openTestRoamApp(t, dir)
	rb := b.Services().Roam
	if len(rb.Summary()) != 0 {
		t.Fatalf("summary persisted after Clear: %+v", rb.Summary())
	}
	if rb.Mode() != recommend.RoamFamiliar {
		t.Fatalf("Clear reset mode to %q, want familiar", rb.Mode())
	}
}

func TestRoamRecordingVersionsAndShortBatches(t *testing.T) {
	a := &App{}
	studio := media.Track{ID: "file:studio", Source: media.SourceFile, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000, ISRC: "TWA530300001"}
	upload := studio
	upload.ID, upload.Source, upload.Title, upload.ISRC = "pl:demo/music:42", media.PluginSource("demo", "music"), "晴天 (Official Audio)", ""
	upload.Artists = []media.Ref{{Name: "周杰倫"}}
	live := upload
	live.ID, live.Title = "pl:demo/music:43", "晴天 (Live Video)"
	other := studio
	other.ID, other.ISRC = "file:other", "TWA530300002"
	first, err := a.orderRoam(t.Context(), "pop", []media.Track{studio, upload, live, other})
	if err != nil || !slices.Equal(roamTrackIDs(first), []string{studio.ID, live.ID, other.ID}) {
		t.Fatalf("recordings %v: %v", roamTrackIDs(first), err)
	}
	if _, err := a.orderRoam(t.Context(), "pop", roamLibrary(2, 2)); err != nil {
		t.Fatal(err)
	}
	next, err := a.orderRoamChoices(t.Context(), "pop", []media.Track{upload, roamLibrary(3, 3)[2]})
	if err != nil || len(next) != 2 || next[0].Track.ID == upload.ID || next[1].Tier != recommend.TierRecent {
		t.Fatalf("lost earlier recording: %+v %v", next, err)
	}
}

func TestRoamAccessBeforeRecordingDedup(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	var songs []media.Track
	for _, name := range []string{"trial", "member"} {
		remove, err := a.PluginSources().Register(name, name, name, name, []string{"*.kugou.com"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
			AvailabilityBatch: func(ctx context.Context, ids []string) ([]pluginsources.Availability, error) {
				if !slices.Equal(ids, []string{name}) {
					t.Errorf("wrong source IDs %v", ids)
				}
				state := "preview"
				if name == "member" {
					state = "vip"
				}
				return []pluginsources.Availability{{ID: name, State: state}}, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(remove)
		src := media.PluginSource(name, name)
		songs = append(songs, media.Track{ID: media.ID(src, name), Source: src, Title: "Same recording", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 210000})
	}
	for _, online := range []bool{true, false} {
		choices, err := a.rankRoam(t.Context(), RoamPersonal, songs, nil, nil, 20, online)
		if err != nil || len(choices) != 1 || choices[0].Track.ID != songs[1].ID {
			t.Fatalf("online=%v access=%v err=%v", online, choices, err)
		}
	}
}

func TestRoamAccessChecksReplacementsBeforeTruncating(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	var checked int
	remove, err := a.PluginSources().Register("test", "test", "test", "test", []string{"*.kugou.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
		pluginsources.Options{AvailabilityBatch: func(_ context.Context, ids []string) ([]pluginsources.Availability, error) {
			checked += len(ids)
			var rows []pluginsources.Availability
			for _, id := range ids {
				state := "restricted"
				if id == "full" {
					state = "purchased"
				}
				rows = append(rows, pluginsources.Availability{ID: id, State: state})
			}
			return rows, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	src := media.PluginSource("test", "test")
	var songs []media.Track
	for _, id := range []string{"first", "second", "full"} {
		songs = append(songs, media.Track{ID: media.ID(src, id), Source: src, Title: id, Artists: []media.Ref{{Name: "Band"}}, DurationMs: 210000})
	}
	choices, err := a.rankRoam(t.Context(), RoamPersonal, songs, nil, nil, 1, true)
	if err != nil || checked != len(songs) || len(choices) != 1 || choices[0].Track.ID != songs[2].ID {
		t.Fatalf("checked=%d choices=%v err=%v", checked, choices, err)
	}
}

func TestRoamOfficialVideoCredits(t *testing.T) {
	studio := media.Track{ID: "file:song", Title: "叶有灯", DurationMs: 245000, Artists: []media.Ref{{Name: "MyGO!!!!!"}}}
	upload := media.Track{ID: "pl:demo/music:mv", Source: media.PluginSource("demo", "music"), DurationMs: 246000,
		Title: "【Official Music Video】叶有灯（Candle） / MyGO!!!!!【原创歌曲】", Artists: []media.Ref{{Name: "Shared channel"}}}
	live := upload
	live.ID, live.Title = "pl:demo/music:live", "【Official Music Video】叶有灯（Live） / MyGO!!!!!"
	other := upload
	other.ID, other.Title = "pl:demo/music:other", "【Official Music Video】叶有灯 / CRYCHIC"
	var recordings match.Recordings
	key := recordings.Key(upload)
	if recordings.Key(studio) != key || recordings.Key(live) == key || recordings.Key(other) == key {
		t.Fatal("expected only the matching official upload to share the studio recording")
	}
}
