package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) bilibiliAccount(c *ui.Context, connected bool) {
	s.group(c, "Bilibili", func() {
		if connected {
			s.row(c, locales.AccountSettingsSignedIn(), locales.AccountSettingsBilibiliFolders(), func() {
				if s.button(c, "bilibili-out", locales.AccountSettingsSignOut(), false).Disabled(s.signingIn != "").Clicked() {
					s.account("bilibili", "", s.svc.Accounts.BilibiliLogout)
				}
			})
			return
		}
		s.row(c, locales.AccountSettingsBilibiliTitle(), locales.AccountSettingsBilibiliHint(), func() {
			if s.button(c, "bilibili-in", locales.AccountSettingsBilibiliTitle(), true).Disabled(s.signingIn != "").Clicked() {
				s.startBilibiliLogin()
			}
		})
	})
}

func (s *shell) startBilibiliLogin() {
	s.cancelNetEaseLogin()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	seq := s.neteaseQR.seq
	s.neteaseQR = neteaseQRState{open: true, bilibili: true, loading: true, seq: seq, cancel: cancel}
	go func() {
		defer cancel()
		report := func(status netease.QRStatus, err error) { s.update(func() { s.netEaseLoginResult(seq, status, err) }) }
		qr, err := s.svc.Accounts.BilibiliQR(ctx)
		if err != nil {
			report(0, err)
			return
		}
		s.update(func() {
			if dialog := &s.neteaseQR; dialog.open && dialog.seq == seq {
				dialog.loading, dialog.matrix, dialog.status = false, qr.Matrix, netease.QRWaiting
			}
		})
		watchNetEaseQR(ctx, 2*time.Second, func(request context.Context) (netease.QRStatus, error) {
			status, err := s.svc.Accounts.BilibiliCheck(request, qr)
			if err != nil {
				return 0, err
			}
			switch status {
			case bilibili.Confirmed:
				return netease.QRSigned, nil
			case bilibili.Scanned:
				return netease.QRConfirm, nil
			case bilibili.Waiting:
				return netease.QRWaiting, nil
			default:
				return netease.QRExpired, nil
			}
		}, report)
	}()
}

func (s *shell) bilibiliLibrary(c *ui.Context) {
	const key = "bilibili:favorites"
	folders := fetch(s, key, s.svc.Collection.BilibiliFavorites)
	switch {
	case !folders.done:
		s.loading(c)
	case folders.err != nil:
		s.problem(c, folders.err, func() { s.forget(key) })
	case len(folders.value) == 0:
		ui.Text(c, locales.AccountSettingsBilibiliEmpty())
	default:
		s.shelf(c, key, locales.AccountSettingsBilibiliFolders(), func() {
			s.nearShelfTiles(c, key, len(folders.value), func(i int) {
				folder := folders.value[i]
				if len(folder.Artwork) == 0 && folder.TrackCount > 0 {
					folder.Artwork = s.playlistStart(folder.ID).value.Artwork
				}
				s.playlistTile(c, key+count(i), folder)
			})
		})
	}
}
