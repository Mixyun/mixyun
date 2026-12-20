package main

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// marketTabLabels are the names of the tabs, in marketTabs' order.
func marketTabLabels() []string {
	return []string{locales.MarketplaceThemes(), locales.MarketplacePlugins(), locales.MarketplaceSources()}
}

var marketTabs = []string{"themes", "plugins", "sources"}

// marketSourcesTab is the index of the built-in music sources in marketTabs.
const marketSourcesTab = 2

// marketplacePage shows the themes and plugins of the community registry.
func (s *shell) marketplacePage(c *ui.Context, tab string) {
	k := &s.lk
	selected := max(slices.Index(marketTabs, tab), 0)
	// A refresh asks the registry itself, past the answer the app keeps
	// for ten minutes.
	fresh := s.refreshingKey("registry")
	var reg *loaded[addons.Registry]
	getRegistry := func() *loaded[addons.Registry] {
		if reg == nil {
			reg = fetch(s, "registry", func(ctx context.Context) (addons.Registry, error) { return s.svc.Addons.Registry(ctx, fresh) })
		}
		return reg
	}
	s.pageScroll(c, func() {
		before := selected
		counts := []int{-1, -1, len(settings.MusicSources)}
		if cached, ok := s.loads["registry"].(*loaded[addons.Registry]); ok && cached.done && cached.err == nil {
			counts[0], counts[1] = len(cached.value.Themes), len(cached.value.Plugins)
		}
		s.pageHeaderCounts(c, locales.MarketplaceTitle(), marketTabLabels(), counts, &selected)
		if selected != before {
			s.router.Replace("/marketplace/" + marketTabs[selected])
		}
		// Sources are built into Mixyun: they stay manageable offline and
		// while the remote marketplace is off.
		if selected == marketSourcesTab {
			s.sourceSettings(c)
			return
		}
		reg = getRegistry()
		kind := addons.KindTheme
		if selected == 1 {
			kind = addons.KindPlugin
		}
		ui.RichText(c).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 24).Children(func() {
			ui.Text(c, locales.MarketplaceCommunity())
			if src := reg.value.SourceURL; src == "" || src == settings.DefaultRegistryURL || src == settings.LegacyRegistryURL {
				s.linkOf(c, locales.MarketplaceShareYours(), settings.MarketplaceShareURL)
			}
			ui.Text(c, locales.MarketplaceShareEnd())
		})
		switch {
		case !reg.done:
			s.loading(c)
			return
		case errors.Is(reg.err, app.ErrMarketplaceOff):
			s.emptyLine(c, locales.MarketplaceOff())
			ui.Row(c).Padding(12, 0).Children(func() {
				if s.link(c, "marketplace-source", locales.MarketplaceManageSource()) {
					s.navigate("/settings/plugins")
				}
			})
			return
		case reg.err != nil:
			s.problem(c, reg.err, func() { s.forget("registry") })
			return
		}
		entries := reg.value.Themes
		if kind == addons.KindPlugin {
			entries = reg.value.Plugins
		}
		if len(entries) == 0 {
			s.emptyLine(c, locales.MarketplaceNothingHere())
			return
		}
		ui.Row(c).Wrap().Gap(10).AlignItems(ui.Start).Children(func() {
			for _, e := range entries {
				s.marketCard(c, kind, e, reg.value.BaseURL, reg.value.SourceURL)
			}
		})
	})
	if s.confirm(c, "install-plugin", &s.confirmingPlugin, locales.MarketplaceInstallTitle(s.pluginToInstall.Name),
		warningOf(s.pluginToInstall),
		locales.MarketplaceInstall()) {
		s.install(addons.KindPlugin, s.pluginToInstall, s.pluginSource)
	}
}

// warningOf is what installing a plugin asks, with what it asks for.
func warningOf(e addons.Entry) string {
	if len(e.Permissions) == 0 {
		return locales.MarketplaceWarning()
	}
	return locales.MarketplaceWarningAsks(strings.Join(e.Permissions, ", "))
}

// installed returns the version of an add-on installed, and whether it's
// built in.
func (s *shell) installed(kind addons.Kind, id string) (version string, builtin, ok bool) {
	if kind == addons.KindTheme {
		for _, t := range s.inv.Themes {
			if t.ID == id {
				return t.Version, t.Builtin, true
			}
		}
		return "", false, false
	}
	for _, p := range s.inv.Plugins {
		if p.ID == id {
			return p.Version, p.Builtin, true
		}
	}
	return "", false, false
}

