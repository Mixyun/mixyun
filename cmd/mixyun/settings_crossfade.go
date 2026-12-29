package main

import (
	"slices"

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

func init() { addSettings(soundRows, 21, (*shell).automixRows) }

func (s *shell) automixRows() {
	on := s.settingsFlag("automix", s.set.Automix)
	s.row(locales.AutomixTitle(), locales.AutomixDescription(), func() {
		el := s.pointerKeys(ui.Switch(on, "").Label(locales.AutomixTitle()))
		el.OnChange(func() {
			s.set.Automix = on.Peek()
			s.save()
		})
	}, "automix bpm dj beat mix")
	ui.Show(on, func() {
		s.plainRow(locales.AutomixBars(), "", func() {
			bars := []int{4, 8, 16, 32}
			s.settingsSegmented(slices.Index(bars, s.set.MixBars), locales.AutomixBars(), []string{"4", "8", "16", "32"}, func(i int) {
				if i >= 0 && i < len(bars) {
					s.set.MixBars = bars[i]
					s.save()
				}
			})
		})
		s.row(locales.AutomixKeys(), locales.AutomixKeysDescription(), func() { s.settingsSwitch(&s.set.MatchKeys, locales.AutomixKeys(), s.save) })
	})
}
