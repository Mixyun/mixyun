package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// speedRows are the rows of Settings › Playback › Speed, one for each kind
// of track, which register from their features' files.
const speedRows = "playback › Speed"

func init() { addSettings("playback", 30, (*shell).speedSettings) }

// speedSettings sets the speed of what MixMusic plays itself, at its own
// pitch, by kind: songs, and podcasts' episodes.
func (s *shell) speedSettings() {
	s.group(locales.SpeedTitle(), func() {
		s.settingsOf(speedRows)
		// Spotify's players have no speed to set, and a live stream has
		// nothing ahead of its live edge to play faster.
		s.helpHint(locales.SpeedHint())
	})
}

func init() { addSettings(speedRows, 10, (*shell).songSpeedRow) }

// songSpeedRow sets the speed of songs.
func (s *shell) songSpeedRow() {
	s.speedRow("song-speed", locales.SpeedSongs(), locales.SpeedOfSongs(), &s.set.SongSpeed, "music")
}

// speedRow sets a speed, from settings.MinSpeed to settings.MaxSpeed by
// settings.SpeedStep, and offers the tracks' own while another is set. The
// search of the settings finds it by the words of a speed, at any, and by
// words, its own.
func (s *shell) speedRow(key, title, label string, v *float64, words string) {
	sig := ui.NewSignal(*v)
	desc := func() string {
		if speed := sig.Get(); speed != 1 {
			return locales.SpeedAt(speedLabel(speed))
		}
		return locales.SpeedOwn()
	}
	initial := locales.SpeedOwn()
	if *v != 1 {
		initial = locales.SpeedAt(speedLabel(*v))
	}
	s.valueRow(title, initial, desc, func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			// Left of the slider, which stays where it is as it comes.
			normal := s.settingsLink(key+"-normal", locales.SpeedNormal(), func() {
				*v = 1
				sig.Set(1)
				s.save()
			})
			normal.Hidden(func() bool { return sig.Get() == 1 })
			sl := ui.StepSlider(sig, settings.MinSpeed, settings.MaxSpeed, settings.SpeedStep).Key(key).Style(style.Width(200)).Label(label)
			sl.OnChange(func() {
				*v = settings.CleanSpeed(sig.Peek())
				sig.Set(*v)
				s.save()
			})
		})
	}, "faster slower tempo rate pitch", words)
}
