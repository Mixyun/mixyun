package main

import (
	"runtime"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

func TestSettingsBesideQueue(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	st := s.svc.Preferences.Get()
	st.FontScale = 1.3
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.panel = "queue"
	s.refreshChrome()
	tt.Resize(960, 820)
	show(s, tt, settingsPath("general", ""))
	heading, found := tt.Find(locales.LanguageTitle())
	selectBox, ok := tt.AccessByRole(ui.RolePopUpButton, locales.LanguageTitle())
	control := selectBox.Bounds
	if !found || !ok || control.Y < heading.Y+heading.H || control.X > heading.X+32 || control.W < 200 {
		t.Fatalf("expected the language selector below the label at the left edge: %v, %v", heading, control)
	}
}

// The language selector stays beside its label on wide screens. Neither
// layout needs a second line explaining the selector.
func TestPhoneSettingsRows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, size := range [][2]int{{390, 3000}, {360, 3000}} {
		s := newTestShell(t)
		tt := testerOf(t, s, size[0], size[1])
		show(s, tt, settingsPath("general", ""))
		if _, ok := tt.Find(locales.LanguageDescription()); ok {
			t.Errorf("%v: the language's row describes itself", size)
		}
		if _, ok := tt.Find(locales.LanguageSystem()); !ok {
			t.Fatalf("%v: no language select: %q", size, tt.Texts())
		}
		show(s, tt, settingsPath("appearance", ""))
		if _, ok := tt.Find(locales.AppearanceFollowComputerDescription()); ok {
			t.Errorf("%v: following the computer describes itself", size)
		}
	}

	onPhone = false
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, settingsPath("general", ""))
	showsOnly(t, tt, "general settings", []string{locales.LanguageTitle(), locales.DesktopSettingsTrayTitle(), locales.WelcomeGuide()},
		[]string{locales.LanguageDescription(), locales.DesktopSettingsTrayAbout(), locales.WelcomeGuideAbout()})
	label, ok := tt.Find(locales.LanguageTitle())
	if !ok {
		t.Fatal("missing language label")
	}
	selector, ok := tt.AccessByRole(ui.RolePopUpButton, locales.LanguageTitle())
	sel := selector.Bounds
	if !ok {
		t.Fatalf("wide: no language select: %q", tt.Texts())
	}
	if sel.Y >= label.Y+label.H || sel.X <= label.X+label.W {
		t.Errorf("a wide window's select at %v isn't beside the label at %v", sel, label)
	}
}

func TestSettingsSearchHiddenCopy(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	defer tt.Close()
	show(s, tt, settingsPath("playback", ""))
	showsOnly(t, tt, "playback settings", []string{locales.PlaybackQuality(), locales.PlaybackAutoSourceDesc(), locales.AudioAsAccountSignIn()},
		[]string{locales.PlaybackQualityDesc(), locales.SpeedHint()})
	show(s, tt, settingsPath("", "ten bands"))
	showsOnly(t, tt, "search by explanation", []string{locales.EqualizerTitle()}, []string{locales.EqualizerDesc()})
}

// Help is optional across sections, even for custom controls and forms.
// Expanding and collapsing it leaves each setting in place.
func TestSettingsHelp(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4200)
	defer tt.Close()
	for _, c := range []struct{ tab, label, note string }{
		{"accounts", locales.AccountsClientID(), locales.AccountSettingsSpotifyDashboard()},
		{"appearance", locales.AppearanceFollowComputer(), locales.AppearanceLayoutBlendDescription()},
		{"playback", locales.SpeedSongs(), locales.SpeedHint()},
		{"audio", locales.ReplayGain(), locales.ReplayGainDesc()},
		{"lyrics", locales.LyricsSourcesTitle(), lyricsSourcesAbout()},
		{"content", locales.SkipAITitle(), locales.SkipAIDesc()},
		{"sync", locales.BackupExportTitle(), locales.BackupExportAbout()},
		{"storage", locales.CacheSettingsSize(), locales.CacheSettingsLimit("1 GB")},
		{"desktop", keepOnTopTitle(), keepOnTopDescription()},
		{"shortcuts", locales.ShortcutsCommandPalette(), globalHint(runtime.GOOS)},
		{"plugins", locales.MarketplaceSource(), locales.MarketplaceRemoteAbout()},
		{"assistants", locales.AgentSetupSkill(), locales.AgentSetupAbout()},
		{"about", locales.AboutVersion(), locales.AboutDescription(s.svc.System.Info().DataDir)},
	} {
		show(s, tt, settingsPath(c.tab, ""))
		showsOnly(t, tt, c.tab, []string{c.label}, []string{c.note})
		click(t, s, tt, locales.SettingsShowHelp())
		showsOnly(t, tt, c.tab, []string{c.label, c.note}, nil)
		click(t, s, tt, locales.SettingsShowHelp())
		showsOnly(t, tt, c.tab, []string{c.label}, []string{c.note})
	}
}

func TestCompactSettingsWarnings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3600)
	defer tt.Close()
	show(s, tt, "/settings/accounts")
	click(t, s, tt, locales.AccountSettingsYouTubeSignInButton())
	click(t, s, tt, locales.AccountSettingsYouTubeImportTitle())
	click(t, s, tt, locales.AccountSettingsYouTubeBrowser())
	click(t, s, tt, "Firefox")
	showsAll(t, tt, "browser import", locales.AccountSettingsYouTubeImportHint(), locales.AccountSettingsYouTubeImportButton())
	click(t, s, tt, locales.WelcomeBack())
	click(t, s, tt, locales.AccountSettingsYouTubeMore())
	click(t, s, tt, locales.AccountSettingsYouTubePasteTitle())
	showsAll(t, tt, "credentials", locales.AccountSettingsYouTubePasteHint(), locales.AccountSettingsYouTubePasteButton())
	click(t, s, tt, locales.TrackInfoClose())
	show(s, tt, "/settings/assistants")
	showsAll(t, tt, "permissions", locales.AssistantsAbout())
	show(s, tt, "/settings/sync")
	click(t, s, tt, s.lk.words("WebDAV"))
	showsAll(t, tt, "server storage", locales.SyncDavHint())
}

// TestPhoneSettingsNothingSqueezed lays every section of the settings
// out on a phone, and finds no text squeezed into a column a few letters
// wide (#1062): a row built by hand, beside a wide control, wrapped the
// equalizer's Preset description one letter a line. Every row goes
// through settingRow, which puts a wide control under its text.
func TestPhoneSettingsNothingSqueezed(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	// The colour file's row shows while the colours come from a file.
	s.set.ColorSource = settings.ColorsFile
	const tall = 14000
	tt := testerOf(t, s, 360, tall)
	for _, tab := range shownSettingsTabs() {
		show(s, tt, settingsPath(tab, ""))
		for _, text := range tt.Texts() {
			if utf8.RuneCountInString(text) < 12 {
				continue
			}
			// A text squeezed out of its row is laid out no wide, or narrow and
			// tall; one past the window's foot isn't laid out at all.
			r, ok := tt.Find(text)
			if ok && r.Y < tall-600 && (r.W == 0 || r.W < 60 && r.H > 60) {
				t.Errorf("%s: %q is squeezed into %v", tab, text, r)
			}
		}
	}
}
