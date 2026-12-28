package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(audioRows, 40, (*shell).surroundRow) }

// surroundRow plays the 5.1 surround mix of the tracks that have one, in
// Settings › Audio › Output. Phones have no such row: the mix takes
// yt-dlp and a JavaScript runtime, which they don't run (#887).
func (s *shell) surroundRow() {
	if onPhone {
		return
	}
	s.helpRow(locales.SurroundTitle(), surroundDescription(), func() {
		s.settingsSwitch(&s.set.Surround, locales.SurroundTitle(), s.save)
	})
}

// surroundDescription tells what 5.1 surround does, in Settings › Audio.
func surroundDescription() string { return locales.SurroundDescription() }
