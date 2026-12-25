package main

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
func (s *shell) marketplaceSourceSettings() {
	st := s.svc.Addons.Marketplace()
	s.group(locales.MarketplaceSourceGroup(), func() {
		s.row(locales.MarketplaceSource(), locales.MarketplaceRemoteAbout(), func() {
			on := !s.set.RegistryOff
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&on).Label(locales.MarketplaceRemote()).Disabled(s.registryBusy).Changed() {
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
		s.row(locales.MarketplaceRegistryURL(), current, func() {
			d := s.registryDraft()
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&d.text).Key(registryURLKey), fieldURL).Placeholder("https://example.com/registry.json").Style(style.Width(320)).Label(locales.MarketplaceRegistryURL())
		}, "registry url directory https source")
		if !st.Off && st.URL == settings.LegacyRegistryURL {
			s.hint(locales.MarketplaceLegacyRegistry())
		}
		s.found("", locales.MarketplaceRegistryVerify()+" "+locales.MarketplaceRegistryUse()+" verify use registry switch", func() {
			ui.Row().Style(style.Padding(12, 0), style.Gap(8)).Children(func() {
				addr := strings.TrimSpace(s.registryDraft().text)
				busy := s.registryBusy
				s.button("registry-verify", locales.MarketplaceRegistryVerify(), false).Disabled(busy || addr == "").OnClick(func() {
					s.checkRegistry(addr, false)
				})
				s.button("registry-use", locales.MarketplaceRegistryUse(), true).Disabled(busy || addr == "").OnClick(func() {
					s.checkRegistry(addr, true)
				})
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
