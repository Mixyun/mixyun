package main

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(audioRows, 20, (*shell).loudnessRow) }

// loudnessRow turns loud tracks down to one level, in Settings › Audio
// › Sound.
func (s *shell) loudnessRow() {
	even := locales.LoudnessEvenDesc()
	if s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect || s.set.SpotifyPlayback == settings.SpotifyPlaybackHere && spotifyPlaysHere {
		even = locales.LoudnessEvenDescSpotify()
	}
	s.row(locales.LoudnessEven(), even, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.Loudness).Label(locales.LoudnessEven()).Changed() {
			s.save()
		}
	})
}

func init() { addSettings(audioRows, 30, (*shell).levellingRow) }

// levellingRow squeezes loud and quiet moments closer together, in
// Settings › Audio › Output.
func (s *shell) levellingRow() {
	s.row(locales.LoudnessLevelling(), locales.LoudnessLevellingDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.Normalize).Label(locales.LoudnessLevelling()).Changed() {
			s.save()
		}
	}, "normalize loudness")
}

func init() { addSettings(audioRows, 25, (*shell).replayGainRow) }

// replayGainRow plays the music on this computer by its files' ReplayGain
// tags, in Settings › Audio › Output (#23).
func (s *shell) replayGainRow() {
	modes := []settings.ReplayGain{settings.ReplayGainOff, settings.ReplayGainTrack, settings.ReplayGainAlbum}
	s.row(locales.ReplayGain(), locales.ReplayGainDesc(), func() {
		chosen := slices.Index(modes, s.set.ReplayGain)
		if s.segmented("replay-gain", locales.ReplayGain(), &chosen, locales.ReplayGainOff(), locales.ReplayGainTrack(), locales.ReplayGainAlbum()) {
			s.set.ReplayGain = modes[chosen]
			s.save()
		}
	}, "replaygain normalize volume album")
}
