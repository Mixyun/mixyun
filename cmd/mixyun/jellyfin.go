package main

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// jellyfinAccount configures a Jellyfin server with its API token and
// chooses one of its read-only music libraries.
func (s *shell) jellyfinAccount(c *ui.Context, jf app.JellyfinAccount) {
	s.group(c, "Jellyfin", func() {
		if jf.SignedIn {
			s.row(c, locales.AccountSettingsJellyfinSignedIn(), jf.Server, func() {
				if s.button(c, "jellyfin-out", locales.AccountSettingsDisconnect(), false).Clicked() {
					s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.JellyfinLogout(ctx) })
				}
			}, "jellyfin sign out, disconnect")
			if jf.UserName != "" || jf.UserID != "" {
				user := jf.UserName
				if user == "" {
					user = jf.UserID
				}
				s.row(c, locales.AccountSettingsJellyfinUser(), user, func() {})
			} else {
				s.hint(c, locales.AccountSettingsJellyfinUserTokenNeeded())
			}
			libs := fetch(s, "jellyfin:libraries", s.svc.Accounts.JellyfinLibraries)
			switch {
			case !libs.done:
				s.loading(c)
			case libs.err != nil:
				s.problem(c, libs.err, func() { s.forget("jellyfin:libraries") })
			case len(libs.value) == 0:
				s.hint(c, locales.AccountSettingsJellyfinNoLibraries())
			default:
				s.row(c, locales.AccountSettingsJellyfinLibraries(), locales.AccountSettingsJellyfinLibrariesDesc(), func() {})
				for i, lib := range libs.value {
					selected := lib.ID == jf.LibraryID
					label := lib.Name
					if selected {
						label = locales.AccountSettingsJellyfinSelectedLabel(lib.Name)
					}
					s.row(c, label, lib.ID, func() {
						if s.button(c, "jellyfin-library-"+count(i), locales.AccountSettingsJellyfinUse(lib.Name), false).Disabled(selected).Clicked() {
							id := lib.ID
							s.account("jellyfin-library", locales.AccountSettingsJellyfinLibrarySelected(), func(ctx context.Context) error {
								return s.svc.Accounts.JellyfinSelectLibrary(ctx, id)
							})
						}
					})
				}
			}
			if jf.LibraryName != "" {
				s.hint(c, locales.AccountSettingsJellyfinSelected(jf.LibraryName))
			}
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(c, locales.AccountSettingsJellyfinConnect(), locales.AccountSettingsJellyfinForm(), func() {
			s.row(c, locales.AccountSettingsJellyfinServer(), "", func() {
				keyboard(ui.TextInput(c.Key("jellyfin-server"), &s.jellyfinServer), fieldURL).Placeholder("https://media.example.com").Width(260).Label(locales.AccountSettingsJellyfinServer())
			})
			s.row(c, locales.AccountSettingsJellyfinToken(), "", func() {
				keyboard(ui.TextInput(c.Key("jellyfin-token"), &s.jellyfinToken), fieldCode).Password().Width(260).Label(locales.AccountSettingsJellyfinToken())
			})
			busy := s.signingIn == "jellyfin"
			label := locales.AccountSettingsJellyfinConnect()
			if busy {
				label = locales.AccountSettingsJellyfinWaiting()
			}
			ui.Row(c).Padding(12, 0).Children(func() {
				server, token := strings.TrimSpace(s.jellyfinServer), strings.TrimSpace(s.jellyfinToken)
				if s.button(c, "jellyfin-in", label, true).Disabled(busy || server == "" || token == "").Clicked() {
					s.account("jellyfin", locales.AccountSettingsJellyfinConnected(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.JellyfinConnect(ctx, server, token)
						return err
					})
				}
			})
			s.hint(c, locales.AccountSettingsJellyfinHint())
		})
	})
}

// jellyfinLibrary shows the playlists of the connected Jellyfin user. An
// API key with no user keeps library search and playback, and here says a
// user access token is needed.
func (s *shell) jellyfinLibrary(c *ui.Context) {
	col := s.svc.Collection
	noneAlbums := func(context.Context) ([]media.Album, error) { return nil, nil }
	noneArtists := func(context.Context) ([]media.Artist, error) { return nil, nil }
	s.serviceLibrary(c, "jellyfin",
		fetch(s, "jellyfin:playlists", col.JellyfinPlaylists),
		fetch(s, "jellyfin:albums", noneAlbums),
		fetch(s, "jellyfin:artists", noneArtists),
		func(*ui.Context) {},
	)
}
