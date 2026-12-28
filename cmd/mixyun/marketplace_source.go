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
	busy := ui.NewSignal(s.registryBusy)
	d := s.registryDraft()
	text := ui.NewSignal(d.text)
	s.group(locales.MarketplaceSourceGroup(), func() {
		s.helpRow(locales.MarketplaceSource(), locales.MarketplaceRemoteAbout(), func() {
			on := ui.NewSignal(!s.set.RegistryOff)
			s.pointerKeys(ui.Switch(on, "").Label(locales.MarketplaceRemote())).Disabled(busy).OnChange(func() {
				s.set.RegistryOff = !on.Peek()
				s.save()
				s.forget("registry")
			})
		}, "remote marketplace registry off disable")
		current := st.URL
		if st.Off {
			current = locales.MarketplaceRegistryOff()
		} else {
			current = locales.MarketplaceRegistryCurrent(st.URL)
		}
		s.rowOf(locales.MarketplaceRegistryURL(), current, func() {
			keyboard(ui.TextInput(text), fieldURL).Key(registryURLKey).Placeholder("https://example.com/registry.json").Style(style.Width(320)).Label(locales.MarketplaceRegistryURL()).OnChange(func() {
				d.text = text.Peek()
			})
		}, func() bool { return !st.Off && text.Get() == st.URL && s.helpHidden() }, "registry url directory https source")
		if !st.Off && st.URL == settings.LegacyRegistryURL {
			s.hint(locales.MarketplaceLegacyRegistry())
		}
		s.found("", locales.MarketplaceRegistryVerify()+" "+locales.MarketplaceRegistryUse()+" verify use registry switch", func() {
			s.marketplaceRegistryButtons(text, busy, d)
		})
	})
}

func (s *shell) marketplaceRegistryButtons(text *ui.Signal[string], busy *ui.Signal[bool], d *draft) {
	ui.Row().Style(style.Padding(12, 0), style.Gap(8)).Children(func() {
		disabled := func() bool {
			return busy.Get() || strings.TrimSpace(text.Get()) == ""
		}
		s.button("registry-verify", locales.MarketplaceRegistryVerify(), false).Disabled(disabled).OnClick(func() {
			d.text = strings.TrimSpace(text.Peek())
			s.checkRegistry(d.text, false, busy, text)
		})
		s.button("registry-use", locales.MarketplaceRegistryUse(), true).Disabled(disabled).OnClick(func() {
			d.text = strings.TrimSpace(text.Peek())
			s.checkRegistry(d.text, true, busy, text)
		})
	})
}

func (s *shell) checkRegistry(addr string, use bool, busy *ui.Signal[bool], text *ui.Signal[string]) {
	s.registryBusy = true
	busy.Set(true)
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
			busy.Set(false)
			if err != nil {
				s.pushNote(noticeOf(err))
				return
			}
			if use {
				s.registryDraft().text = addr
				text.Set(addr)
				s.forget("registry")
				s.refresh()
				s.pushNote(notice(locales.MarketplaceRegistrySwitched()))
			} else {
				s.pushNote(notice(locales.MarketplaceRegistryVerified(count(len(r.Themes)), count(len(r.Plugins)))))
			}
		})
	}()
}
