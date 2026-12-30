package main

import (
	"slices"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/cast"
	"github.com/mixyun/mixyun/locales"
)

// TestPhoneSettingsTabs shows no On the desktop section on a phone (#893):
// its tab is gone, and a link to it shows the first section. A computer
// shows it.
func TestPhoneSettingsTabs(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := tester(t, s)
		show(s, tt, "/settings")
		if got := slices.Contains(tt.Texts(), settingsTabName("desktop")); got == phone {
			t.Errorf("on a phone %v, the settings show On the desktop's tab %v", phone, got)
		}
		if got := slices.Contains(tt.Texts(), settingsTabName("assistants")); got == phone {
			t.Errorf("on a phone %v, the settings show AI assistants' tab %v", phone, got)
		}
		show(s, tt, "/settings/desktop")
		if got := tt.HasText(locales.DesktopSettingsMediaKeysTitle()); got == phone {
			t.Errorf("on a phone %v, a link to On the desktop shows the tray %v", phone, got)
		}
	}
}

func TestPhoneSettingsList(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 4000)
	show(s, tt, "/settings")
	for _, section := range shownSettingsTabs() {
		label := s.lk.words(s.lk.sentence(settingsTabName(section)))
		if settingsIcons[section] == "" || !tt.HasText(label) {
			t.Errorf("missing settings row %q", label)
		}
	}
	tapOn(t, s, tt, s.lk.words(s.lk.sentence(locales.SettingsTabPlayback())))
	if s.router.Path() != "/settings/playback" || !s.router.CanGoBack() || tt.HasText(locales.EqualizerTitle()) {
		t.Fatalf("playback did not open independently: %q", s.router.Path())
	}
	for section, title := range map[string]string{"audio": locales.EqualizerTitle(), "content": locales.CleanVersionsPrefer(), "sync": locales.BackupExportTitle()} {
		show(s, tt, settingsPath(section, ""))
		if s.router.Title() != s.lk.sentence(settingsTabName(section)) || !tt.HasText(title) {
			t.Errorf("%s: %q", section, tt.Texts())
		}
	}
	for _, section := range []string{"accounts", "general", "storage", "about"} {
		show(s, tt, settingsPath(section, ""))
		if tt.HasText(locales.BackupExportTitle()) || tt.HasText(locales.SyncRepoLabel()) {
			t.Errorf("sync settings duplicated in %s", section)
		}
	}
}

// TestPhoneSettingsFind finds none of On the desktop's rows, nor the global
// shortcuts, in a phone's search of the settings: what nothing holds there.
// A computer finds each.
func TestPhoneSettingsFind(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, q := range []string{"tray", "discord", "assistants", "from any app", "settings.json"} {
		for _, phone := range []bool{false, true} {
			onPhone = phone
			s := newTestShell(t)
			none := slices.Contains(paneTexts(t, s, settingsPath("", q)), locales.SettingsNoMatch(q))
			if none != phone {
				t.Errorf("on a phone %v, a search of the settings for %q finds nothing %v", phone, q, none)
			}
		}
	}
}

// TestPhoneSettingsReset resets the settings from General on a phone too,
// where settings.json, which no editor opens there, shows no row.
func TestPhoneSettingsReset(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := tester(t, s)
		show(s, tt, settingsPath("", "settings.json"))
		if _, got := tt.Find(locales.DesktopSettingsOpen()); got == phone {
			t.Errorf("on a phone %v, settings.json opens %v", phone, got)
		}
		show(s, tt, settingsPath("", "defaults"))
		if !tt.HasText(locales.DesktopSettingsReset()) {
			t.Errorf("on a phone %v, the settings find no reset", phone)
		}
		if !phone {
			continue
		}
		s.set.Theme = "daylight"
		s.save()
		click(t, s, tt, locales.DesktopSettingsResetButton())
		click(t, s, tt, locales.DesktopSettingsResetButton())
		s.drain()
		if got := s.svc.Preferences.Get().Theme; got == "daylight" {
			t.Errorf("the reset left the theme %q", got)
		}
	}
}

// TestPhoneCommands leaves out of a phone's command palette, and of its
// shortcuts, what belongs to computers: the mini player, keeping the
// window on top, settings.json and the backups. A computer has them.
func TestPhoneCommands(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		for _, cmd := range s.commands() {
			if computerCommands[cmd.id] && phone {
				t.Errorf("a phone's palette has %s", cmd.id)
			}
		}
		ids := map[string]bool{}
		for _, cmd := range s.commands() {
			ids[cmd.id] = true
		}
		if !phone && (!ids["view.mini"] || !ids["view.keepOnTop"] || !ids["settings.openFile"] || !ids["backup.export"]) {
			t.Errorf("a computer's palette lacks what phones leave out: %v", ids)
		}
		tt := tester(t, s)
		show(s, tt, "/settings/shortcuts")
		if got := tt.HasText(s.lk.words(locales.GlobalKeysGroup())); got == phone {
			t.Errorf("on a phone %v, Shortcuts lists the global ones %v", phone, got)
		}
		if got := tt.HasText(locales.CmdViewMini()); got == phone {
			t.Errorf("on a phone %v, Shortcuts lists the mini player %v", phone, got)
		}
	}
}

