package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 20, (*shell).crossfadeRow) }

// crossfadeRow overlaps the tracks, in Settings › Playback › Sound.
func (s *shell) crossfadeRow() {
	sig := ui.NewSignal(float64(s.set.Crossfade))
	desc := func() string {
		if seconds := int(sig.Get() + 0.5); seconds > 0 {
			return locales.CrossfadeOverlap(seconds)
		}
		return locales.CrossfadeOff()
	}
	initial := locales.CrossfadeOff()
	if s.set.Crossfade > 0 {
		initial = locales.CrossfadeOverlap(s.set.Crossfade)
	}
	s.valueRow(locales.CrossfadeTitle(), initial, desc, func() {
		el := ui.StepSlider(sig, 0, 12, 1).Key("crossfade").Style(style.Width(200)).Label(locales.CrossfadeTitle())
		el.OnChange(func() {
			s.set.Crossfade = int(sig.Peek() + 0.5)
			s.save()
		})
	}, "overlap follow each other gapless 首尾相接 重叠")
}
