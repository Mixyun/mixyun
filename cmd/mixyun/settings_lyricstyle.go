package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

// lyricStyleChoices are the lyrics' styles, in the order of
// settings.LyricStyles, as Settings › Appearance offers them, named in the
// language shown: built on each call, as the language may change.
func lyricStyleChoices() []choice {
	out := make([]choice, len(lyricStyles))
	for i, st := range lyricStyles {
		out[i] = choice{title: st.title(), description: st.about()}
	}
	return out
}

func init() { addSettings("lyrics", 20, (*shell).lyricStyleSettings) }

// lyricFaceLabel names the face of the custom lyrics style, as the
// settings' select shows it.
func lyricFaceLabel(id string) string {
	switch id {
	case settings.LyricFaceQuicksand:
		return locales.LyricCustomFaceQuicksand()
	case settings.LyricFaceRoboto:
		return locales.LyricCustomFaceRoboto()
	case settings.LyricFaceArchivo:
		return locales.LyricCustomFaceArchivo()
	}
	return locales.LyricCustomFaceSelawik()
}

// lyricStyleSettings choose how the lyrics page looks: their style and the
// size of their text, with a preview of what the two make. When the style is
// the user's own, its controls sit above the preview. Large-screen devices
// also get the full-screen lyrics' own group, with the bouncing ball and
// the button that shows them.
func (s *shell) lyricStyleSettings() {
	s.group(locales.LyricStyleSettingsGroup(), func() {
		stylev := slices.Index(settings.LyricStyles, s.set.LyricsStyle)
		options := lyricStyleChoices()
		if s.lk.headings == headingsLight {
			// Tiles' own words are lowercase, as the layout choices'.
			for i, o := range options {
				o.title = s.lk.words(o.title)
				options[i] = o
			}
		}
		styleSig := ui.NewSignal(stylev)
		s.settingsChoicesWith(styleSig, "lyric-style", locales.LyricStyleSettingsGroup(), options, func(i int) {
			if i >= 0 && i < len(settings.LyricStyles) {
				s.set.LyricsStyle = settings.LyricStyles[i]
				s.save()
			}
		})
		custom := slices.Index(settings.LyricStyles, settings.LyricStyleCustom)
		ui.Show(func() bool { return styleSig.Get() == custom }, func() { s.lyricCustomSettings() })
		s.found(locales.LyricStyleSettingsPreview(), locales.LyricStyleSettingsPreviewDesc(), func() { s.lyricPreview() })
		pct := ui.NewSignal(math.Round(s.set.LyricsSize * 100))
		s.valueRow(locales.LyricStyleSettingsSize(),
			locales.LyricStyleSettingsSizePercent(int(s.set.LyricsSize*100+0.5)),
			func() string {
				return locales.LyricStyleSettingsSizePercent(int(pct.Get() + 0.5))
			}, func() {
				// The slider goes by whole percents: stepping from 0.6 to 1.8 by 0.1
				// reaches 1.8000000000000003, past its end, which it steps back from.
				el := ui.StepSlider(pct, settings.MinLyricsSize*100, settings.MaxLyricsSize*100, settings.LyricsSizeStep*100).Key("lyric-size").Style(style.Width(200)).Label(locales.LyricStyleSettingsSize())
				el.OnChange(func() {
					s.set.LyricsSize = pct.Peek() / 100
					s.save()
				})
			}, "font")
		s.helpRow(locales.LyricsInterludeComments(), locales.LyricsInterludeCommentsDescription(), func() {
			s.settingsSwitch(&s.set.LyricsInterludeComments, locales.LyricsInterludeComments(), s.save)
		}, "karaoke")
	})
	if !s.stageAvailable() {
		return
	}
	s.group(locales.LyricsFullScreen(), func() {
		ball := ui.NewSignal(s.set.LyricsBall)
		s.helpRow(locales.LyricStyleSettingsBall(), locales.LyricStyleSettingsBallDesc(), func() {
			el := s.pointerKeys(ui.Switch(ball, "").Label(locales.LyricStyleSettingsBallShow()))
			el.OnChange(func() {
				s.set.LyricsBall = ball.Peek()
				s.save()
			})
		}, "karaoke")
		ui.Show(ball, func() {
			// How the ball goes from a line to the next: one motion, or a
			// different one for each line.
			labels, chosen := make([]string, len(ballMotions)), ""
			for i, m := range ballMotions {
				labels[i] = m.name()
				if m.id == s.set.LyricsBallMotion {
					chosen = m.name()
				}
			}
			s.helpRow(locales.LyricStyleSettingsBallMotion(), ballMotionOf(s.set.LyricsBallMotion).about(), func() {
				s.settingsSelect(chosen, labels, locales.LyricStyleSettingsBallMotionLabel(), func(v string) {
					if i := slices.Index(labels, v); i >= 0 {
						s.set.LyricsBallMotion = ballMotions[i].id
						s.save()
					}
				}).Style(style.Width(200))
			}, "boomerang", "loop", "motion", "animation")
		})
		s.plainRow(locales.CmdViewLyricsStage(), locales.LyricStyleSettingsStageDesc(), func() {
			s.button("lyric-stage-show", locales.LyricStyleSettingsStageShow(), false).OnClick(func() {
				s.toggleStage()
			})
		})
	})
}

