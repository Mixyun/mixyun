package main

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

// The shared dock floats over the scroll view and reserves enough space
// for the last row even on short screens.
func TestPhoneDockScrollRoom(t *testing.T) {
	const w, h = 360, 360
	const dockHeight = phoneBar + phoneGap + phoneShortTabH + phoneFloat
	asDevice(t, "android", w, h)
	for _, glass := range []bool{false, true} {
		s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: testTracks[:2]})
		s.set.FrostedGlass = glass
		tracks := pullAlbum(s, 10).value.Tracks
		for _, tr := range tracks {
			if err := s.svc.Collection.SetLiked(t.Context(), tr, true); err != nil {
				t.Fatal(err)
			}
		}
		tt := testerOf(t, s, w, h)
		tapTab(s, tt, w, h, 0, 2)
		tt.Scroll(ui.Point{X: w / 2, Y: 160}, 0, 10000)
		settle(tt)
		if s.pageY() <= 0 || s.phone.foot != dockHeight {
			t.Fatalf("scroll %v, dock %v", s.pageY(), s.phone.foot)
		}
		if r, ok := tt.Find(s.svc.Collection.Liked()[len(tracks)-1].Title); !ok || r.Y+r.H > h-dockHeight || r.Y < 0 {
			t.Fatalf("last song covered: %v", r)
		}
		if r, ok := tt.Find(locales.PlayerOpenNowPlaying()); !ok || r.Y < h-dockHeight || r.Y+r.H > h-phoneShortTabH-phoneFloat-phoneGap {
			t.Fatalf("player outside dock: %v", r)
		}
	}
}

func openDrawerSettings(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	tapOn(t, s, tt, locales.RailExpand())
	settle(tt)
	tapOn(t, s, tt, s.lk.words(locales.RailSettings()))
	settle(tt)
	if s.phone.drawer.Peek() || s.router.Path() != "/settings" {
		t.Fatalf("drawer: open %v route %s", s.phone.drawer.Peek(), s.router.Path())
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
		// Each visible tab has a matching accessible name.
		for _, tab := range phoneTabs {
			label := s.lk.words(tab.label())
			if c.phone && !tt.HasText(label) {
				t.Errorf("missing tab label %q", label)
			}
			_, has := tt.AccessByRole(ui.RoleTab, label)
			if has != c.phone {
				t.Errorf("%dx%d: tab %q present %v", c.w, c.h, tab.path, has)
			}
		}
	}
}

// Each tab keeps its history until the user taps the selected tab again.
func TestPhoneTabs(t *testing.T) {
	for _, size := range testPhones {
		w, h := size[0], size[1]
		asDevice(t, "android", w, h)
		s := newTestShell(t)
		tt := testerOf(t, s, w, h)
		check := func(path string, tab int, back bool) {
			t.Helper()
			if s.router.Path() != path || s.phone.tab != tab || s.router.CanGoBack() != back {
				t.Fatalf("got %q tab %d back %v, want %q tab %d back %v", s.router.Path(), s.phone.tab, s.router.CanGoBack(), path, tab, back)
			}
		}
		check("/", 0, false)
		tapOn(t, s, tt, locales.RailLikedSongs())
		check("/library/liked", 0, true)
		tapTab(s, tt, w, h, 0, 1)
		check("/roam", 1, false)
		tapTab(s, tt, w, h, 0, 2)
		check("/library", 2, false)
		tapTab(s, tt, w, h, 0, 3)
		check("/search", 3, false)
		openDrawerSettings(t, s, tt)
		check("/settings", 3, true)
		for _, section := range shownSettingsTabs() {
			label := s.lk.words(s.lk.sentence(settingsTabName(section)))
			if _, ok := tt.Find(label); !ok {
				t.Errorf("missing setting %q", label)
			}
		}
		tapOn(t, s, tt, s.lk.words(s.lk.sentence(locales.SettingsTabPlayback())))
		check("/settings/playback", 3, true)
		tapTab(s, tt, w, h, 0, 0)
		check("/library/liked", 0, true)
		tapTab(s, tt, w, h, 0, 0)
		check("/", 0, false)
		tapOn(t, s, tt, locales.TopbarSearch())
		check("/search", 0, true)
		if !tt.Focused(locales.TopbarSearch()) {
			t.Error("tapping search did not focus the keyboard")
		}
		if tt.HasText(s.lk.words("Explore")) {
			t.Error("YouTube Music added Explore to phone search")
		}
		tapTab(s, tt, w, h, 0, 3)
		check("/settings/playback", 3, true)
		tapOn(t, s, tt, locales.TopbarBack())
		check("/settings", 3, true)
		tapTab(s, tt, w, h, 0, 2)
		check("/library", 2, false)
	}
}

