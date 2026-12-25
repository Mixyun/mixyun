package main

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPhoneGlassShowsContentUnderBars(t *testing.T) {
	// Short enough for the library's rows to reach behind the bars.
	const w, h = 360, 400
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.Layout = settings.LayoutBlend }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, w, h)
	tapTab(s, tt, w, h, 0, 2)
	barTop := float32(h - phoneFoot)
	row := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q in the library: %q", label, tt.Texts())
		}
		return r
	}
	s.set.FrostedGlass = true
	tt.Frame()
	before := tt.Image()
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-glass-on")
	}
	s.set.FrostedGlass = false
	tt.Frame()
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-glass-off")
	}
	// The page shows the whole window with the glass off too: the bars
	// float over it, rather than a strip of the ground behind them (#88).
	if s.here.view < float32(h) {
		t.Errorf("with the glass off, the page stops at %v, short of the window's %v", s.here.view, h)
	}
	s.set.FrostedGlass = true
	tt.Frame()
	if r := row(locales.RailDownloads()); r.Y+r.H <= barTop {
		t.Fatalf("Downloads at %v should extend behind the bars starting at %v", r, barTop)
	}
	tt.Scroll(ui.Point{X: w / 2, Y: 160}, 0, 10_000)
	tt.Advance(time.Second)
	if r := row(locales.LibraryHistory()); r.Y+r.H > barTop {
		t.Fatalf("History at %v did not scroll clear of the bars at %v", r, barTop)
	}
	after := tt.Image()
	changed := 0
	for y := int(barTop) + 4; y < int(barTop)+int(phoneBar)-4; y++ {
		for x := 40; x < 70; x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Error("scrolling the library did not change any pixels inside the glass player bar")
	}
	tapTab(s, tt, w, h, 0, 0)
	if s.router.Path() != "/" {
		t.Fatalf("the floating glass tabs did not take the tap: %q", s.router.Path())
	}
}

// TestPhonePlainBarsFloatOverThePage shows that with the frosted glass
// off the bars float over the page as they do with it on: the page shows
// in the room between them, rather than a strip of the window's ground
// behind them, and the last item scrolls clear of them (#88).
func TestPhonePlainBarsFloatOverThePage(t *testing.T) {
	// Short enough for the library's rows to reach behind the bars.
	const w, h = 360, 400
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.Layout = settings.LayoutBlend }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.set.FrostedGlass = false
	tt := testerOf(t, s, w, h)
	tapTab(s, tt, w, h, 0, 2)
	// The room between the player bar and the tabs, over the page.
	gapTop, gapBottom := float32(h)-phoneTabH-2*phoneFloat, float32(h)-phoneTabH-phoneFloat
	before := tt.Image()
	tt.Scroll(ui.Point{X: w / 2, Y: 200}, 0, 120)
	tt.Advance(time.Second)
	after := tt.Image()
	changed := 0
	for y := int(gapTop) + 1; y < int(gapBottom); y++ {
		for x := 60; x < w-60; x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Error("the room between the player bar and the tabs shows the page, not a strip of the ground")
	}
	// The last item scrolls clear of the bars.
	barTop := float32(h - phoneFoot)
	tt.Scroll(ui.Point{X: w / 2, Y: 200}, 0, 10_000)
	tt.Advance(time.Second)
	r, ok := tt.Find(locales.LibraryHistory())
	if !ok {
		t.Fatalf("no History in the library: %q", tt.Texts())
	}
	if r.Y+r.H > barTop {
		t.Errorf("History at %v did not scroll clear of the bars at %v", r, barTop)
	}
}