// marketCard shows an add-on of the registry, a theme in its own colours.
func (s *shell) marketCard(c *ui.Context, kind addons.Kind, e addons.Entry, baseURL, sourceURL string) {
	k := &s.lk
	version, builtin, has := s.installed(kind, e.ID)
	outdated := has && !builtin && version != e.Version
	ui.Column(c.Key(string(kind)+"-"+e.ID)).Width(300).Border(1, k.border).Radius(k.radius).Clip().Children(func() {
		preview := ui.Box(c.Key("preview")).Height(120).FillWidth().Center()
		shows := s.inView(c, preview)
		if kind == addons.KindTheme {
			if bg, ok := parseColor(e.Colors["bg"]); ok {
				preview.Background(col(bg))
			}
		} else {
			preview.Background(k.surface2)
		}
		preview.Children(func() {
			switch {
			case kind == addons.KindPlugin:
				brand := marketSourceIcon(e.Source)
				if shows && e.Icon != "" {
					key := e.Checksums[e.Icon]
					if key == "" {
						key = e.Version
					}
					iconURL := baseURL + e.Path + "/" + e.Icon + "?v=" + key
					if image := s.art.get(c, iconURL, s.artPixels(52)); image != nil {
						brand = image
					}
				}
				if brand != nil {
					ui.Image(c, brand).Size(52, 52).ClipInset(0, 0, 0, 0, 11)
				} else {
					ui.Icon(c, icon("puzzle")).FontSize(40).TextColor(k.muted)
				}
			case e.Preview != "":
				// Only a preview in view downloads, and tries again.
				if shows {
					if b := s.art.get(c, baseURL+e.Path+"/"+e.Preview, 600); b != nil {
						ui.Image(c, b).Fill().Fit(ui.Cover)
					}
				}
			default:
				ui.Row(c).Gap(4).Children(func() {
					for i := 1; i <= 4; i++ {
						if t, ok := parseColor(e.Colors["tile-"+count(i)]); ok {
							ui.Box(c).Size(22, 22).Background(col(t))
						}
					}
				})
			}
		})
		ui.Column(c).Padding(16).Gap(6).Children(func() {
			ui.Text(c, k.words(e.Name)).FontSize(k.size(1.5)).FontWeight(k.titleWeight()).Font(k.display).SingleLine()
			ui.Text(c, locales.MarketplaceByAuthor(e.Version, e.Author)).FontSize(k.captionSize()).TextColor(k.muted)
			if e.Description != "" {
				ui.Text(c, e.Description).FontSize(k.smallSize()).MaxLines(3)
			}
			if len(e.Permissions) > 0 {
				ui.Text(c, k.sentence(locales.MarketplaceAsksForList(strings.Join(e.Permissions, ", ")))).FontSize(k.captionSize()).TextColor(k.muted)
			}
			ui.Row(c).Gap(8).Margin(8, 0, 0).Children(func() {
				busy := s.installingAddon == e.ID
				switch {
				case builtin:
					ui.Text(c, k.sentence(locales.MarketplaceBuiltIn())).FontSize(k.smallSize()).TextColor(k.muted)
				case has && !outdated:
					if s.button(c, "remove-"+e.ID, locales.MarketplaceRemove(), false).Disabled(busy).Clicked() {
						s.uninstall(kind, e)
					}
				case kind == addons.KindPlugin && !e.APICompatible(addons.PluginAPI):
					ui.Text(c, k.sentence(locales.MarketplaceOlder())).FontSize(k.smallSize()).TextColor(k.muted)
				default:
					label := locales.MarketplaceInstall()
					switch {
					case busy:
						label = locales.MarketplaceInstalling()
					case outdated:
						label = locales.MarketplaceUpdateTo(e.Version)
					}
					if s.button(c, "install-"+e.ID, label, true).Disabled(busy).Clicked() {
						if kind == addons.KindPlugin && !outdated {
							s.pluginToInstall, s.pluginSource, s.confirmingPlugin = e, sourceURL, true
						} else {
							s.install(kind, e, sourceURL)
						}
					}
				}
				// The theme shown, which, while the themes follow the system,
				// is the light or the dark one.
				if has && kind == addons.KindTheme && s.set.ActiveTheme(s.lk.systemDark) != e.ID {
					use := s.buttonBase(c.Key("use-" + e.ID)).Label(locales.MarketplaceUse(e.Name)).Cursor(ui.CursorPointer)
					if use.Clicked() {
						s.chooseTheme(e.ID)
					}
					use.Children(func() { ui.Text(c, k.sentence(locales.MarketplaceUseIt())).FontSize(k.smallSize()).TextColor(k.accent) })
				}
			})
		})
	})
}

// install installs or updates an add-on of the registry source its card
// came from.
func (s *shell) install(kind addons.Kind, e addons.Entry, sourceURL string) {
	s.installingAddon = e.ID
	_, _, had := s.installed(kind, e.ID)
	go func() {
		_, err := s.svc.Addons.InstallFrom(context.Background(), sourceURL, kind, e.ID)
		s.update(func() {
			s.installingAddon = ""
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			message := locales.MarketplaceInstalled(e.Name)
			if had {
				message = locales.MarketplaceUpdated(e.Name)
			}
			// What was installed is one click away from use.
			id := e.ID
			use := actionToast{message: message, action: locales.MarketplaceUseIt(), run: func() { s.chooseTheme(id) }}
			if kind == addons.KindPlugin {
				use.action, use.run = locales.MarketplaceEnable(), func() {
					if !slices.Contains(s.set.EnabledPlugins, id) {
						s.set.EnabledPlugins = append(slices.Clone(s.set.EnabledPlugins), id)
						s.save()
					}
				}
			}
			s.actionToasts = append(s.actionToasts, use)
		})
	}()
}

// uninstall removes an add-on, after making sure nothing uses it.
func (s *shell) uninstall(kind addons.Kind, e addons.Entry) {
	switch kind {
	case addons.KindTheme:
		if s.set.Theme == e.ID {
			s.set.Theme = "mix"
			s.save()
		}
	case addons.KindPlugin:
		s.set.EnabledPlugins = slices.DeleteFunc(slices.Clone(s.set.EnabledPlugins), func(id string) bool { return id == e.ID })
		s.save()
	}
	if _, err := s.svc.Addons.Uninstall(kind, e.ID); err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	s.notes = append(s.notes, notice(locales.MarketplaceRemoved(e.Name)))
}
