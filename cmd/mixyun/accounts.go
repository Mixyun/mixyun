package main

import (
	"context"
	"errors"

	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/youtube"
	"github.com/mixyun/mixyun/locales"
)

func init() { addSettings("accounts", 10, (*shell).accountSettings) }

// accountSettings sign in and out of Spotify, YouTube Music and Last.fm:
// in Settings › Accounts, and in the guide of the first launch.
func (s *shell) accountSettings() {
	st := s.accounts()
	if s.sourceOn(media.SourceSpotify) {
		s.spotifyAccount(st.Spotify)
	}
	if s.sourceOn(media.SourceYouTube) {
		s.youtubeAccount(st.YouTube)
	}
	if s.sourceOn(media.SourceNavidrome) {
		s.navidromeAccount(st.Navidrome)
	}
	if s.sourceOn(media.SourceJellyfin) {
		s.jellyfinAccount(st.Jellyfin)
	}
	if s.sourceOn(media.SourceNAS) {
		s.nasSettings()
	}
	s.pluginAccounts()
	s.lastfmAccount(st.Lastfm)
}

func (s *shell) spotifyAccount(sp app.SpotifyAccount) {
	c := ui.Current()
	s.accountGroup("Spotify", sp.SignedIn, func() {
		if sp.SignedIn && sp.Error == "" {
			who := locales.AccountSettingsSignedIn()
			if sp.Profile != nil {
				who = locales.AccountSettingsSignedInAs(sp.Profile.Name)
			}
			s.plainRow(who, locales.AccountSettingsSpotifyDesc(), func() {
				s.button("spotify-out", locales.AccountSettingsSignOut(), false).OnClick(func() {
					s.signOutOfSpotify()
				})
			}, "sign out, log out")
			return
		}
		if sp.Error != "" {
			s.found(locales.AccountSettingsSpotifyRefused(), sp.Error, func() {
				s.alert(locales.AccountSettingsSpotifyRefused(), sp.Error, nil).Style(style.Margin(12, 0))
			})
		}
		// The form shows whole, as its button needs its field.
		s.found(locales.AccountSettingsSpotifySignIn(), locales.AccountSettingsSpotifyForm(), func() {
			if sp.RedirectURI == "" {
				sp.RedirectURI = s.svc.System.Info().RedirectURI
			}
			s.steps(
				func() {
					ui.Text(locales.AccountSettingsSpotifyStep1())
					s.linkOf(locales.AccountSettingsSpotifyDashboard(), "https://developer.spotify.com/dashboard")
					ui.Text(locales.AccountSettingsSpotifyStep1Tail())
				},
				func() {
					ui.Text(locales.AccountSettingsSpotifyRedirect())
					ui.Text(sp.RedirectURI).Style(style.Font(monospace()))
					ui.Text(" ")
					s.linkOf(locales.AccountSettingsCopy(), "").OnClick(func() {
						c.WriteClipboard(sp.RedirectURI)
						s.pushNote(notice(locales.AccountSettingsCopiedRedirect()))
					})
				},
				func() {
					ui.Text(locales.AccountSettingsSpotifyUsers())
				},
				func() { ui.Text(locales.AccountSettingsSpotifyPaste()) },
			)
			var clientID *draft
			s.row(locales.AccountsClientID(), "", func() {
				var in *ui.TextInputElement
				in, clientID = s.settingInput("client-id", s.set.SpotifyClientID, func(id string) {
					s.set.SpotifyClientID = id
					s.save()
				})
				in.Placeholder(locales.AccountSettingsCharsPlaceholder()).Style(style.Width(260)).Label(locales.AccountsClientID())
			})
			busy := s.signingIn == "spotify"
			label := locales.AccountSettingsSignInSpotify()
			if busy {
				label = locales.AccountSettingsWaitingBrowser()
			}
			ui.Row().Style(style.Gap(8), style.Padding(12, 0)).Children(func() {
				// The Client ID's draft, which its row's control made, unless
				// the search of the settings left the row out.
				id := s.set.SpotifyClientID
				if clientID == nil {
					clientID = s.drafts["client-id"]
				}
				if clientID != nil {
					id = strings.TrimSpace(clientID.text)
				}
				s.button("spotify-in", label, true).Disabled(busy || id == "").OnClick(func() {
					if id != s.set.SpotifyClientID {
						s.set.SpotifyClientID = id
						s.save()
					}
					s.pushNote(notice(locales.AccountSettingsFinishSpotify()))
					s.account("spotify", locales.AccountSettingsSignedInSpotify(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.SpotifyLogin(ctx)
						return err
					})
				})
				// A sign-in Spotify refused stays until the user drops it: every
				// request of Spotify fails meanwhile.
				if sp.SignedIn {
					s.button("spotify-out", locales.AccountSettingsSignOut(), false).Disabled(busy).OnClick(func() {
						s.signOutOfSpotify()
					})
				}
			})
			s.helpHint(locales.AccountSettingsSpotifyHint())
		})
	})
}

