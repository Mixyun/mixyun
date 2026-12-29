package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("plugins", 10, (*shell).pluginSettings) }

// pluginSettings list the plugins installed, which the user enables or
// removes. The web interface runs them, for now.
func (s *shell) pluginSettings() {
	k := &s.lk
	link := func(key, label string, fn func()) {
		s.linkOf(k.sentence(label), "").Key(key).Style(style.FontSize(k.smallSize())).OnClick(fn)
	}
	diagnosing := ui.NewSignal(false)
	var target addons.Plugin
	plugins := ui.NewSignalFunc(slices.Clone(s.inv.Plugins), nil)
	s.groupWith(locales.PluginSettingsGroup(), func() {
		link("get-plugins", locales.PluginSettingsGetPlugins(), func() {
			s.navigate("/marketplace/plugins")
		})
		if opensFolders() {
			link("plugins-folder", locales.PluginSettingsOpenFolder(), func() {
				s.openFolder(addons.KindPlugin)
			})
		}
		link("reload-plugins", locales.PluginSettingsReload(), func() {
			s.plugins.Retry()
			s.inv = s.svc.Addons.Reload()
			plugins.Set(slices.Clone(s.inv.Plugins))
		})
	}, func() {
		ui.Show(func() bool { return len(plugins.Get()) == 0 }, func() {
			s.hint(locales.PluginSettingsNone())
		})
		ui.For(plugins, func(p addons.Plugin) string { return p.ID }, func(p addons.Plugin) {
			desc := strings.TrimSpace(locales.PluginSettingsDescribed(p.Description, p.Author))
			row := s.helpRow
			if f := s.plugins.Failure(p.ID); f != "" {
				desc = locales.PluginSettingsFailed(desc, f)
				row = s.row
			}
			row(p.Name+" "+p.Version, desc, func() {
				enabled := slices.Contains(s.set.EnabledPlugins, p.ID)
				if p.Source == "" {
					on := ui.NewSignal(enabled)
					s.pointerKeys(ui.Switch(on, "").Label(locales.PluginSettingsEnable(p.Name))).OnChange(func() { s.enablePlugin(p, on.Peek()) })
				} else if !enabled {
					// Manually copied scripts still need the user's trust before first run.
					link("trust-"+p.ID, locales.PluginSettingsEnableButton(), func() { s.enablePlugin(p, true) })
				} else {
					s.pluginAccountActions(p, false)
				}
				s.iconButton("diagnostics-"+p.ID, "details", locales.PluginDiagnosticsTitle(p.Name), false, 16).OnClick(func() { target = p; diagnosing.Set(true) })
				if !p.Builtin {
					s.iconButton("remove-plugin-"+p.ID, "trash", locales.PluginSettingsRemoveLabel(p.Name), false, 16).OnClick(func() {
						s.ask(locales.PluginSettingsRemoveTitle(p.Name), locales.PluginSettingsRemoveBody(), locales.PluginSettingsRemove(), func() {
							s.uninstall(addons.KindPlugin, addons.Entry{ID: p.ID, Name: p.Name})
						})
					})
				}
			})
		})
		s.problems(addons.KindPlugin)
	})

	ui.Show(diagnosing, func() { s.pluginDiagnostics(diagnosing, target) })
	s.marketplaceSourceSettings()
}

// enablePlugin enables a plugin, once the user said they trust it, or
// disables it.
func (s *shell) enablePlugin(p addons.Plugin, on bool) {
	s.enablePluginThen(p, on, nil)
}

// enablePluginThen enables or disables a plugin and runs done after the
// change when enabling succeeded.
func (s *shell) enablePluginThen(p addons.Plugin, on bool, done func()) {
	set := func() {
		ids := slices.DeleteFunc(slices.Clone(s.set.EnabledPlugins), func(id string) bool { return id == p.ID })
		if on {
			ids = append(ids, p.ID)
		}
		s.set.EnabledPlugins = ids
		s.save()
		if on {
			s.syncPlugins()
			if done != nil {
				done()
			}
		}
	}
	if !on || p.Builtin {
		set()
		return
	}
	body := locales.PluginSettingsEnableBody()
	if len(p.Permissions) > 0 {
		body = locales.PluginSettingsEnableAsks(strings.Join(p.Permissions, ", "))
	}
	s.ask(locales.PluginSettingsEnableTitle(p.Name), body, locales.PluginSettingsEnableButton(), set)
}
