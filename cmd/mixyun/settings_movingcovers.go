package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("content", 50, (*shell).movingCoverSettings) }

// movingCoverSettings play the covers that move, in Settings › Content,
// beside the picture of music videos (movingcover.go).
func (s *shell) movingCoverSettings() {
	s.group(locales.MovingCoversGroup(), func() {
		s.row(locales.MovingCoversShow(), locales.MovingCoversDesc(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.MovingCovers).Label(locales.MovingCoversShow()).Changed() {
				s.save()
			}
		}, "gif animated animation")
	})
}

// toggleMovingCovers turns the covers that move on or off.
func (s *shell) toggleMovingCovers() {
	s.set.MovingCovers = !s.set.MovingCovers
	s.save()
}
