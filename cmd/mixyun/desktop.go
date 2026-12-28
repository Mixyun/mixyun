package main

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("desktop", 10, (*shell).desktopSettings) }

// desktopRows are the rows of Settings › On the desktop that register
// from their features' files, below Discord's.
const desktopRows = "desktop › On the desktop"

func (s *shell) desktopSettings() {
	s.group(locales.DesktopSettingsGroup(), func() {
		toggle := func(key, title, description string, v *bool, words ...string) {
			s.plainRow(title, description, func() {
				el := s.settingsSwitch(v, title, s.save)
				el.Key(key)
			}, words...)
		}
		toggle("media-keys", locales.DesktopSettingsMediaKeysTitle(), locales.DesktopSettingsMediaKeysAbout(), &s.set.MediaKeys)
		toggle("notifications", locales.DesktopSettingsNotificationsTitle(), locales.DesktopSettingsNotificationsAbout(), &s.set.Notifications)
		toggle("title", locales.DesktopSettingsTitleTitle(), locales.DesktopSettingsTitleAbout(), &s.set.ShowInTitle)
		discord := s.settingsFlag("discord-presence", s.set.DiscordPresence)
		s.plainRow(locales.DesktopSettingsDiscordTitle(), locales.DesktopSettingsDiscordAbout(), func() {
			el := s.pointerKeys(ui.Switch(discord, "").Label(locales.DesktopSettingsDiscordTitle()))
			el.Key("discord")
			el.OnChange(func() {
				s.set.DiscordPresence = discord.Peek()
				s.save()
			})
		})
		ui.Show(discord, func() {
			describe := func() {
				ui.Text(locales.DesktopSettingsDiscordBefore())
				s.linkOf(locales.DesktopSettingsDiscordPortal(), "https://discord.com/developers/applications")
				ui.Text(locales.DesktopSettingsDiscordAfter())
			}
			s.helpRowWith(locales.DesktopSettingsDiscordAppID(), describe, func() {
				in, _ := s.settingInput("discord-app", s.set.DiscordAppID, func(id string) {
					s.set.DiscordAppID = id
					s.save()
				})
				in.Placeholder(locales.DesktopSettingsDiscordPlaceholder())
				in.Element.Style(style.Width(260)).Label(locales.DesktopSettingsDiscordAppID())
			}, "Discord shows the name of Mixyun's application. To show another, create one in the developer portal and paste its application ID.")
		})
		s.settingsOf(desktopRows)
	})
}

func init() { addSettings("general", 20, (*shell).startSettings) }

// startSettings are how Mixyun starts and closes: at login, and to the
// tray.
func (s *shell) startSettings() {
	if onPhone {
		return
	}
	s.group(locales.GeneralStartGroup(), func() {
		s.plainRow(locales.DesktopSettingsTrayTitle(), locales.DesktopSettingsTrayAbout(), func() {
			s.settingsSwitch(&s.set.CloseToTray, locales.DesktopSettingsTrayTitle(), s.save)
		}, "minimize background")
		s.row(locales.DesktopSettingsLogin(), "", func() {
			// The system says, beside the main thread.
			login := ui.NewAsync[struct{}, bool](nil, func(context.Context, struct{}) (bool, error) {
				return s.svc.Preferences.OpenAtLogin(), nil
			})
			ui.Loading(func() {
				sw := s.pointerKeys(ui.Switch(ui.NewSignal(false), "").Label(locales.DesktopSettingsLogin()))
				sw.Disabled(true)
			}, func() {
				on := ui.NewSignal(login.Peek())
				sw := s.pointerKeys(ui.Switch(on, "").Label(locales.DesktopSettingsLogin()))
				sw.OnChange(func() {
					v := on.Peek()
					go func() {
						err := s.svc.Preferences.SetOpenAtLogin(v)
						s.update(func() {
							if err != nil {
								s.pushNote(noticeOf(err))
								on.Set(!v)
							}
						})
					}()
				})
			})
		}, "startup launch")
	})
}

func init() { addSettings(advancedOf("general"), 10, (*shell).settingsFileSettings) }

func (s *shell) openResetSettingsDialog() {
	s.settingsFlag("reset-settings", s.resetting).Set(true)
}

