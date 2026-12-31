package main

import (
	"testing"

	"github.com/mixyun/mixyun/locales"
)

func TestAutoPauseSetting(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/settings/playback")
	for _, want := range []bool{true, false} {
		clickSwitch(t, s, tt, locales.PlaybackAutoPause())
		if s.svc.Preferences.Get().AutoPause != want {
			t.Fatalf("auto-pause did not change to %v", want)
		}
	}
}
