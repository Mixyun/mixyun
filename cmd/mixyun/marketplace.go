package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/addons"
	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/colorfile"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

// marketTabLabels are the names of the tabs, in marketTabs' order.
func marketTabLabels() []string {
	return []string{locales.MarketplaceThemes(), locales.MarketplacePlugins()}
}

var marketTabs = []string{"themes", "plugins"}

// marketSourceQRLogin names the community music-source plugins known to
// offer QR sign-in, so their card can offer install and sign in before the
// plugin runs. Once a plugin is loaded, its registered source decides.
var marketSourceQRLogin = map[string]bool{
	"netease":  true,
	"qqmusic":  true,
	"bilibili": true,
}

// Each theme gets one card. Installed community themes keep their registry
// actions, while built-ins and themes outside this registry use local previews.
func (s *shell) marketThemes(reg addons.Registry) ([]addons.Theme, []addons.Entry) {
	var local []addons.Theme
	seen := make(map[string]bool)
	for _, t := range s.inv.Themes {
		if t.Builtin {
			local = append(local, t)
			seen[t.ID] = true
		}
	}
	var community []addons.Entry
	for _, e := range reg.Themes {
		if !seen[e.ID] {
			community = append(community, e)
			seen[e.ID] = true
		}
	}
	for _, t := range s.inv.Themes {
		if !seen[t.ID] {
			local = append(local, t)
		}
	}
	return local, community
}

func (s *shell) themeCards(themes []addons.Theme) {
	k := &s.lk
	active := s.set.ActiveTheme(k.systemDark)
	const gap = 10
	columns := max(1, int((s.catalogWidth()+gap)/(k.size(11.75)+gap)))
	if k.phone {
		columns = 2
	}
	ui.Box().Style(
		style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(gap), style.GapY(gap),
		style.MarginBottom(k.tokens().Space5),
	).Children(func() {
		for _, t := range themes {
			s.themeCard(t, active == t.ID)
		}
	})
	s.problems(addons.KindTheme)
}

// themeCard shows a theme in its own ground and ink, with its four tiles;
// the current one wears an accent outline.
func (s *shell) themeCard(t addons.Theme, current bool) {
	k := &s.lk
	id, name := t.ID, t.Name
	tk := s.cardLook(id)
	attrs := []style.Attr{
		style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween),
		style.Padding(14), style.Background(tk.bg), style.BorderWidth(1), style.BorderColor(tk.border),
		style.Cursor(style.CursorPointer),
	}
	if k.phone {
		attrs = append(attrs, style.Radius(k.radiusSm+4), style.Height(108))
	} else {
		attrs = append(attrs, style.Height(124))
		if k.cards {
			attrs = append(attrs, style.Radius(k.radiusSm))
		}
	}
	if current {
		attrs = append(attrs, style.BorderWidth(3), style.BorderColor(k.accent))
	}
	card := s.buttonBase().Key("theme-" + id).Style(attrs...).Label(name).AccessSelected(func() bool { return current })
	card.OnClick(func() {
		s.chooseTheme(id)
	})
	titleSize, swatch := k.size(1.5), float32(22)
	if k.phone {
		titleSize, swatch = k.size(1.15), 20
	}
	card.Children(func() {
		ui.Text(name).Style(style.FontSize(titleSize), style.FontWeight(style.Weight(tk.titleWeight())), style.Font(tk.display), style.TextColor(tk.text), style.MinWidth(0), style.SingleLine(true))
		ui.Row().Style(style.Gap(4)).Children(func() {
			for i := range 4 {
				attrs := []style.Attr{style.Width(swatch), style.Height(swatch), style.Background(tk.tile(i))}
				if k.phone {
					attrs = append(attrs, style.Radius(4))
				}
				ui.Box().Style(attrs...)
			}
		})
		ui.Text(themeBy(t)).Style(style.FontSize(k.captionSize()), style.TextColor(tk.muted), style.MinWidth(0), style.SingleLine(true))
	})
}

