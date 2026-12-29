package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func TestCrossfadeDescriptionFollowsSlider(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/playback")
	a, ok := tt.AccessByRole(ui.RoleSlider, locales.CrossfadeTitle())
	slider := a.Bounds
	if !ok {
		t.Fatal("missing crossfade slider")
	}
	for _, seconds := range []int{12, 0} {
		x := slider.X + 1
		want := locales.CrossfadeOff()
		if seconds > 0 {
			x = slider.X + slider.W - 1
			want = locales.CrossfadeOverlap(seconds)
		}
		tt.ClickAt(ui.Point{X: x, Y: slider.Y + slider.H/2})
		s.drain()
		tt.Frame()
		if got := s.svc.Preferences.Get().Crossfade; got != seconds || !tt.HasText(want) {
			t.Fatalf("saved %d, want %d and description %q", got, seconds, want)
		}
	}
}

func TestAutomixControls(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/playback")
	toggle := func(label string, checked bool) {
		t.Helper()
		sw, ok := tt.AccessByRole(ui.RoleSwitch, label)
		if !ok || sw.Checked != checked {
			t.Fatalf("expected %q checked=%t", label, checked)
		}
		tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
		s.drain()
		tt.Frame()
	}
	toggle(locales.AutomixTitle(), true)
	if s.svc.Preferences.Get().Automix {
		t.Fatal("turning off Automix did not persist")
	}
	toggle(locales.AutomixTitle(), false)
	toggle(locales.AutomixKeys(), false)
	if got := s.svc.Preferences.Get(); !got.Automix || !got.MatchKeys || got.MixBars != 8 || got.Crossfade != 0 {
		t.Fatal("mix settings did not persist independently")
	}
}
