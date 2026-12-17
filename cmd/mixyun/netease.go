package main

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) neteaseAccount(c *ui.Context, ne app.NetEaseAccount) {
	s.group(c, locales.AccountsNetEaseGroup(), func() {
		if !ne.SignedIn {
			hint := locales.AccountSettingsNetEaseHint() + " " + locales.AccountSettingsNetEaseWeb()
			if onPhone {
				hint = locales.AccountSettingsNetEaseAppHint() + " " + locales.AccountSettingsNetEaseMobile()
			}
			s.found(c, locales.AccountSettingsNetEaseSignInTitle(), hint+" "+locales.AccountSettingsNetEaseQRScan()+" "+locales.AccountSettingsNetEaseQRWaiting(), func() {
				ui.Row(c).Wrap().Gap(8).Padding(12, 0).Children(func() {
					if onPhone && s.button(c, "netease-app", locales.AccountSettingsNetEaseMobile(), true).Disabled(s.signingIn != "").Clicked() {
						s.startNetEaseLogin(true)
					}
					if s.button(c, "netease-in", locales.AccountSettingsNetEaseQRScan(), !onPhone).Disabled(s.signingIn != "").Clicked() {
						s.startNetEaseLogin(false)
					}
					if !onPhone {
						label := locales.AccountSettingsNetEaseWeb()
						if s.signingIn == "netease" {
							label = locales.AccountSettingsWaitingWindow()
						}
						if s.button(c, "netease-web", label, false).Disabled(s.signingIn != "").Clicked() {
							s.account("netease", locales.AccountSettingsNetEaseSignedIn(), func(ctx context.Context) error {
								_, err := s.svc.Accounts.NetEaseLogin(ctx)
								return err
							})
						}
					}
				})
			})
			return
		}
		if ne.Error != "" {
			s.found(c, locales.AccountSettingsNetEaseRefused(), ne.Error, func() {
				s.alert(c, locales.AccountSettingsNetEaseRefused(), ne.Error, nil).Margin(12, 0)
			})
		}
		who := locales.AccountSettingsSignedIn()
		if ne.Profile != nil {
			who = locales.AccountSettingsSignedInAs(ne.Profile.Name)
		}
		s.found(c, who, locales.AccountSettingsNetEaseSignedInDesc()+" "+locales.AccountSettingsSignOut()+" log out", func() {
			ui.Row(c).Padding(12, 0).Gap(12).AlignItems(ui.Center).Children(func() {
				if ne.Profile != nil && ne.Profile.ImageURL != "" {
					s.cover(c, "netease-avatar", []media.Image{{URL: ne.Profile.ImageURL}}, 40, true)
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, who).FontSize(s.lk.bodySize()).MaxLines(2)
					if ne.Profile == nil && ne.Error == "" && !s.lk.phone {
						ui.Text(c, locales.AccountSettingsNetEaseSignedInDesc()).FontSize(s.lk.smallSize()).TextColor(s.lk.muted)
					}
				})
				if ne.Profile != nil && ne.Profile.VIP {
					ui.Text(c, "VIP").FontSize(s.lk.smallSize()).TextColor(s.lk.accent).Shrink(0)
				}
				if s.button(c, "netease-out", locales.AccountSettingsSignOut(), false).Clicked() {
					s.ask(locales.AccountSettingsNetEaseSignOutTitle(), locales.AccountSettingsNetEaseSignOutBody(), locales.AccountSettingsSignOut(), func() {
						s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.NetEaseLogout(ctx) })
					})
				}
			})
		})
	})
}

// neteaseLibrary shows the user's playlists on NetEase Cloud Music, then
// the songs they liked there. NetEase keeps no albums or artists for it.
func (s *shell) neteaseLibrary(c *ui.Context) {
	col := s.svc.Collection
	none := func(context.Context) ([]media.Album, error) { return nil, nil }
	noArtists := func(context.Context) ([]media.Artist, error) { return nil, nil }
	s.serviceLibrary(c, "netease",
		fetch(s, "netease:playlists", col.NetEasePlaylists),
		fetch(s, "netease:albums", none),
		fetch(s, "netease:artists", noArtists),
		func(c *ui.Context) {
			liked := fetch(s, "netease:liked", col.NetEaseLiked)
			var links func()
			if liked.done && liked.err == nil && len(liked.value.Tracks) > 0 {
				links = func() {
					if s.link(c, "netease-sync-liked", locales.NeteaseSyncToLiked()) {
						s.syncTracksToLiked(liked.value.Tracks, locales.NeteaseLiked())
					}
				}
			}
			s.sectionHead(c, locales.NeteaseLiked(), links)
			switch {
			case !liked.done:
				s.loading(c)
			case liked.err != nil:
				s.problem(c, liked.err, func() { s.forget("netease:liked") })
			default:
				s.trackList(c, "netease-liked", liked.value.Tracks, trackListOptions{art: true, album: true, empty: locales.NeteaseNoLiked()})
			}
		})
}

