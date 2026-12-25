package main

import (
	"context"
	"errors"

	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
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
	// shortcut: Navidrome has no switch in the music sources; add one if asked.
	s.navidromeAccount(st.Navidrome)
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
	s.group("Spotify", func() {
		if sp.SignedIn && sp.Error == "" {
			who := locales.AccountSettingsSignedIn()
			if sp.Profile != nil {
				who = locales.AccountSettingsSignedInAs(sp.Profile.Name)
			}
			s.row(who, locales.AccountSettingsSpotifyDesc(), func() {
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
					// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.linkOf(locales.AccountSettingsCopy(), "").OnClick(func() {
						c.WriteClipboard(sp.RedirectURI)
						s.notes = append(s.notes, notice(locales.AccountSettingsCopiedRedirect()))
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
				// TODO(mygo 1.0): this handler changes s.set.SpotifyClientID, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("spotify-in", label, true).Disabled(busy || id == "").OnClick(func() {
					if id != s.set.SpotifyClientID {
						s.set.SpotifyClientID = id
						s.save()
					}
					s.notes = append(s.notes, notice(locales.AccountSettingsFinishSpotify()))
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
			s.hint(locales.AccountSettingsSpotifyHint())
		})
	})
}

// signOutOfSpotify asks, then has MixMusic forget the Spotify sign-in.
func (s *shell) signOutOfSpotify() {
	s.ask(locales.AccountSettingsSpotifySignOutTitle(), locales.AccountSettingsSpotifySignOutBody(), locales.AccountSettingsSignOut(), func() {
		s.account("", "", func(context.Context) error { return s.svc.Accounts.SpotifyLogout() })
	})
}

func (s *shell) youtubeAccount(yt app.YouTubeAccount) {
	s.group("YouTube Music", func() {
		if !yt.SignedIn {
			// One sign-in at a time, of the three ways.
			busy := strings.HasPrefix(s.signingIn, "youtube")
			s.found(locales.AccountSettingsYouTubeSignInTitle(), locales.AccountSettingsYouTubeForm(), func() {
				s.hint(locales.AccountSettingsYouTubeHint())
				label := locales.AccountSettingsYouTubeSignInButton()
				if s.signingIn == "youtube" {
					label = locales.AccountSettingsWaitingWindow()
				}
				// TODO(mygo 1.0): this handler changes s.youtubeCookies.problem, s.youtubePick, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("youtube-in", label, true).Disabled(busy).OnClick(func() {
					s.youtubeCookies.problem, s.youtubePick = "", false
					s.account("youtube", locales.AccountSettingsYouTubeSignedIn(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.YouTubeLogin(ctx)
						return err
					})
				})
				s.hint(locales.AccountSettingsYouTubeSession())
			})
			// A phone has no browser profiles to read, nor developer
			// tools to copy a cookie header from.
			if !onPhone {
				s.youtubeBrowserSignIn(busy)
				s.youtubeCookieSignIn(busy)
			}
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
		s.row(who, locales.AccountSettingsYouTubeSignedInDesc(), func() {
			s.button("youtube-out", locales.AccountSettingsSignOut(), false).OnClick(func() {
				s.ask(locales.AccountSettingsYouTubeSignOutTitle(), locales.AccountSettingsYouTubeSignOutBody(), locales.AccountSettingsSignOut(), func() {
					s.youtubePick = false
					s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.YouTubeLogout(ctx) })
				})
			})
		}, "sign out, log out")
		s.youtubeChannels()
		s.row(locales.AccountSettingsYouTubeHistoryTitle(), locales.AccountSettingsYouTubeHistoryDesc(), func() {
			on := ui.NewSignal(s.set.YouTubeHistory)
			s.pointerKeys(ui.Switch(on, locales.AccountSettingsYouTubeHistoryLabel())).OnChange(func() {
				s.set.YouTubeHistory = on.Peek()
				s.save()
			})
		})
	})
}

