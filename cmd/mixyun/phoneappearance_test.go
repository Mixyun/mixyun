package main

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

func TestPhoneAppearance(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.FollowSystem = true }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, 360, 800)
	show(s, tt, settingsPath("appearance", ""))
	if tt.HasText(s.lk.words(locales.AppearanceLayoutTitle())) || tt.HasText("Aurora") || !tt.HasText(s.lk.sentence(locales.AppearanceFollowSystem())) {
		t.Fatalf("unexpected Appearance items: %q", tt.Texts())
	}
	choose := func(mode string) {
		t.Helper()
		tapOn(t, s, tt, s.lk.sentence(locales.AppearanceDisplayMode()))
		if err := chooseMenu(tt, mode); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	choose(locales.AppearanceScheduledDarkMode())
	if st := s.svc.Preferences.Get(); !st.ScheduleDarkMode || st.FollowSystem {
		t.Fatalf("choosing schedule saved follow=%v, scheduled=%v", st.FollowSystem, st.ScheduleDarkMode)
	}
	if s.phone.darkWheelOpen != "dark-mode-start" {
		t.Fatalf("scheduled dark mode did not open start wheel: %q", s.phone.darkWheelOpen)
	}
	// Tap hour 21 directly above 22, and scroll the minute wheel down to 30.
	h21, ok := tt.Find("21")
	if !ok {
		t.Fatalf("no hour 21 on wheel: %q", tt.Texts())
	}
	tap(s, tt, h21.X+h21.W/2, h21.Y+h21.H/2)
	colon, ok := tt.Find(":")
	if !ok {
		t.Fatalf("no wheel separator: %q", tt.Texts())
	}
	tt.Scroll(ui.Point{X: colon.X + colon.W + 42, Y: colon.Y + colon.H/2}, 0, 30*timeWheelItemH)
	tt.Advance(time.Second)
	if got := s.svc.Preferences.Get().DarkModeStart; got != "21:30" {
		t.Fatalf("start time saved as %q, want 21:30", got)
	}
	if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-appearance-scheduled")
	}
	if !tt.HasText(locales.AppearanceInLightMode()) || !tt.HasText(locales.AppearanceInDarkMode()) {
		t.Fatalf("missing automatic theme choices: %q", tt.Texts())
	}
	tapOn(t, s, tt, s.lk.words(locales.AppearanceThemeMarketplace()))
	if path := s.router.Path(); path != "/marketplace/themes" || !tt.HasText("Daylight") {
		t.Fatalf("Themes opened %q with %q", path, tt.Texts())
	}
	// Themes sit two across on a phone.
	anime, ok1 := tt.Find("Anime")
	aurora, ok2 := tt.Find("Aurora")
	if !ok1 || !ok2 {
		t.Fatalf("missing Anime/Aurora cards: %q", tt.Texts())
	}
	if anime.Y != aurora.Y || aurora.X <= anime.X+anime.W {
		t.Fatalf("themes should be 2 per row, got Anime=%v Aurora=%v", anime, aurora)
	}
	if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-appearance-themes")
	}
	tapOn(t, s, tt, locales.TopbarBack())
	choose(locales.AppearanceManualMode())
	if st := s.svc.Preferences.Get(); st.FollowSystem || st.ScheduleDarkMode || st.DarkModeStart != "21:30" {
		t.Fatalf("manual saved follow=%v, scheduled=%v, start=%s", st.FollowSystem, st.ScheduleDarkMode, st.DarkModeStart)
	}
	tapOn(t, s, tt, s.lk.words(locales.AppearanceThemeMarketplace()))
	tapOn(t, s, tt, "Aurora")
	if got := s.svc.Preferences.Get().Theme; got != "aurora" {
		t.Fatalf("theme selection saved %q, want aurora", got)
	}
}

func TestPhoneScheduleSwitchesThemeAtMinuteBoundary(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	tt := testerOf(t, s, 360, 800)
	now := tt.Now().Local()
	start := now.Truncate(time.Minute).Add(time.Minute)
	s.set.FollowSystem, s.set.ScheduleDarkMode = false, true
	s.set.DarkModeStart, s.set.DarkModeEnd = start.Format("15:04"), start.Add(time.Minute).Format("15:04")
	s.set.DarkTheme, s.set.LightTheme = "midnight", "daylight"
	s.restyleAt(now)
	tt.Frame()
	check := func(want string) {
		t.Helper()
		if theme, ok := s.activeTheme(); !ok || theme.ID != want {
			t.Fatalf("at %v, active theme %q, want %q", tt.Now(), theme.ID, want)
		}
	}
	check("daylight")
	tt.Advance(start.Sub(now) + time.Second)
	check("midnight")
	tt.Advance(time.Minute)
	check("daylight")
}

func TestPhoneAppearanceMenuPopover(t *testing.T) {
	for _, tc := range []struct {
		name  string
		theme string
		glass bool
	}{
		{"light", "daylight", true},
		{"dark", "mix", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const w, h = 390, 844
			asDevice(t, "android", w, h)
			s := newTestShell(t)
			if _, err := s.svc.Preferences.Update(func(st *settings.Settings) {
				st.Layout = settings.LayoutBlend
				st.FollowSystem = false
				st.Theme = tc.theme
				st.FrostedGlass = tc.glass
			}); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			tt := testerOf(t, s, w, h)
			tt.SetInsets(24, 0, 24, 0)
			show(s, tt, settingsPath("appearance", ""))
			btn, ok := tt.Find(s.lk.sentence(locales.AppearanceDisplayMode()))
			if !ok {
				t.Fatalf("no display mode button: %q", tt.Texts())
			}
			tap(s, tt, btn.X+btn.W/2, btn.Y+btn.H/2)
			if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
				renderTo(t, s, tt, dir, "phone-appearance-menu-"+tc.name)
			}
			item, ok := tt.Find(locales.AppearanceScheduledDarkMode())
			if !ok {
				t.Fatalf("popover menu did not draw %q in window: %q", locales.AppearanceScheduledDarkMode(), tt.Texts())
			}
			if item.H < 44 {
				t.Errorf("popover menu item height %v < 44", item.H)
			}
			if item.Y < btn.Y+btn.H {
				t.Errorf("popover menu item %v is not below button %v", item, btn)
			}
			tap(s, tt, item.X+item.W/2, item.Y+item.H/2)
			if !s.svc.Preferences.Get().ScheduleDarkMode {
				t.Fatal("tapping popover menu item did not enable scheduled dark mode")
			}
		})
	}
}