// syncTracksToLiked adds tracks from a NetEase playlist into Mixyun's Liked
// songs in one batch and reports how many new tracks were added.
func (s *shell) syncTracksToLiked(tracks []media.Track, title string) {
	for _, t := range tracks {
		if s.a.IsDisliked(t.ID) {
			s.p.Disliked(t.ID, false)
		}
	}
	go func() {
		added, err := s.svc.Collection.LikeTracks(tracks)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.tick(feelSuccess)
			if added == 0 {
				s.notes = append(s.notes, notice(locales.NeteaseSyncLikedNone(title)))
			} else {
				s.notes = append(s.notes, notice(locales.NeteaseSyncLikedDone(added, title)))
			}
		})
	}()
}

// syncNetEasePlaylistToLiked fetches a NetEase playlist and syncs all of its
// tracks into Mixyun's Liked songs.
func (s *shell) syncNetEasePlaylistToLiked(id, title string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		p, err := s.svc.Catalog.Playlist(ctx, id)
		if err != nil {
			s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
			return
		}
		name := title
		if name == "" {
			name = p.Title
		}
		s.update(func() { s.syncTracksToLiked(p.Tracks, name) })
	}()
}

type neteaseQRState struct {
	bilibili bool
	qqmusic  bool
	open     bool
	seq      int
	cancel   context.CancelFunc
	viaApp   bool
	loading  bool
	retrying bool
	matrix   [][]bool
	image    *ui.Bitmap
	status   netease.QRStatus
	err      string
}

func (s *shell) cancelNetEaseLogin() {
	if cancel := s.neteaseQR.cancel; cancel != nil {
		cancel()
	}
	s.neteaseQR = neteaseQRState{seq: s.neteaseQR.seq + 1}
}

func (s *shell) startNetEaseLogin(viaApp bool) {
	s.cancelNetEaseLogin()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	seq := s.neteaseQR.seq
	s.neteaseQR = neteaseQRState{open: true, seq: seq, cancel: cancel, viaApp: viaApp, loading: true}
	go func() {
		defer cancel()
		if viaApp {
			_, err := s.svc.Accounts.NetEaseAppLogin(ctx)
			s.update(func() { s.netEaseLoginResult(seq, netease.QRSigned, err) })
			return
		}
		request, stop := context.WithTimeout(ctx, 20*time.Second)
		code, err := s.svc.Accounts.NetEaseQR(request)
		stop()
		if err != nil {
			s.update(func() { s.netEaseLoginResult(seq, 0, err) })
			return
		}
		s.update(func() {
			if dialog := &s.neteaseQR; dialog.open && dialog.seq == seq {
				dialog.loading, dialog.matrix, dialog.status = false, code.Matrix, netease.QRWaiting
			}
		})
		watchNetEaseQR(ctx, time.Second, func(request context.Context) (netease.QRStatus, error) {
			status, _, err := s.svc.Accounts.NetEaseQRCheck(request, code.Key)
			return status, err
		}, func(status netease.QRStatus, err error) {
			s.update(func() { s.netEaseLoginResult(seq, status, err) })
		})
	}()
}

func watchNetEaseQR(ctx context.Context, interval time.Duration, check func(context.Context) (netease.QRStatus, error), report func(netease.QRStatus, error)) {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	failures := 0
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				report(netease.QRExpired, nil)
			}
			return
		case <-timer.C:
		}
		request, cancel := context.WithTimeout(ctx, 10*time.Second)
		status, err := check(request)
		cancel()
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		if ctx.Err() != nil && status != netease.QRSigned {
			report(netease.QRExpired, nil)
			return
		}
		var network *url.Error
		if status != netease.QRSigned && failures < 3 && (errors.As(err, &network) || errors.Is(err, context.DeadlineExceeded)) {
			failures++
			report(0, nil)
			timer.Reset(interval << failures)
			continue
		}
		if status == 0 && err == nil {
			err = errors.New("missing QR status")
		}
		report(status, err)
		if err != nil || status != netease.QRWaiting && status != netease.QRConfirm {
			return
		}
		failures = 0
		timer.Reset(interval)
	}
}

