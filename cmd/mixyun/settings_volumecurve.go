package main

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(advancedOf("playback"), 10, (*shell).volumeSettings) }

// volumeSettings choose the volume's curve, in Settings › Playback ›
// Advanced › Volume (#383).
func (s *shell) volumeSettings() {
	s.group(locales.VolumeCurveGroup(), func() {
		s.helpRow(locales.VolumeCurveTitle(), volumeCurveDescription(), func() {
			curve := max(slices.Index(volume.Curves, s.set.VolumeCurve), 0)
			s.settingsSegmented(curve, locales.VolumeCurveTitle(), []string{locales.VolumeCurveNatural(), locales.VolumeCurveLinear()}, func(i int) {
				if i >= 0 && i < len(volume.Curves) {
					s.set.VolumeCurve = volume.Curves[i]
					s.save()
				}
			})
		}, "loudness", "decibel", "slider")
	})
}

// volumeCurveDescription tells what the curves do.
func volumeCurveDescription() string { return locales.VolumeCurveDescription() }