// The drawer scrolls separately from the tab, including on short screens.
func TestPhoneDrawerDestinations(t *testing.T) {
	for _, size := range [][2]int{{320, 480}, {390, 844}} {
		w, h := size[0], size[1]
		asDevice(t, "android", w, h)
		s := newTestShell(t)
		tt := testerOf(t, s, w, h)
		tt.SetInsets(24, 0, 24, 0)
		tapTab(s, tt, w, h, 24, 2)
		for _, dest := range []struct{ label, path string }{{locales.RailStats(), "/stats"}, {locales.PhoneDrawerMarketplace(), "/marketplace/plugins"}, {locales.PhoneDrawerPlugins(), "/settings/plugins"}} {
			tapOn(t, s, tt, locales.RailExpand())
			settle(tt)
			if r, ok := tt.Find(s.lk.words(dest.label)); !ok || r.Y+r.H > float32(h-100) {
				tt.Scroll(ui.Point{X: float32(w) / 2, Y: 160}, 0, 135)
			}
			tt.Advance(time.Second)
			label := s.lk.words(dest.label)
			r, ok := tt.Find(label)
			if !ok || r.Y+r.H > float32(h-24) {
				t.Fatalf("%q doesn't clear navigation: %v", label, r)
			}
			tapOn(t, s, tt, label)
			if s.router.Path() != dest.path {
				t.Fatalf("tapping %q opened %q", label, s.router.Path())
			}
			tapOn(t, s, tt, locales.TopbarBack())
		}
		show(s, tt, morePath)
		tt.Frame()
		if s.router.Path() != "/settings" || s.phone.tab != 2 {
			t.Fatalf("legacy route opened %q, tab %d", s.router.Path(), s.phone.tab)
		}
		s.set.SourcesOff = []string{settings.SourceYouTubeMusic, settings.SourcePodcasts}
		tapTab(s, tt, w, h, 24, 2)
		if _, ok := tt.Find(s.lk.words(locales.LibraryPodcasts())); ok {
			t.Error("disabled podcasts shown")
		}
	}
}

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
		s.refreshPageView()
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
		if _, ok := tt.Find(locales.PlayerPlay()); ok || s.phone.foot != phoneTabH+phoneFloat {
			t.Errorf("unexpected empty player, foot height: %v", s.phone.foot)
		}
		tt.SetInsets(c.top, 0, 280, 0)
		tt.Frame()
		if s.phone.foot != 0 {
			t.Fatal("keyboard didn't hide navigation")
		}
		tt.SetInsets(c.top, 0, c.bottom, 0)
		tt.Frame()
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
// next; without reserving player space for an empty queue.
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
	for _, label := range []string{locales.PlayerPlay(), locales.PlayerNext(), locales.PlayerQueue()} {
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
	if tt.HasText(s.lk.words(locales.PlayerPickSomething())) {
		t.Errorf("unexpected empty player: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.PlayerOpenNowPlaying()); ok {
		t.Error("an empty player bar opens now playing")
	}
	tapOn(t, s, tt, locales.TopbarSearch())
	if s.router.Path() != "/search" || !tt.Focused(locales.TopbarSearch()) {
		t.Error("Home search did not open search")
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
	if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-library")
	}
	tapOn(t, s, tt, s.lk.words(locales.LibraryHistory()))
	if _, back := tt.Find(locales.TopbarBack()); back || s.router.Path() != "/library/history" || !tt.HasText(s.lk.words(locales.LibraryLiked())) {
		t.Error("history should stay in the library tab strip without adding a back step")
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

	// Drag from Library (2) onto Search (3).
	dragTabs(2, 3)
	if s.router.Path() != "/search" || s.phone.tab != 3 {
		t.Fatalf("drag 2->3 landed on %q, tab %d", s.router.Path(), s.phone.tab)
	}

	// A drag that settles on the same tab keeps its nested page.
	openDrawerSettings(t, s, tt)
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
	tt.Advance(10 * time.Millisecond)
	tt.FingerMove(ui.Point{X: x0 + 14, Y: y})
	tt.Advance(10 * time.Millisecond)
	tt.FingerMove(ui.Point{X: x0 + 28, Y: y})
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
	if s.router.Path() != "/settings/playback" || s.phone.tab != 3 {
		t.Fatalf("mouse drag 1->3 landed on %q, tab %d", s.router.Path(), s.phone.tab)
	}
}

func TestPhoneTabScroll(t *testing.T) {
	const w, h = 360, 640
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	tt := testerOf(t, s, w, h)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(6, 5)}
	show(s, tt, "/")
	scrollBy(tt, 220)
	y := s.pageY()
	if y < 100 {
		t.Fatalf("home did not scroll: %v", y)
	}
	tapTab(s, tt, w, h, 0, 2)
	if s.pageY() != 0 {
		t.Fatalf("new tab inherited scroll %v", s.pageY())
	}
	tapTab(s, tt, w, h, 0, 0)
	if abs32(s.pageY()-y) > 1 {
		t.Fatalf("home scroll %v, want %v", s.pageY(), y)
	}
	tapTab(s, tt, w, h, 0, 0)
	if s.pageY() != 0 {
		t.Fatalf("repeat tap left scroll %v", s.pageY())
	}
}

func TestPhoneTabScrollHistory(t *testing.T) {
	const w, h = 360, 640
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	tt := testerOf(t, s, w, h)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(8, 5)}
	show(s, tt, "/")
	scrollBy(tt, 260)
	if s.pageY() < 100 {
		t.Fatal("home did not scroll")
	}
	tapTab(s, tt, w, h, 0, 2)
	tapTab(s, tt, w, h, 0, 0)
	album := pullAlbum(s, 35)
	path := albumPath(album.value.ID)
	show(s, tt, path)
	if y := s.pageY(); y != 0 {
		t.Errorf("new album inherited home scroll %v", y)
	}
	scrollBy(tt, 260)
	first := s.pageY()
	tapTab(s, tt, w, h, 0, 2)
	show(s, tt, path)
	if y := s.pageY(); y != 0 {
		t.Errorf("library inherited another tab's album scroll %v", y)
	}
	scrollBy(tt, 180)
	second := s.pageY()
	if first <= 0 || second <= 0 || first == second {
		t.Fatalf("expected distinct scroll positions, got %v and %v", first, second)
	}
	tapTab(s, tt, w, h, 0, 0)
	if s.router.Location() != path || s.pageY() != first {
		t.Errorf("home resumed at %q, %v, want %q, %v", s.router.Location(), s.pageY(), path, first)
	}
	tapTab(s, tt, w, h, 0, 0)
	if s.router.Location() != "/" || s.pageY() != 0 || s.router.CanGoBack() {
		t.Errorf("retap left home at %q, %v", s.router.Location(), s.pageY())
	}
	tapTab(s, tt, w, h, 0, 2)
	if s.router.Location() != path || s.pageY() != second {
		t.Errorf("library resumed at %q, %v, want %q, %v", s.router.Location(), s.pageY(), path, second)
	}
}

