package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("content", 40, (*shell).musicVideoSettings) }

// musicVideoSettings show the picture of music videos, in Settings ›
// Playback.
func (s *shell) musicVideoSettings() {
	s.group(locales.VideosGroup(), func() {
		desc := locales.VideosDesc()
		row := s.helpRow
		problem := s.videoProblem()
		if problem != "" {
			desc = problem
			row = s.row
		}
		row(locales.VideosShow(), desc, func() {
			sw := s.settingsSwitch(&s.set.MusicVideos, locales.VideosShow(), s.save)
			if problem != "" {
				sw.Disabled(true)
			}
		})
	})
}
