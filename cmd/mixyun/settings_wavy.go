package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 70, (*shell).wavyProgressRow) }

// wavyProgressRow draws the played part of the seek bar as a wave, in
// Settings › Appearance › Colour and type.
func (s *shell) wavyProgressRow() {
	s.plainRow(locales.WavyProgressTitle(), locales.WavyProgressDescription(), func() {
		s.settingsSwitch(&s.set.WavyProgress, locales.WavyProgressTitle(), s.save)
	}, "seek bar", "squiggly", "wave")
}