func TestPhoneCreateMixWithKeyboard(t *testing.T) {
	const w, h = 320, 568
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	tt := testerOf(t, s, w, h)
	tapTab(s, tt, w, h, 0, 2)
	tapOn(t, s, tt, locales.RailNewMix())
	tt.SetInsets(24, 0, 240, 0)
	tt.Frame()
	tt.Type("Concert")
	tt.Frame()
	for _, label := range []string{locales.RailName(), locales.RailCreate()} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > w || r.Y < 24 || r.Y+r.H > h-240 {
			t.Fatalf("%s outside keyboard-safe area: %v", label, r)
		}
	}
	tapOn(t, s, tt, locales.RailCreate())
	if len(s.svc.Collection.Playlists()) != 1 || section(s.router.Path()) != "playlist" {
		t.Fatalf("create opened %q", s.router.Path())
	}
}

func TestPhoneTrackActionsBack(t *testing.T) {
	asDevice(t, "android", 360, 640)
	s, tt, _ := touchAlbum(t, true, 360, 640)
	tapOn(t, s, tt, locales.TracksMoreFor("Lantern 1"))
	settle(tt)
	if s.actionSheetSignal().Peek() == nil || titlePlaying(t, s) != "" {
		t.Fatal("more should open actions without starting playback")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.actionSheetSignal().Peek() != nil || s.router.Path() != "/album/al-x" {
		t.Fatal("Back did not dismiss just the track actions")
	}
	tapOn(t, s, tt, locales.TracksMoreFor("Lantern 1"))
	settle(tt)
	tapOn(t, s, tt, locales.PanelAddToQueue())
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 && st.Queue[0].Track.Title == "Lantern 1" })
}

