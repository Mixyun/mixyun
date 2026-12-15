package main

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

const registryURLKey = "registry-url"

func (s *shell) registryDraft() *draft {
	d := s.drafts[registryURLKey]
	if d == nil {
		d = &draft{text: s.set.RegistryURL}
		s.drafts[registryURLKey] = d
	}
	return d
}

// marketplaceSourceSettings lets the user view the registry source, verify
// and switch to an HTTPS registry, and turn the remote marketplace off
// without touching installed add-ons or their data.
func (s *shell) marketplaceSourceSettings(c *ui.Context) {
	st := s.svc.Addons.Marketplace()
	s.group(c, locales.MarketplaceSourceGroup(), func() {
		s.row(c, locales.MarketplaceSource(), locales.MarketplaceRemoteAbout(), func() {
			on := !s.set.RegistryOff
			if s.switchOf(c.Key("marketplace-on"), &on).Label(locales.MarketplaceRemote()).Disabled(s.registryBusy).Changed() {
				s.set.RegistryOff = !on
				s.save()
				s.forget("registry")
			}
		}, "remote marketplace registry off disable")
		current := st.URL
		if st.Off {
			current = locales.MarketplaceRegistryOff()
		} else {
			current = locales.MarketplaceRegistryCurrent(st.URL)
		}
		s.row(c, locales.MarketplaceRegistryURL(), current, func() {
			d := s.registryDraft()
			keyboard(ui.TextInput(c.Key(registryURLKey), &d.text), fieldURL).Placeholder("https://example.com/registry.json").Width(320).Label(locales.MarketplaceRegistryURL())
		}, "registry url directory https source")
		if !st.Off && st.URL == settings.LegacyRegistryURL {
			s.hint(c, locales.MarketplaceLegacyRegistry())
		}
		s.found(c, "", locales.MarketplaceRegistryVerify()+" "+locales.MarketplaceRegistryUse()+" verify use registry switch", func() {
			ui.Row(c).Padding(12, 0).Gap(8).Children(func() {
				addr := strings.TrimSpace(s.registryDraft().text)
				busy := s.registryBusy
				if s.button(c, "registry-verify", locales.MarketplaceRegistryVerify(), false).Disabled(busy || addr == "").Clicked() {
					s.checkRegistry(addr, false)
				}
				if s.button(c, "registry-use", locales.MarketplaceRegistryUse(), true).Disabled(busy || addr == "").Clicked() {
					s.checkRegistry(addr, true)
				}
			})
		})
	})
}

func (s *shell) checkRegistry(addr string, use bool) {
	s.registryBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var r addons.Registry
		var err error
		if use {
			r, err = s.svc.Addons.UseRegistry(ctx, addr)
		} else {
			r, err = s.svc.Addons.VerifyRegistry(ctx, addr)
		}
		s.update(func() {
			s.registryBusy = false
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			if use {
				s.registryDraft().text = addr
				s.forget("registry")
				s.refresh()
				s.notes = append(s.notes, notice(locales.MarketplaceRegistrySwitched()))
			} else {
				s.notes = append(s.notes, notice(locales.MarketplaceRegistryVerified(count(len(r.Themes)), count(len(r.Plugins)))))
			}
		})
	}()
}
