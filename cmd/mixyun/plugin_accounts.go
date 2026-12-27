package main

import (
	"context"
	"image"
	"image/draw"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/qrcode"
	"github.com/fzn0x/mixmusic/locales"
)

const pluginAccountLoad = "plugin-account:"

func (s *shell) syncPluginSourceLoads() {
	revision := s.a.PluginSources().Revision()
	if s.pluginSourceRevision == revision {
		return
	}
	s.pluginSourceRevision = revision
	for key := range s.loads {
		if strings.HasPrefix(key, "plugin-") || strings.HasPrefix(key, "playlist:pl:") {
			delete(s.loads, key)
		}
	}
}

func (s *shell) pluginAccountStatus(source media.Source) *loaded[pluginsources.AccountStatus] {
	key := pluginAccountLoad + string(source)
	s.keepFresh(key, 5*time.Minute)
	return fetch(s, key, func(ctx context.Context) (pluginsources.AccountStatus, error) {
		return s.a.PluginSources().Account(ctx, source)
	})
}

func (s *shell) pluginAccounts(c *ui.Context) {
	for _, source := range s.a.PluginSources().List() {
		if source.Auth && s.sourceOn(source.Source) {
			s.pluginAccount(c, source)
		}
	}
}

func (s *shell) pluginAccount(c *ui.Context, entry pluginsources.Entry) {
	key := "source-account-" + string(entry.Source)
	s.group(c, entry.Name, func() {
		res := s.pluginAccountStatus(entry.Source)
		if !res.done {
			s.found(c, entry.Name, locales.AccountSettingsPluginQRSignIn(), func() { s.loading(c) })
			return
		}
		if res.err != nil {
			s.found(c, entry.Name, res.err.Error(), func() {
				s.problem(c.Key(key+"-problem"), res.err, func() { s.forget(pluginAccountLoad + string(entry.Source)) })
			})
		}
		st := res.value
		if st.SignedIn {
			who := locales.AccountSettingsSignedIn()
			if st.Name != "" {
				who = locales.AccountSettingsSignedInAs(st.Name)
			}
			s.found(c, who, st.Benefit+" "+locales.AccountSettingsSignOut(), func() {
				s.settingRow(c, func(text ui.Element) {
					text.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
							if st.Avatar != "" {
								s.cover(c, key+"-avatar", []media.Image{{URL: st.Avatar}}, 40, true).Shrink(0)
							}
							ui.Column(c).MinWidth(0).Gap(4).Children(func() {
								ui.Text(c, who).FontSize(s.lk.bodySize())
								if st.Benefit != "" {
									ui.Text(c, st.Benefit).FontSize(s.lk.smallSize()).TextColor(s.lk.muted)
								}
							})
						})
					})
				}, func() {
					if s.button(c, key+"-out", locales.AccountSettingsSignOut(), false).Disabled(s.signingIn != "").Clicked() {
						s.ask(entry.Name, locales.AccountSettingsPluginSignOut(), locales.AccountSettingsSignOut(), func() {
							s.account(key, "", func(ctx context.Context) error {
								return s.a.PluginSources().SignOut(ctx, entry.Source)
							})
						})
					}
				})
			})
			return
		}
		s.row(c, locales.AccountSettingsPluginSignedOut(), "", func() {
			if entry.QR && s.button(c, key+"-qr", locales.AccountSettingsPluginQRSignIn(), true).Disabled(s.signingIn != "").Clicked() {
				s.startPluginQR(entry)
			}
		}, locales.AccountSettingsPluginQRSignIn())
	})
}

type pluginQRDialog struct {
	entry  pluginsources.Entry
	cancel context.CancelFunc
	matrix [][]bool
	result pluginsources.QRResult
	err    error
}

func (s *shell) cancelPluginQR() {
	if q := s.pluginQR; q != nil {
		q.cancel()
		s.pluginQR = nil
	}
}

