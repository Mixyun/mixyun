package main

import (
	"context"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPhoneLibraryOpensSections(t *testing.T) {
	asDevice(t, "android", 320, 640)
	s := newTestShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.Layout = settings.LayoutBlend }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	track := media.Track{ID: "yt:moon", Source: media.SourceYouTube, Title: "Moon in the Water"}
	if err := s.svc.Collection.SetLiked(context.Background(), track, true); err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 320, 640)
	tapOn(t, s, tt, locales.RailLibrary())
	if !tt.HasText(track.Title) || !tt.HasText(locales.SourcesFiles()) || tt.HasText("Spotify") {
		t.Fatalf("library index shows %q", tt.Texts())
	}
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-library-320")
	}
	tapOn(t, s, tt, s.lk.words(locales.LibraryLiked()))
	if s.router.Path() != "/library" || s.router.CanGoBack() || !tt.HasText(track.Title) {
		t.Fatal("tapping the active category opened a duplicate page")
	}
	tapOn(t, s, tt, s.lk.words(locales.LibraryHistory()))
	if s.router.CanGoBack() || !tt.HasText(s.lk.words(locales.LibraryNoHistory())) || tt.HasText(track.Title) {
		t.Fatalf("history did not replace liked songs: %q", tt.Texts())
	}
	tapOn(t, s, tt, s.lk.words(locales.LibraryLiked()))
	tapOn(t, s, tt, locales.PlayerUnlike())
	until(t, s, tt, "empty liked list", func() bool { return tt.HasText(s.lk.words(locales.LibraryNothingLiked())) })
	if s.router.Path() != "/library" || tt.HasText(track.Title) {
		t.Fatalf("removing the last like changed category: %q", tt.Texts())
	}
}

