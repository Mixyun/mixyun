package main

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// welcomeGuide is the guide of the first launch: open while it shows, at
// step of welcomeSteps.
type welcomeGuide struct {
	open bool
	step int
}

// welcomeSteps are the steps of the guide of the first launch: each builds
// the settings' own groups, whose defaults hold until the user changes
// them, so that Next straight through is a working setup. The steps change
// at once, without sliding, for the desktop that asks for less motion too.
var welcomeSteps = []func(*shell){
	(*shell).languageSettings,
	// A computer that joins the others first takes their settings in,
	// which the steps after show.
	(*shell).welcomeSync,
	func(s *shell) {
		s.themeSettings()
		s.layoutSettings()
	},
	(*shell).sourceSettings,
	(*shell).accountSettings,
	func(s *shell) {
		s.group(locales.LyricsSettingsGroup(), func() { s.translateToRow() })
	},
	(*shell).startSettings,
	(*shell).agentSetup,
}

// welcomeSync is the guide's step of the sync between computers: what
// it's for, then Settings › Sync’s own group, which Next skips.
func (s *shell) welcomeSync() {
	// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.WelcomeSync()).Style(style.FontSize(s.lk.bodySize()), style.Padding(12, 0, 0, 0))
	s.syncSettings()
}

// welcomeFirstRun opens the guide of the first launch in a new install,
// which had no settings.json as MixMusic started, until the user finished
// or skipped it. Installs that had one never see it.
func (s *shell) welcomeFirstRun() {
	s.welcome.open = !onPhone && s.svc.Preferences.FirstRun() && !s.set.FirstRunDone
}

// openWelcome opens the guide of the first launch again, at its first step.
func (s *shell) openWelcome() { s.welcome = welcomeGuide{open: true} }

// welcomeDialog shows the guide of the first launch while it's open: a
// step, with Skip, Back and Next. Finishing it, Skip, Escape or a click
// outside it close it, keeping what the user chose, and save that it was
// done.
func (s *shell) welcomeDialog() {
	g := &s.welcome
	if !g.open {
		return
	}
	steps := welcomeSteps
	last := g.step == len(steps)-1
	// A key of each step's own starts its body at the top.
	key := "welcome-" + strconv.Itoa(g.step)
	s.dialog(&g.open, dialogOptions{key: key, title: locales.WelcomeTitle(), width: 640}, func() {
		// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.WelcomeStep(g.step+1, len(steps))).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted))
		// TODO(mygo 1.0): steps reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
		steps[g.step]()
	}, func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if !last && s.dialogButton("welcome-skip", locales.WelcomeSkip(), false).Clicked() {
			g.open = false
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if g.step > 0 && s.dialogButton("welcome-back", locales.WelcomeBack(), false).Clicked() {
			g.step--
		}
		next := locales.WelcomeNext()
		if last {
			next = locales.WelcomeDone()
		}
		// TODO(mygo 1.0): this handler changes g.open, g.step, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("welcome-next", next, true).AutoFocus().OnClick(func() {
			if last {
				g.open = false
			} else {
				g.step++
			}
		})
	})
	if !g.open {
		*g = welcomeGuide{}
		if !s.set.FirstRunDone {
			s.set.FirstRunDone = true
			s.save()
		}
	}
}

func init() { addSettings("general", 50, (*shell).welcomeSettings) }

// welcomeSettings open the guide of the first launch again, on a
// computer.
func (s *shell) welcomeSettings() {
	if onPhone {
		return
	}
	s.group(locales.WelcomeGuide(), func() {
		s.row(locales.WelcomeGuide(), locales.WelcomeGuideAbout(), func() {
			s.button("welcome-open", locales.WelcomeGuideOpen(), false).OnClick(func() {
				s.openWelcome()
			})
		}, "first run", "onboarding", "setup")
	})
}
