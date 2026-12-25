package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// remoteCodeDialog shows the code this computer shows while another pairs
// with it, with the other's name, until the pairing ends: Cancel, or
// Escape, refuses it.
func (s *shell) remoteCodeDialog() {
	v := &s.remote
	rc := s.a.Remote()
	code, ok := rc.Code()
	if !ok {
		v.codeOpen, v.codeOf = false, ""
		return
	}
	if v.codeOf != code.Code {
		v.codeOpen, v.codeOf = true, code.Code
	}
	if !v.codeOpen {
		return
	}
	k := &s.lk
	shown := code.Code[:3] + " " + code.Code[3:]
	message := locales.RemoteCodeMessage(code.Name, shown)
	s.dialog(&v.codeOpen, dialogOptions{key: "remote-code", title: locales.RemoteCodeTitle(code.Name), width: 460, alert: true, message: message}, func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RemoteCodeAsks(code.Name)).Style(style.FontSize(k.bodySize()))
		// TODO(mygo 1.0): .FontSize(k.size(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(shown).Style(style.FontSize(k.size(2.5)), style.FontWeight(style.Weight(k.titleWeight())), style.FontFeatures("tnum")).Selectable().
			Label(locales.RemoteCodeLabel(shown))
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RemoteCodeExpires()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}, func() {
		// TODO(mygo 1.0): this handler changes v.codeOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("remote-code-cancel", locales.ShortcutsCancel(), false).AutoFocus().OnClick(func() {
			v.codeOpen = false
		})
	})
	if !v.codeOpen {
		// Cancel, or Escape.
		rc.CancelCode()
	}
}
