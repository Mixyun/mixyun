package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("content", 20, (*shell).explicitContentSettings) }

// explicitRows are the rows of Settings › Playback › Explicit content,
// which register from their features' files.
const explicitRows = "playback › Explicit content"

// explicitContentSettings show the rows of explicit content: the version
// an album that comes explicit and clean shows, and whether explicit
// content shows at all.
func (s *shell) explicitContentSettings() {
	s.group(locales.CleanVersionsGroup(), func() { s.settingsOf(explicitRows) })
}

func init() { addSettings(explicitRows, 10, (*shell).cleanVersionsRow) }

// cleanVersionsRow chooses the version an album that comes explicit and
// clean shows and opens on (versions.go): the clean one, and no other,
// while explicit content is hidden (explicit.go).
func (s *shell) cleanVersionsRow() {
	description := locales.CleanVersionsDesc()
	on, fixed := s.set.PrefersClean(), s.set.HideExplicit
	row := s.helpRow
	if fixed {
		description = locales.CleanVersionsFixed()
		row = s.row
	}
	row(locales.CleanVersionsPrefer(), description, func() {
		el, _ := s.settingsBoolSwitch(on, locales.CleanVersionsPrefer(), func(v bool) {
			if fixed {
				return
			}
			s.set.CleanVersions = v
			s.save()
		})
		if fixed {
			el.Disabled(true)
		}
	})
}