// settingsFileSettings open settings.json, and put the settings back as
// they come.
func (s *shell) settingsFileSettings() {
	reset := s.settingsFlag("reset-settings", s.resetting)
	ui.Watch(reset.Get, func(on, _ bool) { s.resetting = on })
	s.group(locales.DesktopSettingsSettingsFile(), func() {
		// A phone has no editor nor file manager to open it in (#63).
		if opensFolders() {
			s.helpRow(locales.DesktopSettingsSettingsFile(), locales.DesktopSettingsSettingsFileAbout(), func() {
				s.button("settings-file-open", locales.DesktopSettingsOpen(), false).OnClick(func() {
					s.openSettingsFile()
				})
				s.button("settings-file-show", locales.DesktopSettingsShowInFolder(), false).OnClick(func() {
					s.showSettingsFile()
				})
			}, "settings.json json config")
		}
		s.row(locales.DesktopSettingsReset(), locales.DesktopSettingsResetAbout(), func() {
			s.button("reset", locales.DesktopSettingsResetButton(), false).OnClick(func() {
				reset.Set(true)
			})
		}, "defaults")
	})
	s.confirm("reset-settings", reset, locales.DesktopSettingsResetTitle(), locales.DesktopSettingsResetConfirm(), locales.DesktopSettingsResetButton(), func() {
		if _, err := s.svc.Preferences.Reset(); err != nil {
			s.pushNote(noticeOf(err))
		}
	})
}

func init() { addSettings("shortcuts", 10, (*shell).shortcutSettings) }

// shortcutSettings list the commands and their keys, which the user
// records by pressing them: Escape cancels, Backspace removes the
// shortcut, and a command that had the keys gives them up.
func (s *shell) shortcutSettings() {
	c := ui.Current()
	k := &s.lk
	rec := s.settingsRecording()
	rev := s.shortcutsRevision()
	groups := []string{}
	byGroup := map[string][]command{}
	palette := locales.ShortcutsCommandPalette()
	for _, cmd := range s.commands() {
		if _, ok := byGroup[cmd.group]; !ok {
			groups = append(groups, cmd.group)
		}
		byGroup[cmd.group] = append(byGroup[cmd.group], cmd)
		if keys := shortcutLabel(s.shortcutOf(cmd)); cmd.id == "view.palette" && keys != "" {
			palette = locales.ShortcutsCommandPaletteKeys(keys)
		}
	}
	// The search of the settings shows the commands it finds without the
	// section's introduction.
	if pg := s.find.building; pg != nil {
		ui.Show(func() bool {
			rev.Get()
			return !pg.searchingQ(pg.query.Get()) && (!s.helpHidden() || len(s.set.Shortcuts) != 0 || len(s.set.GlobalShortcuts) != 0)
		}, func() {
			ui.Row().Style(style.Gap(24), style.Align(style.Center), style.Margin(0, 0, 32)).Children(func() {
				ui.Text(locales.ShortcutsHint(palette)).Hidden(s.helpHidden).
					Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0), style.MaxWidth(640))
				resetAll := s.settingsLink("shortcuts-reset", locales.ShortcutsResetAll(), func() {
					s.set.Shortcuts, s.set.GlobalShortcuts = nil, nil
					s.setSettingsRecording("")
					s.shortcutsChanged()
					s.save()
				})
				resetAll.Hidden(func() bool {
					rev.Get()
					rec.Get()
					return len(s.set.Shortcuts) == 0 && len(s.set.GlobalShortcuts) == 0
				})
			})
		})
	}
	s.globalShortcutSettings()
	for _, g := range groups {
		group := g
		s.group(commandGroup(g), func() {
			for _, cmd := range byGroup[group] {
				cmd := cmd
				current := s.shortcutOf(cmd)
				var keys []string
				if current != "" {
					keys = []string{shortcutWords(current)}
				}
				s.row(cmd.title, "", func() {
					actionOf := func() string {
						recVal := rec.Get()
						curr := s.shortcutOf(cmd)
						switch {
						case recVal == cmd.id:
							return locales.ShortcutsCancel()
						case shortcutLabel(curr) == "":
							return locales.ShortcutsSet()
						}
						return locales.ShortcutsChange()
					}
					label := func() string {
						recVal := rec.Get()
						curr := s.shortcutOf(cmd)
						text := shortcutLabel(curr)
						switch {
						case recVal == cmd.id:
							text = locales.ShortcutsRecording()
						case text == "":
							text = locales.ShortcutsNone()
						}
						return text
					}
					ink := func() style.Color {
						if rec.Get() == cmd.id {
							return k.accent
						}
						return k.muted
					}
					ui.Text(func() string { return label() }).Style(
						style.FontSize(k.smallSize()), style.Dynamic(func() style.Attr { return style.TextColor(ink()) }),
						style.MinWidth(120), style.TextAlign(style.End), style.AlignSelf(style.Center),
					)
					b := s.button("shortcut-edit-"+cmd.id, "", false).Label(func() string {
						return locales.ShortcutsEditLabel(actionOf(), cmd.title)
					})
					b.Children(func() {
						ui.Text(func() string { return k.sentence(actionOf()) }).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.SingleLine(true))
					})
					b.OnClick(func() {
						if rec.Peek() == cmd.id {
							s.setSettingsRecording("")
							return
						}
						s.setSettingsRecording(cmd.id)
						s.recordingFocused = false
						c.Announce(locales.ShortcutsAnnounce(cmd.title))
					})
					b.OnKey(func(ev ui.KeyEvent) bool {
						if rec.Peek() != cmd.id {
							return false
						}
						return s.recordKey(cmd, ev)
					})
					b.OnFocus(func(focused bool) {
						if focused {
							return
						}
						if rec.Peek() == cmd.id {
							s.setSettingsRecording("")
						}
					})
					reset := s.button("shortcut-reset-"+cmd.id, locales.ShortcutsReset(), false).Label(locales.ShortcutsResetLabel(cmd.title))
					reset.Hidden(func() bool {
						rev.Get()
						recVal := rec.Get()
						_, custom := s.set.Shortcuts[cmd.id]
						return !custom || recVal == cmd.id
					})
					reset.OnClick(func() {
						s.setShortcut(cmd, cmd.shortcut)
					})
				}, keys...)
			}
		})
	}
}

