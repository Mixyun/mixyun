package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

// TestRoamForgetTrackConcurrentRecordListening checks ForgetTrack does not
// mutate the shared labels map while listening learning writes it.
func TestRoamForgetTrackConcurrentRecordListening(t *testing.T) {
	dir := t.TempDir()
	a := openTestRoamApp(t, dir)
	r := a.Services().Roam
	if err := r.SetLearning(true); err != nil {
		t.Fatal(err)
	}
	track := media.Track{
		ID: "file:race", Source: media.SourceFile, Title: "Race Song",
		Artists: []media.Ref{{Name: "Race Artist"}}, Genre: "pop", DurationMs: 200000,
	}
	if err := a.Services().Collection.SetLiked(t.Context(), track, true); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(3)
		go func() {
			defer wg.Done()
			for range 50 {
				_ = r.ForgetTrack(track.ID)
			}
		}()
		go func() {
			defer wg.Done()
			for range 50 {
				a.RecordListening(recommend.Event{
					Track: track, Origin: recommend.Roam, Reason: recommend.NaturalEnd,
					Duration: 100 * time.Second, Covered: 95 * time.Second,
				})
			}
		}()
		go func() {
			defer wg.Done()
			for range 50 {
				a.RecordListening(recommend.Event{
					Track: track, Origin: recommend.Roam, Reason: recommend.UserSkip,
					Duration: 100 * time.Second, Covered: 10 * time.Second,
				})
			}
		}()
	}
	wg.Wait()
	if err := r.ForgetTrack(track.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.roamPrefs.Get().Labels[track.ID]; ok {
		t.Fatal("ForgetTrack left the track label in roam preferences")
	}
}

// TestRoamChoicesCacheIsBoundedAndCleared checks the reason cache stops at
// its limit and Roam.Clear forgets every cached reason.
func TestRoamChoicesCacheIsBoundedAndCleared(t *testing.T) {
	dir := t.TempDir()
	a := openTestRoamApp(t, dir)
	r := a.Services().Roam
	a.roamMu.Lock()
	for i := range roamChoiceLimit + 300 {
		a.rememberRoamChoicesLocked([]recommend.Choice{{
			Track:  media.Track{ID: fmt.Sprintf("file:%d", i), Source: media.SourceFile, Title: fmt.Sprintf("Song %d", i)},
			Reason: "a new song to discover",
		}})
	}
	size := len(a.roamChoices)
	last := fmt.Sprintf("file:%d", roamChoiceLimit+299)
	_, hasLast := a.roamChoices[last]
	a.roamMu.Unlock()
	if size > roamChoiceLimit {
		t.Fatalf("roamChoices holds %d entries, want at most %d", size, roamChoiceLimit)
	}
	if !hasLast {
		t.Fatal("the newest cached recommendation reason was evicted")
	}
	if _, ok := r.Reason(last); !ok {
		t.Fatal("cached reason missing before Clear")
	}
	if err := r.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Reason(last); ok {
		t.Fatal("Roam.Clear left a stale recommendation reason cached")
	}
	a.roamMu.Lock()
	size = len(a.roamChoices)
	a.roamMu.Unlock()
	if size != 0 {
		t.Fatalf("roamChoices holds %d entries after Clear, want 0", size)
	}
}

