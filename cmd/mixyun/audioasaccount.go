package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// audioAsAccountOffer offers, once, to play audio as the account, when the
// accounts tell that the YouTube Music account has Premium and the switch
// is off (#471): a dialog says what it brings and what it risks, and turns
// it on only when asked. It waits while another dialog asks something.
// Answered either way, or closed, it never shows again; the switch stays
// in Settings › Playback › Sound. Phones, which have no such switch (#887),
// never offer it.
func (s *shell) audioAsAccountOffer() {
	if onPhone || s.set.AudioAsAccount || s.set.AudioAsAccountOffered || s.offer != nil || s.asking != nil {
		return
	}
	if yt := s.accounts().YouTube; !yt.SignedIn || !yt.Premium {
		return
	}
	k := &s.lk
	answer := func(on bool) {
		s.set.AudioAsAccountOffered = true
		if on {
			s.set.AudioAsAccount = true
		}
		s.save()
	}
	open := ui.NewSignal(true)
	s.dialog(open, dialogOptions{key: "audio-as-account-offer", title: locales.AudioAccount2Title(), width: 480, alert: true,
		message: audioAsAccountOfferText()}, func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(audioAsAccountOfferText()).Style(style.FontSize(k.bodySize()))
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.AudioAccount2Change()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}, func() {
		// The offer comes unasked, and takes the focus from where it was:
		// not now has it, so that a Space pressed for the music or typed
		// in a search turns nothing on.
		s.dialogButton("audio-as-account-not-now", locales.AudioAccount2NotNow(), false).AutoFocus().OnClick(func() {
			open.Set(false)
			answer(false)
		})
		s.dialogButton("audio-as-account-on", locales.AudioAccount2TurnOn(), true).OnClick(func() {
			open.Set(false)
			answer(true)
		})
	})
	ui.Watch(open.Get, func(on, prev bool) {
		if !on && prev && !s.set.AudioAsAccountOffered {
			answer(false)
		}
	})
}

// audioAsAccountOfferText tells what playing audio as the account brings,
// and what it risks.
func audioAsAccountOfferText() string { return locales.AudioAccount2Offer() }