// Android first offers Escape to a layer or selection and sends Back only
// when nothing took Escape. Register the lowest priority shortcut as a probe.
func TestPhoneSystemBack(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	al := pullAlbum(s, 9).value
	passed := false
	tt := ui.NewTester(func() {
		ui.Shortcut(0, ui.KeyEscape, func() { passed = true })
		s.view()
	}, 390, 844)
	settle(tt)
	back := func(want string, consumed bool) {
		t.Helper()
		passed = false
		tt.Key(0, ui.KeyEscape)
		if passed {
			tt.Key(0, ui.KeyBack)
		}
		s.drain()
		settle(tt)
		if got := s.router.Location(); got != want || passed == consumed {
			t.Fatalf("Back: route %q, Escape consumed %t; want %q, %t", got, !passed, want, consumed)
		}
	}
	tapTab(s, tt, 390, 844, 0, 2)
	s.navigate("/library/liked")
	settle(tt)
	path := albumPath(al.ID)
	s.navigate(path)
	settle(tt)
	tapOn(t, s, tt, locales.TracksMoreFor(al.Tracks[1].Title))
	settle(tt)
	back(path, true)
	if s.actionSheetSignal().Peek() != nil {
		t.Fatal("track menu stayed open")
	}
	s.pickClick("album", 0, al.Tracks[0], al.Tracks, ui.Cmd)
	settle(tt)
	back(path, true)
	if len(s.picks.ids) != 0 {
		t.Fatal("selection stayed active")
	}
	s.p.PlayTracks(al.Tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	settle(tt)
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	s.openPhoneQueue()
	settle(tt)
	back(path, true)
	if s.queueOpenSignal().Peek() || !s.phone.sheet {
		t.Fatal("Back should only close the queue")
	}
	back(path, true)
	if s.phone.sheet {
		t.Fatal("player stayed open")
	}
	back("/library/liked", false)
	back("/library", false)
	tapOn(t, s, tt, locales.RailExpand())
	settle(tt)
	back("/library", true)
	if s.phone.drawer.Peek() {
		t.Fatal("drawer stayed open")
	}
	openDrawerSettings(t, s, tt)
	s.navigate("/settings/playback")
	settle(tt)
	back("/settings", false)
	tapOn(t, s, tt, locales.SettingsSearchLabel())
	typeKeys(s, tt, "crossfade")
	settle(tt)
	back("/settings", true)
	back("/library", false)
	tapTab(s, tt, 390, 844, 0, 0)
	tapOn(t, s, tt, locales.TopbarSearch())
	settle(tt)
	back("/", false)
	back("/", false)
}

func TestPhoneMixFirstScreen(t *testing.T) {
	asDevice(t, "android", 320, 568)
	s := newTestShell(t)
	tracks := pullAlbum(s, 9).value.Tracks
	p, err := s.svc.Collection.CreatePlaylist("A very long playlist title for the drive by the ocean", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 320, 568)
	tt.SetInsets(32, 0, 24, 0)
	show(s, tt, "/library/mixes")
	settle(tt)
	open := sheetControl(t, tt, p.Title)
	play := sheetControl(t, tt, locales.TilesPlay(p.Title))
	if open.X+open.W > play.X || play.X+play.W > 320 || play.W < 44 {
		t.Fatalf("open %v overlaps play %v", open, play)
	}
	tapOn(t, s, tt, p.Title)
	until(t, s, tt, "playlist", func() bool { return tt.HasText(tracks[1].Title) })
	settle(tt)
	dock := sheetControl(t, tt, locales.PlayerOpenNowPlaying())
	for _, label := range []string{locales.LibraryPlay(), locales.TrackToolsSearchLabel(locales.CollectionKindMix()), tracks[1].Title} {
		r, ok := tt.Find(label)
		if !ok || r.Y+r.H > dock.Y || r.X < 0 || r.X+r.W > 320 {
			t.Fatalf("%q at %v, dock %v", label, r, dock)
		}
	}
}

func TestPhoneDrawerActions(t *testing.T) {
	asDevice(t, "android", 393, 852)
	s := newTestShell(t)
	tt := testerOf(t, s, 393, 852)
	tapTab(s, tt, 393, 852, 0, 2)
	open := func() { t.Helper(); tapOn(t, s, tt, locales.RailExpand()); settle(tt) }
	open()
	tapOn(t, s, tt, s.lk.words(locales.SettingsTabAccounts()))
	settle(tt)
	if s.phone.drawer.Peek() || s.router.Path() != "/settings/accounts" || tt.HasText(locales.AccountSettingsYouTubeSignInButton()) {
		t.Fatal("expected folded account forms")
	}
	tapOn(t, s, tt, "YouTube Music")
	settle(tt)
	if !tt.HasText(locales.AccountSettingsYouTubeSignInButton()) {
		t.Fatal("sign-in form did not open")
	}
	tapOn(t, s, tt, locales.TopbarBack())
	settle(tt)
	open()
	tapOn(t, s, tt, s.lk.words(locales.EqualizerTitle()))
	settle(tt)
	if s.router.Path() != "/settings/audio" || !tt.HasText(locales.EqualizerPreset()) {
		t.Fatalf("equalizer shortcut: %q, %q", s.router.Path(), tt.Texts())
	}
	tapOn(t, s, tt, locales.TopbarBack())
	settle(tt)
	open()
	tapOn(t, s, tt, s.lk.words(locales.AppearanceInDarkMode()))
	settle(tt)
	if err := chooseMenu(tt, locales.AppearanceInLightMode()); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if s.lk.dark || s.set.FollowSystem || s.set.ScheduleDarkMode || s.phone.drawer.Peek() {
		t.Fatal("light mode did not take effect")
	}
	open()
	tapOn(t, s, tt, s.lk.words(locales.HomeEditButton()))
	settle(tt)
	if s.router.Path() != "/" || !s.home.editing.Peek() || s.phone.drawer.Peek() {
		t.Fatal("edit home did not switch to the editor")
	}
}

func TestPhoneProgressRing(t *testing.T) {
	asDevice(t, "android", 320, 640)
	s := newTestShell(t)
	// Keep the last second visible without an Automix transition.
	s.p.PlayTracks(testTracks[:1], 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 320, 640)
	settle(tt)
	open := sheetControl(t, tt, locales.PlayerOpenNowPlaying())
	ring := ui.Rect{X: open.X, Y: open.Y, W: phoneArt, H: open.H}
	ink := func(sec int) int {
		t.Helper()
		at := time.Duration(sec) * time.Second
		s.p.Time(at, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == at })
		settle(tt)
		return inkIn(tt.Image(), ring, s.lk.phonePlayingInk())
	}
	start, half, end := ink(0), ink(100), ink(199)
	if half <= start+10 || end <= half+10 {
		t.Fatalf("ring at 0, 50 and 99 percent: %d, %d, %d", start, half, end)
	}
}