// TestPhoneOpensNoFolders offers on a phone, which shows no app's folders,
// none of MixYun's: the downloads', the offline cache's, the themes',
// the plugins' and the logs'. A computer offers each.
func TestPhoneOpensNoFolders(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 9000)
		for path, labels := range map[string][]string{
			"/settings/storage":    {locales.DownloadSettingsOpenLabel()},
			"/settings/appearance": {locales.AppearanceOpenThemesFolder()},
			"/settings/plugins":    {locales.PluginSettingsOpenFolder()},
			"/settings/about":      {locales.AboutOpenLogs()},
		} {
			show(s, tt, path)
			for _, label := range labels {
				if _, got := tt.Find(label); got == phone {
					t.Errorf("on a phone %v, %s shows %q %v", phone, path, label, got)
				}
			}
		}
	}
}

// TestPhoneSharesFiles names Share what shows a file on a computer: a
// phone's system shares it, having no file manager.
func TestPhoneSharesFiles(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		if got := showInFolderLabel() == locales.ShareMenu(); got != phone {
			t.Errorf("on a phone %v, showing a file is Share %v", phone, got)
		}
	}
}

func TestPhoneNoCastButton(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newCastShell(t, cast.Device{ID: "tv", Name: "Living Room TV", Model: "Chromecast", Host: "192.0.2.1", Port: 8009})
		s.svc.Player.FindCastDevices()
		for deadline := time.Now().Add(5 * time.Second); len(s.svc.Player.CastDevices()) == 0; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the device wasn't found")
			}
		}
		tt := tester(t, s)
		if _, got := tt.Find("Cast to a device"); got == phone {
			t.Errorf("on a phone %v, the cast button shows %v", phone, got)
		}
	}
}

// TestPhoneSettingsLeaveOut leaves out of a phone's settings what a phone
// has no use for: the zoom and the density, which the system and a finger
// set, the sidebar's pages, the downloads' folder no other app
// shows, and the keyboard in the lyrics sources' hint; the licenses fold
// into a row. A computer shows them all.
func TestPhoneSettingsLeaveOut(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	notice := noticeName(fontNotices()[0])
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := testerOf(t, s, 390, 12000)
		for _, c := range []struct{ section, text string }{
			{"appearance", locales.MenuZoomLabel()}, {"appearance", locales.AppearanceDensity()},
			{"appearance", s.lk.words(locales.SidebarGroup())},
			{"storage", s.kept.Status().Folder}, {"lyrics", locales.LyricsSourcesAbout()}, {"about", notice},
		} {
			show(s, tt, settingsPath(c.section, ""))
			if got := tt.HasText(c.text); got == phone {
				t.Errorf("on a phone %v, %s shows %q %v", phone, c.section, c.text, got)
			}
		}
		show(s, tt, settingsPath("accounts", ""))
		if tt.HasText(locales.AccountSettingsYouTubeImportTitle()) || tt.HasText(locales.AccountSettingsYouTubePasteTitle()) {
			t.Error("account settings exposed desktop login methods outside the dialog")
		}
		if phone {
			show(s, tt, settingsPath("about", ""))
			tapOn(t, s, tt, s.lk.words(locales.AboutShow()))
			if !tt.HasText(notice) {
				t.Errorf("the licenses' row shows no %q", notice)
			}
		}
	}
}

// TestStageSettingsOnlyOnLargeScreens keeps the full-screen lyrics' bouncing
// ball settings and search entries off desktop windows and phone-sized
// layouts, showing them only on large-screen devices. The lyrics page
// preview never publishes a ball: that belongs to the full-screen stage.
func TestStageSettingsOnlyOnLargeScreens(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T)
		w     int
		want  bool
	}{
		{"desktop", func(t *testing.T) {}, 1280, false},
		{"phone", func(t *testing.T) { asDevice(t, "android", 390, 844) }, 390, false},
		{"large screen", func(t *testing.T) { asLargeScreen(t) }, 1280, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.setup(t)
			s := newTestShell(t)
			tt := testerOf(t, s, c.w, 4000)
			show(s, tt, settingsPath("lyrics", ""))
			for _, text := range []string{locales.LyricStyleSettingsBall(), locales.LyricStyleSettingsBallMotion()} {
				if got := tt.HasText(text); got != c.want {
					t.Errorf("%s: Settings > Lyrics shows %q %v", c.name, text, got)
				}
			}
			tt.Advance(previewTick)
			tt.Frame()
			for _, q := range []string{"bouncing ball", "boomerang"} {
				show(s, tt, settingsPath("", q))
				found := !slices.Contains(tt.Texts(), locales.SettingsNoMatch(q))
				if found != c.want {
					t.Errorf("%s: searching settings for %q found %v, want %v", c.name, q, found, c.want)
				}
			}
		})
	}
}
