package main

import (
	"context"
	"image"
	"image/draw"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/qrcode"
	"github.com/fzn0x/mixmusic/locales"
)

const pluginAccountLoad = "plugin-account:"

func (s *shell) syncPluginSourceLoads() bool {
	revision := s.a.PluginSources().Revision()
	if s.pluginSourceRevision == revision {
		return false
	}
	s.pluginSourceRevision = revision
	s.pruneLikedRequests(true)
	for key := range s.loads {
		if strings.HasPrefix(key, "plugin-") || strings.HasPrefix(key, "playlist:pl:") {
			if read, ok := s.loads[key].(*playlistRead); ok && read.cancel != nil {
				read.cancel()
			}
			delete(s.loads, key)
		}
	}
	return true
}

func (s *shell) pluginAccountStatus(source media.Source) *loaded[pluginsources.AccountStatus] {
	key := pluginAccountLoad + string(source)
	s.keepFresh(key, 5*time.Minute)
	return fetch(s, key, func(ctx context.Context) (pluginsources.AccountStatus, error) {
		return libraryRead(s.a.PluginSources().Account(ctx, source))
	})
}

func (s *shell) pluginAccounts() {
	for _, source := range s.a.PluginSources().List() {
		if source.Auth && s.sourceOn(source.Source) {
			s.pluginAccount(source)
		}
	}
}

func (s *shell) pluginSignOutButton(entry pluginsources.Entry) {
	key := "source-account-" + string(entry.Source)
	s.button(key+"-out", locales.AccountSettingsSignOut(), false).Disabled(s.signingIn != "").OnClick(func() {
		s.ask(entry.Name, locales.AccountSettingsPluginSignOut(), locales.AccountSettingsSignOut(), func() {
			s.account(key, "", func(ctx context.Context) error {
				return s.a.PluginSources().SignOut(ctx, entry.Source)
			})
		})
	})
}

func (s *shell) pluginAccount(entry pluginsources.Entry) {
	key := "source-account-" + string(entry.Source)
	res := s.pluginAccountStatus(entry.Source)
	s.accountGroup(entry.Name, res.done && res.err == nil && res.value.SignedIn, func() {
		if !res.done {
			s.found(entry.Name, locales.AccountSettingsPluginQRSignIn(), func() { s.loading() })
			return
		}
		if res.err != nil {
			s.found(entry.Name, res.err.Error(), func() {
				s.problem(res.err, func() { s.forget(pluginAccountLoad + string(entry.Source)) })
			})
		}
		st := res.value
		if st.SignedIn {
			who := locales.AccountSettingsSignedIn()
			if st.Name != "" {
				who = locales.AccountSettingsSignedInAs(st.Name)
			}
			s.found(who, st.Benefit+" "+locales.AccountSettingsSignOut(), func() {
				s.settingRow(func(text ui.Element) {
					text.Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
							if st.Avatar != "" {
								s.cover(key+"-avatar", []media.Image{{URL: st.Avatar}}, 40, true).Style(style.NoShrink(true))
							}
							ui.Column().Style(style.MinWidth(0), style.Gap(4)).Children(func() {
								ui.Text(who).Style(style.FontSize(s.lk.bodySize()))
								if st.Benefit != "" {
									ui.Text(st.Benefit).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted))
								}
							})
						})
					})
				}, func() {
					s.pluginSignOutButton(entry)
				})
			})
			return
		}
		s.row(locales.AccountSettingsPluginSignedOut(), "", func() {
			if entry.QR {
				s.button(key+"-qr", locales.AccountSettingsPluginQRSignIn(), true).Disabled(s.signingIn != "").OnClick(func() {
					s.startPluginQR(entry)
				})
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
	// Signals mirror the dialog's data for its retained content.
	matrixSig *ui.Signal[[][]bool]
	resultSig *ui.Signal[pluginsources.QRResult]
	errSig    *ui.Signal[error]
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
	var noErr error
	q := &pluginQRDialog{
		entry: entry, cancel: cancel,
		matrixSig: ui.NewSignalFunc[[][]bool](nil, nil),
		resultSig: ui.NewSignal(pluginsources.QRResult{}),
		errSig:    ui.NewSignalFunc(noErr, nil),
	}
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
						q.matrixSig.Set(matrix)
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
					q.resultSig.Set(update)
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
				s.forget(pluginAccountLoad + string(entry.Source))
				s.refreshPageView()
				return
			}
			q.err, q.result = err, result
			if timedOut {
				q.err, q.result = nil, pluginsources.QRResult{Status: pluginsources.QRExpired}
			}
			q.errSig.Set(q.err)
			q.resultSig.Set(q.result)
		})
	}()
}