func TestPhoneDrawerRelease(t *testing.T) {
	const width = 390
	asDevice(t, "android", width, 844)
	s := newTestShell(t)
	tt := testerOf(t, s, width, 844)
	show(s, tt, "/")
	settle(tt)
	position := func() float32 {
		r, ok := tt.Find(locales.RailExpand())
		if !ok {
			t.Fatal("missing Home menu")
		}
		return r.X
	}
	left := position()
	for _, distance := range []float32{196, 148, 0} {
		for _, dir := range []float32{1, -1} {
			prev := position()
			if distance == 0 {
				label := locales.RailExpand()
				if dir < 0 {
					label = locales.RailCollapse()
				}
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			} else {
				start := float32(54)
				if dir < 0 {
					start = 320
				}
				tt.FingerDown(ui.Point{X: start, Y: 180})
				for i := 1; i <= 4; i++ {
					tt.FingerMove(ui.Point{X: start + dir*distance*float32(i)/4, Y: 180})
				}
				prev = position()
				tt.FingerUp(ui.Point{X: start + dir*distance, Y: 180})
			}
			for i := range 24 {
				x := position()
				if x < left-0.01 || x > left+width/2+0.01 || (x-prev)*dir < -0.01 {
					t.Fatalf("drag %v, frame %d: Home moved %.2f -> %.2f, bounds %.2f..%.2f", dir*distance, i, prev, x, left, left+width/2)
				}
				prev = x
				tt.Frame()
			}
			want := left
			if dir > 0 {
				want += width / 2
			}
			if abs32(position()-want) > 0.01 {
				t.Fatalf("Home stopped at %v, want %v", position(), want)
			}
		}
	}
}
