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
	if v.codeOpen == nil {
		v.codeOpen = ui.NewSignal(false)
	}
	rc := s.a.Remote()
	code, ok := rc.Code()
	if !ok || !v.codeOpen.Peek() {
		return
	}
	k := &s.lk
	shown := code.Code[:3] + " " + code.Code[3:]
	message := locales.RemoteCodeMessage(code.Name, shown)
	s.dialog(v.codeOpen, dialogOptions{key: "remote-code", title: locales.RemoteCodeTitle(code.Name), width: 460, alert: true, message: message}, func() {
		ui.Text(locales.RemoteCodeAsks(code.Name)).Style(style.FontSize(k.bodySize()))
		ui.Text(shown).Style(style.FontSize(k.size(2.5)), style.FontWeight(style.Weight(k.titleWeight())), style.FontFeatures("tnum")).Selectable().
			Label(locales.RemoteCodeLabel(shown))
		ui.Text(locales.RemoteCodeExpires()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}, func() {
		s.dialogButton("remote-code-cancel", locales.ShortcutsCancel(), false).AutoFocus().OnClick(func() {
			v.codeOpen.Set(false)
		})
	})
	wasOpen := false
	ui.Watch(v.codeOpen.Get, func(on, prev bool) {
		if !on && wasOpen {
			rc.CancelCode()
		}
		wasOpen = on
	})
}

// syncRemoteCode mirrors the code this computer shows from the remote
// control's state, which arrives on the UI thread as it changes.
func (s *shell) syncRemoteCode() {
	v := &s.remote
	if v.codeOpen == nil {
		v.codeOpen = ui.NewSignal(false)
	}
	code, ok := s.a.Remote().Code()
	if !ok {
		if v.codeOpen.Peek() {
			v.codeOpen.Set(false)
		}
		v.codeOf = ""
		return
	}
	if v.codeOf != code.Code {
		if !v.codeOpen.Peek() {
			v.codeOpen.Set(true)
		}
		v.codeOf = code.Code
	}
}
