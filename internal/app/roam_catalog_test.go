package app

import (
	"context"
	"fmt"
	"path/filepath"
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