// lyricCustomSettings shape the custom lyrics style: its face, weight, line
// height, fade, blur, glow and cover corners. Each change is kept at once,
// and the preview below follows it.
func (s *shell) lyricCustomSettings() {
	c := &s.set.LyricsCustom
	s.helpRow(locales.LyricCustomTitle(), locales.LyricCustomDesc(), func() {
		s.settingsLink("lyric-custom-reset", locales.LyricCustomReset(), func() {
			s.set.LyricsCustom = settings.DefaultLyricCustom()
			s.save()
			s.refreshPageView()
		})
	}, "reset", "default", "custom")
	s.helpRow(locales.LyricCustomFace(), locales.LyricCustomFaceDesc(), func() {
		labels := make([]string, len(settings.LyricFaces))
		chosen := ""
		for i, face := range settings.LyricFaces {
			labels[i] = lyricFaceLabel(face)
			if face == c.Face {
				chosen = labels[i]
			}
		}
		s.settingsSelect(chosen, labels, locales.LyricCustomFace(), func(v string) {
			if i := slices.Index(labels, v); i >= 0 {
				c.Face = settings.LyricFaces[i]
				s.save()
			}
		}).Style(style.Width(200))
	}, "font", "typeface", "selawik", "quicksand", "roboto", "archivo")
	s.lyricCustomSlider("lyric-custom-weight", locales.LyricCustomWeight(), float64(c.Weight),
		settings.MinLyricWeight, settings.MaxLyricWeight, settings.LyricWeightStep,
		func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) },
		func(v float64) { c.Weight = int(math.Round(v)) }, "bold", "thick", "font")
	s.lyricCustomSlider("lyric-custom-leading", locales.LyricCustomLeading(), c.Leading,
		settings.MinLyricLeading, settings.MaxLyricLeading, 0.05,
		func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) },
		func(v float64) { c.Leading = v }, "line height", "spacing")
	s.lyricCustomSlider("lyric-custom-dim", locales.LyricCustomDim(), c.Dim,
		settings.MinLyricDim, settings.MaxLyricDim, 0.05,
		lyricPercent,
		func(v float64) { c.Dim = v }, "opacity", "neighbor", "dim")
	s.lyricCustomSlider("lyric-custom-fade", locales.LyricCustomFade(), c.Fade,
		settings.MinLyricFade, settings.MaxLyricFade, 0.01,
		lyricPercent,
		func(v float64) { c.Fade = v }, "fade", "distance")
	s.lyricCustomSlider("lyric-custom-floor", locales.LyricCustomFloor(), c.Floor,
		settings.MinLyricFloor, settings.MaxLyricFloor, 0.05,
		lyricPercent,
		func(v float64) { c.Floor = v }, "opacity", "floor", "farthest")
	s.lyricCustomSlider("lyric-custom-blur", locales.LyricCustomBlur(), c.Blur,
		settings.MinLyricBlur, settings.MaxLyricBlur, 0.5,
		func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
		func(v float64) { c.Blur = v }, "blur", "soft")
	s.lyricCustomSlider("lyric-custom-maxblur", locales.LyricCustomMaxBlur(), c.MaxBlur,
		settings.MinLyricMaxBlur, settings.MaxLyricMaxBlur, 1,
		func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) },
		func(v float64) { c.MaxBlur = v }, "blur", "most")
	s.lyricCustomSlider("lyric-custom-glow", locales.LyricCustomGlow(), c.Glow,
		settings.MinLyricGlow, settings.MaxLyricGlow, 1,
		func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) },
		func(v float64) { c.Glow = v }, "glow", "halo")
	s.lyricCustomSlider("lyric-custom-cover", locales.LyricCustomCover(), c.Cover,
		settings.MinLyricCover, settings.MaxLyricCover, 2,
		func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) },
		func(v float64) { c.Cover = v }, "cover", "corner", "radius")
	s.lyricCustomSlider("lyric-custom-scrim", locales.LyricCustomScrim(), c.Scrim,
		settings.MinLyricsScrim, settings.MaxLyricsScrim, 0.02,
		lyricPercent,
		func(v float64) { c.Scrim = v }, "scrim", "background", "dark")
}

// lyricCustomSlider is a row of a custom style setting, a slider that shows
// its value and keeps each change.
func (s *shell) lyricCustomSlider(key, title string, initial, lo, hi, step float64, format func(float64) string, set func(float64), words ...string) {
	sig := ui.NewSignal(initial)
	s.valueRow(title, format(initial), func() string { return format(sig.Get()) }, func() {
		el := ui.StepSlider(sig, lo, hi, step).Key(key).Style(style.Width(200)).Label(title)
		el.OnChange(func() {
			set(sig.Peek())
			s.save()
		})
	}, words...)
}

// lyricPercent is a fraction as a whole percentage, as 42%.
func lyricPercent(v float64) string { return fmt.Sprintf("%d%%", int(math.Round(v*100))) }
