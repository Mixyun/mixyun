package main

import (
	"errors"
	"os"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

func TestPhoneHomeLayout(t *testing.T) {
	const width, height = 320, 640
	asDevice(t, "android", width, height)
	s := newTestShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.Layout = settings.LayoutBlend }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, width, height)
	show(s, tt, "/")
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q on Home: %q", label, tt.Texts())
		}
		return r
	}
	source := find(locales.HomePhoneAllSources())
	menu := find(locales.RailExpand())
	find(locales.HomePhoneForYou())
	if r, ok := tt.Find(locales.TopbarSearch()); ok && r.Y < height/2 {
		t.Error("duplicate search field on Home")
	}
	first := find(locales.RailLikedSongs())
	last := find(locales.RailYourMixes())
	if source.Y != menu.Y || source.H < 44 || menu.W < 44 || menu.X+menu.W > source.X {
		t.Errorf("source and menu should share a toolbar with room to tap: %v, %v", source, menu)
	}
	if first.Y != last.Y || first.X+first.W > last.X || last.Y+last.H > height/2 {
		t.Errorf("home shortcuts should fit in the upper half of the screen: %v, %v", first, last)
	}
	if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-home-320")
	}
	tapOn(t, s, tt, locales.HomePhoneAllSources())
	if err := chooseMenu(tt, "YouTube Music"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := s.set.HomePivot; got != string(media.SourceYouTube) {
		t.Errorf("selected source = %q, want %q", got, media.SourceYouTube)
	}
	find("YouTube Music")
}

func TestPhoneHomeRecommendations(t *testing.T) {
	asDevice(t, "android", 384, 854)
	s := newTestShell(t)
	tracks := pullAlbum(s, 10).value.Tracks
	for i, tr := range tracks {
		if i < 4 {
			if err := s.svc.Collection.RecordPlay(tr); err != nil {
				t.Fatal(err)
			}
		} else if err := s.svc.Collection.SetLiked(t.Context(), tr, true); err != nil {
			t.Fatal(err)
		}
	}
	tt := testerOf(t, s, 384, 854)
	show(s, tt, "/")
	settle(tt)
	picks := sheetControl(t, tt, locales.HomeRecommendations())
	if picks.H < 80 || tt.HasText(locales.HomeEditRecent()) || tt.HasText(tracks[0].Title) {
		t.Fatalf("expected only the recommendation playlist on Home, got %v %q", picks, tt.Texts())
	}
	s.toTab("/library")
	settle(tt)
	tapOn(t, s, tt, s.lk.words(locales.LibraryHistory()))
	tapOn(t, s, tt, locales.HomeEditRecent())
	if s.router.Path() != "/library/history/recent" || !tt.HasText(tracks[3].Title) {
		t.Fatalf("recent playlist: %v %q", s.router.Path(), tt.Texts())
	}
	tapOn(t, s, tt, locales.TopbarBack())
	s.toTab("/")
	settle(tt)
	tapOn(t, s, tt, locales.TilesPlay(locales.HomeRecommendations()))
	until(t, s, tt, "recommendation queue", func() bool { return len(s.st.Queue) >= 6 })
	s.setHomeShelves(layoutOf(homeRecent, "-"+homeRecommendations))
	settle(tt)
	if _, ok := tt.Find(locales.HomeRecommendations()); ok {
		t.Fatal("hidden recommendations still visible")
	}
}

// TestHomeFollowsPlays shows on Home what the user played and made after
// it first showed: the jump back in tile, recently played and your mixes
// follow the library, as the tiles of liked songs and mixes did.
func TestHomeFollowsPlays(t *testing.T) {
	s := newTestShell(t)
	col := s.svc.Collection
	if err := col.RecordPlay(testTracks[0]); err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	show(s, tt, "/")
	if _, ok := tt.Find("Play " + testTracks[0].Title + " again"); !ok {
		t.Fatalf("jump back in doesn't offer what played: %q", tt.Texts())
	}
	if !shelfShows(tt, "Recently played") || shelfShows(tt, "Your mixes") {
		t.Fatalf("Home's own shelves: %q", tt.Texts())
	}

	// Behind the page, as the player records a play.
	if err := col.RecordPlay(testTracks[2]); err != nil {
		t.Fatal(err)
	}
	mix, err := col.CreatePlaylist("Night drive", "", testTracks[:1])
	if err != nil {
		t.Fatal(err)
	}
	s.refreshPageView()
	tt.Frame()
	if _, ok := tt.Find("Play " + testTracks[2].Title + " again"); !ok {
		t.Errorf("jump back in doesn't offer what played last: %q", tt.Texts())
	}
	if !shelfShows(tt, "Your mixes") || !tt.HasText("Night drive") {
		t.Errorf("the new mix isn't on Home: %q", tt.Texts())
	}

	if err := col.DeletePlaylist(mix.ID); err != nil {
		t.Fatal(err)
	}
	s.refreshPageView()
	tt.Frame()
	if shelfShows(tt, "Your mixes") {
		t.Errorf("the mix deleted stays on Home: %q", tt.Texts())
	}
}