// TestPhoneSearchFloatsOverThePage shows the search box over Home floating
// over the page, rather than in a strip of its own: the page keeps the room
// for it at its top, and scrolls under it, showing in the room below it
// (#88).
func TestPhoneSearchFloatsOverThePage(t *testing.T) {
	const w, h = 360, 800
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.Layout = settings.LayoutBlend }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.set.FrostedGlass = true
	tt := testerOf(t, s, w, h)
	// The service's shelves, which testerOf leaves empty: some, long enough
	// for the page to scroll.
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(3, 4)}
	show(s, tt, "/")
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q on Home: %q", label, tt.Texts())
		}
		return r
	}
	box := find(locales.TopbarSearch())
	if box.Y < 0 || box.Y+box.H > phoneSearchHeight {
		t.Errorf("the search box at %v does not float in the room over the page, %v", box, phoneSearchHeight)
	}
	if s.here.view < float32(h) {
		t.Errorf("the page stops at %v, short of the window's %v", s.here.view, h)
	}
	// At the page's top, the first of it shows below the box.
	if first := find(locales.HomeFilterEverything()); first.Y < box.Y+box.H {
		t.Errorf("the page starts at %v, under the search box at %v", first, box)
	}
	// The page scrolls on under the box: the room below the box shows it.
	before := tt.Image()
	scrollBy(tt, 120)
	after := tt.Image()
	changed := 0
	for y := int(box.Y+box.H) + 1; y < int(phoneSearchHeight); y++ {
		for x := 40; x < w-40; x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Error("the room below the search box does not show the page scrolling under it")
	}
}

// The phones the tests hold the window as: an iPhone's 390 by 844 DIPs, and
// an Android phone's 360 by 800.
var testPhones = [][2]int{{390, 844}, {360, 800}}

// tabBarHeight is the height of the phone's bar of tabs, with the room
// around its pill.
func tabBarHeight() float32 { return phoneTabH + 2*phoneFloat }

// tapTab taps tab i of the phone's bar with a finger, in a window w by h
// whose foot an inset of bottom covers, as a phone's home bar does.
func tapTab(s *shell, tt *ui.Tester, w, h int, bottom float32, i int) {
	x := float32(w) * (float32(i) + 0.5) / float32(len(phoneTabs))
	y := float32(h) - bottom - tabBarHeight()/2
	tap(s, tt, x, y)
}

// tap taps the window at (x, y) with a finger, and lets what it started
// end.
func tap(s *shell, tt *ui.Tester, x, y float32) {
	tt.FingerDown(ui.Point{X: x, Y: y})
	tt.FingerUp(ui.Point{X: x, Y: y})
	s.drain()
	tt.Frame()
	tt.Advance(time.Second)
}

// tapOn taps what shows or is labeled label.
func tapOn(t *testing.T, s *shell, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q to tap: %q", label, tt.Texts())
	}
	tap(s, tt, r.X+r.W/2, r.Y+r.H/2)
}

// TestPhoneLayoutFollowsWidth lays a window narrower than 600 DIPs out as
// a phone's, whatever the device (#889): the tabs, no rail and no top bar,
// and the phone's narrow margins. At 600 and wider it's a computer's again,
// on the same page, as an iPad's window that leaves Slide Over.
func TestPhoneLayoutFollowsWidth(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	wide := designOf(s.set.Layout).gutter
	for _, c := range []struct {
		w, h  int
		phone bool
	}{{390, 844, true}, {360, 800, true}, {599, 900, true}, {600, 900, false}, {1280, 820, false}, {390, 844, true}} {
		tt.Resize(float32(c.w), float32(c.h))
		show(s, tt, "/library")
		_, palette := tt.Find(locales.TopbarPalette())
		switch {
		case s.phone.on != c.phone:
			t.Errorf("%dx%d: the phone's layout %v, want %v", c.w, c.h, s.phone.on, c.phone)
		case palette == c.phone:
			t.Errorf("%dx%d: the top bar shows %v, want %v", c.w, c.h, palette, !c.phone)
		case c.phone && s.lk.gutter != phoneGutter, !c.phone && s.lk.gutter != wide:
			t.Errorf("%dx%d: the pages' margins %v", c.w, c.h, s.lk.gutter)
		case s.router.Path() != "/library":
			t.Errorf("%dx%d: the window went to %q", c.w, c.h, s.router.Path())
		}
		// A tab, an icon alone, is labeled.
		texts := slices.Compact(tt.Texts())
		tabs := []string{"home", "roam", "library", "settings"}
		if has := len(texts) >= len(tabs) && slices.Equal(texts[len(texts)-len(tabs):], tabs); has != c.phone {
			t.Errorf("%dx%d: the tabs show %v, want %v: %q", c.w, c.h, has, c.phone, texts)
		}
	}
}