// recordKey takes a key pressed as the user records cmd's shortcut; Tab
// goes on, as the focus leaves.
func (s *shell) recordKey(cmd command, ev ui.KeyEvent) bool {
	if ev.Key == ui.KeyTab {
		return false
	}
	switch {
	case ev.Repeat:
	case ev.Key == ui.KeyEscape:
		s.setSettingsRecording("")
	case ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete:
		s.setShortcut(cmd, "")
	default:
		// A modifier alone waits for its key.
		if keys := shortcutName(ev.Mods, ev.Key); keys != "" {
			s.setShortcut(cmd, keys)
		}
	}
	return true
}

// setShortcut gives a command the keys of a shortcut, "" for none; a
// command that had them gives them up.
func (s *shell) setShortcut(cmd command, keys string) {
	s.setSettingsRecording("")
	if s.set.Shortcuts == nil {
		s.set.Shortcuts = map[string]string{}
	}
	if keys != "" {
		s.giveUpGlobal(cmd.id, keys)
		for _, other := range s.commands() {
			if other.id != cmd.id && sameShortcut(s.shortcutOf(other), keys) {
				s.set.Shortcuts[other.id] = ""
				s.pushNote(notice(locales.ShortcutsDisplaced(other.title)))
			}
		}
	}
	if sameShortcut(keys, cmd.shortcut) {
		delete(s.set.Shortcuts, cmd.id)
	} else {
		s.set.Shortcuts[cmd.id] = keys
	}
	s.shortcutsChanged()
	s.save()
}

func (s *shell) updateSignals() (*ui.Signal[bool], *ui.Signal[int64], *ui.Signal[int64], *ui.Signal[string]) {
	f := &s.find
	if f.updateUpdating == nil {
		f.updateUpdating = ui.NewSignal(s.updating)
		f.updateDone = ui.NewSignal(s.updateDone)
		f.updateTotal = ui.NewSignal(s.updateTotal)
		f.updatedSig = ui.NewSignal(s.updated)
	}
	return f.updateUpdating, f.updateDone, f.updateTotal, f.updatedSig
}

func init() { addSettings("general", 30, (*shell).updateSettings) }

