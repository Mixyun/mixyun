package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSourcesMovedToMarketplaceAndPlugins removes the standalone Settings
// › Sources page, redirects old links to the marketplace's Sources tab, and
// keeps the built-in sources manageable offline from both new entries.
func TestSourcesMovedToMarketplaceAndPlugins(t *testing.T) {
	if slices.Contains(settingsTabs, "sources") {
		t.Fatalf("settings still has a standalone sources section: %v", settingsTabs)
	}
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2200)
	show(s, tt, "/settings/sources")
	if s.router.Path() != "/marketplace/sources" {
		t.Fatalf("old sources path = %q, want /marketplace/sources", s.router.Path())
	}
	for _, want := range []string{s.lk.words(locales.SourcesGroup()), sourceLabel(settings.SourceYouTubeMusic), sourceLabel(settings.SourceNAS), locales.MarketplaceBuiltIn(), locales.SettingsTabAccounts()} {
		if !tt.HasText(want) {
			t.Errorf("Marketplace › Sources lacks %q: %q", want, tt.Texts())
		}
	}
	if got := s.loads["registry"]; got != nil {
		t.Errorf("opening built-in sources fetched the registry: %#v", got)
	}

	// The last source on cannot be turned off from the new entry.
	for _, key := range settings.MusicSources[1:] {
		if s.set.SourceOn(key) {
			clickSwitch(t, s, tt, sourceLabel(key))
		}
	}
	for _, key := range settings.MusicSources[1:] {
		if s.set.SourceOn(key) {
			t.Fatalf("%s did not turn off: %v", key, s.set.SourcesOff)
		}
	}
	clickSwitch(t, s, tt, sourceLabel(settings.MusicSources[0]))
	if !s.set.SourceOn(settings.MusicSources[0]) {
		t.Fatal("the last source on was turned off")
	}

	// Account-bearing sources navigate to account settings.
	show(s, tt, "/marketplace/sources")
	click(t, s, tt, locales.SettingsTabAccounts())
	if s.router.Path() != "/settings/accounts" {
		t.Fatalf("source account link went to %q", s.router.Path())
	}

	// Plugin management also keeps the sources area, and Settings search
	// finds it there.
	show(s, tt, "/settings/plugins")
	if !tt.HasText(s.lk.words(locales.SourcesGroup())) || !tt.HasText(sourceLabel(settings.SourceJellyfin)) {
		t.Fatalf("Settings › Plugins lacks the sources area: %q", tt.Texts())
	}
	show(s, tt, settingsPath("", "music sources"))
	if !tt.HasText(s.lk.words(locales.SourcesGroup())) {
		t.Fatalf("settings search doesn't find music sources: %q", tt.Texts())
	}

	// The new sources page works offline / with the remote marketplace off.
	s.set.RegistryOff = true
	s.save()
	show(s, tt, "/marketplace/sources")
	if !tt.HasText(sourceLabel(settings.SourceYouTubeMusic)) || tt.HasText(locales.MarketplaceOff()) {
		t.Fatalf("offline source management unavailable: %q", tt.Texts())
	}
	if s.loads["registry"] != nil {
		t.Errorf("offline sources page fetched the registry: %#v", s.loads["registry"])
	}

	// Narrow phone layout renders the same controls.
	asDevice(t, "android", 390, 844)
	ps := newTestShell(t)
	pt := testerOf(t, ps, 390, 2400)
	show(ps, pt, "/marketplace/sources")
	if !pt.HasText(sourceLabel(settings.SourceJellyfin)) || !pt.HasText(locales.MarketplaceBuiltIn()) {
		t.Fatalf("phone sources page lacks controls: %q", pt.Texts())
	}
}
