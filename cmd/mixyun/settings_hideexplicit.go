package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(explicitRows, 20, (*shell).hideExplicitRow) }

// hideExplicitDescription says what Hide explicit content does.
func hideExplicitDescription() string { return locales.ExplicitHideDesc() }

// hideExplicitRow hides explicit content, in Settings › Content ›
// Explicit content (explicit.go).
func (s *shell) hideExplicitRow() {
	s.helpRow(locales.ExplicitHideTitle(), hideExplicitDescription(), func() {
		s.settingsSwitch(&s.set.HideExplicit, locales.ExplicitHideTitle(), func() {
			s.save()
			// Prefer clean versions follows this setting too.
			s.refreshPageView()
		})
	}, "parental", "children", "kids", "family", "clean", "mature", "advisory")
}