// updateSettings check for new versions, and install them without asking.
func (s *shell) updateSettings() {
	u := s.svc.System.Updates()
	if noReleases(u.Kind) {
		return
	}
	s.group(locales.UpdatesGroup(), func() {
		asks := newVersionDoes(u)
		last := ""
		if t, err := time.Parse(time.RFC3339, u.LastCheck); err == nil {
			last = locales.UpdatesLastChecked(t.Local().Format("2 Jan 2006, 15:04"))
		}
		checks, downloads := u.AutomaticChecks, u.AutomaticChecks && u.AutomaticDownloads
		set := func(checks, downloads bool) {
			if _, err := s.svc.System.SetUpdates(checks, downloads); err != nil {
				s.pushNote(noticeOf(err))
			}
		}
		checkSig := ui.NewSignal(checks)
		description := last
		if !u.Enabled {
			description = strings.TrimSpace(asks + " " + last)
		}
		s.row(locales.UpdatesCheckTitle(), description, func() {
			el := s.pointerKeys(ui.Switch(checkSig, "").Label(locales.UpdatesCheckTitle()))
			el.OnChange(func() {
				v := checkSig.Peek()
				set(v, u.AutomaticDownloads)
			})
		}, locales.UpdatesCheckAbout(asks, last), "GitHub")
		if u.Enabled {
			installSig := ui.NewSignal(downloads)
			s.plainRow(locales.UpdatesInstallTitle(), locales.UpdatesInstallAbout(), func() {
				el := s.pointerKeys(ui.Switch(installSig, "").Label(locales.UpdatesInstallTitle()))
				el.OnChange(func() {
					v := installSig.Peek()
					set(u.AutomaticChecks || v, v)
				})
			})
		}
	})
}

// noReleases tells whether a copy of kind looks for no new version: a
// development build, and an iPhone's or an iPad's, which their users
// build from the source (#906).
func noReleases(kind string) bool { return kind == "development" || kind == "ios" }

// newVersionDoes tells, after the row of the checks, what a new version
// found does in a copy of u's: Flathub's comes through the software
// center.
func newVersionDoes(u app.UpdateStatus) string {
	switch {
	case u.Enabled && !u.AutomaticDownloads:
		return locales.UpdatesAsks()
	case u.Kind == "flathub":
		return locales.UpdatesFlathub()
	case !u.Enabled:
		return locales.UpdatesOffers()
	}
	return ""
}

// buildName tells how a copy of kind was installed, as UpdateStatus.Kind
// says; ok is false for a kind it doesn't know.
func buildName(kind string) (name string, ok bool) {
	switch kind {
	case "installer":
		return locales.UpdatesBuildInstaller(), true
	case "portable":
		return locales.UpdatesBuildPortable(), true
	case "app":
		return locales.UpdatesBuildApp(), true
	case "archive":
		return locales.UpdatesBuildArchive(), true
	case "deb":
		return locales.UpdatesBuildDeb(), true
	case "rpm":
		return locales.UpdatesBuildRpm(), true
	case "pacman":
		return locales.UpdatesBuildPacman(), true
	case "appimage":
		return locales.UpdatesBuildAppImage(), true
	case "flatpak":
		return locales.UpdatesBuildFlatpak(), true
	case "flathub":
		return locales.UpdatesBuildFlathub(), true
	case "android":
		return locales.UpdatesBuildApk(), true
	case "development":
		return locales.UpdatesBuildDevelopment(), true
	}
	return "", false
}

// releaseRow tells whether a newer version is out, and installs it, or
// offers its download where this copy can't replace itself; once one is
// installed, it restarts MixMusic.
func (s *shell) releaseRow(u app.UpdateStatus) {
	// An iPhone's copy, built from the source, has no release (#906).
	if u.Kind == "ios" {
		return
	}
	if installed := cmp.Or(s.updated, u.Installed); installed != "" {
		s.row(locales.UpdatesInstalledTitle(installed), locales.UpdatesRestartHint(), func() {
			s.button("restart", locales.UpdatesRestartNow(), true).OnClick(func() {
				go s.svc.System.Restart()
			})
		})
		return
	}
	// The search of the settings finds the newest version by these words,
	// without asking GitHub for it.
	const words = "newest newer version update release"
	pg := s.find.building
	if _, asked := s.loads["release"]; !asked && pg != nil && !pg.matchesBuild("", words) {
		return
	}
	rev := ui.NewSignal(0)
	ui.DynamicOn(rev.Get, func(_ int) {
		s.releaseRowBody(u, words, rev)
	})
}

