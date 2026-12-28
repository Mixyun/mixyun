package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("content", 50, (*shell).movingCoverSettings) }

// movingCoverSettings play the covers that move, in Settings › Content,
// beside the picture of music videos (movingcover.go).
func (s *shell) movingCoverSettings() {
	s.group(locales.MovingCoversGroup(), func() {
		s.helpRow(locales.MovingCoversShow(), locales.MovingCoversDesc(), func() {
			s.settingsSwitch(&s.set.MovingCovers, locales.MovingCoversShow(), s.save)
		}, "gif animated animation")
	})
}

// toggleMovingCovers turns the covers that move on or off.
func (s *shell) toggleMovingCovers() {
	s.set.MovingCovers = !s.set.MovingCovers
	s.save()
}
