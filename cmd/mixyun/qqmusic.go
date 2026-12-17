package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/png"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) qqmusicAccount(c *ui.Context, qq app.QQMusicAccount) {
	s.group(c, locales.AccountsQQMusicGroup(), func() {
		if qq.Expired {
			title := locales.AccountSettingsQQMusicExpiredTitle()
			text := locales.AccountSettingsQQMusicExpiredBody()
			s.found(c, title, text, func() {
				s.alert(c, title, text, func() {
					if s.button(c, "qqmusic-again", locales.AccountSettingsQQMusicScanAgain(), true).Disabled(s.signingIn != "").Clicked() {
						s.startQQMusicLogin()
					}
					if !qq.SignedIn && s.button(c, "qqmusic-out", locales.AccountSettingsSignOut(), false).Disabled(s.signingIn != "").Clicked() {
						s.account("qqmusic", "", s.svc.Accounts.QQMusicLogout)
					}
				}).Margin(12, 0)
			})
			if !qq.SignedIn {
				return
			}
		}
		if qq.SignedIn {
			who := locales.AccountSettingsSignedIn()
			if qq.UIN != "" {
				who = locales.AccountSettingsSignedInAs(qq.UIN)
			}
			s.row(c, who, locales.AccountSettingsQQMusicSignedInDesc(), func() {
				if qq.VIP {
					ui.Text(c, "VIP").FontSize(s.lk.smallSize()).TextColor(s.lk.accent).Shrink(0)
				}
				if s.button(c, "qqmusic-out", locales.AccountSettingsSignOut(), false).Disabled(s.signingIn != "").Clicked() {
					s.account("qqmusic", "", s.svc.Accounts.QQMusicLogout)
				}
			}, "sign out, log out, vip, qqmusic")
			return
		}
		s.row(c, locales.AccountSettingsQQMusicTitle(), locales.AccountSettingsQQMusicHint(), func() {
			if s.button(c, "qqmusic-in", locales.AccountSettingsQQMusicTitle(), true).Disabled(s.signingIn != "").Clicked() {
				s.startQQMusicLogin()
			}
		}, "qqmusic, sign in, log in, qr")
	})
}

func (s *shell) startQQMusicLogin() {
	s.cancelNetEaseLogin()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	seq := s.neteaseQR.seq
	s.neteaseQR = neteaseQRState{open: true, qqmusic: true, loading: true, seq: seq, cancel: cancel}
	go func() {
		defer cancel()
		report := func(status netease.QRStatus, err error) {
			s.update(func() { s.netEaseLoginResult(seq, status, err) })
		}
		request, stop := context.WithTimeout(ctx, 20*time.Second)
		qr, err := s.svc.Accounts.QQMusicQR(request)
		stop()
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return
			}
			report(0, err)
			return
		}
		img, _, err := image.Decode(bytes.NewReader(qr.Image))
		if err != nil {
			report(0, err)
			return
		}
		bmp := ui.NewBitmap(img)
		s.update(func() {
			if dialog := &s.neteaseQR; dialog.open && dialog.seq == seq {
				dialog.loading, dialog.image, dialog.status = false, bmp, netease.QRWaiting
			}
		})
		watchNetEaseQR(ctx, 2*time.Second, func(request context.Context) (netease.QRStatus, error) {
			status, _, err := s.svc.Accounts.QQMusicQRCheck(request, qr.Key)
			if err != nil {
				return 0, err
			}
			return mapQQMusicQRStatus(status), nil
		}, report)
	}()
}

func mapQQMusicQRStatus(status qqmusic.QRStatus) netease.QRStatus {
	switch status {
	case qqmusic.QRSigned:
		return netease.QRSigned
	case qqmusic.QRConfirm:
		return netease.QRConfirm
	case qqmusic.QRWaiting:
		return netease.QRWaiting
	case qqmusic.QRExpired:
		return netease.QRExpired
	default:
		return netease.QRStatus(status)
	}
}
