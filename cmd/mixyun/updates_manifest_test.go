package main

import (
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// TestUpdateMissingManifest checks that when the updater is enabled on this
// copy but the newest release carries no update manifest for this platform,
// About and the update offer dialog offer its download instead of Install,
// and explain why in plain words in English and Simplified Chinese (#98).
func TestUpdateMissingManifest(t *testing.T) {
	u := app.UpdateStatus{Enabled: true, Kind: "archive"}
	withFile := app.Release{
		Version:  "0.9.0",
		Newer:    true,
		Date:     "2026-12-09T12:57:00Z",
		Page:     "https://github.com/Mixyun/mixyun/releases/tag/v0.9.0",
		Download: "https://github.com/Mixyun/mixyun/releases/download/v0.9.0/mixmusic-0.9.0-linux-amd64.tar.gz",
		File:     "mixmusic-0.9.0-linux-amd64.tar.gz",
	}
	noFile := app.Release{
		Version: "0.9.0",
		Newer:   true,
		Date:    "2026-12-09T12:57:00Z",
		Page:    "https://github.com/Mixyun/mixyun/releases/tag/v0.9.0",
	}
	installable := withFile
	installable.Installable = true

	prev := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return prev }) })

	for _, lang := range []string{"en", "zh-Hans"} {
		t.Run(lang, func(t *testing.T) {
			i18n.SetLocaleFunc(func() string { return lang })
			s := newTestShell(t)

			about := func() *ui.Tester {
				tt := ui.NewTester(func() {
					s.releaseRow(u)
				}, 1200, 800)
				tt.Frame()
				return tt
			}
			// Settings › About: missing manifest with a download file.
			s.loads["release"] = &loaded[app.Release]{done: true, value: withFile}
			tt := about()
			if !tt.HasText(locales.UpdatesDownloadArchive()) {
				t.Errorf("About without manifest does not offer download: %q", tt.Texts())
			}
			if tt.HasText(locales.UpdatesInstallVersion("0.9.0")) {
				t.Errorf("About without manifest offers Install: %q", tt.Texts())
			}
			if !tt.HasText(locales.UpdatesReplaceNoManifest(withFile.File)) {
				t.Errorf("About without manifest lacks plain explanation: %q", tt.Texts())
			}

			// Settings › About: missing manifest and no download file.
			s.loads["release"] = &loaded[app.Release]{done: true, value: noFile}
			tt = about()
			if tt.HasText(locales.UpdatesInstallVersion("0.9.0")) || tt.HasText(locales.UpdatesDownloadArchive()) {
				t.Errorf("About without manifest or file offers install/download: %q", tt.Texts())
			}
			if !tt.HasText(locales.UpdatesNoManifest()) {
				t.Errorf("About without manifest or file lacks plain explanation: %q", tt.Texts())
			}

			// Settings › About: release with manifest offers Install.
			s.loads["release"] = &loaded[app.Release]{done: true, value: installable}
			tt = about()
			if !tt.HasText(locales.UpdatesInstallVersion("0.9.0")) {
				t.Errorf("About with manifest does not offer Install: %q", tt.Texts())
			}
			if tt.HasText(locales.UpdatesDownloadArchive()) {
				t.Errorf("About with manifest offers download instead of Install: %q", tt.Texts())
			}

			offer := func() *ui.Tester {
				dt := ui.NewTester(func() {
					s.updateOfferWith(u)
				}, 1200, 800)
				dt.Frame()
				return dt
			}
			// Update offer dialog: missing manifest offers download and plain hint.
			s.setOffer(&withFile)
			dt := offer()
			if !dt.HasText(locales.UpdatesDownloadArchive()) {
				t.Errorf("offer without manifest does not offer download: %q", dt.Texts())
			}
			if dt.HasText(locales.UpdateOfferInstall("0.9.0")) {
				t.Errorf("offer without manifest offers Install: %q", dt.Texts())
			}
			if !dt.HasText(locales.UpdatesReplaceNoManifest(withFile.File)) {
				t.Errorf("offer without manifest lacks plain explanation: %q", dt.Texts())
			}

			// Update offer dialog: release with manifest offers Install.
			s.setOffer(&installable)
			dt = offer()
			if !dt.HasText(locales.UpdateOfferInstall("0.9.0")) {
				t.Errorf("offer with manifest does not offer Install: %q", dt.Texts())
			}
			if dt.HasText(locales.UpdatesDownloadArchive()) {
				t.Errorf("offer with manifest offers download instead of Install: %q", dt.Texts())
			}
		})
	}
}