// TestRoamPluginSourcesAndRoamHook checks enabled plugin sources contribute
// candidates through search, and through the reserved roam hook when they
// provide one.
func TestRoamPluginSourcesAndRoamHook(t *testing.T) {
	dir := t.TempDir()
	a := openTestRoamApp(t, dir)
	if err := a.settings.Update(func(st *settings.Settings) error {
		st.SourcesOff = append([]string(nil), settings.MusicSources...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var searchCalls, roamCalls int
	searchTrack := media.Track{ID: media.PluginSourceID("searchplugin", "src", "S1"), Source: media.PluginSource("searchplugin", "src"), Title: "From Search", Artists: []media.Ref{{Name: "Search Artist"}}}
	roamTrack := media.Track{ID: media.PluginSourceID("roamplugin", "src", "R1"), Source: media.PluginSource("roamplugin", "src"), Title: "From Roam Hook", Artists: []media.Ref{{Name: "Roam Artist"}}}
	removeSearch, err := a.PluginSources().Register("searchplugin", "Search Plugin", "src", "Search Source", []string{"*.example.com"},
		func(_ context.Context, q string) ([]media.Track, error) {
			searchCalls++
			return []media.Track{{ID: "S1", Title: searchTrack.Title, Artists: searchTrack.Artists}}, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://audio.example.com/a.mp3", MimeType: "audio/mpeg"}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	defer removeSearch()
	removeRoam, err := a.PluginSources().Register("roamplugin", "Roam Plugin", "src", "Roam Source", []string{"*.example.com"},
		func(context.Context, string) ([]media.Track, error) {
			t.Error("the source's search was called instead of its roam hook")
			return nil, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://audio.example.com/a.mp3", MimeType: "audio/mpeg"}, nil
		},
		pluginsources.Options{Roam: func(_ context.Context, tag string) ([]media.Track, error) {
			roamCalls++
			return []media.Track{{ID: "R1", Title: roamTrack.Title, Artists: roamTrack.Artists}}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer removeRoam()

	choices, err := (&Catalog{a: a}).RoamChoices(t.Context(), "摇滚")
	if err != nil {
		t.Fatal(err)
	}
	if searchCalls != 1 || roamCalls != 1 {
		t.Fatalf("plugin calls: search=%d roam=%d, want 1 each", searchCalls, roamCalls)
	}
	ids := map[string]bool{}
	for _, ch := range choices {
		ids[ch.Track.ID] = true
	}
	if len(choices) != 2 || !ids[searchTrack.ID] || !ids[roamTrack.ID] {
		t.Fatalf("choices = %+v, want both plugin candidates", choices)
	}
}

// TestRoamForgetTrackSnapshotKeepsSharedMapIntact verifies ForgetTrack
// replaces the labels map rather than mutating the one readers hold.
func TestRoamForgetTrackSnapshotKeepsSharedMapIntact(t *testing.T) {
	prefs, err := store.Open(filepath.Join(t.TempDir(), "roam.json"), roamPrefs{Mode: recommend.RoamBalanced.String()})
	if err != nil {
		t.Fatal(err)
	}
	if err := prefs.Update(func(p *roamPrefs) error {
		p.Labels = map[string]string{"file:a": "A", "file:b": "B"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	taste := recommend.NewProfile()
	if err := taste.Record(media.Track{ID: "file:a", Title: "A", Artists: []media.Ref{{Name: "Artist"}}}, recommend.SignalLike, time.Now()); err != nil {
		t.Fatal(err)
	}
	a := &App{roamPrefs: prefs, taste: taste}
	before := prefs.Get().Labels
	if err := (&Roam{a: a}).ForgetTrack("file:a"); err != nil {
		t.Fatal(err)
	}
	if len(before) != 2 || before["file:a"] != "A" {
		t.Fatalf("ForgetTrack mutated the shared labels map: %v", before)
	}
	after := prefs.Get().Labels
	if after["file:a"] != "" || after["file:b"] != "B" {
		t.Fatalf("labels after ForgetTrack = %v", after)
	}
}

func TestRoamUnmatchedLocalFallbackDoesNotFloodOnlineGenre(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	a.youtube = nil
	rock := media.Track{
		ID: "file:rock-1", Source: media.SourceFile, Title: "Loud Guitars",
		Artists: []media.Ref{{Name: "Rock Band"}}, Genre: "rock", DurationMs: 200000,
	}
	if err := a.Services().Collection.SetLiked(t.Context(), rock, true); err != nil {
		t.Fatal(err)
	}

	classicalSource := media.PluginSource("demo", "classical")
	remove, err := a.PluginSources().Register("demo", "Demo", "classical", "Classical", []string{"audio.example.com"},
		func(_ context.Context, tag string) ([]media.Track, error) {
			if tag == "古典" {
				return []media.Track{{ID: "C1", Title: "Nocturne", Artists: []media.Ref{{Name: "Chopin"}}}}, nil
			}
			return nil, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://audio.example.com/c.mp3", MimeType: "audio/mpeg"}, nil
		},
		pluginsources.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()

	choices, err := (&Catalog{a: a}).RoamChoices(t.Context(), "古典")
	if err != nil {
		t.Fatal(err)
	}
	if len(choices) != 1 || choices[0].Track.Source != classicalSource {
		t.Fatalf("classical roam leaked unrelated local tracks: %+v", choices)
	}

	// When no source matches a tag, local fallback still keeps roaming working.
	fallbackChoices, err := (&Catalog{a: a}).RoamChoices(t.Context(), "金属")
	if err != nil {
		t.Fatal(err)
	}
	if len(fallbackChoices) != 1 || fallbackChoices[0].Track.ID != rock.ID {
		t.Fatalf("fallback roam = %+v, want local fallback track %s", fallbackChoices, rock.ID)
	}
}

func TestRoamRemoteErrorsNotSwallowedWhenLocalEmpty(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	a.youtube = nil
	wantErr := errors.New("upstream offline")
	remove, err := a.PluginSources().Register("demo", "Demo", "broken", "Broken", []string{"audio.example.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, wantErr },
		func(context.Context, media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://audio.example.com/a.mp3", MimeType: "audio/mpeg"}, nil
		},
		pluginsources.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()

	tracks, err := (&Catalog{a: a}).RoamChoices(t.Context(), "流行")
	if !errors.Is(err, wantErr) || len(tracks) != 0 {
		t.Fatalf("RoamChoices() = (%v, %v), want error %v", tracks, err, wantErr)
	}
}

func TestRoamLocalCandidatesRespectSourceToggles(t *testing.T) {
	a := localRoamHost(t, t.TempDir())
	remove := testFileProvider(t, a)
	localTrack := media.Track{
		ID: "file:local-1", Source: media.SourceFile, Title: "Local Song",
		Artists: []media.Ref{{Name: "Local"}}, Genre: "pop", DurationMs: 200000,
	}
	uninstalledPluginTrack := media.Track{
		ID: "pl:gone/src:1", Source: media.PluginSource("gone", "src"), Title: "Gone Song",
		Artists: []media.Ref{{Name: "Gone"}}, Genre: "pop", DurationMs: 200000,
	}
	if err := a.Services().Collection.SetLiked(t.Context(), localTrack, true); err != nil {
		t.Fatal(err)
	}
	if err := a.Services().Collection.SetLiked(t.Context(), uninstalledPluginTrack, true); err != nil {
		t.Fatal(err)
	}

	// Uninstalled plugin track is filtered out while local file track remains.
	liked, err := (&Catalog{a: a}).RoamChoices(t.Context(), RoamLiked)
	if err != nil {
		t.Fatal(err)
	}
	if len(liked) != 1 || liked[0].Track.ID != localTrack.ID {
		t.Fatalf("RoamLiked = %+v, want only %s", liked, localTrack.ID)
	}

	remove()
	liked, err = (&Catalog{a: a}).RoamChoices(t.Context(), RoamLiked)
	if err != nil {
		t.Fatal(err)
	}
	if len(liked) != 0 {
		t.Fatalf("RoamLiked with local files off = %+v, want empty", liked)
	}
}

func TestRoamChoicesCacheStrictLimitAndFIFO(t *testing.T) {
	a := &App{}
	fill := make([]recommend.Choice, roamChoiceLimit)
	for i := range fill {
		fill[i] = recommend.Choice{
			Track:  media.Track{ID: fmt.Sprintf("file:%d", i), Title: fmt.Sprintf("S%d", i)},
			Reason: "old",
		}
	}
	a.roamMu.Lock()
	a.rememberRoamChoicesLocked(fill)
	// Mix an existing ID (file:0) with 5 new IDs: map must stay at roamChoiceLimit,
	// file:0 and the 5 new IDs must be kept, and the oldest untouched IDs (file:1..5) evicted.
	mixed := []recommend.Choice{
		{Track: media.Track{ID: "file:0", Title: "S0"}, Reason: "refreshed"},
		{Track: media.Track{ID: "file:new-1", Title: "N1"}, Reason: "new"},
		{Track: media.Track{ID: "file:new-2", Title: "N2"}, Reason: "new"},
		{Track: media.Track{ID: "file:new-3", Title: "N3"}, Reason: "new"},
		{Track: media.Track{ID: "file:new-4", Title: "N4"}, Reason: "new"},
		{Track: media.Track{ID: "file:new-5", Title: "N5"}, Reason: "new"},
	}
	a.rememberRoamChoicesLocked(mixed)
	gotLen := len(a.roamChoices)
	got0, has0 := a.roamChoices["file:0"]
	_, has1 := a.roamChoices["file:1"]
	_, hasNew5 := a.roamChoices["file:new-5"]
	a.roamMu.Unlock()

	if gotLen != roamChoiceLimit {
		t.Fatalf("roamChoices len = %d, want %d", gotLen, roamChoiceLimit)
	}
	if !has0 || got0.Reason != "refreshed" {
		t.Fatalf("refreshed entry file:0 = (%+v, %v), want refreshed", got0, has0)
	}
	if has1 {
		t.Fatal("oldest untouched entry file:1 was not evicted")
	}
	if !hasNew5 {
		t.Fatal("new entry file:new-5 missing from cache")
	}
}

func TestRoamPersonalSpacesAcrossQueueBoundary(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	songs := roamLibrary(3, 2)
	if _, err := a.library.LikeAll(songs); err != nil {
		t.Fatal(err)
	}
	catalog := &Catalog{a: a}
	// The user may edit the queue after ranking. Its tail is another
	// upload of song 3 by the first candidate's artist.
	tail := songs[2]
	tail.ID = "yt:tail"
	tail.Source = media.SourceYouTube
	tail.Artists = []media.Ref{{ID: "yt:artist", Name: "ARTIST 0"}}
	got, err := catalog.RoamBatch(t.Context(), RoamPersonal, []media.Track{tail})
	if err != nil || !slices.Equal(roamTrackIDs(got), []string{songs[1].ID, songs[0].ID}) {
		t.Fatalf("queue refill: %v, %v", roamTrackIDs(got), err)
	}
}

func TestRoamBatchDrainsPoolAndHonorsAutoplay(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	a.youtube = nil
	catalog := &Catalog{a: a}
	songs := roamLibrary(45, 15)
	for _, song := range songs {
		if err := a.Services().Collection.SetLiked(t.Context(), song, true); err != nil {
			t.Fatal(err)
		}
	}
	for _, tag := range []string{RoamLiked, RoamPersonal} {
		var queued []media.Track
		seen := map[string]bool{}
		for _, want := range []int{20, 20, 5, 0} {
			batch, err := catalog.RoamBatch(t.Context(), tag, queued)
			if err != nil || len(batch) != want {
				t.Fatalf("after %d: got %d, want %d: %v", len(queued), len(batch), want, err)
			}
			for _, song := range batch {
				if seen[song.ID] {
					t.Fatalf("repeated %s", song.ID)
				}
				seen[song.ID] = true
			}
			queued = append(queued, batch...)
		}
		if len(a.roamPushed[tag]) != len(songs) {
			t.Fatalf("remembered %d songs", len(a.roamPushed[tag]))
		}
	}
	if err := a.settings.Update(func(s *settings.Settings) error { s.Autoplay = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if tracks, err := catalog.Roam(t.Context(), RoamPersonal); err != nil || len(tracks) != len(songs) {
		t.Fatalf("autoplay off: got %d, %v", len(tracks), err)
	}
}

func TestRoamMixesSearchWithFeedsAfterSourceFailure(t *testing.T) {
	a := &App{}
	pool := roamLibrary(8, 8)
	fetch := func(tracks []media.Track) func(context.Context, string) ([]media.Track, error) {
		return func(context.Context, string) ([]media.Track, error) { return tracks, nil }
	}
	got, err := a.collectRoamCandidates(t.Context(), "rock",
		roamCandidateFetcher{search: true, fetch: fetch(pool[4:6])},
		roamCandidateFetcher{search: true, fetch: fetch(pool[6:])},
		roamCandidateFetcher{fetch: fetch(pool[:4])},
		roamCandidateFetcher{fetch: func(context.Context, string) ([]media.Track, error) { return nil, errors.New("offline") }},
		roamCandidateFetcher{fetch: fetch([]media.Track{{ID: "pl:gone/src:1", Title: "Removed"}})},
	)
	want := []string{"file:1", "file:2", "file:5", "file:3", "file:4", "file:7", "file:6", "file:8"}
	if err != nil || !slices.Equal(roamTrackIDs(got), want) {
		t.Fatalf("mixed pool: %v %v", roamTrackIDs(got), err)
	}
}

func TestRoamPersonalUsesOnlySourceOwnSeedAndLikes(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	src := media.PluginSource("radioexample", "src")
	seed := media.Track{ID: media.PluginSourceID("radioexample", "src", "one"), Source: src, Title: "Seed", Artists: []media.Ref{{Name: "Known"}}}
	remove, err := a.PluginSources().Register("radioexample", "Example", "src", "Music", []string{"*.example.com"}, func(_ context.Context, q string) ([]media.Track, error) {
		if q != "Known" {
			t.Errorf("unexpected search %q", q)
		}
		return []media.Track{{ID: "two", Title: "Fresh", Artists: seed.Artists}}, nil
	}, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
		Roam: func(context.Context, string) ([]media.Track, error) {
			t.Error("personal mix used tag hook")
			return nil, nil
		},
		Liked: func(context.Context) ([]media.Track, error) {
			return []media.Track{{ID: "three", Title: "Remote like", Artists: []media.Ref{{Name: "Another"}}}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	if err := a.library.SetLiked(seed, true); err != nil {
		t.Fatal(err)
	}
	if err := a.Services().Roam.SetMode(recommend.RoamExplore); err != nil {
		t.Fatal(err)
	}
	choices, err := a.Services().Catalog.RoamChoices(t.Context(), RoamPersonal)
	if err != nil || len(choices) != 3 || choices[0].Track.Title != "Fresh" || !choices[1].Replay || !choices[2].Replay {
		t.Fatalf("personal choices: %+v, %v", choices, err)
	}
	if len(a.Services().Roam.Summary()) != 0 {
		t.Fatal("ranking wrote a profile with learning off")
	}
}

func TestRoamPersonalGenrelessPlaylistPreviewAndStart(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	songs := roamLibrary(4, 3)
	seed, other, unrelated, fresh := songs[0], songs[1], songs[2], songs[3]
	fresh.Artists = other.Artists
	if err := a.library.SetLiked(seed, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.library.CreatePlaylist("shared", "", []media.Track{seed, other}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.library.CreatePlaylist("other", "", []media.Track{unrelated, fresh}); err != nil {
		t.Fatal(err)
	}
	svc := a.Services()
	if err := svc.Roam.SetMode(recommend.RoamFamiliar); err != nil {
		t.Fatal(err)
	}
	preview, err := svc.Catalog.RoamPreview(t.Context())
	if err != nil || len(preview) != 4 || preview[0].Track.ID != seed.ID {
		t.Fatalf("familiar preview: %+v %v", preview, err)
	}
	if err := svc.Roam.SetMode(recommend.RoamExplore); err != nil {
		t.Fatal(err)
	}
	preview, err = svc.Catalog.RoamPreview(t.Context())
	if err != nil || len(preview) != 4 || preview[0].Track.ID != fresh.ID {
		t.Fatalf("explore preview: %+v %v", preview, err)
	}
	batch, err := svc.Catalog.Roam(t.Context(), RoamPersonal)
	if err != nil || len(batch) != 4 || batch[0].ID != fresh.ID {
		t.Fatalf("first batch: %v %v", roamTrackIDs(batch), err)
	}
}

func TestRoamMetadataIsBoundedAndPreviewIsOffline(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	src := media.PluginSource("metademo", "src")
	calls := 0
	remove, err := a.PluginSources().Register("metademo", "Demo", "src", "Music", []string{"*.example.com"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{Metadata: func(ctx context.Context, id string) (pluginsources.Metadata, error) {
		calls++
		return pluginsources.Metadata{Genres: []string{"Rock"}, Language: "ja"}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	tracks := roamLibrary(4, 4)
	for i := range tracks {
		tracks[i].Source = src
		tracks[i].ID = media.ID(src, fmt.Sprint(i))
	}
	if _, err := a.library.CreatePlaylist("Demo", "", tracks); err != nil {
		t.Fatal(err)
	}
	catalog := a.Services().Catalog
	if _, err := catalog.RoamPreview(t.Context()); err != nil || calls != 0 {
		t.Fatalf("preview: %d calls, %v", calls, err)
	}
	batch, err := catalog.Roam(t.Context(), RoamPersonal)
	if err != nil || len(batch) != 4 || calls != 2 {
		t.Fatalf("batch: %d tracks, %d calls, %v", len(batch), calls, err)
	}
	preview, err := catalog.RoamPreview(t.Context())
	if err != nil || len(preview) != 4 || calls != 2 || preview[0].Track.Genre != "Rock" {
		t.Fatalf("cached preview: %v %d %v", preview, calls, err)
	}
}

func TestRoamPersonalEmptyRadioDoesNotSearchUploader(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	src := media.PluginSource("videos", "channel")
	seed := media.Track{ID: media.ID(src, "one"), Source: src, Title: "Song", Artists: []media.Ref{{Name: "Uploader"}}}
	remove, err := a.PluginSources().Register("videos", "Videos", "channel", "Music", []string{"*.example.com"},
		func(context.Context, string) ([]media.Track, error) {
			t.Error("empty music radio fell back to a channel search")
			return nil, nil
		},
		func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
		pluginsources.Options{Radio: func(context.Context, media.Track) ([]media.Track, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	if err := a.library.SetLiked(seed, true); err != nil {
		t.Fatal(err)
	}
	tracks, err := a.Services().Catalog.Roam(t.Context(), RoamPersonal)
	if err != nil || len(tracks) != 1 || tracks[0].ID != seed.ID {
		t.Fatalf("expected the liked song, got %v, %v", tracks, err)
	}
}

func TestRoamPersonalRemoteSeed(t *testing.T) {
	for _, mode := range []string{"radio", "search", "offline", "signed-out", "switch", "empty", "disliked"} {
		t.Run(mode, func(t *testing.T) {
			a := openTestRoamApp(t, t.TempDir())
			reg := a.PluginSources()
			src := media.PluginSource("starter", "src")
			seed := media.Track{ID: "seed", Title: "Saved song", Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 198000}
			fresh := media.Track{ID: "new", Title: "New song", Artists: seed.Artists, DurationMs: 178000}
			var reads, calls int
			opts := pluginsources.Options{
				Auth: pluginsources.AuthHooks{Status: func(context.Context) (pluginsources.AccountStatus, error) {
					return pluginsources.AccountStatus{SignedIn: mode != "signed-out", ID: "me"}, nil
				}, SignOut: func(context.Context) error { return nil }},
				Liked: func(context.Context) ([]media.Track, error) {
					reads++
					if mode == "empty" {
						return nil, nil
					}
					return []media.Track{seed}, nil
				},
				Radio: func(ctx context.Context, track media.Track) ([]media.Track, error) {
					calls++
					if track.ID != media.ID(src, "seed") {
						t.Errorf("foreign seed %q", track.ID)
					}
					switch mode {
					case "offline":
						return nil, context.DeadlineExceeded
					case "switch":
						if err := reg.SignOut(ctx, src); err != nil {
							t.Error(err)
						}
					}
					return []media.Track{fresh}, nil
				},
			}
			if mode == "search" {
				opts.Radio = nil
			}
			remove, err := reg.Register("starter", "Demo", "src", "Service", []string{"example.org"}, func(_ context.Context, q string) ([]media.Track, error) {
				calls++
				if mode != "search" || q != "Artist" {
					t.Errorf("unexpected query %q", q)
				}
				return []media.Track{fresh}, nil
			}, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, opts)
			if err != nil {
				t.Fatal(err)
			}
			defer remove()
			if mode == "signed-out" {
				if got, err := a.Services().Catalog.Roam(t.Context(), RoamLiked); err != nil || len(got) != 0 || reads != 0 {
					t.Fatalf("signed-out liked roam: %v %v reads=%d", got, err, reads)
				}
			}
			if mode == "disliked" {
				blocked := seed
				blocked.Source, blocked.ID = src, media.ID(src, "seed")
				if _, err := a.library.SetDisliked(blocked, true); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.Services().Roam.SetMode(recommend.RoamExplore); err != nil {
				t.Fatal(err)
			}
			got, err := a.Services().Catalog.RoamChoices(t.Context(), RoamPersonal)
			if err != nil && !errors.Is(err, pluginsources.ErrAccountChanged) {
				t.Fatal(err)
			}
			switch mode {
			case "radio", "search":
				if calls != 1 || reads != 1 || len(got) != 2 || !got[0].Discovery || got[0].Track.Title != "New song" || !got[1].Replay {
					t.Fatalf("reads=%d calls=%d choices=%+v", reads, calls, got)
				}
			case "offline":
				if calls != 1 || len(got) != 1 || !got[0].Replay {
					t.Fatalf("lost saved track: %+v", got)
				}
			case "switch":
				if calls != 1 || len(got) != 0 {
					t.Fatalf("stale recommendations: %+v", got)
				}
			default:
				if calls != 0 || mode == "signed-out" && reads != 0 || len(got) != 0 {
					t.Fatalf("reads=%d calls=%d choices=%+v", reads, calls, got)
				}
			}
		})
	}
}

func TestRoamDropsAccountChangedDuringAccess(t *testing.T) {
	a := openTestRoamApp(t, t.TempDir())
	reg := a.PluginSources()
	var tracks []media.Track
	for _, name := range []string{"stale", "available"} {
		src := media.PluginSource(name, "src")
		opts := pluginsources.Options{
			Auth: pluginsources.AuthHooks{Status: func(context.Context) (pluginsources.AccountStatus, error) {
				return pluginsources.AccountStatus{SignedIn: true, ID: "first"}, nil
			}, SignOut: func(context.Context) error { return nil }},
			AvailabilityBatch: func(ctx context.Context, ids []string) ([]pluginsources.Availability, error) {
				if name == "stale" {
					if err := reg.SignOut(ctx, src); err != nil {
						t.Error(err)
					}
				}
				return []pluginsources.Availability{{ID: "song", State: "playable"}}, nil
			},
		}
		remove, err := reg.Register(name, name, "src", name, []string{"example.org"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, opts)
		if err != nil {
			t.Fatal(err)
		}
		defer remove()
		tracks = append(tracks, media.Track{ID: media.ID(src, "song"), Source: src, Title: name, Artists: []media.Ref{{Name: name}}})
	}
	choices, err := a.rankRoam(t.Context(), RoamPersonal, tracks, nil, nil, 20, true)
	if err != nil || len(choices) != 1 || choices[0].Track.Title != "available" {
		t.Fatalf("stale access: %+v, %v", choices, err)
	}
	if len(a.roamPushed[RoamPersonal]) != 1 {
		t.Fatal("remembered stale upload")
	}
}