// TestPhoneTabs goes from tab to tab of the phone's bar with a finger. A
// tab starts the history afresh, with no way back to another; a page it
// opens has a way back, in the window's own bar where the system shows
// none, and keeps its tab lit. Settings lists its pages followed by the
// pages the bar has no room for, and Home shows the search box.
func TestPhoneTabs(t *testing.T) {
	for _, size := range testPhones {
		w, h := size[0], size[1]
		s := newTestShell(t)
		tt := testerOf(t, s, w, h)
		show(s, tt, "/")
		if s.phone.tab != 0 {
			t.Fatalf("%dx%d: Home shows tab %d", w, h, s.phone.tab)
		}
		if _, ok := tt.Find(locales.TopbarSearch()); !ok {
			t.Errorf("%dx%d: no search box on Home: %q", w, h, tt.Texts())
		}
		tapTab(s, tt, w, h, 0, 1)
		if s.router.Path() != "/roam" || s.phone.tab != 1 || s.router.CanGoBack() {
			t.Fatalf("%dx%d: Roam's tab went to %q, tab %d, back %v", w, h, s.router.Path(), s.phone.tab, s.router.CanGoBack())
		}
		if _, ok := tt.Find(locales.TopbarBack()); ok {
			t.Errorf("%dx%d: a way back on a tab's first page", w, h)
		}
		tapTab(s, tt, w, h, 0, 3)
		if s.router.Path() != "/settings" || s.phone.tab != 3 || s.router.CanGoBack() {
			t.Fatalf("%dx%d: Settings' tab went to %q, tab %d, back %v", w, h, s.router.Path(), s.phone.tab, s.router.CanGoBack())
		}
		for _, section := range shownSettingsTabs() {
			label := s.lk.words(s.lk.sentence(settingsTabName(section)))
			if _, ok := tt.Find(label); !ok {
				t.Errorf("%dx%d: Settings has no %q: %q", w, h, label, tt.Texts())
			}
		}
		for _, page := range []string{"explore", "podcasts", "stats", "marketplace"} {
			if _, ok := tt.Find(page); !ok {
				t.Errorf("%dx%d: Settings has no %s: %q", w, h, page, tt.Texts())
			}
		}
		tapOn(t, s, tt, s.lk.words(s.lk.sentence(locales.SettingsTabPlayback())))
		if s.router.Path() != "/settings/playback" || s.phone.tab != 3 {
			t.Fatalf("%dx%d: Settings' Playback went to %q, tab %d", w, h, s.router.Path(), s.phone.tab)
		}
		tapOn(t, s, tt, locales.TopbarBack())
		if s.router.Path() != "/settings" {
			t.Fatalf("%dx%d: back from Playback went to %q", w, h, s.router.Path())
		}
		tt.Scroll(ui.Point{X: float32(w) / 2, Y: 160}, 0, 10_000)
		tt.Advance(time.Second)
		tapOn(t, s, tt, "stats")
		if s.router.Path() != "/stats" || s.phone.tab != 3 {
			t.Fatalf("%dx%d: Settings' stats went to %q, tab %d", w, h, s.router.Path(), s.phone.tab)
		}
		tapOn(t, s, tt, locales.TopbarBack())
		if s.router.Path() != "/settings" {
			t.Fatalf("%dx%d: back from stats went to %q", w, h, s.router.Path())
		}
		tapTab(s, tt, w, h, 0, 2)
		if s.router.Path() != "/library" || s.phone.tab != 2 || s.router.CanGoBack() {
			t.Errorf("%dx%d: Library's tab went to %q, tab %d, back %v", w, h, s.router.Path(), s.phone.tab, s.router.CanGoBack())
		}
	}
}

// TestPhoneMorePages lists under Settings the rail's pages the phone's bar
// has no room for, with the podcasts, and no Explore while YouTube Music is
// off, as the rail does. Roam and Settings have tabs of their own.
func TestPhoneMorePages(t *testing.T) {
	s := newTestShell(t)
	ids := func() (out []string) {
		for _, n := range s.morePages() {
			out = append(out, n.id)
		}
		return out
	}
	if got, want := ids(), []string{"explore", "podcasts", "stats", "marketplace"}; !slices.Equal(got, want) {
		t.Errorf("morePages lists %q, want %q", got, want)
	}
	s.set.SourcesOff = []string{settings.SourceYouTubeMusic, settings.SourcePodcasts}
	s.set.SidebarHidden = []string{"roam"}
	if got, want := ids(), []string{"stats", "marketplace"}; !slices.Equal(got, want) {
		t.Errorf("without YouTube Music, podcasts and Roam, morePages lists %q, want %q", got, want)
	}
}

