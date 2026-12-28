package main

// What the user chose the window shows: the music sources on, and the
// sidebar's pages.

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() {
	addSettings("appearance", 50, (*shell).sidebarSettings)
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
	case settings.SourceSpotify, settings.SourceYouTubeMusic, "youtube-music",
		settings.SourceJellyfin, settings.SourceNAS, settings.SourceNavidrome:
		return true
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
		s.helpHint(locales.SidebarAbout())
		for _, n := range nav {
			if !slices.Contains(settings.SidebarPages, n.id) {
				continue
			}
			shown := !slices.Contains(s.set.SidebarHidden, n.id)
			name := n.label()
			s.row(name, "", func() {
				shownSig := ui.NewSignal(shown)
				s.switchOf(shownSig).Key("sidebar-" + n.id).Label(name).OnChange(func() {
					shown := shownSig.Peek()
					hidden := slices.DeleteFunc(slices.Clone(s.set.SidebarHidden), func(id string) bool { return id == n.id })
					if !shown {
						hidden = append(hidden, n.id)
					}
					s.set.SidebarHidden = hidden
					s.save()
				})
			}, "sidebar", "rail", "page")
		}
		// shortcut: the pages show and hide but keep their order; a drag order with upstream's fzn0x/mixmusic#588.
		s.resetRow("sidebar-reset", locales.SidebarResetAbout(), len(s.set.SidebarHidden) > 0, func() { s.set.SidebarHidden = []string{} })
	})
}

// resetRow puts a part of the settings back as a new install has it, by
// reset, once changed tells it isn't.
func (s *shell) resetRow(key, about string, changed bool, reset func()) {
	s.plainRow(locales.CustomizeReset(), about, func() {
		s.button(key, locales.CustomizeResetButton(), false).Disabled(!changed).OnClick(func() {
			reset()
			s.save()
		})
	}, "default")
}