func TestHomeLocalShelfLanguage(t *testing.T) {
	s := newTestShell(t)
	if err := s.svc.Collection.RecordPlay(testTracks[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Collection.CreatePlaylist("Night drive", "", testTracks[:1]); err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/")
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	show(s, tt, "/")
	titles := []string{"最近播放", "混云推荐", "你的歌单"}
	for _, title := range titles {
		if !shelfShows(tt, title) {
			t.Errorf("missing shelf %q on Home: %q", title, tt.Texts())
		}
	}
	if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "home-zh-Hans")
	}
	click(t, s, tt, locales.HomeEditButton())
	for _, title := range titles {
		if _, ok := tt.Find(locales.HomeEditHide(title)); !ok {
			t.Errorf("missing shelf %q in Edit home: %q", title, tt.Texts())
		}
	}
}

func TestHomeHiddenEmptyShelfLanguage(t *testing.T) {
	layout := []settings.HomeShelf{{Key: homeRecent, Title: "最近播放", Hidden: true}}
	full, _ := homeArrangement(layout, nil)
	if got := full[0].Title; got != locales.HomeEditRecent() {
		t.Errorf("hidden shelf kept its saved title %q", got)
	}
}

// TestHomeYoursAlone shows the user's own shelves under the yours pivot
// while the services' shelves still load, and no spinner for them.
func TestHomeYoursAlone(t *testing.T) {
	s := newTestShell(t)
	if err := s.svc.Collection.RecordPlay(testTracks[0]); err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{}
	s.set.HomePivot = string(media.SourceLocal)
	show(s, tt, "/")
	if !shelfShows(tt, "Recently played") {
		t.Errorf("yours doesn't show what played: %q", tt.Texts())
	}
	if _, ok := tt.Find("Loading"); ok {
		t.Error("yours waits for the services")
	}
}

// TestHomeServiceFails shows the shelves of the service that answered, and
// why the other's didn't, which try again asks for alone.
func TestHomeServiceFails(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	youtube := &loaded[[]media.Shelf]{done: true, value: shelves(1, 3)}
	s.loads["home:spotify"] = &loaded[[]media.Shelf]{done: true, err: errors.New("spotify: the service is down")}
	s.loads["home:youtube"] = youtube
	show(s, tt, "/")
	if !tt.HasText("spotify: the service is down") || !shelfShows(tt, "Shelf 0") {
		t.Fatalf("Home with Spotify down: %q", tt.Texts())
	}
	click(t, s, tt, "try again")
	if l, ok := s.loads["home:spotify"].(*loaded[[]media.Shelf]); !ok || l.err != nil && l.done {
		t.Errorf("try again didn't ask Spotify again: %+v", s.loads["home:spotify"])
	}
	if s.loads["home:youtube"] != youtube {
		t.Error("try again asked YouTube Music again too")
	}
}

// shelfShows tells whether the shelf of title shows, by its arrows.
func shelfShows(tt *ui.Tester, title string) bool {
	_, ok := tt.Find(locales.TilesScrollOn(title))
	return ok
}

func TestHomeRecommendationsFollowSources(t *testing.T) {
	s := newTestShell(t)
	if err := s.svc.Collection.RecordPlay(paperBoats); err != nil {
		t.Fatal(err)
	}
	if got := shelfKeys(s.localShelves()); len(got) != 2 || got[0] != homeRecent || got[1] != homeRecommendations {
		t.Fatalf("initial shelves: %v", got)
	}
	setRenderProviders(t, s, settings.Customize{SourcesOff: []string{settings.SourceYouTubeMusic}})
	if got := shelfKeys(s.localShelves()); len(got) != 1 || got[0] != homeRecent {
		t.Fatalf("disabled source still recommended: %v", got)
	}
}

