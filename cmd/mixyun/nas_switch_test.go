package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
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

// TestNASAccountSettingsHiddenWhenOff checks that Settings › Accounts does
// not read the saved NAS account or its directory while NAS is off, and
// shows the saved account again when NAS is back on.
func TestNASAccountSettingsHiddenWhenOff(t *testing.T) {
	s, account, track := nasShell(t)
	tt := testerOf(t, s, 1280, 3000)
	s.nas.expanded = true
	s.set.SourcesOff = []string{settings.SourceNAS}
	delete(s.loads, "nas-account")
	show(s, tt, "/settings/accounts")
	if _, ok := s.loads["nas-account"]; ok {
		t.Error("with NAS off, Accounts read the NAS account")
	}
	if slices.Contains(tt.Texts(), account.Username) {
		t.Errorf("with NAS off, Accounts shows the saved user %q", account.Username)
	}
	for _, text := range []string{locales.SyncDavFolder(), locales.AccountSettingsNasBrowse(), account.Folder, track.Title} {
		if tt.HasText(text) {
			t.Errorf("with NAS off, Accounts shows %q: %q", text, tt.Texts())
		}
	}

	s.set.SourcesOff = nil
	s.nas.expanded = true
	s.nas.account = account
	s.loads["nas-account"] = &loaded[app.NASAccount]{done: true, value: account}
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(account, []media.Track{track})}
	show(s, tt, "/settings/accounts")
	if !tt.HasText(account.Folder) {
		t.Fatalf("with NAS on again, Accounts does not show the saved account folder: %q", tt.Texts())
	}
}

// TestNASDisableFromSourcesCancelsRequests turns NAS off from Settings ›
// Music sources and checks that in-flight listing and scan requests are
// cancelled and a directory refresh cannot start a new request.
func TestNASDisableFromSourcesCancelsRequests(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	var listingCanceled, scanCanceled bool
	s.nas.cancel = func() { listingCanceled = true }
	s.nasScanCancel = func() { scanCanceled = true }
	show(s, tt, "/settings/sources")
	clickSwitch(t, s, tt, "NAS")
	if !slices.Contains(s.set.SourcesOff, settings.SourceNAS) {
		t.Fatalf("clicking NAS did not switch it off: %v", s.set.SourcesOff)
	}
	if !listingCanceled || !scanCanceled {
		t.Errorf("cancelled listing=%v scan=%v, want both", listingCanceled, scanCanceled)
	}
	s.openNASDirectory("")
	if s.nas.cancel != nil {
		t.Error("directory refresh started a request with NAS off")
	}
}

// TestNASDisableOnRefreshCancelsRequests checks the settings reload path
// also cancels in-flight NAS requests when NAS is switched off outside the
// source switch itself.
func TestNASDisableOnRefreshCancelsRequests(t *testing.T) {
	s := newTestShell(t)
	var listingCanceled, scanCanceled bool
	s.nas.cancel = func() { listingCanceled = true }
	s.nasScanCancel = func() { scanCanceled = true }
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceNAS}
	})
	if !listingCanceled || !scanCanceled {
		t.Errorf("cancelled listing=%v scan=%v, want both", listingCanceled, scanCanceled)
	}
}