func TestPhoneLibraryCategoryScroll(t *testing.T) {
	const w, h = 360, 640
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	for _, tr := range pullAlbum(s, 32).value.Tracks {
		if err := s.svc.Collection.SetLiked(t.Context(), tr, true); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 15 {
		if _, err := s.svc.Collection.CreatePlaylist("Drive "+count(i), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	tt := testerOf(t, s, w, h)
	tapTab(s, tt, w, h, 0, 2)
	liked, mixes := s.lk.words(locales.LibraryLiked()), s.lk.words(locales.LibraryMixes())
	tabBounds := func() ui.Rect {
		t.Helper()
		tab, ok := tt.AccessByRole(ui.RoleTab, mixes)
		if !ok || tab.Bounds.H < 44 || tab.Bounds.W < 44 {
			t.Fatalf("mixes tab: %+v", tab)
		}
		return tab.Bounds
	}
	before := tabBounds()
	scrollBy(tt, 450)
	y := s.pageY()
	if y < 100 || tabBounds() != before {
		t.Fatalf("category moved with the list at %v", y)
	}
	var playing media.Track
	for _, tr := range s.svc.Collection.Liked() {
		if r, ok := tt.Find(tr.Title); ok && r.Y > 200 && r.Y < 360 && r.W > 0 {
			playing = tr
			break
		}
	}
	if playing.Title == "" {
		t.Fatal("no liked song in view")
	}
	tapOn(t, s, tt, playing.Title)
	if got := titlePlaying(t, s); got != playing.Title || abs32(s.pageY()-y) > 1 {
		t.Fatalf("playing %q at %v, want %q at %v", got, s.pageY(), playing.Title, y)
	}
	settle(tt)
	r, ok := tt.Find(playing.Title)
	if !ok || r.Y < 160 || r.Y > 400 {
		t.Fatalf("playing row moved out of view: %v", r)
	}
	fingerSwipe(tt, 60, r.Y+r.H/2, 300, r.Y+r.H/2)
	tapOn(t, s, tt, locales.SwipeUnlike())
	until(t, s, tt, "remove liked song", func() bool { return !s.a.IsLiked(playing.ID) })
	settle(tt)
	if abs32(s.pageY()-y) > 1 || s.router.Location() != "/library" {
		t.Fatalf("unlike moved the list to %v at %q", s.pageY(), s.router.Location())
	}
	tapOn(t, s, tt, mixes)
	if s.router.Path() != "/library/mixes" || s.router.CanGoBack() || s.pageY() != 0 {
		t.Fatalf("mixes opened at %q, %v", s.router.Location(), s.pageY())
	}
	scrollBy(tt, 200)
	my := s.pageY()
	if my < 50 {
		t.Fatal("mixes did not scroll")
	}
	tapOn(t, s, tt, liked)
	if abs32(s.pageY()-y) > 1 {
		t.Fatalf("liked scroll %v, want %v", s.pageY(), y)
	}
	tapOn(t, s, tt, mixes)
	if abs32(s.pageY()-my) > 1 {
		t.Fatalf("mixes scroll %v, want %v", s.pageY(), my)
	}
	for _, p := range s.svc.Collection.Playlists() {
		if r, ok := tt.Find(p.Title); ok && r.Y > 160 && r.Y < 400 {
			tapOn(t, s, tt, p.Title)
			if s.router.Path() != playlistPath(p.ID) || !s.router.CanGoBack() {
				t.Fatal("playlist did not open as a detail")
			}
			tapOn(t, s, tt, locales.TopbarBack())
			if s.router.Path() != "/library/mixes" || s.router.CanGoBack() || abs32(s.pageY()-my) > 1 {
				t.Fatalf("back from playlist: %q at %v", s.router.Path(), s.pageY())
			}
			tapTab(s, tt, w, h, 0, 0)
			tapTab(s, tt, w, h, 0, 2)
			if s.router.Path() != "/library/mixes" || abs32(s.pageY()-my) > 1 {
				t.Fatal("library lost its category or scroll across bottom tabs")
			}
			tapTab(s, tt, w, h, 0, 2)
			if s.router.Path() != "/library/mixes" || s.pageY() != 0 {
				t.Fatal("reselect should scroll this category to the top")
			}
			return
		}
	}
	t.Fatal("no playlist in view")
}

func TestPhoneLibraryLastSelectionDoesNotPlay(t *testing.T) {
	asDevice(t, "android", 390, 844)
	for _, cover := range []bool{false, true} {
		s := newTestShell(t)
		tr := testTracks[0]
		if err := s.svc.Collection.SetLiked(t.Context(), tr, true); err != nil {
			t.Fatal(err)
		}
		tt := testerOf(t, s, 390, 844)
		tapTab(s, tt, 390, 844, 0, 2)
		s.pickClick("liked", 0, tr, s.svc.Collection.Liked(), ui.Cmd)
		settle(tt)
		if !tt.HasText(locales.TrackSelectRow(tr.Title)) {
			t.Fatalf("no selection checkbox: %q", tt.Texts())
		}
		label := tr.Title
		if cover {
			label = locales.TrackSelectDeselect() + " · " + tr.Title
		}
		tapOn(t, s, tt, label)
		if got := titlePlaying(t, s); got != "" || len(s.picks.ids) != 0 {
			t.Errorf("tapping %q left %d picked and played %q", label, len(s.picks.ids), got)
		}
	}
}

func TestPhoneLibraryMenuAndEmptyMixes(t *testing.T) {
	asDevice(t, "android", 320, 568)
	s := newTestShell(t)
	tt := testerOf(t, s, 320, 568)
	tapTab(s, tt, 320, 568, 0, 2)
	tapOn(t, s, tt, s.lk.words(locales.LibraryMixes()))
	if !tt.HasText(locales.HomeEditNoPlaylists()) || !tt.HasText(locales.RailNewMix()) {
		t.Fatalf("empty mixes: %q", tt.Texts())
	}
	tapOn(t, s, tt, locales.CompactHeadMore(locales.RailLibrary()))
	if err := chooseMenu(tt, locales.SourcesFiles()); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tab, ok := tt.AccessByRole(ui.RoleTab, s.lk.words(locales.SourcesFiles()))
	if !ok || tab.Bounds.W < 44 || tab.Bounds.X < 0 || tab.Bounds.X+tab.Bounds.W > 320-phoneGutter-44 || s.router.Path() != "/library/computer" || s.router.CanGoBack() {
		t.Fatalf("files tab %v, route %q, back %v", tab.Bounds, s.router.Path(), s.router.CanGoBack())
	}
}

func TestPhoneLibraryPluginCollections(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	local := testTracks[0]
	if err := s.svc.Collection.SetLiked(t.Context(), local, true); err != nil {
		t.Fatal(err)
	}
	remove, err := s.a.PluginSources().Register("phone-collection", "Test source", "src", "Test source", []string{"*.example.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
		pluginsources.Options{
			Liked: func(context.Context) ([]media.Track, error) {
				return []media.Track{{ID: "remote", Title: "Remote song"}}, nil
			},
			Playlists: func(context.Context) ([]media.Playlist, error) {
				return []media.Playlist{{ID: "mix", Title: "Remote mix"}}, nil
			},
			Playlist: func(context.Context, string) (media.Playlist, error) {
				return media.Playlist{ID: "mix", Title: "Remote mix"}, nil
			},
		})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	tt := testerOf(t, s, 360, 800)
	tapTab(s, tt, 360, 800, 0, 2)
	waitText(t, s, tt, "Remote song")
	if !tt.HasText(local.Title) {
		t.Fatal("plugin likes displaced local likes")
	}
	tapOn(t, s, tt, s.lk.words(locales.LibraryMixes()))
	waitText(t, s, tt, "Remote mix")
	if tt.HasText(locales.HomeEditNoPlaylists()) || s.router.CanGoBack() {
		t.Fatal("remote playlist did not populate the category")
	}
}

func TestPhoneLibrarySwipeCategories(t *testing.T) {
	asDevice(t, "android", 320, 568)
	s := newTestShell(t)
	tt := testerOf(t, s, 320, 568)
	tapTab(s, tt, 320, 568, 0, 2)
	tab, ok := tt.AccessByRole(ui.RoleTab, s.lk.words(locales.LibraryHistory()))
	if !ok {
		t.Fatal("missing history tab")
	}
	y := tab.Bounds.Y + tab.Bounds.H/2
	fingerSwipe(tt, 230, y, 24, y)
	if s.router.Path() != "/library" || s.pageY() != 0 {
		t.Fatal("a horizontal drag activated a category or scrolled the list")
	}
	// A plugin can finish loading while the user looks for another tab.
	s.refreshPageNow()
	settle(tt)
	files, ok := tt.AccessByRole(ui.RoleTab, s.lk.words(locales.SourcesFiles()))
	if !ok || files.Bounds.W < 44 || files.Bounds.X < 0 || files.Bounds.X+files.Bounds.W > 320-phoneGutter-44 {
		t.Fatalf("swipe did not expose files: %v", files.Bounds)
	}
	tapOn(t, s, tt, s.lk.words(locales.SourcesFiles()))
	if s.router.Path() != "/library/computer" || s.router.CanGoBack() {
		t.Fatal("swiped tab did not open in place")
	}
}

func TestPhoneLibraryLongMenu(t *testing.T) {
	asDevice(t, "android", 320, 480)
	s := newTestShell(t)
	for i := range 9 {
		name := "Station " + count(i)
		remove, err := s.a.PluginSources().Register("station-"+count(i), name, "src", name, []string{"*.example.com"},
			func(context.Context, string) ([]media.Track, error) { return nil, nil },
			func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
			pluginsources.Options{Liked: func(context.Context) ([]media.Track, error) { return nil, nil }})
		if err != nil {
			t.Fatal(err)
		}
		defer remove()
	}
	tt := testerOf(t, s, 320, 480)
	tapTab(s, tt, 320, 480, 0, 2)
	tapOn(t, s, tt, locales.CompactHeadMore(locales.RailLibrary()))
	for range 2 {
		fingerSwipe(tt, 235, 360, 235, 110)
	}
	entries := s.pluginLibraryEntries()
	if len(entries) != 9 {
		t.Fatalf("registered %d plugin libraries", len(entries))
	}
	last := entries[len(entries)-1]
	if r, ok := tt.Find(last.Name); !ok || r.H <= 0 || r.Y < 0 || r.Y+r.H > 480 {
		t.Fatalf("last plugin %q out of reach: %v", last.Name, r)
	}
	tapOn(t, s, tt, last.Name)
	if s.router.Location() != libraryPath(string(last.Source)) || !s.router.CanGoBack() {
		t.Fatalf("plugin opened at %q", s.router.Location())
	}
	tapOn(t, s, tt, locales.TopbarBack())
	if s.router.Path() != "/library" || s.router.CanGoBack() {
		t.Fatal("back from plugin did not restore the library")
	}
}

func TestPhoneLibrarySelectionEndsOnTabChange(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	tr := testTracks[0]
	if err := s.svc.Collection.SetLiked(t.Context(), tr, true); err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 390, 844)
	tapTab(s, tt, 390, 844, 0, 2)
	s.pickClick("liked", 0, tr, s.svc.Collection.Liked(), ui.Cmd)
	settle(tt)
	tapOn(t, s, tt, s.lk.words(locales.LibraryHistory()))
	if len(s.picks.ids) != 0 || tt.HasText(locales.TrackSelectBar()) {
		t.Fatal("previous list's selection survived the category change")
	}
	tapOn(t, s, tt, s.lk.words(locales.LibraryLiked()))
	tapOn(t, s, tt, tr.Title)
	if titlePlaying(t, s) != tr.Title {
		t.Fatal("a tap did not play after returning to liked songs")
	}
}

func TestPhoneLibraryStandaloneAndResize(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	s.navigate(libraryPath("mixes"))
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleTab, s.lk.words(locales.LibraryLiked())); ok || !tt.HasText(locales.RailNewMix()) {
		t.Fatal("a direct link should open a standalone playlists page")
	}
	tapOn(t, s, tt, locales.TopbarBack())
	if s.router.Location() != "/" {
		t.Fatal("the home shortcut lost its return path")
	}
	tapTab(s, tt, 390, 844, 0, 2)
	tapOn(t, s, tt, s.lk.words(locales.LibraryMixes()))
	tt.Resize(840, 700)
	settle(tt)
	tt.Resize(390, 844)
	settle(tt)
	if s.router.Location() != libraryPath("mixes") || s.router.CanGoBack() {
		t.Fatal("resizing turned a category into a detail page")
	}
	tapOn(t, s, tt, s.lk.words(locales.LibraryLiked()))
	if s.router.Location() != "/library" {
		t.Fatal("missing categories after resize")
	}
}
