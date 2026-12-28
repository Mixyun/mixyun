package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(skipRows, 20, (*shell).skipDislikedRow) }

// skipDislikedRow skips the songs the user dislikes, in Settings ›
// Playback › Sound, and tells where dislikes go.
func (s *shell) skipDislikedRow() {
	k := &s.lk
	s.helpRow(locales.DislikeSkip(), locales.DislikeSkipDesc(), func() {
		s.settingsSwitch(&s.set.SkipDisliked, locales.DislikeSkip(), s.save)
	})
	// Where dislikes go, and, once there are any, a link to them.
	note, see := dislikesNote(), len(s.svc.Collection.Disliked()) > 0
	if see {
		note = locales.DislikeNoteSee()
	}
	s.found("", note, func() {
		ui.RichText(func() {
			ui.Text(dislikesNote())
			if see {
				ui.Text(" ")
				s.linkOf(locales.DislikeSee(), "/library/disliked")
				ui.Text(locales.DislikeSeeEnd())
			}
		}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0), style.MaxWidth(720))
	})
}

// dislikesNote is what the note under Skip songs you dislike says of where
// dislikes go.
func dislikesNote() string { return locales.DislikeNote() }