func (s *shell) startPluginQR(entry pluginsources.Entry) {
	s.cancelPluginQR()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	q := &pluginQRDialog{entry: entry, cancel: cancel}
	s.pluginQR = q
	go func() {
		defer cancel()
		reg := s.a.PluginSources()
		code, err := reg.QRStart(ctx, entry.Source, entry.Generation)
		if err == nil {
			matrix := code.Matrix
			if matrix == nil {
				matrix, err = qrcode.Matrix(code.URL)
			}
			if err == nil {
				s.update(func() {
					if s.pluginQR == q {
						q.matrix = matrix
					}
				})
			}
		}
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		result := pluginsources.QRResult{}
		for err == nil {
			select {
			case <-ctx.Done():
				err = ctx.Err()
			case <-ticker.C:
				result, err = reg.QRPoll(ctx, entry.Source, entry.Generation, code.Key)
			}
			if err != nil || result.Status == pluginsources.QRSignedIn || result.Status == pluginsources.QRExpired {
				break
			}
			update := result
			s.update(func() {
				if s.pluginQR == q {
					q.result = update
				}
			})
			ticker.Reset(2 * time.Second)
		}
		timedOut := ctx.Err() == context.DeadlineExceeded
		s.update(func() {
			if s.pluginQR != q {
				return
			}
			if result.Status == pluginsources.QRSignedIn && err == nil {
				s.cancelPluginQR()
				return
			}
			q.err, q.result = err, result
			if timedOut {
				q.err, q.result = nil, pluginsources.QRResult{Status: pluginsources.QRExpired}
			}
		})
	}()
}

func (s *shell) pluginSignInDialog(c *ui.Context) {
	q := s.pluginQR
	if q == nil {
		return
	}
	entry, registered := s.a.PluginSources().Get(q.entry.Source)
	if !registered || entry.Generation != q.entry.Generation || !s.sourceOn(entry.Source) {
		s.cancelPluginQR()
		return
	}
	open := true
	ended := q.err != nil || q.result.Status == pluginsources.QRExpired
	s.dialog(c, &open, dialogOptions{key: "plugin-qr", title: q.entry.Name + " · " + locales.AccountSettingsPluginQRSignIn(), width: 360}, func() {
		ui.Column(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			message := locales.AccountSettingsPluginQRWaiting()
			switch {
			case q.err != nil:
				message = q.err.Error()
			case q.result.Status == pluginsources.QRExpired:
				message = locales.AccountSettingsPluginQRExpired()
			case q.result.Status == pluginsources.QRConfirm:
				message = locales.AccountSettingsPluginQRConfirm()
			case len(q.matrix) == 0:
				message = locales.AccountSettingsPluginQRLoading()
			case onPhone:
				message = locales.AccountSettingsPluginQRPhone()
			}
			if !ended && len(q.matrix) > 0 {
				w, _ := c.Size()
				side := min(max(w-120, 140), 242)
				ui.Box(c.Key("plugin-qr-matrix")).Size(side, side).Draw(func(p *ui.Painter, r ui.Rect) {
					drawPluginQR(p, r, q.matrix)
				})
			}
			if q.result.Message != "" && q.err == nil {
				message = q.result.Message
			}
			ui.Text(c, message).FontSize(s.lk.bodySize()).TextAlign(ui.Center)
		})
	}, func() {
		if onPhone && !ended && len(q.matrix) > 0 && q.result.Status != pluginsources.QRConfirm {
			if s.dialogButton(c, "plugin-qr-save", locales.AccountSettingsPluginQRSave(), true).Clicked() {
				matrix := q.matrix
				go s.savePhoneImage("Mixyun-login.png", func(path string) (string, error) {
					return writeImagePNG(path, pluginQRImage(matrix))
				})
			}
		}
		if ended && s.dialogButton(c, "plugin-qr-retry", locales.AccountSettingsPluginQRRetry(), true).Clicked() {
			s.startPluginQR(entry)
		}
		if s.dialogButton(c, "plugin-qr-cancel", locales.ShortcutsCancel(), false).Clicked() {
			open = false
		}
	})
	if !open {
		s.cancelPluginQR()
	}
}

const qrQuiet = 4

// Keep the same white border and whole modules in the photo picker and on screen.
func pluginQRImage(matrix [][]bool) image.Image {
	const scale = 8
	side := (len(matrix) + 2*qrQuiet) * scale
	img := image.NewGray(image.Rect(0, 0, side, side))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	for y, row := range matrix {
		for x, dark := range row {
			if dark {
				left, top := (x+qrQuiet)*scale, (y+qrQuiet)*scale
				draw.Draw(img, image.Rect(left, top, left+scale, top+scale), image.Black, image.Point{}, draw.Src)
			}
		}
	}
	return img
}

func drawPluginQR(p *ui.Painter, r ui.Rect, matrix [][]bool) {
	n := len(matrix) + 2*qrQuiet
	module := max(1, int(r.W)/n)
	pad := (r.W - float32(module*n)) / 2
	p.Fill(r, ui.RGBA(255, 255, 255, 1), 0)
	ink := ui.RGBA(0, 0, 0, 1)
	for y, row := range matrix {
		for x, dark := range row {
			if dark {
				p.Fill(ui.Rect{X: r.X + pad + float32((x+qrQuiet)*module), Y: r.Y + pad + float32((y+qrQuiet)*module), W: float32(module), H: float32(module)}, ink, 0)
			}
		}
	}
}