func (s *shell) releaseRowBody(u app.UpdateStatus, words string, rev *ui.Signal[int]) {
	r := fetch(s, "release", s.svc.System.LatestRelease)
	again := func() {
		if !s.updating {
			s.settingsLink("release-again", locales.UpdatesCheckAgain(), func() {
				s.forget("release")
				rev.Set(rev.Peek() + 1)
			})
		}
	}
	switch rel := r.value; {
	case !r.done:
		s.row(locales.UpdatesLooking(), "", func() {}, words)
	case r.err != nil:
		s.row(locales.UpdatesCouldntLook(), r.err.Error(), again, words)
	case rel.Newer:
		var date string
		if t, err := time.Parse(time.RFC3339, rel.Date); err == nil {
			date = t.Local().Format("2 Jan 2006")
		}
		canInstall := canInstallRelease(u, rel)
		how := replaceHint(u, rel)
		var describe string
		switch {
		case date != "" && !canInstall && how != "":
			describe = locales.UpdatesOutSinceHow(date, how)
		case date != "":
			describe = locales.UpdatesOutSince(date)
		case !canInstall:
			describe = how
		}
		s.row(locales.UpdatesOut(rel.Version), describe, func() {
			again()
			if rel.Page != "" {
				s.button("release-notes", locales.UpdatesWhatsNew(), false).OnClick(func() {
					go s.svc.System.OpenExternal(rel.Page)
				})
			}
			switch {
			case canInstall:
				label := locales.UpdatesInstallVersion(rel.Version)
				switch {
				case s.updating && s.updateTotal > 0:
					label = locales.UpdatesDownloadingPercent(int(100 * s.updateDone / s.updateTotal))
				case s.updating:
					label = locales.UpdatesDownloading()
				}
				s.button("release-install", label, true).Disabled(s.updating).OnClick(func() {
					s.installUpdate()
				})
			case rel.Download != "":
				s.button("release-download", downloadLabel(u.Kind), true).OnClick(func() {
					go s.svc.System.OpenExternal(rel.Download)
				})
			}
		}, words)
	default:
		s.row(locales.UpdatesNewest(), "", again, words)
	}
}

// downloadLabel names the download that replaces a copy of kind, as
// UpdateStatus.Kind says.
func downloadLabel(kind string) string {
	switch kind {
	case "installer":
		return locales.UpdatesDownloadInstaller()
	case "portable":
		return locales.UpdatesDownloadPortable()
	case "app":
		return locales.UpdatesDownloadApp()
	case "archive":
		return locales.UpdatesDownloadArchive()
	case "deb":
		return locales.UpdatesDownloadDeb()
	case "rpm":
		return locales.UpdatesDownloadRpm()
	case "appimage":
		return locales.UpdatesDownloadAppImage()
	case "flatpak":
		return locales.UpdatesDownloadFlatpak()
	case "android":
		return locales.UpdatesDownloadApk()
	}
	return locales.UpdatesDownloadAny()
}

// replacing tells how file, a release's download, takes the place of a
// copy of kind, which can't replace itself.
func replacing(kind, file string) string {
	switch kind {
	case "deb":
		return locales.UpdatesReplaceDeb(file)
	case "rpm":
		return locales.UpdatesReplaceRpm(file)
	case "pacman":
		return locales.UpdatesReplacePacman()
	case "appimage":
		return locales.UpdatesReplaceAppImage(file)
	case "flatpak":
		if file == "" {
			return ""
		}
		return locales.UpdatesReplaceFlatpak(file)
	case "flathub":
		return locales.UpdatesReplaceFlathub()
	case "development":
		return locales.UpdatesReplaceDevelopment()
	case "android":
		if file == "" {
			return ""
		}
		return locales.UpdatesReplaceApk(file)
	}
	if file == "" {
		return ""
	}
	return locales.UpdatesReplaceOther(file)
}

// canInstallRelease reports whether this copy can replace itself with rel:
// the updater is enabled and the release carries an update manifest for
// this platform.
func canInstallRelease(u app.UpdateStatus, rel app.Release) bool {
	return u.Enabled && rel.Installable
}

// replaceHint tells how to install rel when Mixyun cannot update itself to
// it: either because this copy cannot replace itself, or because the
// release has no update manifest for this platform.
func replaceHint(u app.UpdateStatus, rel app.Release) string {
	if u.Enabled && !rel.Installable {
		if rel.File != "" {
			return locales.UpdatesReplaceNoManifest(rel.File)
		}
		return locales.UpdatesNoManifest()
	}
	return replacing(u.Kind, rel.File)
}

// updateOffer offers a new version: to install it, where this copy
// replaces itself and the release has an update manifest, or else to
// download the file that replaces it.
func (s *shell) setOffer(o *app.Release) {
	s.offer = o
	s.refreshDialogs()
}

