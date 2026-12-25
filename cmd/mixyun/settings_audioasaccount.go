package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 15, (*shell).audioAsAccountRow) }

// audioAsAccountTitle names the switch that asks for YouTube Music's audio
// as the user's account, for Premium's higher bitrate (#471).
func audioAsAccountTitle() string { return locales.AudioAsAccountTitle() }

// audioAsAccountDescription tells what the switch brings and what it
// risks, in Settings › Playback › Sound.
func audioAsAccountDescription() string { return locales.AudioAsAccountDesc() }

// audioAsAccountRow asks for the audio of YouTube Music's tracks as the
// user's account, in Settings › Playback › Sound, beside Quality. Phones
// have no such row: asking as the account takes yt-dlp, which they don't
// run (#887).
func (s *shell) audioAsAccountRow() {
	if onPhone {
		return
	}
	description := audioAsAccountDescription()
	if !s.accounts().YouTube.SignedIn {
		description = locales.AudioAsAccountSignIn()
	}
	s.row(audioAsAccountTitle(), description, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.AudioAsAccount).Label(audioAsAccountTitle()).Changed() {
			s.save()
		}
	}, "premium", "bitrate", "signed in", "youtube music")
}
