package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 80, (*shell).coverBackdropRows) }

// coverBackdropRows turn the cover's backdrop of the now playing page on
// and off, and set its veil, in Settings › Appearance › Colour and type.
func (s *shell) coverBackdropRows() {
	sig := ui.NewSignal(s.set.CoverBackdrop)
	s.plainRow(locales.CoverBackdropTitle(), locales.CoverBackdropDescription(), func() {
		el := s.pointerKeys(ui.Switch(sig, "").Label(locales.CoverBackdropTitle()))
		el.OnChange(func() {
			s.set.CoverBackdrop = sig.Peek()
			s.save()
		})
	}, "blur", "background", "apple music", "beat", "节拍", "流动")
	ui.Show(sig, func() {
		veil := ui.NewSignal(s.set.CoverBackdropVeil)
		s.rowLive(locales.CoverBackdropVeilTitle(),
			fmt.Sprintf("%d%% · %s", int(veil.Peek()*100+0.5), locales.CoverBackdropVeilDescription()),
			func() string {
				return fmt.Sprintf("%d%% · %s", int(veil.Get()*100+0.5), locales.CoverBackdropVeilDescription())
			}, func() {
				el := ui.StepSlider(veil, 0, 0.9, 0.05).Key("cover-backdrop-veil").Style(style.Width(200)).Label(locales.CoverBackdropVeilTitle())
				el.OnChange(func() {
					s.set.CoverBackdropVeil = veil.Peek()
					s.save()
				})
			}, "opacity", "transparency", "blur")
	})
	s.backdropRateRow()
}

// The stage and phone sheet also use this rate, even when the user turns
// off the desktop Now Playing backdrop.
func (s *shell) backdropRateRow() {
	s.row(locales.CoverBackdropRateTitle(), locales.CoverBackdropRateDescription(), func() {
		saved := func() string {
			if s.set.CoverBackdropFPS == 0 {
				return ""
			}
			return strconv.Itoa(s.set.CoverBackdropFPS)
		}
		text := ui.NewSignal(saved())
		commit := func() {
			value := strings.TrimSpace(text.Peek())
			fps := 0
			if value != "" {
				n, err := strconv.Atoi(value)
				if err != nil || n < 1 || n > settings.MaxBackdropFPS {
					text.Set(saved())
					s.pushNote(noticeOf(errors.New(locales.CoverBackdropRateRange())))
					return
				}
				fps = n
			}
			if fps != s.set.CoverBackdropFPS {
				s.set.CoverBackdropFPS = fps
				s.save()
			}
			text.Set(saved())
		}
		in := keyboard(ui.TextInput(text), fieldDigits)
		in.Placeholder(locales.CoverBackdropRateAuto()).OnSubmit(commit)
		in.Key("cover-backdrop-fps").Label(locales.CoverBackdropRateTitle()).Style(style.Width(176)).OnFocus(func(focused bool) {
			if !focused {
				commit()
			}
		})
	}, "fps", "refresh rate", "帧率", "刷新率")
}

func init() { addSettings("appearance", 45, (*shell).spectrumSettings) }

func (s *shell) spectrumSettings() {
	if onPhone {
		return
	}
	s.group(locales.NowPlayingVisualizer(), func() {
		sig := ui.NewSignal(s.set.ShowSpectrum)
		s.row(locales.NowPlayingVisualizerShow(), "", func() {
			el := s.pointerKeys(ui.Switch(sig, "").Label(locales.NowPlayingVisualizerShow()))
			el.OnChange(func() {
				s.set.ShowSpectrum = sig.Peek()
				s.save()
			})
		}, "spectrum", "visualizer", "频谱")
		ui.Show(sig, func() {
			s.helpRow(locales.NowPlayingVisualizerPosition(), locales.NowPlayingVisualizerWhere(), func() {
				positions := []settings.SpectrumPosition{settings.SpectrumCoverBottom, settings.SpectrumCoverTop, settings.SpectrumPlayerBar}
				labels := []string{locales.NowPlayingVisualizerBottom(), locales.NowPlayingVisualizerCoverTop(), locales.NowPlayingVisualizerPlayerBar()}
				chosen := labels[max(0, slices.Index(positions, s.set.SpectrumPosition))]
				s.settingsSelect(chosen, labels, locales.NowPlayingVisualizerPosition(), func(v string) {
					if i := slices.Index(labels, v); i >= 0 {
						s.set.SpectrumPosition = positions[i]
						s.save()
					}
				}).Style(style.Width(180))
			}, "spectrum", "visualizer", "频谱")
		})
	})
}