// signOutOfSpotify asks, then has MixYun forget the Spotify sign-in.
func (s *shell) signOutOfSpotify() {
	s.ask(locales.AccountSettingsSpotifySignOutTitle(), locales.AccountSettingsSpotifySignOutBody(), locales.AccountSettingsSignOut(), func() {
		s.account("spotify", "", func(context.Context) error { return s.svc.Accounts.SpotifyLogout() })
	})
}

func (s *shell) signOutOfYouTube() {
	s.ask(locales.AccountSettingsYouTubeSignOutTitle(), locales.AccountSettingsYouTubeSignOutBody(), locales.AccountSettingsSignOut(), func() {
		s.youtubePick = false
		s.account("youtube", "", s.svc.Accounts.YouTubeLogout)
	})
}

func (s *shell) youtubeAccount(yt app.YouTubeAccount) {
	s.accountGroup("YouTube Music", yt.SignedIn, func() {
		if !yt.SignedIn {
			words := locales.AccountSettingsYouTubeForm()
			if !onPhone {
				words += " " + locales.YoutubeBrowserForm() + " " + locales.AccountSettingsYouTubeCookieForm()
			}
			s.found(locales.AccountSettingsYouTubeSignInTitle(), words, func() {
				s.helpHint(locales.AccountSettingsYouTubeHint())
				s.button("youtube-in", locales.AccountSettingsYouTubeSignInButton(), true).Disabled(s.signingIn != "").OnClick(func() {
					if onPhone {
						s.youtubeSignIn("youtube", s.svc.Accounts.YouTubeLogin)
						return
					}
					s.openProviderAccount(media.YouTubeMusicSetting)
				})
			})
			return
		}
		if yt.Error != "" {
			again := locales.AccountSettingsYouTubeAgain(yt.Error)
			s.found(locales.AccountSettingsYouTubeRefused(), again, func() {
				s.alert(locales.AccountSettingsYouTubeRefused(), again, nil).Style(style.Margin(12, 0))
			})
		}
		who := locales.AccountSettingsSignedIn()
		if yt.Account != nil {
			who = locales.AccountSettingsSignedInAs(yt.Account.Name)
		}
		s.plainRow(who, locales.AccountSettingsYouTubeSignedInDesc(), func() {
			s.button("youtube-out", locales.AccountSettingsSignOut(), false).OnClick(s.signOutOfYouTube)
		}, "sign out, log out")
		s.youtubeChannels()
		s.helpRow(locales.AccountSettingsYouTubeHistoryTitle(), locales.AccountSettingsYouTubeHistoryDesc(), func() {
			on := ui.NewSignal(s.set.YouTubeHistory)
			s.pointerKeys(ui.Switch(on, locales.AccountSettingsYouTubeHistoryLabel())).OnChange(func() {
				s.set.YouTubeHistory = on.Peek()
				s.save()
			})
		})
	})
}

// youtubeChannels chooses the account and channel YouTube Music is used
// as, when the session has more than one, or when the one used is no
// longer of it.
func (s *shell) youtubeChannels() {
	// The search of the settings finds the row by what it says, whichever
	// it says, without asking YouTube for the session's channels.
	words := locales.AccountSettingsYouTubeChannelTitle() + " " + locales.AccountSettingsYouTubeChannelAbout() + " " + locales.AccountSettingsYouTubeAccountTitle() + " " + locales.AccountSettingsYouTubeAccountAbout()
	if _, asked := s.loads["channels"]; !asked && !s.findable("", "", words) {
		return
	}
	list := fetch(s, "channels", s.svc.Accounts.YouTubeChannels).value
	current := slices.IndexFunc(list, func(ch youtube.AccountChannel) bool { return ch.Current })
	if len(list) < 2 && (len(list) == 0 || current >= 0) {
		return
	}
	accounts := slices.ContainsFunc(list, func(ch youtube.AccountChannel) bool { return ch.Email != list[0].Email })
	labels := make([]string, len(list))
	chosen := ""
	for i, ch := range list {
		labels[i] = ch.Name
		if ch.Handle != "" {
			labels[i] += " (" + ch.Handle + ")"
		}
		if accounts && ch.Email != "" {
			labels[i] += " · " + ch.Email
		}
		if ch.Unswitchable {
			labels[i] += " · " + locales.AccountSettingsYouTubeUnswitchable()
		}
		if i == current {
			chosen = labels[i]
		}
	}
	title, about := locales.AccountSettingsYouTubeChannelTitle(), locales.AccountSettingsYouTubeChannelAbout()
	if accounts {
		title, about = locales.AccountSettingsYouTubeAccountTitle(), locales.AccountSettingsYouTubeAccountAbout()
	}
	switch {
	case current < 0:
		about = locales.AccountSettingsYouTubeNoAccount()
	case s.youtubePick:
		about = locales.AccountSettingsYouTubeMultiple()
	}
	choice := ui.NewSignal(chosen)
	s.row(title, about, func() {
		s.pointerKeys(ui.Select(choice, labels)).Style(style.Width(260)).Label(title).OnChange(func() {
			picked := choice.Peek()
			switch i := slices.Index(labels, picked); {
			case i < 0:
			case list[i].Unswitchable:
				// It stays listed, and the one used stays chosen.
				s.pushNote(noticeOf(errors.New(locales.AccountSettingsYouTubeSwitchNamed(list[i].Name))))
			default:
				ch := list[i]
				s.youtubePick = false
				// The notice names the channel once switched, unless YouTube
				// Music answered as the account itself, which the app tells.
				s.account("", locales.AccountSettingsYouTubeUsingAs(ch.Name), func(ctx context.Context) error {
					_, err := s.svc.Accounts.SetYouTubeChannel(ctx, ch)
					return err
				})
			}
		})
	}, words)
}

