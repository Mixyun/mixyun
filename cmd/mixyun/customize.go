package main

// What the user chose the window shows: the music sources on, and the
// sidebar's pages.

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() {
	addSettings("appearance", 50, (*shell).sidebarSettings)
}

// sourceLabel names the music source of key, of settings.MusicSources.
func sourceLabel(key string) string {
	switch key {
	case settings.SourceSpotify:
		return "Spotify"
	case settings.SourceYouTubeMusic:
		return "YouTube Music"
	case settings.SourceYouTube:
		return locales.SourcesYouTube()
	case settings.SourceFiles:
		return locales.SourcesFiles()
	case settings.SourceNAS:
		return "NAS"
	case settings.SourceJellyfin:
		return "Jellyfin"
	}
	return locales.LibraryPodcasts()
}

// sourceOn tells whether the music source of the service src is on; what
// is no service's, as the user's own, always is.
func (s *shell) sourceOn(src media.Source) bool {
	return s.set.MediaOn(src)
}

// sourceAccount tells whether the source has an account or connection form in
// Settings › Accounts.
func sourceAccount(key string) bool {
	switch key {
	case settings.SourceSpotify, settings.SourceYouTubeMusic,
		settings.SourceYouTube,
		settings.SourceJellyfin, settings.SourceNAS:
		return true
	}
	return false
}

// sourceSettings turn the music sources on and off, in the marketplace's
// Sources section and in Settings › Plugins. The built-in sources are not
// removable, and the last one on can't go.
func (s *shell) sourceSettings() {
	k := &s.lk
	s.group(locales.SourcesGroup(), func() {
		s.hint(locales.SourcesAbout())
		for _, key := range settings.MusicSources {
			on := s.set.SourceOn(key)
			last := on && s.set.SourcesOffCount() == len(settings.MusicSources)-1
			// Spotify's songs play matched on YouTube Music, which matching
			// still searches while it's off.
			about := ""
			if !on && s.set.SourceOn(settings.SourceSpotify) && key == settings.SourceYouTubeMusic {
				about = locales.SourcesMatchNote()
			}
			name := sourceLabel(key)
			s.row(name, about, func() {
				if !s.welcome.open && sourceAccount(key) {
					if s.link("source-account-"+key, locales.SettingsTabAccounts()) {
						s.navigate("/settings/accounts")
					}
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.sentence(locales.MarketplaceBuiltIn())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(&on).Label(name).Disabled(last).Changed() {
					off := slices.DeleteFunc(slices.Clone(s.set.SourcesOff), func(k string) bool { return k == key })
					if !on {
						off = append(off, key)
					}
					s.set.SourcesOff = off
					if key == settings.SourceNAS && !on {
						s.stopNASRequests()
					}
					s.save()
				}
			}, "source", "service", "built in", "built-in", "accounts")
		}
		// shortcut: the sources keep a fixed order, in All and for the matcher; a drag order once users ask which comes first.
		s.resetRow("sources-reset", locales.SourcesResetAbout(), s.sourcesChanged(), func() {
			s.set.SourcesOff = []string{}
		})
	})
}

// sourcesChanged tells whether any music source is turned off.
func (s *shell) sourcesChanged() bool {
	for _, key := range settings.MusicSources {
		if !s.set.SourceOn(key) {
			return true
		}
	}
	return false
}

// railPages are the pages of nav the sidebar shows: not those the user
// hid, nor Explore, which is YouTube Music's alone, while it's off.
func (s *shell) railPages() []navItem {
	var out []navItem
	for _, n := range nav {
		if slices.Contains(s.set.SidebarHidden, n.id) || n.id == "explore" && !s.set.SourceOn(settings.SourceYouTubeMusic) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// sidebarSettings show and hide the sidebar's pages that may go, in
// Settings › Appearance.
func (s *shell) sidebarSettings() {
	if onPhone { // which has no sidebar: its tabs are fixed
		return
	}
	s.group(locales.SidebarGroup(), func() {
		s.hint(locales.SidebarAbout())
		for _, n := range nav {
			if !slices.Contains(settings.SidebarPages, n.id) {
				continue
			}
			shown := !slices.Contains(s.set.SidebarHidden, n.id)
			name := n.label()
			s.row(name, "", func() {
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(&shown).Label(name).Changed() {
					hidden := slices.DeleteFunc(slices.Clone(s.set.SidebarHidden), func(id string) bool { return id == n.id })
					if !shown {
						hidden = append(hidden, n.id)
					}
					s.set.SidebarHidden = hidden
					s.save()
				}
			}, "sidebar", "rail", "page")
		}
		// shortcut: the pages show and hide but keep their order; a drag order with upstream's fzn0x/mixmusic#588.
		s.resetRow("sidebar-reset", locales.SidebarResetAbout(), len(s.set.SidebarHidden) > 0, func() { s.set.SidebarHidden = []string{} })
	})
}

// resetRow puts a part of the settings back as a new install has it, by
// reset, once changed tells it isn't.
func (s *shell) resetRow(key, about string, changed bool, reset func()) {
	s.row(locales.CustomizeReset(), about, func() {
		s.button(key, locales.CustomizeResetButton(), false).Disabled(!changed).OnClick(func() {
			reset()
			s.save()
		})
	}, "default")
}