func (s *shell) pluginSignInDialog() {
	c := ui.Current()
	q := s.pluginQR
	if q == nil {
		return
	}
	entry, registered := s.a.PluginSources().Get(q.entry.Source)
	if !registered || entry.Generation != q.entry.Generation || !s.sourceOn(entry.Source) {
		s.cancelPluginQR()
		return
	}
	if q.matrixSig == nil {
		q.matrixSig = ui.NewSignalFunc(q.matrix, nil)
		q.resultSig = ui.NewSignal(q.result)
		q.errSig = ui.NewSignalFunc(q.err, nil)
	}
	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(on, _ bool) {
		if !on {
			s.cancelPluginQR()
		}
	})
	ended := ui.NewMemo(func() bool {
		return q.errSig.Get() != nil || q.resultSig.Get().Status == pluginsources.QRExpired
	})
	size := c.Size()
	side := ui.NewMemo(func() float32 {
		w := size.Get().Width
		return min(max(w-120, 140), 242)
	})
	s.dialog(open, dialogOptions{key: "plugin-qr", title: q.entry.Name + " · " + locales.AccountSettingsPluginQRSignIn(), width: 360}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			message := func() string {
				err := q.errSig.Get()
				res := q.resultSig.Get()
				switch {
				case err != nil:
					return err.Error()
				case res.Status == pluginsources.QRExpired:
					return locales.AccountSettingsPluginQRExpired()
				case res.Status == pluginsources.QRConfirm:
					return locales.AccountSettingsPluginQRConfirm()
				case len(q.matrixSig.Get()) == 0:
					return locales.AccountSettingsPluginQRLoading()
				case onPhone:
					return locales.AccountSettingsPluginQRPhone()
				case res.Message != "":
					return res.Message
				}
				return locales.AccountSettingsPluginQRWaiting()
			}
			ui.Show(func() bool { return !ended.Get() && len(q.matrixSig.Get()) > 0 }, func() {
				ui.Box().Key("plugin-qr-matrix").Style(style.Width(side), style.Height(side)).Draw(func(p *ui.Painter, r ui.Rect) {
					drawPluginQR(p, r, q.matrixSig.Peek())
				})
			})
			ui.Text(message).Style(style.FontSize(s.lk.bodySize()), style.TextAlign(style.Center))
		})
	}, func() {
		if onPhone {
			ui.Show(func() bool {
				return !ended.Get() && len(q.matrixSig.Get()) > 0 && q.resultSig.Get().Status != pluginsources.QRConfirm
			}, func() {
				s.dialogButton("plugin-qr-save", locales.AccountSettingsPluginQRSave(), true).OnClick(func() {
					matrix := q.matrixSig.Peek()
					go s.savePhoneImage("Mixyun-login.png", func(path string) (string, error) { return writeImagePNG(path, pluginQRImage(matrix)) })
				})
			})
		}
		ui.Show(ended, func() {
			s.dialogButton("plugin-qr-retry", locales.AccountSettingsPluginQRRetry(), true).OnClick(func() {
				s.startPluginQR(entry)
			})
		})
		s.dialogButton("plugin-qr-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
			open.Set(false)
		})
	})
	if !open.Peek() {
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
	const quiet = qrQuiet
	n := len(matrix) + 2*quiet
	module := max(1, int(r.W)/n)
	pad := (r.W - float32(module*n)) / 2
	p.Fill(r, style.RGBA(255, 255, 255, 1), 0)
	ink := style.RGBA(0, 0, 0, 1)
	for y, row := range matrix {
		for x, dark := range row {
			if dark {
				p.Fill(ui.Rect{X: r.X + pad + float32((x+quiet)*module), Y: r.Y + pad + float32((y+quiet)*module), W: float32(module), H: float32(module)}, ink, 0)
			}
		}
	}
}
