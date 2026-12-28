package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSpotifyLosslessHint tells under Spotify tracks' setting how Spotify's
// lossless audio plays in each way they play, with the steps that turn it
// on, and the search of the settings finds it.
func TestSpotifyLosslessHint(t *testing.T) {
	s := newTestShell(t)
	s.settingsHelp().Set(true)
	tt := testerOf(t, s, 1280, 1800)
	for _, mode := range []settings.SpotifyPlayback{settings.SpotifyPlaybackHere, settings.SpotifyPlaybackConnect, settings.SpotifyPlaybackMatch} {
		st := s.svc.Preferences.Get()
		st.SpotifyPlayback = mode
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		show(s, tt, "/settings/content")
		hint := spotifyLossless(mode)
		if !tt.HasText(hint) {
			t.Errorf("%s: Settings › Playback doesn't tell %q: %q", mode, hint, tt.Texts())
		}
		if connect := strings.Contains(hint, "plays only with On Spotify Connect"); connect == (mode == settings.SpotifyPlaybackConnect) {
			t.Errorf("%s: the hint %q", mode, hint)
		}
		if !strings.Contains(hint, "Settings and privacy › Media quality › Lossless") || !strings.Contains(hint, "Change quality settings › Lossless") {
			t.Errorf("%s: the hint doesn't tell how to turn Lossless on: %q", mode, hint)
		}
		if !strings.Contains(hint, "Premium Platinum in the countries where Spotify sells Lite, Standard and Platinum plans") {
			t.Errorf("%s: the hint doesn't tell the plan lossless needs: %q", mode, hint)
		}
	}
	show(s, tt, "/settings?q=lossless")
	until(t, s, tt, "the search", func() bool { return tt.HasText(spotifyLossless(settings.SpotifyPlaybackMatch)) })
}

// Phones omit the desktop playback option. On desktop, a disabled
// option always explains why; an available one only needs optional help.
func TestPhoneSpotifyPlaybackChoices(t *testing.T) {
	defer func(phone, here bool) { onPhone, spotifyPlaysHere = phone, here }(onPhone, spotifyPlaysHere)
	for _, tc := range []struct {
		phone, available bool
		width            int
	}{
		{true, false, 392},
		{false, false, 1280},
		{false, true, 1280},
	} {
		onPhone, spotifyPlaysHere = tc.phone, tc.available
		s := newTestShell(t)
		tt := testerOf(t, s, tc.width, 1800)
		show(s, tt, "/settings/content")
		showsAll(t, tt, "Spotify choices", s.lk.words(locales.PlaybackOnConnect()), s.lk.words(locales.PlaybackFromYouTube()))
		choice := s.lk.words(locales.PlaybackFromSpotify())
		warning, help := locales.PlaybackSpotifyNoWebKit(), locales.PlaybackSpotifyHere()
		switch {
		case tc.phone:
			showsOnly(t, tt, "phone", nil, []string{choice, warning, help})
		case !tc.available:
			showsOnly(t, tt, "unavailable", []string{choice, warning}, []string{help})
		default:
			showsOnly(t, tt, "available", []string{choice}, []string{warning, help})
			click(t, s, tt, locales.SettingsShowHelp())
			showsOnly(t, tt, "expanded", []string{choice, help}, []string{warning})
		}
		tt.Close()
	}
}
