package main

import (
	"cmp"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("general", 10, (*shell).languageSettings) }

// languageSettings choose the language MixMusic shows: System, which
// follows the computer's languages, or one of its catalogs' (locales/),
// each named in itself. MyGo keeps the choice.
func (s *shell) languageSettings() {
	c := ui.Current()
	s.group(locales.LanguageTitle(), func() {
		s.row(locales.LanguageTitle(), locales.LanguageDescription(), func() {
			tags := append([]string{""}, mygo.App.Languages()...)
			names := []string{locales.LanguageSystem()}
			for _, t := range tags[1:] {
				names = append(names, i18n.Autonym(t))
			}
			// shortcut: MyGo doesn't say whether a language was chosen, so one
			// chosen that the computer's languages would pick shows as System;
			// upgrade if MyGo tells the choice.
			chosen := names[0]
			system := cmp.Or(i18n.Match(mygo.App.PreferredLanguages(), tags[1:]), tags[1])
			if i := slices.Index(tags, c.Locale()); i > 0 && tags[i] != system {
				chosen = names[i]
			}
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.selectOf(&chosen, names).Style(style.Width(220)).Label(locales.LanguageTitle()).Changed() {
				if i := slices.Index(names, chosen); i >= 0 {
					mygo.App.SetLocale(tags[i])
				}
			}
		}, "language", "english", "chinese", "语言", "中文", "简体中文")
	})
}