// youtubeCookieSignIn signs in to YouTube Music with the session of a
// browser the user signed in with, or with a Cookie header they paste:
// where the sign-in window can't open, or Google refuses it. busy is set
// while a sign-in waits. The search of the settings shows the two ways
// whole, with why the last try failed: the buttons need the fields.
func (s *shell) youtubeCookieSignIn(busy bool) {
	k, yc := &s.lk, &s.youtubeCookies
	if yc.browsers == nil {
		yc.browsers = s.svc.Accounts.YouTubeBrowsers()
		for _, b := range yc.browsers {
			yc.names = append(yc.names, b.Name)
		}
		yc.browser = yc.names[0]
		yc.words = strings.Join(yc.names, " ")
	}
	if !s.findable(locales.AccountSettingsYouTubeCookieTitle(), locales.AccountSettingsYouTubeCookieForm(), yc.words, yc.problem) {
		return
	}
	browser := ui.NewSignal(yc.browser)
	profile := ui.NewSignal(yc.profile)
	pasted := ui.NewSignal(yc.pasted)
	s.show(func() {
		if yc.problem != "" {
			s.alert(locales.AccountSettingsYouTubeDidntSignIn(), yc.problem, nil).Style(style.Margin(12, 0))
		}
		s.row(locales.AccountSettingsYouTubeImportTitle(), locales.AccountSettingsYouTubeImportDesc(), func() {
			// Wide enough for "Chromium (Flatpak)".
			s.pointerKeys(ui.Select(browser, yc.names)).Style(style.Width(200)).Label(locales.AccountSettingsYouTubeBrowser()).OnChange(func() {
				yc.browser = browser.Peek()
			})
		})
		s.row(locales.AccountSettingsYouTubeProfileTitle(), locales.AccountSettingsYouTubeProfileDesc(), func() {
			keyboard(ui.TextInput(profile), fieldCode).Key("youtube-profile").Placeholder(k.sentence(locales.AccountSettingsYouTubeProfilePlaceholder())).Style(style.Width(260)).Label(locales.AccountSettingsYouTubeProfileTitle()).OnChange(func() {
				yc.profile = profile.Peek()
			})
		})
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			label := locales.AccountSettingsYouTubeImportButton()
			if s.signingIn == "youtube-import" {
				label = locales.AccountSettingsYouTubeImporting()
			}
			s.button("youtube-import", label, false).Disabled(busy).OnClick(func() {
				browserID, profileName := "", profile.Peek()
				if i := slices.Index(yc.names, browser.Peek()); i >= 0 {
					browserID = yc.browsers[i].ID
				}
				s.youtubeSignIn("youtube-import", func(ctx context.Context) error {
					_, err := s.svc.Accounts.YouTubeImportCookies(ctx, browserID, profileName)
					return err
				})
			})
		})
		s.hint(locales.AccountSettingsYouTubeImportHint())
		ui.Column().Style(style.Gap(8), style.Padding(14, 0)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AccountSettingsYouTubePasteTitle()).Style(style.FontSize(k.bodySize()))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AccountSettingsYouTubePasteDesc()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720))
			keyboard(ui.TextArea(pasted), fieldCode).Key("youtube-cookies").Placeholder("SAPISID=…; SID=…").Style(style.Height(88), style.MaxWidth(720)).Label(locales.AccountSettingsYouTubeCookieLabel()).OnChange(func() {
				yc.pasted = pasted.Peek()
			}).OnScroll(func(ev ui.ScrollEvent) bool {
				s.pull.inside = true
				return false
			})
			label := locales.AccountSettingsYouTubePasteButton()
			if s.signingIn == "youtube-paste" {
				label = locales.AccountSettingsYouTubeSigningIn()
			}
			s.button("youtube-paste", label, false).Disabled(func() bool {
				return busy || strings.TrimSpace(pasted.Get()) == ""
			}).OnClick(func() {
				session := pasted.Peek()
				yc.pasted = ""
				pasted.Set("") // it holds the session: it stays no longer than this try
				s.youtubeSignIn("youtube-paste", func(ctx context.Context) error {
					_, err := s.svc.Accounts.YouTubePasteCookies(ctx, session)
					return err
				})
			})
		})
		s.hint(locales.AccountSettingsYouTubePasteHint())
	})
}

// youtubeSignIn signs in to YouTube Music with cookies beside the main
// thread, as do says, while kind says which way waits. A sign-in that
// fails says why above the ways, until the next try; one that works asks
// for the account and channel, when the session has more than one.
func (s *shell) youtubeSignIn(kind string, do func(ctx context.Context) error) {
	s.signingIn, s.youtubeCookies.problem = kind, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := do(ctx)
		s.update(func() {
			if s.signingIn == kind {
				s.signingIn = ""
			}
			if err != nil {
				// A sentence of the alert, but yt-dlp's name as it is.
				msg := err.Error()
				if msg != "" && !strings.HasPrefix(msg, "yt-dlp") {
					msg = strings.ToUpper(msg[:1]) + msg[1:]
				}
				s.youtubeCookies.problem = msg
				s.forget("accounts")
				return
			}
			s.youtubePick = true
			s.notes = append(s.notes, notice(locales.AccountSettingsYouTubeSignedIn()))
			clear(s.loads)
		})
	}()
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
				s.notes = append(s.notes, noticeOf(errors.New(locales.AccountSettingsYouTubeSwitchNamed(list[i].Name))))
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
	s.group("Last.fm", func() {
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
						// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						s.button("lastfm-again", label, true).Disabled(busy).OnClick(func() {
							s.notes = append(s.notes, notice(locales.AccountSettingsApproveLastfm()))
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
			s.row(locales.AccountSettingsLastfmLoves(), locales.AccountSettingsLastfmLovesDesc(), func() {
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
					s.notes = append(s.notes, notice(locales.AccountSettingsApproveLastfm()))
					s.account("lastfm", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.LastfmLogin(ctx, apiKey, sharedSecret)
						return err
					})
				})
			})
			s.hint(locales.AccountSettingsLastfmHint())
		})
	})
}

// steps lists what the user does, in order: paragraphs, which may hold
// links.
func (s *shell) steps(steps ...func()) {
	k := &s.lk
	ui.Column().Style(style.Gap(8), style.Padding(12, 0)).Children(func() {
		for i, step := range steps {
			ui.Row().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d.", i+1).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.Width(20), style.NoShrink(true))
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := do(ctx)
		s.update(func() {
			if s.signingIn == kind {
				s.signingIn = ""
			}
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				s.forget("accounts")
				return
			}
			if done != "" {
				s.notes = append(s.notes, notice(done))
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
			clear(s.loads)
		})
	}()
}
