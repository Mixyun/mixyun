package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestAddSettings keeps the parts of a place in their order, whatever the
// order they register in, and refuses two parts at one order, and a place
// in no section.
func TestAddSettings(t *testing.T) {
	var parts []settingsPart
	for _, order := range []int{30, 10, 20, 15} {
		parts = withPart(parts, "playback", order, func(*shell) {})
	}
	for i, want := range []int{10, 15, 20, 30} {
		if parts[i].order != want {
			t.Fatalf("the parts are at %v", parts)
		}
	}
	panics := func(name string, add func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s doesn't panic", name)
			}
		}()
		add()
	}
	panics("a part at a taken order", func() { withPart(parts, "playback", 20, nil) })
	panics("a part in no section", func() { addSettings("nowhere › Sound", 10, nil) })
	if _, ok := settingsParts["nowhere › Sound"]; ok {
		t.Error("a part in no section registered")
	}
	for place, parts := range settingsParts {
		for i := 1; i < len(parts); i++ {
			if parts[i-1].order >= parts[i].order {
				t.Errorf("the parts of %s are out of order", place)
			}
		}
	}
}

// TestSettingsOrder shows the groups and rows that register from their
// features' files in their sections, in order.
func TestSettingsOrder(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4400)
	for path, texts := range map[string][]string{
		"/settings/appearance": {"layout", "Layout", "theme", "Follow the computer", "mix options", "colour and type",
			"Colours from a file", "Follow the artwork", "Accent colour", "Zoom", "Text size", "Density", "Icons only in the sidebar"},
		"/settings/playback": {"sound", "Quality", "Crossfade", locales.PlaybackAutoplay(), "speed", "skip parts of videos"},
		"/settings/audio":    {"output", "Output device", "Even loudness", "Volume levelling", "Play 5.1 surround when a track has it", "equalizer"},
		"/settings/content": {"spotify tracks", "How Spotify tracks play", "explicit content", "songs to skip", "Skip songs made with AI",
			"Skip songs you dislike", "music videos"},
		"/settings/lyrics":  {"Translate lyrics to", "Lyrics sources", "lyrics style"},
		"/settings/storage": {"downloads", "offline cache", "music on this computer", "tools"},
	} {
		show(s, tt, path)
		var above float32
		for _, text := range texts {
			r, ok := tt.Find(text)
			if !ok {
				t.Errorf("%s doesn't show %q", path, text)
				continue
			}
			if r.Y <= above {
				t.Errorf("%s shows %q above what comes before it", path, text)
			}
			above = r.Y
		}
	}
}

// openAdvanced opens the fold of what few change at the foot of each
// section of the settings.
func openAdvanced(t *testing.T, s *shell) {
	t.Helper()
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.AdvancedSettings = true }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
}

// TestAdvancedFold folds what few change at a section's foot, opens it on
// a click, which the settings keep, and has the search find a folded row
// and open the fold for it.
func TestAdvancedFold(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	if !tt.HasText("Advanced") || tt.HasText("Volume curve") {
		t.Fatalf("the fold doesn't fold the volume curve: %q", tt.Texts())
	}
	click(t, s, tt, "Advanced")
	if !tt.HasText("Volume curve") || !s.svc.Preferences.Get().AdvancedSettings {
		t.Fatalf("opening the fold shows %q, keeps %v", tt.Texts(), s.svc.Preferences.Get().AdvancedSettings)
	}
	click(t, s, tt, "Advanced")
	if tt.HasText("Volume curve") || s.svc.Preferences.Get().AdvancedSettings {
		t.Fatal("closing the fold leaves it open")
	}

	show(s, tt, settingsPath("", "volume curve"))
	if !tt.HasText("Volume curve") {
		t.Fatalf("the search doesn't find the folded row: %q", tt.Texts())
	}
	click(t, s, tt, "Show volume in playback")
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/playback" || !tt.HasText("Volume curve") {
		t.Errorf("show in went to %q, showing %q", got, tt.Texts())
	}
}

