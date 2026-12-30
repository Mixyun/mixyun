package main

import (
	"context"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// customize saves what change sets of the window's choices, and has s show
// it.
func customize(t *testing.T, s *shell, change func(c *settings.Customize)) {
	t.Helper()
	config := s.set.Customize
	change(&config)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.Customize = config }); err != nil {
		t.Fatal(err)
	}
	setRenderProviders(t, s, config)
}

func TestSuggestionSourceChange(t *testing.T) {
	shell := newTestShell(t)
	active, cancel := context.WithCancel(t.Context())
	defer cancel()
	shell.suggestContext, shell.cancelSuggestions = active, cancel
	shell.suggestedFor = "snow"
	shell.suggested = media.Suggestions{Searches: []string{"old snow"}}
	shell.loads["suggest:snow"] = &loaded[media.Suggestions]{done: true, value: shell.suggested}
	shell.loads["suggest:pending"] = &loaded[media.Suggestions]{}
	customize(t, shell, func(config *settings.Customize) { config.SourcesOff = []string{settings.SourceYouTubeMusic} })
	if active.Err() != context.Canceled {
		t.Fatal("source change kept pending requests active")
	}
	if shell.loads["suggest:snow"] != nil || shell.loads["suggest:pending"] != nil || shell.suggestedFor != "" || len(shell.suggested.Searches) > 0 {
		t.Fatal("source change retained old suggestions")
	}
}

// TestSourcesOff leaves the services turned off out of Home, unfetched,
// and out of Search, and hides the pivots once one service is left.
func TestSourcesOff(t *testing.T) {
	s := newTestShell(t)
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceSpotify, settings.SourceYouTube}
	})
	tt := testerOf(t, s, 1280, 1400)
	delete(s.loads, "home:spotify")
	delete(s.loads, "home:youtube")
	show(s, tt, "/")
	if _, ok := s.loads["home:spotify"]; ok {
		t.Error("Home fetches home:spotify, turned off")
	}
	if _, ok := s.loads["home:youtube"]; !ok {
		t.Error("Home doesn't fetch YouTube Music's shelves")
	}
	if tt.HasText(locales.HomeFilterEverything()) {
		t.Errorf("Home shows its pivots with one service on: %q", tt.Texts())
	}

	s.loads["search:tide"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{SpotifySignedIn: true,
		Spotify: media.SearchResults{Tracks: []media.Track{{ID: "sp:1", Source: media.SourceSpotify, Title: "Spotify Tide"}}},
		YouTube: media.SearchResults{Tracks: []media.Track{{ID: "yt:1", Source: media.SourceYouTube, Title: "YouTube Tide"}}},
	}}
	show(s, tt, searchPath("tide"))
	if !tt.HasText("YouTube Tide") || tt.HasText("Spotify Tide") {
		t.Errorf("Search with Spotify off shows %q", tt.Texts())
	}
	if _, ok := tt.Find("Services"); ok {
		t.Error("Search offers its services with one on")
	}
}

// TestHomePivotKept keeps the pivot of Home chosen in the settings, for
// the next launch.
func TestHomePivotKept(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/")
	click(t, s, tt, "youtube music")
	if got := s.svc.Preferences.Get().HomePivot; got != string(media.SourceYouTube) {
		t.Errorf("HomePivot = %q, want youtube", got)
	}
}

// TestRailPages leaves the pages the user hid off the sidebar, and
// Explore while YouTube Music is off; Home, Roam, Library and
// Settings stay.
func TestRailPages(t *testing.T) {
	s := newTestShell(t)
	customize(t, s, func(c *settings.Customize) {
		c.SidebarHidden = []string{"stats", "home"}
		c.SourcesOff = []string{settings.SourceYouTubeMusic}
	})
	var ids []string
	for _, n := range s.railPages() {
		ids = append(ids, n.id)
	}
	if want := []string{"home", "roam", "library", "marketplace", "settings"}; !slices.Equal(ids, want) {
		t.Errorf("the sidebar shows %v, want %v", ids, want)
	}
}
