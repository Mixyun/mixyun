package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("content", 30, (*shell).skipSettings) }

// skipRows are the rows of Settings › Content › Songs to skip, which
// register from their features' files.
const skipRows = "content › Songs to skip"

// skipSettings are the songs that play passes over.
func (s *shell) skipSettings() {
	s.group(locales.ContentSkipGroup(), func() { s.settingsOf(skipRows) })
}

func init() { addSettings(skipRows, 10, (*shell).skipAIRow) }

// skipAIRow skips the tracks YouTube labels as made with AI, in Settings ›
// Content › Songs to skip.
func (s *shell) skipAIRow() {
	s.helpRow(locales.SkipAITitle(), locales.SkipAIDesc(), func() {
		s.settingsSwitch(&s.set.SkipAI, locales.SkipAITitle(), s.save)
	})
}
