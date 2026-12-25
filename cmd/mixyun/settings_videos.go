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
		problem := s.videoProblem()
		if problem != "" {
			desc = problem
		}
		s.row(locales.VideosShow(), desc, func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.MusicVideos).Label(locales.VideosShow()).Disabled(problem != "").Changed() {
				s.save()
			}
		})
	})
}
