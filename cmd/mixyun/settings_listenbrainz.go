package main

import (
	"context"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// The ListenBrainz group comes below Last.fm's, which the accounts' own
// part holds (accounts.go, at 10).
func init() { addSettings("accounts", 20, (*shell).listenbrainzSettings) }

// The keys of the drafts of the group's inputs.
const (
	listenbrainzTokenKey  = "listenbrainz-token"
	listenbrainzServerKey = "listenbrainz-server"
	listenbrainzAgainKey  = "listenbrainz-again"
)

// listenbrainzDraft is the draft of an input of the group, by its key.
func (s *shell) listenbrainzDraft(key string) *draft {
	d := s.drafts[key]
	if d == nil {
		d = &draft{}
		s.drafts[key] = d
	}
	return d
}

// listenbrainzSettings connect MixMusic to ListenBrainz, or to a server of
// the user's that speaks its API, and disconnect it.
func (s *shell) listenbrainzSettings() {
	lb := s.accounts().ListenBrainz
	s.accountGroup("ListenBrainz", lb.Connected, func() {
		if lb.Connected {
			s.listenbrainzConnected(lb)
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(locales.ListenBrainzSettingsConnectTitle(), locales.ListenBrainzSettingsForm(), func() {
			s.steps(
				func() {
					ui.Text(locales.ListenBrainzSettingsStep1())
					s.linkOf(locales.ListenBrainzSettingsTokenLink(), "https://listenbrainz.org/settings/")
					ui.Text(locales.ListenBrainzSettingsStep1Tail())
				},
				func() { ui.Text(locales.ListenBrainzSettingsStep2()) },
			)
			token, server := s.listenbrainzDraft(listenbrainzTokenKey), s.listenbrainzDraft(listenbrainzServerKey)
			tsig, ssig := token.signal(), server.signal()
			s.row(locales.ListenBrainzSettingsUserToken(), "", func() {
				in := keyboard(ui.TextInput(tsig), fieldCode)
				in.Password(true)
				in.Placeholder(locales.ListenBrainzSettingsTokenPlaceholder())
				in.Key(listenbrainzTokenKey).Style(style.Width(260)).Label(locales.ListenBrainzSettingsUserToken())
			})
			s.helpRow(locales.ListenBrainzSettingsServerLabel(), locales.ListenBrainzSettingsServer(), func() {
				in := keyboard(ui.TextInput(ssig), fieldURL)
				in.Placeholder("https://api.listenbrainz.org")
				in.Key(listenbrainzServerKey).Style(style.Width(260)).Label(locales.ListenBrainzSettingsServerLabel())
			})
			ui.Show(func() bool { return plainHTTP(ssig.Get()) }, func() { s.listenbrainzWarning() })
			busy := s.signingIn == "listenbrainz"
			label := locales.ListenBrainzSettingsConnect()
			if busy {
				label = locales.ListenBrainzSettingsChecking()
			}
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				s.button("listenbrainz-in", label, true).Disabled(func() bool {
					return busy || strings.TrimSpace(tsig.Get()) == ""
				}).OnClick(func() {
					tok, addr := strings.TrimSpace(tsig.Peek()), strings.TrimSpace(ssig.Peek())
					tsig.Set("")
					token.text = "" // it stays no longer than this try
					s.account("listenbrainz", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.ListenBrainzLogin(ctx, tok, addr)
						return err
					})
				})
			})
			s.helpHint(locales.ListenBrainzSettingsHint())
		})
	})
}