// themeBy tells who made a theme: "built in", or "by" its author.
func themeBy(t addons.Theme) string {
	if t.Builtin {
		return locales.AppearanceThemeBuiltIn()
	}
	return locales.AppearanceThemeBy(t.Author)
}

// cardLook is the look of theme id's card, made once for the themes
// installed.
func (s *shell) cardLook(id string) *look {
	themes := s.inv.Themes
	if s.cardLooks == nil || len(themes) != len(s.cardThemes) || len(themes) > 0 && &themes[0] != &s.cardThemes[0] ||
		s.cardLayout != s.set.Layout {
		s.cardLooks, s.cardThemes, s.cardLayout = map[string]*look{}, themes, s.set.Layout
	}
	tk, ok := s.cardLooks[id]
	if !ok {
		l := newLook(settings.Settings{Appearance: settings.Appearance{Theme: id, FontScale: 1, Layout: s.set.Layout}}, themes, false, "", colorfile.Colors{})
		tk = &l
		s.cardLooks[id] = tk
	}
	return tk
}

// marketplacePage shows local themes even before the registry is available.
func (s *shell) marketplacePage(tab string) {
	k := &s.lk
	selected := max(slices.Index(marketTabs, tab), 0)
	reg := fetch(s, "registry", func(ctx context.Context) (addons.Registry, error) {
		return s.svc.Addons.Registry(ctx, s.refreshingKey("registry"))
	})
	confirming := s.pluginConfirmingSignal()
	pending := s.pluginPendingSignal()
	pendingSource := s.pluginSourceSignal()
	sel := ui.NewSignal(selected)
	ui.Watch(sel.Get, func(v, prev int) {
		if v != prev && v >= 0 && v < len(marketTabs) {
			s.router.Replace("/marketplace/" + marketTabs[v])
		}
	})
	s.pageScroll(func() {
		local := s.inv.Themes
		var community []addons.Entry
		pluginCount := -1
		if reg.done && reg.err == nil {
			local, community = s.marketThemes(reg.value)
			pluginCount = len(reg.value.Plugins)
		}
		counts := []int{len(local) + len(community), pluginCount}
		s.pageHeaderCounts(locales.MarketplaceTitle(), marketTabLabels(), counts, sel)
		kind, entries := addons.KindTheme, community
		if selected == 1 {
			kind, entries = addons.KindPlugin, reg.value.Plugins
		} else {
			s.themeCards(local)
			if reg.done && reg.err == nil && len(entries) == 0 {
				return
			}
		}
		ui.Row().Style(style.Align(style.Center), style.Margin(0, 0, 24, 0), style.Gap(12)).Children(func() {
			ui.RichText(func() {
				ui.Text(locales.MarketplaceCommunity())
				if src := reg.value.SourceURL; src == "" || src == settings.DefaultRegistryURL || src == settings.LegacyRegistryURL {
					s.linkOf(locales.MarketplaceShareYours(), settings.MarketplaceShareURL)
				}
				ui.Text(locales.MarketplaceShareEnd())
			}).Style(style.Grow(1), style.FontSize(k.smallSize()), style.TextColor(k.muted))
			if kind == addons.KindPlugin {
				refresh := s.button("marketplace-refresh", locales.MarketplaceRefresh(), false).Disabled(func() bool { return !reg.done || reg.refreshing })
				refresh.OnClick(func() {
					if reg.refresh() {
						s.syncRefreshState()
					}
				})
			}
		})
		switch {
		case !reg.done:
			s.loading()
			return
		case errors.Is(reg.err, app.ErrMarketplaceOff):
			s.emptyLine(locales.MarketplaceOff())
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				link := s.linkOf(k.sentence(locales.MarketplaceManageSource()), "").Style(style.FontSize(k.smallSize()))
				link.OnClick(func() {
					s.navigate("/settings/plugins")
				})
			})
			return
		case reg.err != nil:
			s.problem(reg.err, func() { s.forget("registry") })
			return
		}
		if len(entries) == 0 {
			s.emptyLine(locales.MarketplaceNothingHere())
			return
		}
		ui.Row().Style(style.Wrap(true), style.Gap(10), style.Align(style.Stretch)).Children(func() {
			for _, e := range entries {
				s.marketCard(kind, e, reg.value.BaseURL, reg.value.SourceURL, confirming, pending, pendingSource)
			}
		})
	})
	ui.Show(confirming, func() {
		s.dialog(confirming, dialogOptions{key: "install-plugin", title: locales.MarketplaceInstallTitle(pending.Peek().Name), width: 480, alert: true}, func() {
			ui.Text(func() string { return locales.MarketplaceInstallTitle(pending.Get().Name) }).Style(style.FontWeight(style.Bold))
			ui.Text(func() string { return warningOf(pending.Get()) }).Style(style.FontSize(s.lk.bodySize()))
		}, func() {
			s.dialogButton("install-plugin-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
				confirming.Set(false)
			})
			s.dialogButton("install-plugin-ok", locales.MarketplaceInstall(), true).AutoFocus().OnClick(func() {
				confirming.Set(false)
				e, src := pending.Peek(), pendingSource.Peek()
				s.install(addons.KindPlugin, e, src)
			})
		})
	})
}