// waitingText says how many plays wait to be sent to a scrobbling
// service, by the word it names them by: "scrobble" or "listen".
func waitingText(n int, word, service string) string {
	if word == "listen" {
		return locales.AccountSettingsWaitingListens(n, service)
	}
	return locales.AccountSettingsWaitingScrobbles(n, service)
}

// lastfmExpiredText tells what to do when Last.fm refuses the connection.
func lastfmExpiredText(lf app.LastfmAccount) string {
	text := locales.AccountSettingsLastfmAgain()
	if lf.Waiting > 0 {
		text += " " + locales.AccountSettingsLastfmWaiting(lf.Waiting)
	}
	return text
}

// lastfmOtherText asks what becomes of the waiting scrobbles when another
// Last.fm user approved the new connection.
func lastfmOtherText(lf app.LastfmAccount) string {
	return locales.AccountSettingsLastfmOther(lf.Waiting, lf.Name, lf.Other)
}

// lastfmDisconnectText is the question disconnecting asks.
func lastfmDisconnectText(lf app.LastfmAccount) string {
	text := locales.AccountSettingsDisconnectAskBody()
	if lf.Waiting > 0 {
		text += " " + locales.AccountSettingsLastfmDropped(lf.Waiting)
	}
	return text
}

func (s *shell) lastfmAccount(lf app.LastfmAccount) {
	s.accountGroup("Last.fm", lf.Connected, func() {
		if lf.Connected {
			if lf.Other != "" {
				title, text := locales.AccountSettingsLastfmSendTitle(lf.Other), lastfmOtherText(lf)
				s.found(title, text, func() {
					s.alert(title, text, func() {
						s.button("lastfm-send", locales.AccountSettingsLastfmSend(), true).OnClick(func() {
							s.account("", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmResolve(ctx, true) })
						})
						s.button("lastfm-drop", locales.AccountSettingsLastfmDrop(), false).OnClick(func() {
							s.account("", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmResolve(ctx, false) })
						})
					}).Style(style.Margin(12, 0))
				})
			} else if lf.Expired {
				title := locales.AccountSettingsLastfmGone()
				text := lastfmExpiredText(lf)
				s.found(title, text, func() {
					s.alert(title, text, func() {
						busy := s.signingIn == "lastfm"
						label := locales.AccountSettingsLastfmConnectAgain()
						if busy {
							label = locales.AccountSettingsWaitingLastfm()
						}
						s.button("lastfm-again", label, true).Disabled(busy).OnClick(func() {
							s.pushNote(notice(locales.AccountSettingsApproveLastfm()))
							s.account("lastfm", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmReconnect(ctx) })
						})
					}).Style(style.Margin(12, 0))
				})
			}
			s.row(locales.AccountSettingsScrobblingAs(lf.Name), locales.AccountSettingsScrobbleDesc(), func() {
				on := ui.NewSignal(s.set.Scrobbling)
				s.pointerKeys(ui.Switch(on, locales.AccountSettingsScrobbleSwitch())).OnChange(func() {
					s.set.Scrobbling = on.Peek()
					s.save()
				})
			})
			if lf.Waiting > 0 && !lf.Expired && lf.Other == "" {
				s.hint(waitingText(lf.Waiting, "scrobble", "Last.fm"))
			}
			s.helpRow(locales.AccountSettingsLastfmLoves(), locales.AccountSettingsLastfmLovesDesc(), func() {
				on := ui.NewSignal(s.set.LastfmLoves)
				s.pointerKeys(ui.Switch(on, locales.AccountSettingsLastfmLovesLabel())).OnChange(func() {
					s.set.LastfmLoves = on.Peek()
					s.save()
				})
			})
			s.found(locales.AccountSettingsDisconnect(), "sign out log out of Last.fm", func() {
				ui.Row().Style(style.Padding(12, 0)).Children(func() {
					s.button("lastfm-out", locales.AccountSettingsDisconnect(), false).OnClick(func() {
						s.ask(locales.AccountSettingsDisconnectAskTitle(), lastfmDisconnectText(lf), locales.AccountSettingsDisconnect(), func() {
							s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.LastfmLogout(ctx) })
						})
					})
				})
			})
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(locales.AccountSettingsConnectLastfm(), locales.AccountSettingsLastfmForm(), func() {
			key := ui.NewSignal(s.lastfmKey)
			secret := ui.NewSignal(s.lastfmSecret)
			s.steps(
				func() {
					ui.Text(locales.AccountSettingsLastfmStep1A())
					s.linkOf("Last.fm", "https://www.last.fm/api/account/create")
					ui.Text(locales.AccountSettingsLastfmStep1B())
				},
				func() { ui.Text(locales.AccountSettingsLastfmStep2()) },
				func() { ui.Text(locales.AccountSettingsLastfmStep3()) },
			)
			s.row(locales.AccountSettingsAPIKey(), "", func() {
				keyboard(ui.TextInput(key), fieldCode).Key("lastfm-key").Placeholder(locales.AccountSettingsCharsPlaceholder()).Style(style.Width(260)).Label(locales.AccountSettingsAPIKey()).OnChange(func() {
					s.lastfmKey = key.Peek()
				})
			})
			s.row(locales.AccountSettingsSharedSecret(), "", func() {
				keyboard(ui.TextInput(secret), fieldCode).Password(true).Key("lastfm-secret").Placeholder(locales.AccountSettingsCharsPlaceholder()).Style(style.Width(260)).Label(locales.AccountSettingsSharedSecret()).OnChange(func() {
					s.lastfmSecret = secret.Peek()
				})
			})
			busy := s.signingIn == "lastfm"
			label := locales.AccountSettingsConnectButton()
			if busy {
				label = locales.AccountSettingsWaitingLastfm()
			}
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				s.button("lastfm-in", label, true).Disabled(func() bool {
					return busy || strings.TrimSpace(key.Get()) == "" || strings.TrimSpace(secret.Get()) == ""
				}).OnClick(func() {
					apiKey, sharedSecret := strings.TrimSpace(key.Peek()), strings.TrimSpace(secret.Peek())
					s.pushNote(notice(locales.AccountSettingsApproveLastfm()))
					s.account("lastfm", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.LastfmLogin(ctx, apiKey, sharedSecret)
						return err
					})
				})
			})
			s.helpHint(locales.AccountSettingsLastfmHint())
		})
	})
}