// listenbrainzConnected is the group once connected: what becomes of the
// listens waiting, when the server refuses the token or another user's
// came; the switches; and disconnect.
func (s *shell) listenbrainzConnected(lb app.ListenBrainzAccount) {
	if lb.Other != "" {
		title, text := locales.ListenBrainzSettingsOtherTitle(lb.Other), listenbrainzOtherText(lb)
		s.found(title, text, func() {
			s.alert(title, text, func() {
				s.button("listenbrainz-send", locales.ListenBrainzSettingsSendThem(), true).OnClick(func() {
					s.account("", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error { return s.svc.Accounts.ListenBrainzResolve(ctx, true) })
				})
				s.button("listenbrainz-drop", locales.ListenBrainzSettingsDropThem(), false).OnClick(func() {
					s.account("", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error { return s.svc.Accounts.ListenBrainzResolve(ctx, false) })
				})
			}).Style(style.Margin(12, 0))
		})
	} else if lb.Expired {
		title, text := locales.ListenBrainzSettingsNoLongerAccepts(listenbrainzName(lb)), listenbrainzExpiredText(lb)
		s.found(title, text, func() {
			s.alert(title, text, func() {
				again := s.listenbrainzDraft(listenbrainzAgainKey)
				asig := again.signal()
				in := keyboard(ui.TextInput(asig), fieldCode)
				in.Password(true)
				in.Placeholder(locales.ListenBrainzSettingsNewTokenPlaceholder())
				in.Key(listenbrainzAgainKey).Style(style.Width(260)).Label(locales.ListenBrainzSettingsNewTokenLabel())
				busy := s.signingIn == "listenbrainz"
				label := locales.ListenBrainzSettingsConnectAgain()
				if busy {
					label = locales.ListenBrainzSettingsChecking()
				}
				s.button("listenbrainz-reconnect", label, true).Disabled(func() bool {
					return busy || strings.TrimSpace(asig.Get()) == ""
				}).OnClick(func() {
					tok := strings.TrimSpace(asig.Peek())
					asig.Set("")
					again.text = ""
					s.account("listenbrainz", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error {
						return s.svc.Accounts.ListenBrainzReconnect(ctx, tok)
					})
				})
			}).Style(style.Margin(12, 0))
		})
	}
	s.row(locales.AccountSettingsScrobblingAs(lb.Name), listenbrainzAbout(lb), func() {
		s.settingsSwitch(&s.set.ListenBrainzScrobbling, locales.ListenBrainzSettingsScrobbleSwitch(), s.save)
	})
	if lb.Waiting > 0 && !lb.Expired && lb.Other == "" {
		s.hint(waitingText(lb.Waiting, "listen", listenbrainzName(lb)))
	}
	if lb.Plain {
		s.listenbrainzWarning()
	}
	s.helpRow(locales.ListenBrainzSettingsLovesTitle(), locales.ListenBrainzSettingsLoves(), func() {
		s.settingsSwitch(&s.set.ListenBrainzLoves, locales.ListenBrainzSettingsLovesSwitch(), s.save)
	})
	s.found(locales.AccountSettingsDisconnect(), "sign out log out of ListenBrainz", func() {
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			s.button("listenbrainz-out", locales.AccountSettingsDisconnect(), false).OnClick(func() {
				s.ask(locales.ListenBrainzSettingsDisconnectAskTitle(), listenbrainzDisconnectText(lb), locales.AccountSettingsDisconnect(), func() {
					s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.ListenBrainzLogout(ctx) })
				})
			})
		})
	})
}

// listenbrainzWarning warns that the token travels unencrypted.
func (s *shell) listenbrainzWarning() {
	s.found("", locales.ListenBrainzSettingsPlain(), func() {
		ui.Text(locales.ListenBrainzSettingsPlain()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0), style.MaxWidth(720))
	})
}

// plainHTTP reports whether a server's address, as the user writes it, is
// one of plain http.
func plainHTTP(addr string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(addr)), "http://")
}

// listenbrainzName names the server the connection is to: ListenBrainz,
// or the host of the user's own.
func listenbrainzName(lb app.ListenBrainzAccount) string {
	if lb.Server == "" {
		return "ListenBrainz"
	}
	if u, err := url.Parse(lb.Server); err == nil && u.Host != "" {
		return u.Host
	}
	return locales.ListenBrainzSettingsYourServer()
}

// listenbrainzAbout says what scrobbling to the server does.
func listenbrainzAbout(lb app.ListenBrainzAccount) string {
	if lb.Server != "" {
		return locales.ListenBrainzSettingsAboutServer(listenbrainzName(lb))
	}
	return locales.ListenBrainzSettingsAboutListenBrainz()
}

// listenbrainzExpiredText tells what to do when the server refuses the
// token.
func listenbrainzExpiredText(lb app.ListenBrainzAccount) string {
	if lb.Server == "" {
		return locales.ListenBrainzSettingsExpiredListenBrainz(lb.Waiting)
	}
	return locales.ListenBrainzSettingsExpiredServer(lb.Waiting)
}

// listenbrainzOtherText asks what becomes of the waiting listens when the
// new token is another user's.
func listenbrainzOtherText(lb app.ListenBrainzAccount) string {
	return locales.ListenBrainzSettingsOtherText(lb.Waiting, lb.Name, lb.Other)
}

// listenbrainzDisconnectText is the question disconnecting asks.
func listenbrainzDisconnectText(lb app.ListenBrainzAccount) string {
	return locales.ListenBrainzSettingsDisconnectAskBody(listenbrainzName(lb), lb.Waiting)
}
