package main

// The global shortcuts of Settings › Shortcuts: keys that run a few
// commands whichever window is in front (#80).

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// globalRecording starts recording, before a command's ID, while the user
// records the keys of the command's global shortcut: the window's
// shortcuts wait meanwhile, as while the user records one of theirs.
const globalRecording = "global:"

// globalHint is the first line of the group of global shortcuts on goos.
func globalHint(goos string) string {
	switch goos {
	case "linux":
		return locales.GlobalKeysHintLinux()
	case "darwin":
		return locales.GlobalKeysHintMac()
	}
	return locales.GlobalKeysHint()
}

// globalCommandTitle names a command that global shortcuts run, as the
// settings and the command palette call it.
func globalCommandTitle(gc app.GlobalCommand) string {
	switch gc.ID {
	case "player.toggle":
		return locales.CmdPlayerToggle()
	case "player.next":
		return locales.CmdPlayerNext()
	case "player.previous":
		return locales.CmdPlayerPrevious()
	case "player.volumeUp":
		return locales.CmdPlayerVolumeUp()
	case "player.volumeDown":
		return locales.CmdPlayerVolumeDown()
	case "player.mute":
		return locales.CmdPlayerMute()
	case "player.like":
		return locales.CmdPlayerLike()
	case "player.dislike":
		return locales.CmdPlayerDislike()
	case "app.show":
		return locales.GlobalKeysShowApp()
	}
	return gc.Title
}

// globalShortcutSettings list the commands that global shortcuts run, and
// their keys, which the user records as the window's shortcuts. A phone
// gives an app none (#885), so it lists none.
func (s *shell) globalShortcutSettings() {
	if onPhone {
		return
	}
	s.group(locales.GlobalKeysGroup(), func() {
		s.helpHint(globalHint(runtime.GOOS))
		for _, gc := range app.GlobalCommands {
			s.globalShortcutRow(gc)
		}
	})
}

// globalShortcutRow is a command's global shortcut: its keys, and why
// they didn't register, with try again.
func (s *shell) globalShortcutRow(gc app.GlobalCommand) {
	k := &s.lk
	rec := s.settingsRecording()
	rev := s.shortcutsRevision()
	title := globalCommandTitle(gc)
	keys := s.set.GlobalShortcuts[gc.ID]
	var words []string
	if keys != "" {
		words = []string{"global", shortcutWords(keys)}
	} else {
		words = []string{"global"}
	}
	row := s.settingRow(func(text ui.Element) {
		text.Children(func() {
			ui.Text(title).Style(style.FontSize(k.bodySize()))
			ui.Show(func() bool { return rec.Get() == globalRecording+gc.ID }, func() {
				// Keys in use elsewhere never reach the window.
				ui.Text(locales.GlobalKeysInUse()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			ui.Show(func() bool {
				if rec.Get() == globalRecording+gc.ID {
					return false
				}
				rev.Get()
				cur := s.set.GlobalShortcuts[gc.ID]
				return cur != "" && s.svc.Preferences.GlobalShortcutProblem(gc.ID) != ""
			}, func() {
				ui.Row().Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
					ui.Text(func() string {
						rev.Get()
						return s.svc.Preferences.GlobalShortcutProblem(gc.ID)
					}).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.MinWidth(0))
					s.settingsLink("global-retry-"+gc.ID, locales.EpisodeTryAgain(), func() {
						s.svc.Preferences.RetryGlobalShortcuts()
						s.shortcutsChanged()
					})
				})
			})
		})
	}, func() {
		state := func() (label, action string, ink style.Color) {
			rev.Get()
			cur := s.set.GlobalShortcuts[gc.ID]
			label, ink, action = shortcutLabel(cur), k.muted, locales.ShortcutsChange()
			switch {
			case rec.Get() == globalRecording+gc.ID:
				label, ink, action = locales.GlobalKeysRecording(), k.accent, locales.ShortcutsCancel()
			case label == "":
				label, action = locales.ShortcutsNone(), locales.ShortcutsSet()
			}
			return
		}
		ui.Text(func() string {
			label, _, _ := state()
			return label
		}).Style(style.FontSize(k.smallSize()), style.Dynamic(func() style.Attr {
			_, _, ink := state()
			return style.TextColor(ink)
		}), style.MinWidth(120), style.TextAlign(style.End), style.AlignSelf(style.Center))
		b := s.button("global-edit-"+gc.ID, "", false).Label(func() string {
			_, action, _ := state()
			return locales.GlobalKeysEditLabel(action, title)
		})
		b.Children(func() {
			ui.Text(func() string {
				_, action, _ := state()
				return k.sentence(action)
			}).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.SingleLine(true))
		})
		b.OnClick(func() {
			c := ui.Current()
			if rec.Peek() == globalRecording+gc.ID {
				s.setSettingsRecording("")
				s.recordingFocused = false
				return
			}
			s.setSettingsRecording(globalRecording + gc.ID)
			s.recordingFocused = false
			c.Announce(locales.GlobalKeysAnnounce(title))
		})
		b.OnKey(func(ev ui.KeyEvent) bool {
			if rec.Peek() != globalRecording+gc.ID {
				return false
			}
			return s.recordGlobalKey(gc, ev)
		})
		b.OnFocus(func(focused bool) {
			if focused {
				return
			}
			if rec.Peek() == globalRecording+gc.ID {
				s.setSettingsRecording("")
				s.recordingFocused = false
			}
		})
		remove := s.button("global-remove-"+gc.ID, locales.ComputerSettingsRemove(), false).Label(locales.GlobalKeysRemoveLabel(title))
		remove.Hidden(func() bool {
			rev.Get()
			cur := s.set.GlobalShortcuts[gc.ID]
			return cur == "" || rec.Get() == globalRecording+gc.ID
		})
		remove.OnClick(func() {
			s.setGlobalShortcut(gc, "")
		})
	})
	if pg := s.find.building; pg != nil && pg.inside == 0 {
		s.find.pending = nil
		pg.registerItemFull(row, title, "", strings.Join(words, " "), nil, func() string {
			cur := s.set.GlobalShortcuts[gc.ID]
			return shortcutWords(cur) + " " + s.svc.Preferences.GlobalShortcutProblem(gc.ID)
		})
	}
}

