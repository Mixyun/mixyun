package app

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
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

// roamLibrary makes count songs of artists, each with four.
func roamLibrary(count, artists int) []media.Track {
	tracks := make([]media.Track, count)
	for index := range tracks {
		tracks[index] = media.Track{
			ID: fmt.Sprintf("ne:%d", index+1), Source: media.SourceNetEase,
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
		return media.Track{ID: id, Source: media.SourceNetEase, Title: id, Artists: []media.Ref{{Name: artist}}}
	}
	library := []media.Track{
		candidate("ne:a1", "A"), candidate("ne:b1", "B"),
		candidate("ne:a2", "A"), candidate("ne:b2", "B"),
		candidate("ne:c1", "C"),
	}
	recent := []string{player.SongKey(library[4])}
	ordered := orderRoamBatch(library, recent, func(media.Track) bool { return false })
	want := []string{"ne:a1", "ne:b1", "ne:a2", "ne:b2", "ne:c1"}
	if got := roamTrackIDs(ordered); !slices.Equal(got, want) {
		t.Errorf("fresh tier order = %v, want %v", got, want)
	}
}

// TestRoamMajorityArtistBeforeFreshTier keeps the strict majority-artist
// safeguard ahead of freshness: two fresh songs by B and C cannot leave the
// three previously pushed A songs adjacent at the end.
func TestRoamMajorityArtistBeforeFreshTier(t *testing.T) {
	candidate := func(id, artist string) media.Track {
		return media.Track{ID: id, Source: media.SourceNetEase, Title: id, Artists: []media.Ref{{Name: artist}}}
	}
	library := []media.Track{
		candidate("ne:a1", "A"), candidate("ne:a2", "A"), candidate("ne:a3", "A"),
		candidate("ne:b1", "B"), candidate("ne:c1", "C"),
	}
	recent := []string{player.SongKey(library[0]), player.SongKey(library[1]), player.SongKey(library[2])}
	ordered := orderRoamBatch(library, recent, func(media.Track) bool { return false })
	want := []string{"ne:a1", "ne:b1", "ne:a2", "ne:c1", "ne:a3"}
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
								ID: fmt.Sprintf("ne:%d", i), Source: media.SourceNetEase,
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
						if !seen[fmt.Sprintf("ne:%d", i)] {
							t.Fatalf("artists=%v tiers=%v: lost ne:%d", artists, tiersAt, i)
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
		id := fmt.Sprintf("ne:%d", index+1)
		library = append(library, media.Track{ID: id, Source: media.SourceNetEase, Title: id,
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
	other.ID = "ne:99"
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
	if got := application.roamPushed["liked"]; !slices.Equal(got, pushed) {
		t.Fatalf("empty result changed remembered songs: %d, want %d", len(got), len(pushed))
	}
	again, err := application.orderRoam(t.Context(), "liked", library)
	if err != nil {
		t.Fatal(err)
	}
	for _, track := range again[:20] {
		if slices.Contains(pushed, player.SongKey(track)) {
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
	if got := application.roamPushed["liked"]; !slices.Equal(got, pushed) {
		t.Errorf("a canceled answer replaced the remembered songs: %v, want %v", got, pushed)
	}
}

// TestRoamCatalogRealEntry exercises Catalog.Roam through NetEase's HTTP
// client with an old library's history on disk: discoveries lead, pushes
// carry across calls, and the library is neither changed nor extended.
func TestRoamCatalogRealEntry(t *testing.T) {
	const total = 80
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/weapi/playlist/list":
			fmt.Fprint(w, `{"code":200,"playlists":[{"id":1}]}`)
		case "/weapi/v6/playlist/detail":
			ids := make([]string, total)
			for index := range ids {
				ids[index] = fmt.Sprintf(`{"id":%d}`, index+1)
			}
			fmt.Fprintf(w, `{"code":200,"playlist":{"trackIds":[%s]}}`, strings.Join(ids, ","))
		case "/weapi/v3/song/detail":
			songs := make([]string, total)
			for index := range songs {
				n := index + 1
				songs[index] = fmt.Sprintf(`{"id":%d,"name":"Song %d","ar":[{"id":%d,"name":"Artist %d"}]}`, n, index, n, index)
			}
			fmt.Fprintf(w, `{"code":200,"songs":[%s]}`, strings.Join(songs, ","))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	libraryPath := filepath.Join(dir, "library.json")
	legacy := `{"liked":[],"playlists":[],"history":[{"track":{"id":"ne:80","source":"netease","title":"Song 79","artists":[{"name":"Artist 79"}]},"playedAt":"2025-01-01T00:00:00Z"}],"searches":[]}`
	if err := os.WriteFile(libraryPath, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	lib, err := library.Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	preferences, err := store.Open(filepath.Join(dir, "settings.json"), settings.Default())
	if err != nil {
		t.Fatal(err)
	}
	client := netease.New()
	client.BaseURL = server.URL
	application := &App{library: lib, settings: preferences, netease: client}
	catalog := &Catalog{a: application}
	before, err := os.ReadFile(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	first, err := catalog.Roam(t.Context(), "摇滚")
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != total || first[len(first)-1].ID != "ne:80" {
		t.Fatalf("first roam has %d songs, last %q; want the old history song last", len(first), first[len(first)-1].ID)
	}
	pushed := slices.Clone(application.roamPushed["摇滚"])
	if len(pushed) != roamRemembered || slices.Contains(pushed, player.SongKey(first[len(first)-1])) {
		t.Fatalf("remembered %d songs, with the played song pushed: %v", len(pushed), pushed)
	}
	second, err := catalog.Roam(t.Context(), "摇滚")
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != total {
		t.Fatalf("second roam has %d songs, want %d", len(second), total)
	}
	got := map[string]bool{}
	for _, track := range second[:20] {
		key := player.SongKey(track)
		if slices.Contains(pushed, key) {
			t.Errorf("%s led the second roam after being pushed", track.ID)
		}
		got[key] = true
	}
	if len(got) != 20 || second[19].ID != "ne:80" {
		t.Errorf("second roam led with %d of the 20 fresh songs; played song is %q at 20", len(got), second[19].ID)
	}
	after, err := os.ReadFile(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(after, before) {
		t.Error("roaming rewrote the library file")
	}
}
