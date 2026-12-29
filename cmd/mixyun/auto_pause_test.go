package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

func TestAutoPauseSetting(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/settings/playback")
	for _, want := range []bool{false, true} {
		clickSwitch(t, s, tt, locales.PlaybackAutoPause())
		if s.svc.Preferences.Get().AutoPause != want {
			t.Fatalf("auto-pause did not change to %v", want)
		}
	}
}
