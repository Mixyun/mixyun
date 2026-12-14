package main

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// jellyfinAccount configures a Jellyfin server with its API token and
// chooses one of its read-only music libraries.
func (s *shell) jellyfinAccount(c *ui.Context, jf app.JellyfinAccount) {
	s.group(c, "Jellyfin", func() {
		if jf.SignedIn {
			s.row(c, "Signed in to Jellyfin", jf.Server, func() {
				if s.button(c, "jellyfin-out", locales.AccountSettingsDisconnect(), false).Clicked() {
					s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.JellyfinLogout(ctx) })
				}
			}, "jellyfin sign out, disconnect")
			libs := fetch(s, "jellyfin:libraries", s.svc.Accounts.JellyfinLibraries)
			switch {
			case !libs.done:
				s.loading(c)
			case libs.err != nil:
				s.problem(c, libs.err, func() { s.forget("jellyfin:libraries") })
			case len(libs.value) == 0:
				s.hint(c, "No music libraries on this Jellyfin server.")
			default:
				s.row(c, "Music library", "Choose the read-only Jellyfin music library to use.", func() {})
				for i, lib := range libs.value {
					selected := lib.ID == jf.LibraryID
					label := lib.Name
					if selected {
						label += " (selected)"
					}
					s.row(c, label, lib.ID, func() {
						if s.button(c, "jellyfin-library-"+count(i), "Use "+lib.Name, false).Disabled(selected).Clicked() {
							id := lib.ID
							s.account("jellyfin-library", "Selected Jellyfin library", func(ctx context.Context) error {
								return s.svc.Accounts.JellyfinSelectLibrary(ctx, id)
							})
						}
					})
				}
			}
			if jf.LibraryName != "" {
				s.hint(c, "Selected Jellyfin library: "+jf.LibraryName)
			}
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(c, "Connect to Jellyfin", "Read-only Jellyfin music library with a server API token.", func() {
			s.row(c, "Server address", "", func() {
				keyboard(ui.TextInput(c.Key("jellyfin-server"), &s.jellyfinServer), fieldURL).Placeholder("https://media.example.com").Width(260).Label("Server address")
			})
			s.row(c, "API token", "", func() {
				keyboard(ui.TextInput(c.Key("jellyfin-token"), &s.jellyfinToken), fieldCode).Password().Width(260).Label("API token")
			})
			busy := s.signingIn == "jellyfin"
			label := "Connect to Jellyfin"
			if busy {
				label = locales.AccountSettingsNavidromeWaiting()
			}
			ui.Row(c).Padding(12, 0).Children(func() {
				server, token := strings.TrimSpace(s.jellyfinServer), strings.TrimSpace(s.jellyfinToken)
				if s.button(c, "jellyfin-in", label, true).Disabled(busy || server == "" || token == "").Clicked() {
					s.account("jellyfin", "Connected to Jellyfin", func(ctx context.Context) error {
						_, err := s.svc.Accounts.JellyfinConnect(ctx, server, token)
						return err
					})
				}
			})
			s.hint(c, "Read-only Jellyfin access keeps the API token in the system credential store.")
		})
	})
}