func (s *shell) updateOffer() {
	s.updateOfferWith(s.svc.System.Updates())
}

func (s *shell) updateOfferWith(u app.UpdateStatus) {
	k := &s.lk
	offer := s.offer
	if offer == nil {
		return
	}
	canInstall := canInstallRelease(u, *offer)
	open := ui.NewSignal(true)
	updating, done, total, updated := s.updateSignals()
	handled := false
	body := func() {
		ui.Text(func() string {
			v := updated.Get()
			if v == "" {
				return ""
			}
			return locales.UpdateOfferInstalled(v)
		}).Style(style.FontSize(k.bodySize())).Hidden(func() bool { return updated.Get() == "" })
		info := ui.Column()
		info.Children(func() {
			if offer.Notes != "" {
				ui.Text(offer.Notes).Style(style.FontSize(k.bodySize()), style.MaxLines(8), style.MaxWidth(520))
			}
			var hint string
			if canInstall {
				hint = locales.UpdateOfferHaveAuto(s.svc.System.Info().Version)
			} else {
				hint = locales.UpdateOfferHave(s.svc.System.Info().Version, replaceHint(u, *offer))
			}
			ui.Text(hint).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(520))
		})
		info.Hidden(func() bool { return updated.Get() != "" })
		progress := ui.Column()
		progress.Children(func() {
			ui.ProgressBar(func() float64 {
				if !updating.Get() {
					return -1
				}
				if t := total.Get(); t > 0 {
					return float64(done.Get()) / float64(t)
				}
				return -1
			}).Style(style.Width(320))
			ui.Text(locales.UpdateOfferDownloading()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		progress.Hidden(func() bool { return !updating.Get() })
	}
	actions := func() {
		ui.Show(func() bool { return updated.Get() != "" }, func() {
			s.dialogButton("offer-later", locales.UpdateOfferLater(), false).AutoFocus().OnClick(func() {
				handled = true
				s.offer = nil
				open.Set(false)
			})
			s.dialogButton("offer-restart", locales.UpdatesRestartNow(), true).OnClick(func() {
				go s.svc.System.Restart()
			})
		}, func() {
			row := ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				s.dialogButton("offer-skip", locales.UpdateOfferSkip(), false).OnClick(func() {
					handled = true
					open.Set(false)
					s.dismissOffer(true)
				})
				if offer.Page != "" {
					s.dialogButton("offer-notes", locales.UpdatesWhatsNew(), false).OnClick(func() {
						go s.svc.System.OpenExternal(offer.Page)
					})
				}
				s.dialogButton("offer-later", locales.UpdateOfferLater(), false).AutoFocus().OnClick(func() {
					handled = true
					open.Set(false)
					s.dismissOffer(false)
				})
				switch {
				case canInstall:
					s.dialogButton("offer-install", locales.UpdateOfferInstall(offer.Version), true).OnClick(func() {
						s.installUpdate()
					})
				case offer.Download != "":
					s.dialogButton("offer-download", downloadLabel(u.Kind), true).OnClick(func() {
						go s.svc.System.OpenExternal(offer.Download)
					})
				}
			})
			row.Hidden(func() bool { return updating.Get() })
		})
	}
	ui.Watch(open.Get, func(on, prev bool) {
		if on || !prev {
			return
		}
		if handled {
			return
		}
		if !updating.Peek() {
			s.dismissOffer(false)
		}
	})
	s.dialog(open, dialogOptions{key: "offer", title: locales.UpdateOfferTitle(offer.Version), width: 560}, body, actions)
}

func (s *shell) dismissOffer(skip bool) {
	s.offer = nil
	if err := s.svc.System.DismissUpdate(skip); err != nil {
		s.pushNote(noticeOf(err))
	}
}

func (s *shell) installUpdate() {
	updating, done, total, updated := s.updateSignals()
	s.updating, s.updateDone, s.updateTotal = true, 0, 0
	updating.Set(true)
	done.Set(0)
	total.Set(0)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		version, err := s.a.InstallUpdate(ctx, func(d, t int64) {
			s.update(func() {
				s.updateDone, s.updateTotal = d, t
				done.Set(d)
				total.Set(t)
			})
		})
		s.update(func() {
			s.updating = false
			updating.Set(false)
			if err != nil {
				s.pushNote(noticeOf(err))
				return
			}
			s.updated = version
			updated.Set(version)
		})
	}()
}
