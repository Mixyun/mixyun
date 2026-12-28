package main

import (
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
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

// lyricStyleSettings choose how the full-screen lyrics look: their style, the
// size of their text and whether a ball hops over the words, with a preview
// of what the three make, and show them.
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
		s.settingsChoices("lyric-style", locales.LyricStyleSettingsGroup(), stylev, options, func(i int) {
			if i >= 0 && i < len(settings.LyricStyles) {
				s.set.LyricsStyle = settings.LyricStyles[i]
				s.save()
			}
		})
		previewDesc := locales.LyricStyleSettingsPreviewDesc()
		if onPhone {
			previewDesc = locales.LyricsFullScreen()
		}
		s.found(locales.LyricStyleSettingsPreview(), previewDesc, func() { s.lyricPreview() })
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
		if !onPhone {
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
		}
		s.plainRow(locales.LyricsFullScreen(), locales.LyricStyleSettingsStageDesc(), func() {
			s.button("lyric-stage-show", locales.LyricStyleSettingsStageShow(), false).OnClick(func() {
				s.toggleStage()
			})
		})
	})
}