// TestPhoneSettingsStacksMorePages verifies that the Settings tab stacks the
// Settings pages above the remaining pages (Explore, Podcasts, Stats,
// Marketplace) in one scrollable view, keeps the last row clear of the
// floating bars once scrolled, and redirects the legacy /more route.
func TestPhoneSettingsStacksMorePages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		w, h  int
		glass bool
	}{
		{"tall", 390, 844, false},
		{"compact", 320, 480, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const top, bottom = 24, 24
			asDevice(t, "android", tc.w, tc.h)
			s := newTestShell(t)
			s.set.FrostedGlass = tc.glass
			tt := testerOf(t, s, tc.w, tc.h)
			tt.SetInsets(top, 0, bottom, 0)
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("no %q on Settings: %q", label, tt.Texts())
				}
				return r
			}
			tapTab(s, tt, tc.w, tc.h, bottom, 3)
			if s.router.Path() != "/settings" {
				t.Fatalf("Settings tab opened %q", s.router.Path())
			}
			if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
				renderTo(t, s, tt, dir, "phone-settings-"+tc.name)
			}
			about := find(s.lk.words(s.lk.sentence(locales.SettingsTabAbout())))
			explore := find(s.lk.words(locales.ExploreTitle()))
			if about.Y+about.H >= explore.Y {
				t.Fatalf("More group at %v should sit below Settings group ending at %v", explore, about)
			}
			{
				tt.Scroll(ui.Point{X: float32(tc.w) / 2, Y: 160}, 0, 10_000)
				tt.Advance(time.Second)
				playerTop := float32(tc.h - bottom - phoneFoot)
				market := find(s.lk.words(locales.RailMarketplace()))
				if market.Y+market.H > playerTop {
					t.Fatalf("Marketplace at %v did not scroll clear of the player at %v", market, playerTop)
				}
			}
			for _, dest := range []struct {
				label, path string
			}{
				{locales.RailStats(), "/stats"},
				{locales.RailMarketplace(), "/marketplace"},
			} {
				tapTab(s, tt, tc.w, tc.h, bottom, 3)
				tt.Scroll(ui.Point{X: float32(tc.w) / 2, Y: 160}, 0, 10_000)
				tt.Advance(time.Second)
				label := s.lk.words(dest.label)
				tapOn(t, s, tt, label)
				if s.router.Path() != dest.path {
					t.Fatalf("tapping %q opened %q, want %q", label, s.router.Path(), dest.path)
				}
			}
			// Legacy /more route redirects cleanly to /settings.
			show(s, tt, morePath)
			tt.Frame()
			if s.router.Path() != "/settings" || s.phone.tab != 3 {
				t.Fatalf("legacy %q landed on %q, tab %d", morePath, s.router.Path(), s.phone.tab)
			}
		})
	}
}

// TestPhoneHeadsUnderTheTabs shows no heading on a page the tabs name
// (#1032). Its pivots stay, and a page without pivots shows no head at
// all. A page the tabs don't name keeps its heading.
func TestPhoneHeadsUnderTheTabs(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	tt := testerOf(t, s, 360, 800)
	// texts counts the texts shown: the title shows elsewhere too, as in
	// the page's own tabs.
	texts := func() map[string]int {
		n := map[string]int{}
		for _, text := range tt.Texts() {
			n[text]++
		}
		return n
	}
	bar := func(on bool) {
		tabBarNames = func(*shell) bool { return on }
		tt.Frame()
	}
	defer func(was func(*shell) bool) { tabBarNames = was }(tabBarNames)
	for _, page := range []struct{ path, title string }{
		{"/settings", locales.SettingsTitle()},
		{"/roam", locales.RoamTitle()},
	} {
		bar(false)
		show(s, tt, page.path)
		head := s.lk.words(page.title)
		before := texts()
		if before[head] == 0 {
			t.Fatalf("unnamed by the tabs, %s has no heading %q: %q", page.path, head, tt.Texts())
		}
		bar(true)
		after := texts()
		if after[head] != before[head]-1 {
			t.Errorf("named by the tabs, %s shows %q %d times, %d without them", page.path, head, after[head], before[head])
		}
		for text, n := range before {
			if text != head && after[text] < n {
				t.Errorf("named by the tabs, %q went with %s's heading", text, page.path)
			}
		}
	}
}