func (s *shell) pluginConfirmingSignal() *ui.Signal[bool] {
	if s.pluginConfirm == nil {
		s.pluginConfirm = ui.NewSignal(false)
		ui.Watch(s.pluginConfirm.Get, func(on, _ bool) { s.confirmingPlugin = on })
	}
	return s.pluginConfirm
}

func (s *shell) pluginPendingSignal() *ui.Signal[addons.Entry] {
	if s.pluginPending == nil {
		s.pluginPending = ui.NewSignalFunc(addons.Entry{}, nil)
		ui.WatchFunc(s.pluginPending.Get, func(v, _ addons.Entry) { s.pluginToInstall = v }, nil)
	}
	return s.pluginPending
}

func (s *shell) pluginSourceSignal() *ui.Signal[string] {
	if s.pluginSourceSig == nil {
		s.pluginSourceSig = ui.NewSignal("")
		ui.Watch(s.pluginSourceSig.Get, func(v, _ string) { s.pluginSource = v })
	}
	return s.pluginSourceSig
}

func (s *shell) promptPluginInstall(e addons.Entry, source string) {
	s.pluginPendingSignal().Set(e)
	s.pluginSourceSignal().Set(source)
	s.pluginConfirmingSignal().Set(true)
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
func (s *shell) marketCard(kind addons.Kind, e addons.Entry, baseURL, sourceURL string, confirming *ui.Signal[bool], pending *ui.Signal[addons.Entry], pendingSource *ui.Signal[string]) {
	k := &s.lk
	installedVersion, builtin, has := s.installed(kind, e.ID)
	outdated := has && !builtin && mygo.CompareUpdateVersions(e.Version, installedVersion) > 0
	versionLabel := e.Version
	if has {
		versionLabel = locales.MarketplaceInstalled(installedVersion)
	}
	login := kind == addons.KindPlugin && !has && s.pluginSupportsQRLogin(e)
	width := float32(300)
	if s.phone.on {
		width = s.catalogWidth()
	}
	card := ui.Column().Key(string(kind)+"-"+e.ID).Style(style.Width(width), style.BorderWidth(1), style.BorderColor(k.border), style.Radius(k.radius), style.Overflow(style.Clip))
	current := kind == addons.KindTheme && has && s.set.ActiveTheme(k.systemDark) == e.ID
	if current {
		card.Style(style.BorderWidth(3), style.BorderColor(k.accent))
	}
	card.Children(func() {
		previewAttrs := []style.Attr{style.Height(120), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center)}
		if kind == addons.KindTheme {
			if bg, ok := parseColor(e.Colors["bg"]); ok {
				previewAttrs = append(previewAttrs, style.Background(col(bg)))
			}
		} else {
			previewAttrs = append(previewAttrs, style.Background(k.surface2))
		}
		if s.phone.on {
			previewAttrs = append(previewAttrs, style.Height(80))
		}
		preview := ui.Box().Key("preview").Style(previewAttrs...)
		shows := preview.InView(ui.InViewOptions{})
		preview.Children(func() {
			switch {
			case kind == addons.KindPlugin:
				brandFallback := func() {
					if src := marketSourceIcon(e.Source); src != nil {
						ui.Image(func() ui.ImageSource { return src }).Style(style.Width(52), style.Height(52), style.ClipInset(style.Inset{Radius: 11}))
					} else {
						ui.Icon(icon("puzzle")).Style(style.FontSize(40), style.TextColor(k.muted))
					}
				}
				if e.Icon != "" {
					ui.Show(func() bool { return shows.Get() }, func() {
						key := e.Checksums[e.Icon]
						if key == "" {
							key = e.Version
						}
						iconURL := baseURL + e.Path + "/" + e.Icon + "?v=" + key
						ui.Dynamic(func() {
							if image := s.art.watch(iconURL, s.artPixels(52)); image != nil {
								ui.Image(image).Style(style.Width(52), style.Height(52), style.ClipInset(style.Inset{Radius: 11}))
								return
							}
							brandFallback()
						})
					}, brandFallback)
				} else {
					brandFallback()
				}
			case e.Preview != "":
				// Only a preview in view downloads, and tries again.
				ui.Show(func() bool { return shows.Get() }, func() {
					ui.Dynamic(func() {
						if b := s.art.watch(baseURL+e.Path+"/"+e.Preview, 600); b != nil {
							ui.Image(b).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
						}
					})
				})
			default:
				ui.Row().Style(style.Gap(4)).Children(func() {
					for i := 1; i <= 4; i++ {
						if t, ok := parseColor(e.Colors["tile-"+count(i)]); ok {
							ui.Box().Style(style.Width(22), style.Height(22), style.Background(col(t)))
						}
					}
				})
			}
		})
		ui.Column().Style(style.Grow(1), style.Padding(16), style.Gap(6)).Children(func() {
			ui.Text(k.words(e.Name)).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.SingleLine(true))
			ui.Text(locales.MarketplaceByAuthor(versionLabel, e.Author)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			if e.Description != "" {
				ui.Text(e.Description).Style(style.FontSize(k.smallSize()), style.MaxLines(3))
			}
			if len(e.Permissions) > 0 {
				ui.Text(k.sentence(locales.MarketplaceAsksForList(strings.Join(e.Permissions, ", ")))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			}
			busy := s.installingAddon == e.ID
			ui.Row().Style(style.Wrap(true), style.Gap(8), style.MarginTop(style.AutoMargin), style.PaddingTop(8)).Children(func() {
				switch {
				case builtin:
					ui.Text(k.sentence(locales.MarketplaceBuiltIn())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				case has && !outdated:
					s.button("remove-"+e.ID, locales.MarketplaceRemove(), false).Disabled(func() bool { return busy }).OnClick(func() {
						s.uninstall(kind, e)
					})
				case kind == addons.KindPlugin && !e.APICompatible(addons.PluginAPI):
					ui.Text(k.sentence(locales.MarketplaceOlder())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				default:
					label := locales.MarketplaceInstall()
					if login {
						label = locales.MarketplaceInstallAndSignIn()
					}
					switch {
					case busy:
						label = locales.MarketplaceInstalling()
					case outdated:
						label = locales.MarketplaceUpdateTo(e.Version)
					}
					s.button("install-"+e.ID, label, true).Disabled(func() bool { return busy }).OnClick(func() {
						installed, found := s.installedPlugin(e)
						if kind == addons.KindPlugin && (!found || e.AddsPermissions(installed.Permissions)) {
							pending.Set(e)
							pendingSource.Set(sourceURL)
							confirming.Set(true)
						} else {
							s.install(kind, e, sourceURL)
						}
					})
				}
				if kind == addons.KindPlugin && has && !builtin {
					p, _ := s.installedPlugin(e)
					s.pluginAccountActions(p, true)
				}
				if has && kind == addons.KindTheme && !current {
					use := s.buttonBase().Label(locales.MarketplaceUse(e.Name)).Style(style.Cursor(style.CursorPointer))
					if s.phone.on {
						use.Style(style.MinHeight(44), style.Padding(0, 10))
					}
					use.OnClick(func() {
						s.chooseTheme(e.ID)
					})
					use.Children(func() {
						ui.Text(k.sentence(locales.MarketplaceUseIt())).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
					})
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
		inv, err := s.svc.Addons.InstallFrom(context.Background(), sourceURL, kind, e)
		installed, found := pluginOfInventory(inv, e.ID)
		source := kind == addons.KindPlugin && found && installed.Source != ""
		s.update(func() {
			s.installingAddon = ""
			if err != nil {
				s.pushNote(noticeOf(err))
				return
			}
			// Rebuild the card from the installed manifests even if the
			// window hasn't received the add-on change notification yet.
			s.refresh()
			message := locales.MarketplaceInstalled(e.Name)
			if had {
				message = locales.MarketplaceUpdated(e.Name)
			}
			if source {
				s.pushNote(notice(message))
				return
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
			s.pushActionToast(use)
		})
		if err == nil && !had && source && marketSourceQRLogin[installed.Source] {
			s.waitForPluginQR(e.ID, installed.Source)
		}
	}()
}

// pluginOfInventory returns the installed manifest of id.
func pluginOfInventory(inv addons.Inventory, id string) (addons.Plugin, bool) {
	for _, p := range inv.Plugins {
		if p.ID == id {
			return p, true
		}
	}
	return addons.Plugin{}, false
}

// pluginLoginSource finds the installed source that manages its own account.
func (s *shell) pluginLoginSource(e addons.Entry) (pluginsources.Entry, bool) {
	for _, src := range s.a.PluginSources().List() {
		if src.Plugin != e.ID {
			continue
		}
		if e.Source != "" && src.ID != e.Source {
			continue
		}
		if src.Auth {
			return src, true
		}
	}
	return pluginsources.Entry{}, false
}

// pluginLoaded reports whether a source of the marketplace plugin is loaded.
func (s *shell) pluginLoaded(e addons.Entry) bool {
	for _, src := range s.a.PluginSources().List() {
		if src.Plugin == e.ID && (e.Source == "" || src.ID == e.Source) {
			return true
		}
	}
	return false
}

// pluginSupportsQRLogin reports whether a marketplace plugin offers QR
// sign-in. A loaded source's declared capability is authoritative; before a
// plugin runs, the known community login sources are recognized.
func (s *shell) pluginSupportsQRLogin(e addons.Entry) bool {
	if src, ok := s.pluginLoginSource(e); ok {
		return src.QR
	}
	if s.pluginLoaded(e) {
		return false
	}
	source := e.Source
	if source == "" {
		source = e.ID
	}
	return marketSourceQRLogin[source]
}

// installedPlugin returns the installed manifest of a marketplace plugin.
func (s *shell) installedPlugin(e addons.Entry) (addons.Plugin, bool) {
	return pluginOfInventory(addons.Inventory{Plugins: s.inv.Plugins}, e.ID)
}

// Use the installed manifest for account actions, even on a custom registry.
func (s *shell) pluginAccountActions(p addons.Plugin, market bool) {
	if slices.Contains(p.Permissions, "sources.provider") {
		if sourceAccount(p.Source) {
			s.providerAccountActions(p, market)
		}
		return
	}
	e := addons.Entry{ID: p.ID, Source: p.Source}
	k := &s.lk
	if src, ok := s.pluginLoginSource(e); ok {
		res := s.pluginAccountStatus(src.Source)
		if res.done && res.err == nil && res.value.SignedIn {
			s.pluginSignOutButton(src)
			if market {
				who := locales.AccountSettingsSignedIn()
				if res.value.Name != "" {
					who = locales.AccountSettingsSignedInAs(res.value.Name)
				}
				ui.Text(who).Style(style.Order(-1), style.Width(style.Fill), style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			}
			return
		}
		if !src.QR {
			return
		}
		b := s.button("login-"+e.ID, locales.AccountSettingsPluginQRSignIn(), false).Disabled(func() bool { return !res.done || s.signingIn != "" })
		b.OnClick(func() {
			s.startPluginQR(src)
		})
		return
	}
	if !market || !s.pluginSupportsQRLogin(e) {
		return
	}
	b := s.button("login-"+e.ID, locales.AccountSettingsPluginQRSignIn(), false).Disabled(func() bool { return s.signingIn != "" })
	b.OnClick(func() {
		s.marketPluginSignIn(e)
	})
}

// Provider sessions are managed by the host.
func (s *shell) providerAccountActions(p addons.Plugin, market bool) {
	label := locales.SettingsTabAccounts()
	if (p.Source == settings.SourceYouTubeMusic || p.Source == "youtube-music") && !s.accounts().YouTube.SignedIn {
		label = locales.AccountSettingsYouTubeSignInButton()
	}
	busy := s.signingIn != ""
	s.link("source-account-"+p.ID, label).Disabled(busy).OnClick(func() { s.openProviderAccount(p.Source) })
	key := "logout-" + p.ID
	var disconnect func()
	switch p.Source {
	case settings.SourceSpotify:
		if s.accounts().Spotify.SignedIn {
			s.button(key, locales.AccountSettingsSignOut(), false).Disabled(busy).OnClick(s.signOutOfSpotify)
		}
	case settings.SourceYouTubeMusic, "youtube-music":
		if yt := s.accounts().YouTube; yt.SignedIn {
			s.button(key, locales.AccountSettingsSignOut(), false).Disabled(busy).OnClick(s.signOutOfYouTube)
			if market && yt.Account != nil && yt.Account.Name != "" {
				ui.Row().Style(style.Order(-1), style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
					if photo := yt.Account.Photo; strings.HasPrefix(photo, "https://") {
						s.cover("youtube-account-photo", []media.Image{{URL: photo}}, 22, true)
					}
					ui.Text(locales.AccountSettingsSignedInAs(yt.Account.Name)).Style(style.MinWidth(0), style.SingleLine(true), style.FontSize(s.lk.captionSize()), style.TextColor(s.lk.muted))
				})
			}
		}
	case settings.SourceNavidrome:
		if s.accounts().Navidrome.SignedIn {
			disconnect = func() { s.account(p.Source, "", s.svc.Accounts.NavidromeLogout) }
		}
	case settings.SourceJellyfin:
		if s.accounts().Jellyfin.SignedIn {
			disconnect = func() { s.account(p.Source, "", s.svc.Accounts.JellyfinLogout) }
		}
	case settings.SourceNAS:
		saved := fetch(s, "nas-account", s.svc.Accounts.NASAccount)
		if saved.err == nil && saved.value.Folder != "" {
			busy = busy || s.nas.cancel != nil
			disconnect = s.disconnectNAS
		}
	}
	if disconnect != nil {
		s.button(key, locales.AccountSettingsDisconnect(), false).Disabled(busy).OnClick(func() {
			s.ask(p.Name, locales.AccountSettingsPluginSignOut(), locales.AccountSettingsDisconnect(), disconnect)
		})
	}
}

// Provider forms use host controls. Neither the marketplace entry nor the
// plugin script receives the session or the contents of the fields.
func (s *shell) openProviderAccount(source string) {
	s.providerForm = source
	if source == settings.SourceNAS {
		s.nas.ensureSignals()
		s.nas.expanded = true
		s.nas.expandedSig.Set(true)
	}
	s.refreshDialogs()
}

func (s *shell) closeProviderAccount() {
	switch s.providerForm {
	case settings.SourceYouTubeMusic, "youtube-music":
		if cancel := s.youtubeLogin.cancel; cancel != nil {
			cancel()
		}
		s.youtubeLogin = youtubeLoginForm{}
	case settings.SourceNavidrome:
		s.navidromePassword = ""
	case settings.SourceJellyfin:
		s.jellyfinToken = ""
	case settings.SourceNAS:
		s.nas.password = ""
	}
	s.providerForm = ""
}

func (s *shell) providerAccountDialog() {
	source := s.providerForm
	if source == "" {
		return
	}
	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(on, prev bool) {
		if !on && prev && s.providerForm == source {
			s.closeProviderAccount()
		}
	})
	options := dialogOptions{key: "provider-account", title: locales.SettingsTabAccounts(), width: 760}
	login := s.youtubeFormOpen() && !s.accounts().YouTube.SignedIn
	if login {
		options.title, options.width = locales.AccountSettingsYouTubeSignInTitle(), 460
	}
	s.dialog(open, options, func() {
		if login {
			s.youtubeLoginBody()
			return
		}
		switch source {
		case settings.SourceYouTubeMusic, "youtube-music":
			s.youtubeAccount(s.accounts().YouTube)
		case settings.SourceSpotify:
			s.spotifyAccount(s.accounts().Spotify)
		case settings.SourceNavidrome:
			s.navidromeAccount(s.accounts().Navidrome)
		case settings.SourceJellyfin:
			s.jellyfinAccount(s.accounts().Jellyfin)
		case settings.SourceNAS:
			s.nasSettings()
		}
	}, func() {
		if login && s.youtubeLogin.page != "" && s.signingIn == "" {
			s.dialogButton("youtube-back", locales.WelcomeBack(), false).OnClick(func() {
				if s.youtubeLogin.page == "paste" {
					s.youtubeLoginPage("more")
				} else {
					s.youtubeLoginPage("")
				}
			})
		}
		s.dialogButton("provider-close", locales.TrackInfoClose(), false).OnClick(func() { open.Set(false) })
	})
}

// marketPluginSignIn enables an installed login plugin and opens its QR
// sign-in once its source registers.
func (s *shell) marketPluginSignIn(e addons.Entry) {
	p, ok := s.installedPlugin(e)
	if !ok {
		return
	}
	source := p.Source
	if source == "" {
		source = e.Source
	}
	if slices.Contains(s.set.EnabledPlugins, p.ID) {
		s.waitForPluginQR(p.ID, source)
		return
	}
	s.enablePluginThen(p, true, func() { s.waitForPluginQR(p.ID, source) })
}

// waitForPluginQR waits for an enabled plugin to register its source, then
// opens QR sign-in unless its account is already signed in.
func (s *shell) waitForPluginQR(pluginID, sourceID string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for {
			reg := s.a.PluginSources()
			found := false
			var entry pluginsources.Entry
			for _, src := range reg.List() {
				if src.Plugin != pluginID {
					continue
				}
				if sourceID != "" && src.ID != sourceID {
					continue
				}
				entry, found = src, true
				if src.Auth && src.QR {
					break
				}
			}
			if found {
				if !entry.Auth || !entry.QR {
					return
				}
				if st, err := reg.Account(ctx, entry.Source); err == nil && st.SignedIn {
					return
				}
				s.update(func() { s.startPluginQR(entry) })
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(25 * time.Millisecond):
			}
		}
	}()
}

// uninstall removes an add-on, after making sure nothing uses it.
func (s *shell) uninstall(kind addons.Kind, e addons.Entry) {
	if _, err := s.svc.Addons.Uninstall(kind, e.ID); err != nil {
		s.pushNote(noticeOf(err))
		return
	}
	if kind == addons.KindTheme && s.set.Theme == e.ID {
		s.set.Theme = "mix"
		s.save()
	}
	s.refresh()
	s.pushNote(notice(locales.MarketplaceRemoved(e.Name)))
}
