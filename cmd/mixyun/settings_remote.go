package main

// Settings › Desktop › Remote control (#353): whether the other computers
// with MixMusic on the network may find this one, pair with it and
// control it, and the computers paired, each with Remove.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("desktop", 15, (*shell).remoteSettings) }

// remoteRevision wakes the remote control group as its state changes.
func (s *shell) remoteRevision() *ui.Signal[int] {
	f := &s.find
	if f.remoteRev == nil {
		f.remoteRev = ui.NewSignal(0)
	}
	return f.remoteRev
}

func (s *shell) remoteChanged() {
	if rev := s.find.remoteRev; rev != nil {
		rev.Set(rev.Peek() + 1)
	}
}

// remoteSettings turn remote control on and off, and list the computers
// paired, with Remove.
func (s *shell) remoteSettings() {
	rc := s.a.Remote()
	rev := s.remoteRevision()
	stop := s.a.OnRemote(func(string) {
		s.update(func() { rev.Set(rev.Peek() + 1) })
	})
	ui.OnCleanup(stop)
	fw := s.a.Firewall()
	if fw != nil {
		s.firewall.kick = func() { s.readFirewall(fw) }
		fwrev := s.firewall.revision()
		ui.Watch(fwrev.Get, func(v, prev int) {
			if v == prev {
				return
			}
			rev.Set(rev.Peek() + 1)
		})
	}
	s.group(locales.RemoteTitle(), func() {
		ui.DynamicOn(rev.Get, func(_ int) {
			on := rc.On()
			turning := s.remote.turning != nil
			if s.remote.turning != nil {
				on = *s.remote.turning
			}
			s.row(locales.RemoteSwitch(), locales.RemoteAbout(rc.Name()), func() {
				sig := ui.NewSignal(on)
				sw := s.pointerKeys(ui.Switch(sig, "").Label(locales.RemoteSwitch()))
				if turning {
					sw.Disabled(true)
				}
				sw.OnChange(func() {
					s.setRemote(sig.Peek())
				})
			}, "remote control another computer laptop desktop network pair")
			if fw != nil && on {
				s.readFirewall(fw)
				if s.firewallKeepsOut() {
					s.hint(locales.RemoteFirewallHint())
				}
			}
			paired := rc.Paired()
			if len(paired) == 0 {
				s.hint(locales.RemoteNoPaired())
				return
			}
			for _, p := range paired {
				p := p
				s.row(p.Name, pairedAbout(p), func() {
					s.button("remote-remove-"+p.ID, locales.RemoteRemove(), false).Label(locales.RemoteRemoveLabel(p.Name)).OnClick(func() {
						s.forgetPaired(p)
					})
				}, "paired computer remove forget")
			}
		})
	})
}

// pairedAbout tells what a computer paired does to this one, and this one
// to it.
func pairedAbout(p app.PairedComputer) string {
	var about string
	switch {
	case p.ControlsThis && p.Controlled:
		about = locales.RemoteBothWays()
	case p.ControlsThis:
		about = locales.RemoteCanControl()
	case p.Controlled:
		about = locales.RemoteControlled()
	}
	if !p.Paired.IsZero() {
		about = locales.RemotePaired(about, p.Paired.Local().Format("2 January 2006"))
	}
	return about
}

// setRemote turns remote control on or off beside the main thread: the key
// may be made, and the system asked to keep it, the first time.
func (s *shell) setRemote(on bool) {
	s.remote.turning = &on
	s.remoteChanged()
	go func() {
		err := s.a.Remote().SetOn(on)
		s.update(func() {
			s.remote.turning = nil
			// Listening, MixMusic may have been let in or kept out, by
			// Windows Firewall's question: it's read again.
			s.firewall.reread()
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
			s.remoteChanged()
		})
	}()
}

// forgetPaired removes a computer paired: it may no longer control this
// one, and this one no longer controls it.
func (s *shell) forgetPaired(p app.PairedComputer) {
	go func() {
		err := s.a.Remote().Forget(p.ID)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.RemoteRemoved(p.Name)))
			s.remoteChanged()
		})
	}()
}