// TestPhoneSafeArea keeps the phone's page under its status bar and the
// tabs above its home bar, as an iPhone's 47 and 34 DIPs and an Android
// phone's 24 cover them.
func TestPhoneSafeArea(t *testing.T) {
	for _, c := range []struct {
		w, h        int
		top, bottom float32
	}{{390, 844, 47, 34}, {360, 800, 24, 0}} {
		s := newTestShell(t)
		tt := testerOf(t, s, c.w, c.h)
		tt.SetInsets(c.top, 0, c.bottom, 0)
		show(s, tt, "/search")
		box, ok := tt.Find(locales.TopbarSearch())
		if !ok || box.Y < c.top {
			t.Errorf("%dx%d: the search box at %v, under the status bar's %v", c.w, c.h, box, c.top)
		}
		home, ok := tt.Find("home")
		if !ok || home.Y+home.H > float32(c.h)-c.bottom || home.Y < float32(c.h)-c.bottom-tabBarHeight() {
			t.Errorf("%dx%d: Home's tab at %v, not in the bar above the home bar's %v", c.w, c.h, home, c.bottom)
		}
		play, ok := tt.Find(locales.PlayerPlay())
		if !ok || play.Y+play.H > float32(c.h)-c.bottom-tabBarHeight() {
			t.Errorf("%dx%d: the play button at %v, not above the tabs", c.w, c.h, play)
		}
		// What floats over the page, as the bar of the tracks picked,
		// keeps above the player bar and the tabs, not the home bar too.
		if least := phoneBar + tabBarHeight(); s.phone.foot < least || s.phone.foot > least+16 {
			t.Errorf("%dx%d: the foot is %v tall, want the bars' %v", c.w, c.h, s.phone.foot, least)
		}
		tapTab(s, tt, c.w, c.h, c.bottom, 0)
		if s.router.Path() != "/" {
			t.Errorf("%dx%d: Home's tab above the home bar went to %q", c.w, c.h, s.router.Path())
		}
	}
}

// TestPhoneSearchKey has the search's key, Mod+F, put the focus in the
// search box: on a phone, whose box shows on the search's page alone, it
// goes there first.
func TestPhoneSearchKey(t *testing.T) {
	for _, c := range []struct {
		w, h int
		path string
	}{{390, 844, "/search"}, {1280, 820, "/library"}} {
		s := newTestShell(t)
		tt := testerOf(t, s, c.w, c.h)
		show(s, tt, "/library")
		s.focusSearch()
		s.drain()
		tt.Frame()
		tt.Frame()
		if s.router.Path() != c.path || !tt.Focused(locales.TopbarSearch()) {
			t.Errorf("%dx%d: the search's key went to %q, the box focused %v", c.w, c.h, s.router.Path(), tt.Focused(locales.TopbarSearch()))
		}
	}
}

// TestPhonePlayerBar shows in the phone's player bar the title and the
// artists of what plays, which open the now playing sheet, with play and
// next; and, with nothing to play, what to do, and play dimmed.
func TestPhonePlayerBar(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1]}})
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/")
	for _, text := range []string{"Midnight City", "M83"} {
		if !tt.HasText(text) {
			t.Errorf("the player bar has no %q: %q", text, tt.Texts())
		}
	}
	for _, label := range []string{locales.PlayerPlay(), locales.PlayerNext(), locales.PlayerLike()} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the player bar has no %q", label)
		}
	}
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	if !s.phone.sheet || s.router.Path() != "/" {
		t.Errorf("the player bar opened the now playing sheet %v, and went to %q", s.phone.sheet, s.router.Path())
	}

	s = newTestShell(t)
	tt = testerOf(t, s, 390, 844)
	show(s, tt, "/")
	if !tt.HasText(s.lk.words(locales.PlayerPickSomething())) {
		t.Errorf("an empty player bar says nothing: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.PlayerOpenNowPlaying()); ok {
		t.Error("an empty player bar opens now playing")
	}
}

