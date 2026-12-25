package main

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 80, (*shell).coverBackdropRows) }

// coverBackdropRows turn the cover's backdrop of the now playing page on
// and off, and set its veil, in Settings › Appearance › Colour and type.
func (s *shell) coverBackdropRows() {
	s.row(locales.CoverBackdropTitle(), locales.CoverBackdropDescription(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.CoverBackdrop).Label(locales.CoverBackdropTitle()).Changed() {
			s.save()
		}
	}, "blur", "background", "apple music")
	if !s.set.CoverBackdrop {
		return
	}
	veil := fmt.Sprintf("%d%% · %s", int(s.set.CoverBackdropVeil*100+0.5), locales.CoverBackdropVeilDescription())
	s.row(locales.CoverBackdropVeilTitle(), veil, func() {
		// TODO(mygo 1.0): ui.StepSlider takes a signal in 1.0, not a pointer: keep s.set.CoverBackdropVeil in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.StepSlider(&s.set.CoverBackdropVeil, 0, 0.9, 0.05).Key("cover-backdrop-veil").Style(style.Width(200)).Label(locales.CoverBackdropVeilTitle()).Changed() {
			s.save()
		}
	}, "opacity", "transparency", "blur")
}

func init() { addSettings("appearance", 45, (*shell).spectrumSettings) }

func (s *shell) spectrumSettings() {
	if onPhone {
		return
	}
	s.group(locales.NowPlayingVisualizer(), func() {
		s.row(locales.NowPlayingVisualizerShow(), "", func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.ShowSpectrum).Label(locales.NowPlayingVisualizerShow()).Changed() {
				s.save()
			}
		}, "spectrum", "visualizer", "频谱")
		if !s.set.ShowSpectrum {
			return
		}
		s.row(locales.NowPlayingVisualizerPosition(), locales.NowPlayingVisualizerWhere(), func() {
			positions := []settings.SpectrumPosition{settings.SpectrumCoverBottom, settings.SpectrumCoverTop, settings.SpectrumPlayerBar}
			labels := []string{locales.NowPlayingVisualizerBottom(), locales.NowPlayingVisualizerCoverTop(), locales.NowPlayingVisualizerPlayerBar()}
			chosen := labels[max(0, slices.Index(positions, s.set.SpectrumPosition))]
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.selectOf(&chosen, labels).Style(style.Width(180)).Label(locales.NowPlayingVisualizerPosition()).Changed() {
				if i := slices.Index(labels, chosen); i >= 0 {
					s.set.SpectrumPosition = positions[i]
					s.save()
				}
			}
		}, "spectrum", "visualizer", "频谱")
	})
}
