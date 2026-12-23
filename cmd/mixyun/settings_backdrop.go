package main

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 80, (*shell).coverBackdropRows) }

// coverBackdropRows turn the cover's backdrop of the now playing page on
// and off, and set its veil, in Settings › Appearance › Colour and type.
func (s *shell) coverBackdropRows(c *ui.Context) {
	s.row(c, locales.CoverBackdropTitle(), locales.CoverBackdropDescription(), func() {
		if s.switchOf(c.Key("cover-backdrop"), &s.set.CoverBackdrop).Label(locales.CoverBackdropTitle()).Changed() {
			s.save()
		}
	}, "blur", "background", "apple music")
	if !s.set.CoverBackdrop {
		return
	}
	veil := fmt.Sprintf("%d%% · %s", int(s.set.CoverBackdropVeil*100+0.5), locales.CoverBackdropVeilDescription())
	s.row(c, locales.CoverBackdropVeilTitle(), veil, func() {
		if ui.StepSlider(c.Key("cover-backdrop-veil"), &s.set.CoverBackdropVeil, 0, 0.9, 0.05).Width(200).Label(locales.CoverBackdropVeilTitle()).Changed() {
			s.save()
		}
	}, "opacity", "transparency", "blur")
}

func init() { addSettings("appearance", 45, (*shell).spectrumSettings) }

func (s *shell) spectrumSettings(c *ui.Context) {
	if onPhone {
		return
	}
	s.group(c, locales.NowPlayingVisualizer(), func() {
		s.row(c, locales.NowPlayingVisualizerShow(), "", func() {
			if s.switchOf(c.Key("show-spectrum"), &s.set.ShowSpectrum).Label(locales.NowPlayingVisualizerShow()).Changed() {
				s.save()
			}
		}, "spectrum", "visualizer", "频谱")
		if !s.set.ShowSpectrum {
			return
		}
		s.row(c, locales.NowPlayingVisualizerPosition(), locales.NowPlayingVisualizerWhere(), func() {
			positions := []settings.SpectrumPosition{settings.SpectrumCoverBottom, settings.SpectrumCoverTop, settings.SpectrumPlayerBar}
			labels := []string{locales.NowPlayingVisualizerBottom(), locales.NowPlayingVisualizerCoverTop(), locales.NowPlayingVisualizerPlayerBar()}
			chosen := labels[max(0, slices.Index(positions, s.set.SpectrumPosition))]
			if s.selectOf(c.Key("spectrum-position"), &chosen, labels).Width(180).Label(locales.NowPlayingVisualizerPosition()).Changed() {
				if i := slices.Index(labels, chosen); i >= 0 {
					s.set.SpectrumPosition = positions[i]
					s.save()
				}
			}
		}, "spectrum", "visualizer", "频谱")
	})
}
