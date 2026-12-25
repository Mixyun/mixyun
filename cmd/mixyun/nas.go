package main

import (
	"context"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

type nasBrowser struct {
	expanded               bool
	pending                app.NASAccount
	fingerprint            string
	folder, user, password string
	account                app.NASAccount
	directory              string
	entries                []app.NASEntry
	page                   int
	cancel                 context.CancelFunc
	cancelToken            *int
	expandedSig            *ui.Signal[bool]
	fingerprintSig         *ui.Signal[string]
}

// ensureSignals makes the signals its retained controls read, starting from
// the fields' current values.
func (n *nasBrowser) ensureSignals() {
	if n.expandedSig == nil {
		n.expandedSig = ui.NewSignal(n.expanded)
	}
	if n.fingerprintSig == nil {
		n.fingerprintSig = ui.NewSignal(n.fingerprint)
	}
}

// replace resets the browser state, keeping the signals mounted controls
// already hold.
func (n *nasBrowser) replace(next nasBrowser) {
	expanded, fingerprint := n.expandedSig, n.fingerprintSig
	*n = next
	n.expandedSig, n.fingerprintSig = expanded, fingerprint
	if expanded != nil {
		expanded.Set(next.expanded)
	}
	if fingerprint != nil {
		fingerprint.Set(next.fingerprint)
	}
}

func (s *shell) nasSettings() {
	n := &s.nas
	n.ensureSignals()
	title := locales.AccountSettingsNasTitle()
	s.group(title, func() {
		s.found(title, locales.AccountSettingsNasHint()+" fnOS 飞牛", func() {
			ui.Show(func() bool { return n.expandedSig.Get() }, func() {
				if n.cancel != nil {
					s.row(locales.SyncChecking(), "", func() {
						s.button("nas-cancel", locales.LibraryCancel(), false).OnClick(func() {
							n.cancel()
						})
					})
					return
				}
				saved := fetch(s, "nas-account", s.svc.Accounts.NASAccount)
				switch {
				case !saved.done:
					s.loading()
				case saved.err != nil:
					s.problem(saved.err, func() { s.forget("nas-account") })
				case saved.value.Folder == "":
					s.nasForm()
				default:
					if n.account != saved.value {
						n.replace(nasBrowser{expanded: true, account: saved.value})
						if n.expandedSig != nil {
							n.expandedSig.Set(true)
						}
						s.openNASDirectory("")
						return
					}
					s.row(n.account.Username, n.account.Folder, func() {
						s.button("nas-disconnect", locales.AccountSettingsDisconnect(), false).OnClick(func() {
							s.nasAccountRequest(app.NASAccount{}, func(context.Context) ([]app.NASEntry, error) { return nil, s.svc.Accounts.NASDisconnect() })
						})
					})
					s.nasDirectory()
				}
			}, func() {
				s.row(locales.AccountSettingsNasBrowse(), locales.AccountSettingsNasHint(), func() {
					s.button("nas-expand", locales.SettingsFileOpen(), false).OnClick(func() {
						n.expanded = true
						n.expandedSig.Set(true)
						s.forget("nas-account")
					})
				})
			})
		})
	})
}

func (s *shell) nasForm() {
	n := &s.nas
	n.ensureSignals()
	folder := ui.NewSignal(n.folder)
	user := ui.NewSignal(n.user)
	password := ui.NewSignal(n.password)
	fp := n.fingerprintSig
	clearCert := func() {
		active := app.NASAccount{Folder: strings.TrimSpace(folder.Peek()), Username: strings.TrimSpace(user.Peek())}
		if active != n.pending {
			n.fingerprint = ""
			fp.Set("")
		}
	}
	s.row(locales.SyncDavFolder(), "", func() {
		keyboard(ui.TextInput(folder), fieldURL).Key("nas-folder").Placeholder("https://nas.example/dav/Music/").Style(style.MinWidth(0), style.MaxWidth(320), style.Width(style.Fill)).Label(locales.SyncDavFolder()).OnChange(func() {
			n.folder = folder.Peek()
			clearCert()
		})
	})
	s.row(locales.SyncDavUser(), "", func() {
		keyboard(ui.TextInput(user), fieldCode).Key("nas-user").Placeholder("").Style(style.MinWidth(0), style.MaxWidth(320), style.Width(style.Fill)).Label(locales.SyncDavUser()).OnChange(func() {
			n.user = user.Peek()
			clearCert()
		})
	})
	s.row(locales.SyncDavPassword(), "", func() {
		keyboard(ui.TextInput(password), fieldCode).Password(true).Key("nas-password").Placeholder("").Style(style.MinWidth(0), style.MaxWidth(320), style.Width(style.Fill)).Label(locales.SyncDavPassword()).OnChange(func() {
			n.password = password.Peek()
		})
	})
	ui.Show(func() bool {
		return strings.HasPrefix(strings.ToLower(strings.TrimSpace(folder.Get())), "http://")
	}, func() {
		ui.Text(locales.AccountSettingsNasHttp()).Style(style.MaxWidth(680))
	})
	ui.Show(func() bool { return fp.Get() != "" }, func() {
		ui.Text(locales.AccountSettingsNasCertificate()).Style(style.MaxWidth(680))
		ui.Dynamic(func() {
			text := fp.Get()
			for start := 0; start < len(text); start += 16 {
				end := min(start+16, len(text))
				ui.Text(text[start:end])
			}
		})
	})
	s.row(locales.AccountSettingsNasHint(), "", func() {
		ui.Show(func() bool { return fp.Get() != "" }, func() {
			s.button("nas-reject", locales.LibraryCancel(), false).OnClick(func() {
				n.fingerprint = ""
				fp.Set("")
				n.password = ""
				password.Set("")
			})
		})
		connect := func(trust bool) {
			label := locales.SyncConnect()
			if trust {
				label = locales.AccountSettingsNasTrust()
			}
			s.button("nas-connect", label, true).Disabled(func() bool {
				return strings.TrimSpace(folder.Get()) == "" || strings.TrimSpace(user.Get()) == "" || password.Get() == ""
			}).OnClick(func() {
				account := app.NASAccount{Folder: strings.TrimSpace(folder.Peek()), Username: strings.TrimSpace(user.Peek())}
				passwordValue, pin := password.Peek(), fp.Peek()
				n.fingerprint = ""
				fp.Set("")
				n.pending = account
				s.nasAccountRequest(account, func(ctx context.Context) ([]app.NASEntry, error) {
					return s.svc.Accounts.NASConnectPinned(ctx, account, passwordValue, pin)
				})
			})
		}
		ui.Show(func() bool { return fp.Get() != "" }, func() { connect(true) }, func() { connect(false) })
	})
}

func (s *shell) nasRequest(account app.NASAccount, directory string, do func(context.Context) ([]app.NASEntry, error)) {
	s.nasRequestKind(account, directory, false, do)
}

// nasAccountRequest runs an account change (connect or disconnect). Its
// committed store change is reconciled even if a later request superseded
// this one and its cancellation token is stale.
func (s *shell) nasAccountRequest(account app.NASAccount, do func(context.Context) ([]app.NASEntry, error)) {
	s.nasRequestKind(account, "", true, do)
}

func (s *shell) nasRequestKind(account app.NASAccount, directory string, mutatesAccount bool, do func(context.Context) ([]app.NASEntry, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	token := new(int)
	s.nas.cancel = cancel
	s.nas.cancelToken = token
	go func() {
		defer cancel()
		entries, err := do(ctx)
		s.update(func() {
			current := s.nas.cancelToken == token
			if current {
				s.nas.cancel = nil
				s.nas.cancelToken = nil
			}
			if mutatesAccount {
				// The credential store may have changed even if this
				// request was superseded: forget derived views so the
				// next frame reads the account that is actually saved.
				s.forget("nas-account")
				s.forget("nas-index")
				s.nasResults = nasSearchResults{}
			}
			if !current {
				return
			}
			var cert *app.NASCertificateError
			if errors.As(err, &cert) && s.nas.account.Folder == "" {
				s.nas.fingerprint = cert.Fingerprint
				if s.nas.fingerprintSig != nil {
					s.nas.fingerprintSig.Set(cert.Fingerprint)
				}
				return
			}
			s.nas.password = ""
			if err != nil {
				switch {
				case errors.Is(err, context.Canceled):
					return
				case errors.Is(err, app.ErrNASAddress):
					err = errors.New(locales.AccountSettingsNasAddress())
				case errors.Is(err, app.ErrNASAccess):
					err = errors.New(locales.AccountSettingsNasAccess())
				case errors.Is(err, app.ErrNASListing), errors.Is(err, context.DeadlineExceeded):
					err = errors.New(locales.AccountSettingsNasFailure())
				}
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			if account != s.nas.account {
				s.forget("nas-account")
				s.forget("nas-index")
				s.nasResults = nasSearchResults{}
			}
			s.nas.replace(nasBrowser{expanded: true, account: account, directory: directory, entries: entries})
		})
	}()
}

// stopNASRequests cancels in-flight listing and scan requests and drops
// their handles. Completion callbacks check their request token, so a late
// completion cannot clear a newer request's handle or change its state.
func (s *shell) stopNASRequests() {
	if s.nas.cancel != nil {
		s.nas.cancel()
	}
	s.nas.cancel = nil
	s.nas.cancelToken = nil
	if s.nasScanCancel != nil {
		s.nasScanCancel()
	}
	s.nasScanCancel = nil
	s.nasScanToken = nil
}

func (s *shell) openNASDirectory(directory string) {
	if !s.sourceOn(media.SourceNAS) {
		return
	}
	account := s.nas.account
	s.nasRequest(account, directory, func(ctx context.Context) ([]app.NASEntry, error) {
		return s.svc.Accounts.NASList(ctx, account, directory)
	})
}

const nasPageSize = 20

func (s *shell) nasDirectory() {
	n := &s.nas
	index := s.nasIndex()
	s.row(locales.RailLibrary(), "", func() {
		s.button("nas-library", locales.SettingsFileOpen(), false).Disabled(index == nil).OnClick(func() {
			s.navigate("/library/nas")
		})
		s.nasScanButton(n.account, index)
	})
	s.row("/"+n.directory, "", func() {
		if n.directory != "" {
			s.button("nas-up", locales.AccountSettingsNasUp(), false).OnClick(func() {
				parent, _ := path.Split(n.directory)
				s.openNASDirectory(strings.TrimSuffix(parent, "/"))
			})
		}
		s.button("nas-read", locales.SuggestionsRefresh(), false).OnClick(func() {
			s.openNASDirectory(n.directory)
		})
	})
	if n.entries == nil {
		return
	}
	if len(n.entries) == 0 {
		s.hint(locales.AccountSettingsNasEmpty())
		return
	}
	start := n.page * nasPageSize
	end := min(start+nasPageSize, len(n.entries))
	if len(n.entries) > nasPageSize {
		s.row(count(n.page+1)+" / "+count((len(n.entries)+nasPageSize-1)/nasPageSize), "", func() {
			// TODO(mygo 1.0): this handler changes n.page, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("nas-prev", locales.AccountSettingsNasPrevious(), false).Disabled(start == 0).OnClick(func() {
				n.page--
			})
			s.button("nas-next", locales.AccountSettingsNasNext(), false).Disabled(end == len(n.entries)).OnClick(func() {
				n.page++
			})
		})
	}
	for i, entry := range n.entries[start:end] {
		s.row(entry.Name, "", func() {
			key := count(start + i)
			if entry.Directory {
				s.button("nas-open-"+key, locales.SettingsFileOpen(), false).OnClick(func() {
					s.openNASDirectory(path.Join(n.directory, entry.Name))
				})
				return
			}
			track := n.account.Track(n.directory, entry.Name)
			if index != nil && index.Account == n.account {
				track = index.Track(n.directory, entry.Name)
			}
			if len(track.Artwork) > 0 {
				s.cover("nas-cover-"+key, track.Artwork, 32, false)
			}
			s.likeButton("nas-like-"+key, track, 18)
			s.button("nas-play-"+key, locales.LibraryPlay(), true).OnClick(func() {
				s.playTracks([]media.Track{track}, 0)
			})
			s.button("nas-queue-"+key, locales.PanelAddToQueue(), false).OnClick(func() {
				s.queueTrack(track)
			})
		})
	}
}
