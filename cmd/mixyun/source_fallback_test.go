package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

func TestSourceFallbackSetting(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/settings/playback")
	if s.svc.Preferences.Get().AutoSourceFallback {
		t.Fatal("fallback on by default")
	}
	for _, want := range []bool{true, false} {
		clickSwitch(t, s, tt, locales.PlaybackAutoSource())
		if s.svc.Preferences.Get().AutoSourceFallback != want {
			t.Fatalf("expected fallback %v", want)
		}
	}
}
