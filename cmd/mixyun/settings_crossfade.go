package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 20, (*shell).crossfadeRow) }

// crossfadeRow overlaps the tracks, in Settings › Playback › Sound.
func (s *shell) crossfadeRow() {
	desc := func() string {
		if s.set.Crossfade > 0 {
			return locales.CrossfadeOverlap(s.set.Crossfade)
		}
		return locales.CrossfadeOff()
	}
	initial := locales.CrossfadeOff()
	if s.set.Crossfade > 0 {
		initial = locales.CrossfadeOverlap(s.set.Crossfade)
	}
	s.rowLive(locales.CrossfadeTitle(), initial, desc, func() {
		sig := ui.NewSignal(float64(s.set.Crossfade))
		el := ui.StepSlider(sig, 0, 12, 1).Key("crossfade").Style(style.Width(200)).Label(locales.CrossfadeTitle())
		el.OnChange(func() {
			s.set.Crossfade = int(sig.Peek() + 0.5)
			s.save()
		})
	})
}
