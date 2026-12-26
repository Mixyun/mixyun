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
