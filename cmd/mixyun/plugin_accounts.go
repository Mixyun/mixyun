package main

import (
	"context"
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

func (s *shell) pluginAccounts() {
	for _, source := range s.a.PluginSources().List() {
		if source.Auth && s.sourceOn(source.Source) {
			s.pluginAccount(source)
		}
	}
}

func (s *shell) pluginAccount(entry pluginsources.Entry) {
	key := "source-account-" + string(entry.Source)
	s.group(entry.Name, func() {
		res := s.pluginAccountStatus(entry.Source)
		if !res.done {
			s.found(entry.Name, locales.AccountSettingsPluginQRSignIn(), func() { s.loading() })
			return
		}
		if res.err != nil {
			s.found(entry.Name, res.err.Error(), func() {
				// TODO(mygo 1.0): problem no longer takes a context: give the key to the element it makes with .Key
				s.problem(res.err, func() { s.forget(pluginAccountLoad + string(entry.Source)) })
			})
		}
		st := res.value
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
								// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(who).Style(style.FontSize(s.lk.bodySize()))
								if st.Benefit != "" {
									// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(st.Benefit).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted))
								}
							})
						})
					})
				}, func() {
					s.button(key+"-out", locales.AccountSettingsSignOut(), false).Disabled(s.signingIn != "").OnClick(func() {
						s.ask(entry.Name, locales.AccountSettingsPluginSignOut(), locales.AccountSettingsSignOut(), func() {
							s.account(key, "", func(ctx context.Context) error {
								return s.a.PluginSources().SignOut(ctx, entry.Source)
							})
						})
					})
				})
			})
			return
		}
		s.row(locales.AccountSettingsPluginSignedOut(), "", func() {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if entry.QR && s.button(key+"-qr", locales.AccountSettingsPluginQRSignIn(), true).Disabled(s.signingIn != "").Clicked() {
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
	open := true
	ended := q.err != nil || q.result.Status == pluginsources.QRExpired
	s.dialog(&open, dialogOptions{key: "plugin-qr", title: q.entry.Name + " · " + locales.AccountSettingsPluginQRSignIn(), width: 360}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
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
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !ended && len(q.matrix) > 0 {
				// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
				w, _ := c.Size()
				side := min(max(w-120, 140), 242)
				// TODO(mygo 1.0): .Size(side) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("plugin-qr-matrix").Style(style.Width(side), style.Height(side)).Draw(func(p *ui.Painter, r ui.Rect) {
					drawPluginQR(p, r, q.matrix)
				})
			}
			if q.result.Message != "" && q.err == nil {
				message = q.result.Message
			}
			// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(message).Style(style.FontSize(s.lk.bodySize()), style.TextAlign(style.Center))
		})
	}, func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if ended && s.dialogButton("plugin-qr-retry", locales.AccountSettingsPluginQRRetry(), true).Clicked() {
			s.startPluginQR(entry)
		}
		// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("plugin-qr-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
			open = false
		})
	})
	if !open {
		s.cancelPluginQR()
	}
}

func drawPluginQR(p *ui.Painter, r ui.Rect, matrix [][]bool) {
	const quiet = 4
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
