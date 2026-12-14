package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// nasShell is a shell whose NAS index holds one song, and whose search
// found a song of NetEase Cloud Music too.
func nasShell(t *testing.T) (*shell, app.NASAccount, media.Track) {
	t.Helper()
	s := newTestShell(t)
	account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
	track := account.Track("Albums", "Snowfall.flac")
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(account, []media.Track{track})}
	s.loads["search:snow"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		NetEase: media.SearchResults{Tracks: []media.Track{{ID: "ne:1", Source: media.SourceNetEase, Title: "Snow NetEase"}}},
	}}
	return s, account, track
}

// TestNASSourceSwitch turns NAS off in the music sources: its songs leave
// Search, its index isn't read, and the other services still answer; on
// again, the index it had comes back.
func TestNASSourceSwitch(t *testing.T) {
	s, account, track := nasShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("snow"))
	if !tt.HasText(track.Title) || !tt.HasText("Snow NetEase") {
		t.Fatalf("with NAS on, Search shows %q", tt.Texts())
	}

	s.set.SourcesOff = []string{settings.SourceNAS}
	delete(s.loads, "nas-index")
	show(s, tt, searchPath("snow"))
	if tt.HasText(track.Title) {
		t.Errorf("with NAS off, Search still shows %q", tt.Texts())
	}
	if !tt.HasText("Snow NetEase") {
		t.Errorf("with NAS off, the other services are gone: %q", tt.Texts())
	}
	if _, ok := s.loads["nas-index"]; ok {
		t.Error("with NAS off, Search read the NAS index")
	}

	// The index was never cleared: turning NAS on shows it again, with no
	// scan or request.
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(account, []media.Track{track})}
	s.set.SourcesOff = nil
	show(s, tt, searchPath("snow"))
	if !tt.HasText(track.Title) {
		t.Fatalf("with NAS on again, Search shows %q", tt.Texts())
	}
}

// TestNASLibraryPivotSwitch keeps the NAS pivot of the Library off while
// NAS is off, without reading its index.
func TestNASLibraryPivotSwitch(t *testing.T) {
	s, _, track := nasShell(t)
	tt := testerOf(t, s, 1280, 1400)
	s.set.SourcesOff = []string{settings.SourceNAS}
	delete(s.loads, "nas-index")
	show(s, tt, "/library/nas")
	if s.librarySectionOn("nas") || tt.HasText(track.Title) {
		t.Errorf("with NAS off, the Library lists it: %q", tt.Texts())
	}
	if _, ok := s.loads["nas-index"]; ok {
		t.Error("with NAS off, the Library read the NAS index")
	}

	s.set.SourcesOff = nil
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}, []media.Track{track})}
	show(s, tt, "/library/nas")
	if !s.librarySectionOn("nas") || !tt.HasText(track.Title) {
		t.Fatalf("with NAS on, the Library shows %q", tt.Texts())
	}
}
