package main

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// jellyfinAccount configures a Jellyfin server with its API token and
// chooses one of its read-only music libraries.
func (s *shell) jellyfinAccount(jf app.JellyfinAccount) {
	s.accountGroup("Jellyfin", jf.SignedIn, func() {
		if jf.SignedIn {
			s.row(locales.AccountSettingsJellyfinSignedIn(), jf.Server, func() {
				s.button("jellyfin-out", locales.AccountSettingsDisconnect(), false).OnClick(func() {
					s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.JellyfinLogout(ctx) })
				})
			}, "jellyfin sign out, disconnect")
			if jf.UserName != "" || jf.UserID != "" {
				user := jf.UserName
				if user == "" {
					user = jf.UserID
				}
				s.row(locales.AccountSettingsJellyfinUser(), user, func() {})
			} else {
				s.hint(locales.AccountSettingsJellyfinUserTokenNeeded())
			}
			libs := fetch(s, "jellyfin:libraries", s.svc.Accounts.JellyfinLibraries)
			switch {
			case !libs.done:
				s.loading()
			case libs.err != nil:
				s.problem(libs.err, func() { s.forget("jellyfin:libraries") })
			case len(libs.value) == 0:
				s.hint(locales.AccountSettingsJellyfinNoLibraries())
			default:
				s.plainRow(locales.AccountSettingsJellyfinLibraries(), locales.AccountSettingsJellyfinLibrariesDesc(), func() {})
				for i, lib := range libs.value {
					selected := lib.ID == jf.LibraryID
					label := lib.Name
					if selected {
						label = locales.AccountSettingsJellyfinSelectedLabel(lib.Name)
					}
					s.row(label, lib.ID, func() {
						s.button("jellyfin-library-"+count(i), locales.AccountSettingsJellyfinUse(lib.Name), false).Disabled(selected).OnClick(func() {
							id := lib.ID
							s.account("jellyfin-library", locales.AccountSettingsJellyfinLibrarySelected(), func(ctx context.Context) error {
								return s.svc.Accounts.JellyfinSelectLibrary(ctx, id)
							})
						})
					})
				}
			}
			if jf.LibraryName != "" {
				s.hint(locales.AccountSettingsJellyfinSelected(jf.LibraryName))
			}
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(locales.AccountSettingsJellyfinConnect(), locales.AccountSettingsJellyfinForm(), func() {
			server := ui.NewSignal(s.jellyfinServer)
			token := ui.NewSignal(s.jellyfinToken)
			s.row(locales.AccountSettingsJellyfinServer(), "", func() {
				keyboard(ui.TextInput(server), fieldURL).Key("jellyfin-server").Placeholder("https://media.example.com").Style(style.Width(260)).Label(locales.AccountSettingsJellyfinServer()).OnChange(func() {
					s.jellyfinServer = server.Peek()
				})
			})
			s.row(locales.AccountSettingsJellyfinToken(), "", func() {
				keyboard(ui.TextInput(token), fieldCode).Password(true).Key("jellyfin-token").Style(style.Width(260)).Label(locales.AccountSettingsJellyfinToken()).OnChange(func() {
					s.jellyfinToken = token.Peek()
				})
			})
			busy := s.signingIn == "jellyfin"
			label := locales.AccountSettingsJellyfinConnect()
			if busy {
				label = locales.AccountSettingsJellyfinWaiting()
			}
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				s.button("jellyfin-in", label, true).Disabled(func() bool {
					return busy || strings.TrimSpace(server.Get()) == "" || strings.TrimSpace(token.Get()) == ""
				}).OnClick(func() {
					serverValue, tokenValue := strings.TrimSpace(server.Peek()), strings.TrimSpace(token.Peek())
					s.account("jellyfin", locales.AccountSettingsJellyfinConnected(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.JellyfinConnect(ctx, serverValue, tokenValue)
						return err
					})
				})
			})
			s.helpHint(locales.AccountSettingsJellyfinHint())
		})
	})
}

// jellyfinLibrary shows the playlists of the connected Jellyfin user. An
// API key with no user keeps library search and playback, and here says a
// user access token is needed.
func (s *shell) jellyfinLibrary() {
	col := s.svc.Collection
	noneAlbums := func(context.Context) ([]media.Album, error) { return nil, nil }
	noneArtists := func(context.Context) ([]media.Artist, error) { return nil, nil }
	s.serviceLibrary("jellyfin",
		fetch(s, "jellyfin:playlists", col.JellyfinPlaylists),
		fetch(s, "jellyfin:albums", noneAlbums),
		fetch(s, "jellyfin:artists", noneArtists),
		func() {},
	)
}