// TestPhoneBarsFollowTheTheme draws a phone's status bar in light icons
// over a dark theme, and dark ones over a light theme. A computer has no
// such bar to style.
func TestPhoneBarsFollowTheTheme(t *testing.T) {
	var got []mygo.BarStyle
	defer func(was func(mygo.BarStyle)) { setBarStyle = was }(setBarStyle)
	setBarStyle = func(style mygo.BarStyle) { got = append(got, style) }
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		onPhone = phone
		s := newTestShell(t)
		for theme, want := range map[string]mygo.BarStyle{"daylight": mygo.BarStyleDark, "mix": mygo.BarStyleLight} {
			got = nil
			s.set.FollowSystem, s.set.Theme = false, theme
			s.restyle()
			switch {
			case !phone && len(got) > 0:
				t.Errorf("a computer styled the status bar %v", got)
			case phone && (len(got) == 0 || got[len(got)-1] != want):
				t.Errorf("%s: the status bar %v, want %v", theme, got, want)
			}
		}
	}
}

// TestPhoneTabPageHasNoTopBar shows a tab's first page with no bar over it
// while keeping its big page heading; a page reached from it has the way
// back, and its heading.
func TestPhoneTabPageHasNoTopBar(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	tt := testerOf(t, s, 360, 800)
	s.toTab("/library")
	tt.Frame()
	if _, back := tt.Find(locales.TopbarBack()); back || !tt.HasText(s.lk.words(locales.RailLibrary())) {
		t.Errorf("Library's tab shows the way back %v, heading %v", back, tt.HasText(s.lk.words(locales.RailLibrary())))
	}
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-library")
	}
	s.toTab("/settings")
	tt.Frame()
	if _, back := tt.Find(locales.TopbarBack()); back || !tt.HasText(s.lk.words(locales.SettingsTitle())) {
		t.Errorf("Settings' tab shows the way back %v, heading %v", back, tt.HasText(s.lk.words(locales.SettingsTitle())))
	}
	show(s, tt, "/stats")
	if _, back := tt.Find(locales.TopbarBack()); !back {
		t.Errorf("Stats, reached from Settings, shows no way back")
	}
}