// steps lists what the user does, in order: paragraphs, which may hold
// links.
func (s *shell) steps(steps ...func()) {
	s.helpBlock("", func() {
		s.stepList(steps)
	})
}

func (s *shell) stepList(steps []func()) {
	k := &s.lk
	ui.Column().Style(style.Gap(8), style.Padding(12, 0)).Children(func() {
		for i, step := range steps {
			ui.Row().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
				ui.Textf("%d.", i+1).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.Width(20), style.NoShrink(true))
				ui.RichText(func() { step() }).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0))
			})
		}
	})
}

// account signs in or out beside the main thread, while kind, if any, says
// what waits; then it tells how it went, and the pages ask again for what
// they show, which the accounts change.
func (s *shell) account(kind, done string, do func(ctx context.Context) error) {
	s.signingIn = kind
	if s.providerForm != "" {
		s.refreshDialogs()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := do(ctx)
		s.update(func() {
			if s.signingIn == kind {
				s.signingIn = ""
			}
			if err != nil {
				s.pushNote(noticeOf(err))
				s.forget("accounts")
				return
			}
			if done != "" {
				s.pushNote(notice(done))
			}
			if kind == "lastfm" {
				s.lastfmSecret = ""
			}
			if kind == "navidrome" {
				s.navidromePassword = ""
			}
			if kind == "jellyfin" {
				s.jellyfinToken = ""
			}
			s.invalidateAccountViews()
		})
	}()
}

// Keep the plugin card and its registry snapshot while refreshing account data.
func (s *shell) invalidateAccountViews() {
	for key := range s.loads {
		if key != "registry" {
			delete(s.loads, key)
		}
	}
}