func TestPhoneEdgeToEdge(t *testing.T) {
	for _, tc := range []struct {
		w, h          int
		locale, theme string
		top, bottom   float32
	}{
		{320, 640, "en", "mix", 24, 16}, {430, 900, "zh-Hans", "daylight", 46, 24},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			asDevice(t, "android", tc.w, tc.h)
			s := newTestShell(t)
			if _, err := s.svc.Preferences.Update(func(st *settings.Settings) {
				st.Layout = settings.LayoutBlend
				st.FollowSystem = false
				st.Theme = tc.theme
			}); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			was := i18n.Locale()
			i18n.SetLocaleFunc(func() string { return tc.locale })
			t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
			tt := testerOf(t, s, tc.w, tc.h)
			tt.SetInsets(tc.top, 0, tc.bottom, 0)
			s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(6, 4)}
			show(s, tt, "/")
			settle(tt)
			box := sheetControl(t, tt, locales.RailExpand())
			first := sheetControl(t, tt, locales.RailLikedSongs())
			if box.Y < tc.top || first.Y < box.Y+box.H {
				t.Errorf("top inset %v, menu %v, first row %v", tc.top, box, first)
			}
			before := tt.Image()
			scrollBy(tt, first.Y+first.H/2-tc.top/2)
			settle(tt)
			after := tt.Image()
			changed := func(start, end int) bool {
				for y := start; y < end; y++ {
					for x := 20; x < tc.w-20; x++ {
						if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
							return true
						}
					}
				}
				return false
			}
			if !changed(0, int(tc.top)) {
				t.Error("page clipped at status bar")
			}
			if !changed(tc.h-int(tc.bottom), tc.h) {
				t.Error("page clipped at gesture bar")
			}
			if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
				renderTo(t, s, tt, dir, "phone-edges-"+tc.locale)
			}
		})
	}
}

func TestPhoneDrawerPushesPage(t *testing.T) {
	for _, tc := range []struct {
		w, h          int
		locale, theme string
	}{{320, 640, "en", "mix"}, {390, 844, "zh-Hans", "daylight"}} {
		t.Run(tc.locale, func(t *testing.T) {
			asDevice(t, "android", tc.w, tc.h)
			s := newTestShell(t)
			was := i18n.Locale()
			i18n.SetLocaleFunc(func() string { return tc.locale })
			t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
			if _, err := s.svc.Preferences.Update(func(st *settings.Settings) {
				st.Layout = settings.LayoutBlend
				st.Theme = tc.theme
				st.FollowSystem = false
			}); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			s.p.PlayTracks(testTracks[:1], 0)
			tt := testerOf(t, s, tc.w, tc.h)
			tt.SetInsets(42, 0, 24, 0)
			show(s, tt, "/")
			settle(tt)
			dock := sheetControl(t, tt, locales.PlayerOpenNowPlaying())
			menu := sheetControl(t, tt, locales.RailExpand())
			tt.FingerDown(ui.Point{X: 65, Y: 185})
			tt.FingerMove(ui.Point{X: 135, Y: 185})
			tt.Frame()
			if r := sheetControl(t, tt, locales.RailExpand()); abs32(r.X-menu.X-70) > 1 {
				t.Fatalf("menu did not follow finger: %v -> %v", menu, r)
			}
			tt.CancelPress()
			settle(tt)
			if s.phone.drawer.Peek() || sheetControl(t, tt, locales.RailExpand()) != menu {
				t.Fatal("cancelled swipe moved Home")
			}
			fingerSwipe(tt, 65, 185, 185, 185)
			settle(tt)
			if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
				saveRenderFrame(t, tt, dir, "drawer-"+tc.locale)
			}
			if r := sheetControl(t, tt, locales.PlayerOpenNowPlaying()); r != dock {
				t.Fatalf("dock moved %v -> %v", dock, r)
			}
			if r := sheetControl(t, tt, s.lk.words(locales.SettingsTabAccounts())); r.X < 0 || r.X+r.W > float32(tc.w)/2 {
				t.Fatalf("drawer row %v", r)
			}
			tap(s, tt, menu.Center().X+float32(tc.w)/2, menu.Center().Y)
			settle(tt)
			if s.phone.drawer.Peek() || sheetControl(t, tt, locales.RailExpand()) != menu {
				t.Fatal("tapping shifted page did not restore Home")
			}
			tapOn(t, s, tt, locales.RailExpand())
			settle(tt)
			fingerSwipe(tt, 130, 140, 40, 140)
			if s.phone.drawer.Peek() {
				t.Fatal("swipe did not close menu")
			}
		})
	}
}
