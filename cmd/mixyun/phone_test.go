package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

// asDevice stands in for a phone in tests ported from upstream.
func asDevice(t *testing.T, _ string, _, _ int) {
	t.Helper()
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
}

// asLargeScreen makes the test run on a large-screen mobile device, such as a
// tablet, an unfolded foldable or a TV: the only devices that offer the
// full-screen lyrics.
func asLargeScreen(t testing.TB) {
	t.Helper()
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
}

// TestOutputDeviceOnPhone shows no choice of output device on a phone,
// whose system routes its audio: no button beside the volume, though there
// are two devices, no row in Settings › Playback, and no row a search
// finds. It never asks for the devices.
func TestOutputDeviceOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := outputShell(t, func() []app.OutputDevice {
		return []app.OutputDevice{{ID: "hp", Name: "Headphones"}, {ID: "sp", Name: "Speakers", Default: true}}
	})
	tt := testerOf(t, s, 1280, 3200)
	outputFrames(s, tt)
	if _, ok := tt.Find("Output device: System default"); ok {
		t.Error("a device button on a phone")
	}
	show(s, tt, "/settings/playback")
	outputFrames(s, tt)
	if tt.HasText("Output device") || tt.HasText(outputDescription()) {
		t.Errorf("an output device row on a phone: %q", tt.Texts())
	}
	show(s, tt, settingsPath("", "output device"))
	if tt.HasText("Output device") {
		t.Errorf("a search finds an output device on a phone: %q", tt.Texts())
	}
	if s.loads[outputDevicesKey] != nil {
		t.Error("the window asked for the output devices on a phone")
	}
}

// TestFloatOnPhone shows the floating window's button beside the volume on
// a computer, and none on a phone, whose one window fills the screen, nor
// on Linux (floatsLyrics).
func TestFloatOnPhone(t *testing.T) {
	defer func(was, floats bool) { onPhone, floatsLyrics = was, floats }(onPhone, floatsLyrics)
	for _, c := range []struct{ phone, floats, shows bool }{{false, true, true}, {true, true, false}, {false, false, false}} {
		onPhone, floatsLyrics = c.phone, c.floats
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 820)
		show(s, tt, "/")
		if _, ok := tt.Find(locales.PlayerFloat()); ok != c.shows {
			t.Errorf("on a phone %v, floating lyrics %v: the floating window's button shows %v", c.phone, c.floats, ok)
		}
	}
}

func TestYTDLPOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := tester(t, s)
		s.loads["tools"] = &loaded[tools.Status]{done: true, value: tools.Status{}}
		show(s, tt, "/")
		if got := tt.HasText(locales.ToolSettingsInstall()); got {
			t.Errorf("on a phone %v, Home asks for yt-dlp %v", phone, got)
		}
		for _, c := range []struct{ page, text string }{
			{"storage", locales.ToolSettingsNotFound()}, {"audio", locales.SurroundTitle()}, {"playback", audioAsAccountTitle()},
		} {
			show(s, tt, "/settings/"+c.page)
			if got := tt.HasText(c.text); got == phone {
				t.Errorf("on a phone %v, Settings › %s shows %q %v", phone, c.page, c.text, got)
			}
		}
	}
}
