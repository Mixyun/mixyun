package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// welcomeGuide is the guide of the first launch: open while it shows, at
// step of welcomeSteps.
type welcomeGuide struct {
	open bool
	step int

	syncOpen, accountsOpen, lyricsOpen, agentOpen bool
}

// welcomeSteps are the steps of the guide of the first launch: each builds
// the settings' own groups, whose defaults hold until the user changes
// them, so that Next straight through is a working setup. The steps change
// at once, without sliding, for the desktop that asks for less motion too.
var welcomeSteps = []func(*shell){
	func(s *shell) {
		s.languageSettings()
		// Import settings before customizing this computer.
		s.welcomeOption("sync", locales.SettingsTabSync(), &s.welcome.syncOpen, s.welcomeSync)
	},
	func(s *shell) {
		s.button("welcome-plugins", locales.PluginSettingsGetPlugins(), true).OnClick(func() {
			open, _ := s.welcomeSignals()
			open.Set(false)
			s.navigate("/marketplace/plugins")
		})
		s.welcomeOption("accounts", locales.SettingsTabAccounts(), &s.welcome.accountsOpen, s.accountSettings)
	},
	func(s *shell) {
		s.themeSettings()
		s.layoutSettings()
	},
	func(s *shell) {
		s.startSettings()
		s.welcomeOption("lyrics", locales.LyricsSettingsGroup(), &s.welcome.lyricsOpen, func() { s.translateToRow() })
		s.welcomeOption("agent", locales.AgentSetupTitle(), &s.welcome.agentOpen, s.agentSetup)
	},
}

// Keep optional forms closed until requested. Back preserves open sections.
func (s *shell) welcomeOption(key, label string, open *bool, show func()) {
	f := &s.find
	if f.welcomeOptions == nil {
		f.welcomeOptions = map[string]*ui.Signal[bool]{}
	}
	sig := f.welcomeOptions[key]
	if sig == nil {
		sig = ui.NewSignal(*open)
		f.welcomeOptions[key] = sig
	} else if sig.Peek() != *open {
		sig.Set(*open)
	}
	k := &s.lk
	b := s.buttonBase().Key("welcome-"+key).Label(label).Expanded(func() bool { return sig.Get() }).
		Style(style.Gap(8), style.Height(40), style.AlignSelf(style.Start), style.Cursor(style.CursorPointer)).
		Group()
	b.OnClick(func() {
		*open = !*open
		sig.Set(*open)
	})
	b.Children(func() {
		ui.Icon(func() *ui.SVG {
			if sig.Get() {
				return icon("chevronDown")
			}
			return icon("chevronRight")
		}).Style(style.FontSize(16), style.TextColor(k.text), style.GroupHover(style.TextColor(k.accent)))
		ui.Text(label).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.GroupHover(style.TextColor(k.accent)))
	})
	ui.Show(sig.Get, show)
}

// resetWelcomeOptions closes the guide's optional forms on a fresh opening.
func (s *shell) resetWelcomeOptions() {
	for _, sig := range s.find.welcomeOptions {
		sig.Set(false)
	}
}

// welcomeSignals are the guide's open and step signals, made from the
// shell's guide the first time.
func (s *shell) welcomeSignals() (*ui.Signal[bool], *ui.Signal[int]) {
	f := &s.find
	if f.welcomeOpen == nil {
		f.welcomeOpen = ui.NewSignal(s.welcome.open)
		f.welcomeStep = ui.NewSignal(s.welcome.step)
	}
	return f.welcomeOpen, f.welcomeStep
}

// welcomeSync is the guide's step of the sync between computers: what
// it's for, then Settings › Sync’s own group, which Next skips.
func (s *shell) welcomeSync() {
	ui.Text(locales.WelcomeSync()).Style(style.FontSize(s.lk.bodySize()), style.Padding(12, 0, 0, 0))
	s.syncSettings()
}

// welcomeFirstRun opens the guide of the first launch in a new install,
// which had no settings.json as MixMusic started, until the user finished
// or skipped it. Installs that had one never see it.
func (s *shell) welcomeFirstRun() {
	s.welcome.open = !onPhone && s.svc.Preferences.FirstRun() && !s.set.FirstRunDone
	if sig := s.find.welcomeOpen; sig != nil {
		sig.Set(s.welcome.open)
	}
}

// openWelcome opens the guide of the first launch again, at its first step.
func (s *shell) openWelcome() {
	s.welcome = welcomeGuide{open: true}
	s.resetWelcomeOptions()
	open, step := s.welcomeSignals()
	step.Set(0)
	open.Set(true)
}

// welcomeDialog shows the guide of the first launch while it's open: a
// step, with Skip, Back and Next. Finishing it, Skip, Escape or a click
// outside it close it, keeping what the user chose, and save that it was
// done.
func (s *shell) welcomeDialog() {
	open, step := s.welcomeSignals()
	steps := welcomeSteps
	ui.Watch(step.Get, func(v, _ int) { s.welcome.step = v })
	ui.Watch(open.Get, func(on, prev bool) {
		s.welcome.open = on
		if on || !prev {
			return
		}
		// Closed: the next opening starts at the first step.
		s.welcome = welcomeGuide{}
		s.resetWelcomeOptions()
		if step.Peek() != 0 {
			step.Set(0)
		}
		if !s.set.FirstRunDone {
			s.set.FirstRunDone = true
			s.save()
		}
	})
	s.dialog(open, dialogOptions{key: "welcome", title: locales.WelcomeTitle(), width: 640}, func() {
		ui.DynamicOn(step.Get, func(i int) {
			ui.Column().Key("welcome-step-" + count(i)).Children(func() {
				ui.Text(locales.WelcomeStep(i+1, len(steps))).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted))
				if i >= 0 && i < len(steps) {
					steps[i](s)
				}
			})
		})
	}, func() {
		last := func() bool { return step.Get() == len(steps)-1 }
		skip := s.dialogButton("welcome-skip", locales.WelcomeSkip(), false)
		skip.Hidden(last)
		skip.OnClick(func() { open.Set(false) })
		back := s.dialogButton("welcome-back", locales.WelcomeBack(), false)
		back.Hidden(func() bool { return step.Get() == 0 })
		back.OnClick(func() {
			if cur := step.Peek(); cur > 0 {
				step.Set(cur - 1)
			}
		})
		next := s.dialogButton("welcome-next", "", true).AutoFocus()
		next.Label(func() string {
			if last() {
				return locales.WelcomeDone()
			}
			return locales.WelcomeNext()
		})
		next.Children(func() {
			ui.Text(func() string {
				if last() {
					return locales.WelcomeDone()
				}
				return locales.WelcomeNext()
			}).Style(style.FontSize(s.lk.bodySize()), style.TextColor(s.lk.text), style.SingleLine(true))
		})
		next.OnClick(func() {
			if last() {
				open.Set(false)
				return
			}
			step.Set(step.Peek() + 1)
		})
	})
}

func init() { addSettings("general", 50, (*shell).welcomeSettings) }

// welcomeSettings open the guide of the first launch again, on a
// computer.
func (s *shell) welcomeSettings() {
	if onPhone {
		return
	}
	s.group(locales.WelcomeGuide(), func() {
		s.plainRow(locales.WelcomeGuide(), locales.WelcomeGuideAbout(), func() {
			s.button("welcome-open", locales.WelcomeGuideOpen(), false).OnClick(func() {
				s.openWelcome()
			})
		}, "first run", "onboarding", "setup")
	})
}
