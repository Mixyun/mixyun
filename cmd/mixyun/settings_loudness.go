package main

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(audioRows, 20, (*shell).loudnessRow) }

// loudnessRow turns loud tracks down to one level, in Settings › Audio
// › Sound.
func (s *shell) loudnessRow() {
	if s.phone.on {
		s.row(locales.LoudnessEven(), "", func() { s.settingsSwitch(&s.set.Loudness, locales.LoudnessEven(), s.save) }, locales.LoudnessEvenDesc())
		return
	}
	rev := ui.NewSignal(0)
	stop := s.a.Watch(func() {
		s.postUI(func() { rev.Set(rev.Peek() + 1) })
	})
	ui.OnCleanup(stop)
	desc := func() string {
		rev.Get()
		if s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect || s.set.SpotifyPlayback == settings.SpotifyPlaybackHere && spotifyPlaysHere {
			return locales.LoudnessEvenDescSpotify()
		}
		return locales.LoudnessEvenDesc()
	}
	initial := locales.LoudnessEvenDesc()
	if s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect || s.set.SpotifyPlayback == settings.SpotifyPlaybackHere && spotifyPlaysHere {
		initial = locales.LoudnessEvenDescSpotify()
	}
	s.liveSetting(locales.LoudnessEven(), initial, desc, false, s.helpHidden, func() {
		s.settingsSwitch(&s.set.Loudness, locales.LoudnessEven(), s.save)
	})
}

func init() { addSettings(audioRows, 30, (*shell).levellingRow) }

// levellingRow squeezes loud and quiet moments closer together, in
// Settings › Audio › Output.
func (s *shell) levellingRow() {
	s.helpRow(locales.LoudnessLevelling(), locales.LoudnessLevellingDesc(), func() {
		s.settingsSwitch(&s.set.Normalize, locales.LoudnessLevelling(), s.save)
	}, "normalize loudness")
}

func init() { addSettings(audioRows, 25, (*shell).replayGainRow) }

// replayGainRow plays the music on this computer by its files' ReplayGain
// tags, in Settings › Audio › Output (#23).
func (s *shell) replayGainRow() {
	modes := []settings.ReplayGain{settings.ReplayGainOff, settings.ReplayGainTrack, settings.ReplayGainAlbum}
	s.helpRow(locales.ReplayGain(), locales.ReplayGainDesc(), func() {
		chosen := max(slices.Index(modes, s.set.ReplayGain), 0)
		s.settingsSegmented(chosen, locales.ReplayGain(), []string{locales.ReplayGainOff(), locales.ReplayGainTrack(), locales.ReplayGainAlbum()}, func(i int) {
			if i >= 0 && i < len(modes) {
				s.set.ReplayGain = modes[i]
				s.save()
			}
		})
	}, "replaygain normalize volume album")
}