func (s *shell) netEaseLoginResult(seq int, status netease.QRStatus, err error) {
	dialog := &s.neteaseQR
	if !dialog.open || dialog.seq != seq {
		return
	}
	dialog.loading, dialog.retrying = false, false
	switch {
	case err != nil:
		dialog.err = locales.AccountSettingsNetEaseQRProblem()
	case status == 0:
		dialog.retrying = true
	case status == netease.QRSigned:
		bili := dialog.bilibili
		qq := dialog.qqmusic
		s.cancelNetEaseLogin()
		clear(s.loads)
		switch {
		case bili:
			s.notes = append(s.notes, notice(locales.AccountSettingsSignedIn()))
		case qq:
			s.notes = append(s.notes, notice(locales.AccountSettingsQQMusicSignedIn()))
		default:
			s.notes = append(s.notes, notice(locales.AccountSettingsNetEaseSignedIn()))
		}
	case status == netease.QRExpired:
		dialog.status, dialog.matrix, dialog.image = status, nil, nil
	case status == netease.QRWaiting || status == netease.QRConfirm:
		dialog.status = status
	default:
		if dialog.qqmusic {
			dialog.err = locales.AccountSettingsQQMusicRefused()
		} else {
			dialog.err = locales.AccountSettingsNetEaseRefused()
		}
	}
}

func (s *shell) neteaseQRDialog(c *ui.Context) {
	q := &s.neteaseQR
	if !q.open {
		return
	}
	k := &s.lk
	title := locales.AccountSettingsNetEaseSignInTitle()
	waiting, confirm := locales.AccountSettingsNetEaseQRWaiting(), locales.AccountSettingsNetEaseQRConfirm()
	retry := func() { s.startNetEaseLogin(false) }
	if q.bilibili {
		title = locales.AccountSettingsBilibiliTitle()
		waiting = locales.AccountSettingsBilibiliHint()
		confirm = locales.AccountSettingsBilibiliConfirm()
		retry = s.startBilibiliLogin
	} else if q.qqmusic {
		title = locales.AccountSettingsQQMusicTitle()
		waiting = locales.AccountSettingsQQMusicQRWaiting()
		confirm = locales.AccountSettingsQQMusicQRConfirm()
		retry = s.startQQMusicLogin
	}
	s.dialog(c, &q.open, dialogOptions{key: "netease-qr", title: title, width: 360}, func() {
		ui.Column(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			switch {
			case q.err != "":
				ui.Text(c, q.err).FontSize(k.bodySize()).TextColor(k.text).TextAlign(ui.Center)
			case q.viaApp:
				ui.Text(c, locales.AccountSettingsNetEaseAppHint()).FontSize(k.bodySize()).TextColor(k.text).TextAlign(ui.Center)
			case q.status == netease.QRExpired:
				ui.Text(c, locales.AccountSettingsNetEaseQRExpired()).FontSize(k.bodySize()).TextColor(k.text).TextAlign(ui.Center)
			case q.loading:
				ui.Text(c, locales.AccountSettingsNetEaseQRLoading()).FontSize(k.bodySize()).TextColor(k.muted).TextAlign(ui.Center)
			case len(q.matrix) > 0 || q.image != nil:
				w, _ := c.Size()
				side := min(max(w-120, 140), 220)
				if len(q.matrix) > 0 {
					matrix := q.matrix
					ui.Box(c.Key("netease-qr-img")).Size(side, side).Radius(k.radiusSm).Clip().Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(r, ui.RGBA(255, 255, 255, 1), 0)
						n := len(matrix)
						quiet := 4
						mod := r.W / float32(n+2*quiet)
						dark := ui.RGBA(0, 0, 0, 1)
						for row := 0; row < n; row++ {
							for col := 0; col < n; col++ {
								if matrix[row][col] {
									p.Fill(ui.Rect{
										X: r.X + float32(col+quiet)*mod,
										Y: r.Y + float32(row+quiet)*mod,
										W: mod + 0.5,
										H: mod + 0.5,
									}, dark, 0)
								}
							}
						}
					})
				} else {
					ui.Box(c.Key("qqmusic-qr-img")).Size(side, side).Radius(k.radiusSm).Clip().Background(ui.RGBA(255, 255, 255, 1)).Center().Children(func() {
						ui.Image(c, q.image).Size(side, side).Fit(ui.Contain)
					})
				}
				msg := waiting
				switch {
				case q.retrying:
					msg = locales.AccountSettingsNetEaseQRRetry()
				case q.status == netease.QRConfirm:
					msg = confirm
				}
				ui.Text(c, msg).FontSize(k.smallSize()).TextColor(k.muted).TextAlign(ui.Center)
			}
		})
	}, func() {
		if q.viaApp {
			if s.dialogButton(c, "netease-switch-qr", locales.AccountSettingsNetEaseQRScan(), true).Clicked() {
				s.startNetEaseLogin(false)
			}
		} else if q.err != "" || q.status == netease.QRExpired {
			if s.dialogButton(c, "netease-qr-refresh", locales.AccountSettingsNetEaseQRRefresh(), true).Clicked() {
				retry()
			}
		}
		if s.dialogButton(c, "netease-qr-cancel", locales.ShortcutsCancel(), false).Clicked() {
			q.open = false
		}
	})
	if !q.open {
		s.cancelNetEaseLogin()
	}
}
