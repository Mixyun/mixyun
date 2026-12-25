package main

import (
	"testing"
	"unicode/utf8"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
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
	desc, found := tt.Find(locales.LanguageDescription())
	control, ok := tt.Find(locales.LanguageSystem())
	if !found || !ok || control.Y < desc.Y+desc.H || desc.W < 350 {
		t.Fatalf("expected the language selector under a full-width description: %v, %v", desc, control)
	}
}

// TestPhoneSettingsRows shows a phone's settings without what each does:
// the language's row keeps its select, and no description (#63). A wide
// window keeps them side by side.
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
	desc, ok := tt.Find(locales.LanguageDescription())
	if !ok {
		t.Fatalf("wide: no language desc: %q", tt.Texts())
	}
	sel, ok := tt.Find(locales.LanguageSystem())
	if !ok {
		t.Fatalf("wide: no language select: %q", tt.Texts())
	}
	if sel.Y >= desc.Y+desc.H || sel.X <= desc.X+desc.W {
		t.Errorf("a wide window's select at %v isn't beside the description at %v", sel, desc)
	}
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
