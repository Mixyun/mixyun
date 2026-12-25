package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 20, (*shell).crossfadeRow) }

// crossfadeRow overlaps the tracks, in Settings › Playback › Sound.
func (s *shell) crossfadeRow() {
	desc := locales.CrossfadeOff()
	if s.set.Crossfade > 0 {
		desc = locales.CrossfadeOverlap(s.set.Crossfade)
	}
	s.row(locales.CrossfadeTitle(), desc, func() {
		v := float64(s.set.Crossfade)
		// TODO(mygo 1.0): ui.StepSlider takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.StepSlider(&v, 0, 12, 1).Key("crossfade").Style(style.Width(200)).Label(locales.CrossfadeTitle()).Changed() {
			s.set.Crossfade = int(v + 0.5)
			s.save()
		}
	})
}