// recordGlobalKey takes a key pressed as the user records the keys of a
// command's global shortcut; Tab goes on, as the focus leaves.
func (s *shell) recordGlobalKey(gc app.GlobalCommand, ev ui.KeyEvent) bool {
	if ev.Key == ui.KeyTab {
		return false
	}
	switch {
	case ev.Repeat:
	case ev.Key == ui.KeyEscape:
		s.setSettingsRecording("")
	case ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete:
		s.setGlobalShortcut(gc, "")
	default:
		// A modifier alone waits for its key.
		if keys := shortcutName(ev.Mods, ev.Key); keys != "" {
			s.takeGlobalKeys(gc, keys)
		}
	}
	return true
}

// takeGlobalKeys gives a command the keys pressed as its global shortcut,
// unless they can't be one: a toast tells why, and the recording goes on.
func (s *shell) takeGlobalKeys(gc app.GlobalCommand, keys string) {
	if problem := app.GlobalKeysProblem(keys, runtime.GOOS); problem != "" {
		s.pushNote(player.Notice{Message: problem, Error: true})
		return
	}
	s.setGlobalShortcut(gc, keys)
}

// setGlobalShortcut gives a command the keys of a global shortcut, "" for
// none. Another command that had them gives them up, a command of the
// window too: the global shortcut takes them in MixMusic's window as well.
func (s *shell) setGlobalShortcut(gc app.GlobalCommand, keys string) {
	s.setSettingsRecording("")
	if s.set.GlobalShortcuts == nil {
		s.set.GlobalShortcuts = map[string]string{}
	}
	if keys == "" {
		delete(s.set.GlobalShortcuts, gc.ID)
		s.shortcutsChanged()
		s.save()
		return
	}
	s.giveUpGlobal(gc.ID, keys)
	if s.set.Shortcuts == nil {
		s.set.Shortcuts = map[string]string{}
	}
	for _, other := range s.commands() {
		if other.id != gc.ID && sameShortcut(s.shortcutOf(other), keys) {
			s.set.Shortcuts[other.id] = ""
			s.pushNote(notice(locales.ShortcutsDisplaced(other.title)))
		}
	}
	s.set.GlobalShortcuts[gc.ID] = keys
	s.shortcutsChanged()
	s.save()
	// The system may refuse them: the row says so too.
	if problem := s.svc.Preferences.GlobalShortcutProblem(gc.ID); problem != "" {
		s.pushNote(player.Notice{Message: problem, Error: true})
	}
}

// giveUpGlobal takes keys, which the command id gets, from the global
// shortcut of any other command.
func (s *shell) giveUpGlobal(id, keys string) {
	for _, gc := range app.GlobalCommands {
		if gc.ID != id && sameShortcut(s.set.GlobalShortcuts[gc.ID], keys) {
			delete(s.set.GlobalShortcuts, gc.ID)
			s.pushNote(notice(locales.GlobalKeysNoGlobal(globalCommandTitle(gc))))
		}
	}
}

// globalPress takes the press of one of MixMusic's own global shortcuts,
// whose keys never reach the window, as the user records the keys of a
// shortcut in Settings › Shortcuts, or in a search of the settings that
// found it: on the main thread, while the window has the focus. Then too,
// the window runs its own dislike, whose toast takes it back. The command
// of the keys runs otherwise.
func (s *shell) globalPress(id, keys string) bool {
	if s.win != nil && !s.win.IsFocused() {
		return false
	}
	if s.recording == "" {
		return s.globalHere(id)
	}
	if !s.showsShortcuts() {
		// The page went without a frame that ended the recording.
		s.setSettingsRecording("")
		return false
	}
	took := false
	if id, ok := strings.CutPrefix(s.recording, globalRecording); ok {
		for _, gc := range app.GlobalCommands {
			if gc.ID == id {
				s.takeGlobalKeys(gc, keys)
				took = true
			}
		}
	} else {
		for _, cmd := range s.commands() {
			if cmd.id == s.recording {
				s.setShortcut(cmd, keys)
				took = true
				break
			}
		}
	}
	if !took {
		// A plugin's command that went meanwhile.
		s.setSettingsRecording("")
	}
	return took
}

// globalHere runs the window's own command of the global shortcut of id,
// pressed while the window has the focus, for the command that does more
// there: a dislike says so in a toast whose undo takes it back. It tells
// whether it ran.
func (s *shell) globalHere(id string) bool {
	if id != "player.dislike" {
		return false
	}
	for _, cmd := range s.commands() {
		if cmd.id == id {
			cmd.run()
			return true
		}
	}
	return false
}

// showsShortcuts tells whether the page shows the rows of the shortcuts:
// Settings › Shortcuts, or a search of the settings. A search ends the
// recording as its words change, as the row may go.
func (s *shell) showsShortcuts() bool {
	p := s.router.Path()
	if p == "/settings/shortcuts" {
		return true
	}
	return (p == "/settings" || strings.HasPrefix(p, "/settings/")) && s.router.Query("q") != ""
}