// TestPhoneNote keeps of a description the value its first sentence states.
func TestPhoneNote(t *testing.T) {
	for in, want := range map[string]string{
		"12 首歌曲 占用 34 MB。你播放过的歌曲无需网络即可再次播放。":                "12 首歌曲 占用 34 MB",
		"紧凑模式可在屏幕上容纳更多行。":                                   "",
		"12 songs take 34 MB. Songs you played play again.": "12 songs take 34 MB",
		"0.8.0":                                 "0.8.0",
		"100%":                                  "100%",
		"Compact fits more rows on the screen.": "",
		"":                                      "",
	} {
		if got := phoneNote(in); got != want {
			t.Errorf("phoneNote(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestPhoneTabBarDrag drags horizontally across the phone's bottom navigation
// bar to switch tabs smoothly, supports quick flicks, keeps subpages intact
// when dragging back onto the starting tab, and cancels cleanly.
func TestPhoneTabBarDrag(t *testing.T) {
	const w, h = 360, 800
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	tt := testerOf(t, s, w, h)
	show(s, tt, "/")

	tabCenter := func(i int) (float32, float32) {
		x := float32(w) * (float32(i) + 0.5) / float32(len(phoneTabs))
		y := float32(h) - tabBarHeight()/2
		return x, y
	}
	dragTabs := func(from, to int) {
		x0, y := tabCenter(from)
		x1, _ := tabCenter(to)
		tt.FingerDown(ui.Point{X: x0, Y: y})
		tt.Frame()
		for step := float32(1); step <= 8; step++ {
			tt.FingerMove(ui.Point{X: x0 + (x1-x0)*step/8, Y: y})
			tt.Frame()
		}
		tt.FingerUp(ui.Point{X: x1, Y: y})
		s.drain()
		tt.Frame()
		tt.Frame()
		tt.Advance(500 * time.Millisecond)
	}

	// Drag from Home (0) across Roam (1) onto Library (2).
	dragTabs(0, 2)
	if s.router.Path() != "/library" || s.phone.tab != 2 || s.router.CanGoBack() {
		t.Fatalf("drag 0->2 landed on %q, tab %d, back %v", s.router.Path(), s.phone.tab, s.router.CanGoBack())
	}

	// Drag from Library (2) onto Settings (3).
	dragTabs(2, 3)
	if s.router.Path() != "/settings" || s.phone.tab != 3 {
		t.Fatalf("drag 2->3 landed on %q, tab %d", s.router.Path(), s.phone.tab)
	}

	// On a nested Settings subpage, dragging out and back to Settings does not
	// accidentally pop back to /settings.
	tapOn(t, s, tt, s.lk.words(s.lk.sentence(locales.SettingsTabPlayback())))
	if s.router.Path() != "/settings/playback" {
		t.Fatalf("opened %q, want /settings/playback", s.router.Path())
	}
	x3, y := tabCenter(3)
	x1, _ := tabCenter(1)
	tt.FingerDown(ui.Point{X: x3, Y: y})
	tt.Frame()
	for step := float32(1); step <= 4; step++ {
		tt.FingerMove(ui.Point{X: x3 + (x1-x3)*step/4, Y: y})
		tt.Frame()
	}
	for step := float32(1); step <= 4; step++ {
		tt.FingerMove(ui.Point{X: x1 + (x3-x1)*step/4, Y: y})
		tt.Frame()
	}
	tt.FingerUp(ui.Point{X: x3, Y: y})
	s.drain()
	tt.Frame()
	tt.Frame()
	if s.router.Path() != "/settings/playback" || s.phone.tab != 3 {
		t.Fatalf("drag out and back changed page to %q, tab %d", s.router.Path(), s.phone.tab)
	}

	// Starting a drag on a non-active tab (Roam) and dragging left to Home lands on Home.
	dragTabs(1, 0)
	if s.router.Path() != "/" || s.phone.tab != 0 {
		t.Fatalf("drag 1->0 while on tab 3 landed on %q, tab %d", s.router.Path(), s.phone.tab)
	}

	// A canceled drag mid-way leaves the current tab untouched.
	x0, _ := tabCenter(0)
	x2, _ := tabCenter(2)
	tt.FingerDown(ui.Point{X: x0, Y: y})
	tt.Frame()
	for step := float32(1); step <= 6; step++ {
		tt.FingerMove(ui.Point{X: x0 + (x2-x0)*step/6, Y: y})
		tt.Frame()
	}
	tt.FingerCancel()
	s.drain()
	tt.Frame()
	tt.Frame()
	if s.router.Path() != "/" || s.phone.tab != 0 {
		t.Fatalf("canceled drag switched to %q, tab %d", s.router.Path(), s.phone.tab)
	}

	// A quick short flick right on Home advances to Roam.
	tt.FingerDown(ui.Point{X: x0, Y: y})
	tt.Frame()
	tt.Advance(10 * time.Millisecond)
	tt.FingerMove(ui.Point{X: x0 + 14, Y: y})
	tt.Frame()
	tt.Advance(10 * time.Millisecond)
	tt.FingerMove(ui.Point{X: x0 + 28, Y: y})
	tt.Frame()
	tt.FingerUp(ui.Point{X: x0 + 28, Y: y})
	s.drain()
	tt.Frame()
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	if s.router.Path() != "/roam" || s.phone.tab != 1 {
		t.Fatalf("quick flick right landed on %q, tab %d, want /roam (1)", s.router.Path(), s.phone.tab)
	}

	// Mouse dragging across the bar in a narrow window also switches tabs.
	tt.Press(ui.Point{X: x1, Y: y}, 0)
	tt.Frame()
	for step := float32(1); step <= 8; step++ {
		tt.MoveTo(ui.Point{X: x1 + (x3-x1)*step/8, Y: y})
		tt.Frame()
	}
	tt.Release(ui.Point{X: x3, Y: y})
	s.drain()
	tt.Frame()
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	if s.router.Path() != "/settings" || s.phone.tab != 3 {
		t.Fatalf("mouse drag 1->3 landed on %q, tab %d", s.router.Path(), s.phone.tab)
	}
}