// TestSettingsSections lists the sections at the page's left in a wide
// window, and in a selector in a narrow one.
func TestSettingsSections(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/settings")
	if _, ok := tt.AccessByRole(ui.RoleTab, "audio"); !ok {
		t.Fatalf("no section audio at the left: %q", tt.Texts())
	}
	click(t, s, tt, "audio")
	tt.Advance(time.Second)
	if got := s.router.Location(); got != "/settings/audio" || !tt.HasText("Output device") {
		t.Errorf("audio went to %q", got)
	}
	narrow := testerOf(t, s, 640, 1000)
	show(s, narrow, "/settings")
	if _, ok := narrow.AccessByRole(ui.RoleTab, "audio"); ok || !narrow.HasText("general") {
		t.Errorf("a narrow window shows %q", narrow.Texts())
	}
	click(t, s, narrow, "general")
	click(t, s, narrow, "audio")
	narrow.Advance(time.Second)
	if s.router.Path() != "/settings/audio" || !narrow.HasText("Output device") {
		t.Errorf("narrow selector opened %s", s.router.Path())
	}
}

// TestSettingsSectionsStill keeps the search box over the sections list,
// as wide, and the two where they are while the section scrolls.
func TestSettingsSectionsStill(t *testing.T) {
	s := newTestShell(t)
	s.panel = ""
	s.refreshChrome()
	tt := testerOf(t, s, 1280, 800)
	show(s, tt, "/settings/playback")
	places := func() (ui.Rect, ui.Rect) {
		t.Helper()
		box, ok := tt.AccessNamed(locales.SettingsSearchLabel())
		tab, found := tt.AccessByRole(ui.RoleTab, "general")
		if !ok || !found {
			t.Fatalf("no search box or section: %q", tt.Texts())
		}
		return box.Bounds, tab.Bounds
	}
	box, tab := places()
	// The box's field sits inside its outline, past the search icon.
	if box.X < tab.X || box.X+box.W > tab.X+tab.W+1 || box.Y > tab.Y {
		t.Errorf("the search box %+v isn't over the sections %+v", box, tab)
	}
	for range 6 {
		tt.Scroll(ui.Point{X: 900, Y: 500}, 0, 120)
		tt.Frame()
	}
	tt.Advance(time.Second)
	if s.pageY() == 0 {
		t.Fatal("the section didn't scroll")
	}
	if b, tb := places(); b != box || tb != tab {
		t.Errorf("scrolling moved the search box %+v to %+v, the sections %+v to %+v", box, b, tab, tb)
	}
}

func TestSettingsSectionScrollbar(t *testing.T) {
	app := newTestShell(t)
	app.panel = ""
	window := testerOf(t, app, 1280, 720)
	show(app, window, "/settings/playback")
	general, found := window.AccessByRole(ui.RoleTab, "general")
	if !found {
		t.Fatal("missing General tab")
	}
	tab := general.Bounds
	edge, middle := tab.X+tab.W-5, tab.Y+tab.H/2
	window.MoveTo(ui.Point{X: edge, Y: middle})
	window.Frame()
	window.ClickAt(ui.Point{X: edge, Y: middle})
	app.drain()
	window.Frame()
	if got := app.router.Path(); got != "/settings/general" {
		t.Errorf("clicking the General tab near the scrollbar went to %q", got)
	}
	window.Advance(time.Second)
	track := tab.X + tab.W + 10
	window.MoveTo(ui.Point{X: track, Y: middle})
	window.Frame()
	window.Press(ui.Point{X: track, Y: middle}, 0)
	window.MoveTo(ui.Point{X: track, Y: middle + 16})
	window.Frame()
	window.Release(ui.Point{X: track, Y: middle + 16})
	window.Frame()
	after, found := window.AccessByRole(ui.RoleTab, "general")
	if !found || after.Bounds.Y >= tab.Y || app.pageY() != 0 {
		t.Errorf("dragging the sidebar scrollbar moved General from %v to %v, page to %v", tab.Y, after.Bounds.Y, app.pageY())
	}
}
