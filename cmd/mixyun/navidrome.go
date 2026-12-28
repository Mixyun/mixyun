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

// navidromeAccount connects to the user's Navidrome server with its
// address, their name and password, and disconnects.
func (s *shell) navidromeAccount(nd app.NavidromeAccount) {
	s.accountGroup("Navidrome", nd.SignedIn, func() {
		if nd.SignedIn {
			s.row(locales.AccountSettingsSignedInAs(nd.User), nd.Server, func() {
				s.button("navidrome-out", locales.AccountSettingsDisconnect(), false).OnClick(func() {
					s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.NavidromeLogout(ctx) })
				})
			}, "sign out, log out, disconnect")
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(locales.AccountSettingsNavidromeConnect(), locales.AccountSettingsNavidromeForm(), func() {
			server := ui.NewSignal(s.navidromeServer)
			user := ui.NewSignal(s.navidromeUser)
			password := ui.NewSignal(s.navidromePassword)
			s.row(locales.AccountSettingsNavidromeServer(), "", func() {
				keyboard(ui.TextInput(server), fieldURL).Key("navidrome-server").Placeholder("https://music.example.com").Style(style.Width(260)).Label(locales.AccountSettingsNavidromeServer()).OnChange(func() {
					s.navidromeServer = server.Peek()
				})
			})
			s.row(locales.AccountSettingsNavidromeUser(), "", func() {
				keyboard(ui.TextInput(user), fieldCode).Key("navidrome-user").Style(style.Width(260)).Label(locales.AccountSettingsNavidromeUser()).OnChange(func() {
					s.navidromeUser = user.Peek()
				})
			})
			s.row(locales.AccountSettingsNavidromePassword(), "", func() {
				keyboard(ui.TextInput(password), fieldCode).Password(true).Key("navidrome-password").Style(style.Width(260)).Label(locales.AccountSettingsNavidromePassword()).OnChange(func() {
					s.navidromePassword = password.Peek()
				})
			})
			busy := s.signingIn == "navidrome"
			label := locales.AccountSettingsNavidromeConnectButton()
			if busy {
				label = locales.AccountSettingsNavidromeWaiting()
			}
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				s.button("navidrome-in", label, true).Disabled(func() bool {
					return busy || strings.TrimSpace(server.Get()) == "" || strings.TrimSpace(user.Get()) == "" || password.Get() == ""
				}).OnClick(func() {
					serverValue, userValue, passwordValue := strings.TrimSpace(server.Peek()), strings.TrimSpace(user.Peek()), password.Peek()
					s.account("navidrome", locales.AccountSettingsNavidromeConnected(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.NavidromeLogin(ctx, serverValue, userValue, passwordValue)
						return err
					})
				})
			})
			s.helpHint(locales.AccountSettingsNavidromeHint())
		})
	})
}

// navidromeLibrary shows the albums and the artists of the user's Navidrome
// library, whose pages play their songs.
func (s *shell) navidromeLibrary() {
	col := s.svc.Collection
	none := func(context.Context) ([]media.Playlist, error) { return nil, nil }
	noArtists := func(context.Context) ([]media.Artist, error) { return nil, nil }
	s.serviceLibrary("navidrome",
		fetch(s, "navidrome:playlists", none),
		fetch(s, "navidrome:albums", col.NavidromeAlbums),
		// Every artist of the library, not those followed, under a title
		// of its own.
		fetch(s, "navidrome:artists", noArtists),
		func() {
			artists := fetch(s, "navidrome:all-artists", col.NavidromeArtists)
			switch {
			case !artists.done:
				s.loading()
			case artists.err != nil:
				s.problem(artists.err, func() { s.forget("navidrome:all-artists") })
			case len(artists.value) > 0:
				s.shelf("navidrome-artists", locales.LibraryArtists(), func() {
					s.nearShelfTiles("navidrome-artists", len(artists.value), func(i int) {
						s.artistTile("navidrome-artist-"+count(i), artists.value[i])
					})
				})
			}
		})
}
