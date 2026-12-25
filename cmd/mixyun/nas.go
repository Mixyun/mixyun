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
}

func (s *shell) nasSettings() {
	n := &s.nas
	title := locales.AccountSettingsNasTitle()
	s.group(title, func() {
		s.found(title, locales.AccountSettingsNasHint()+" fnOS 飞牛", func() {
			if !n.expanded {
				s.row(locales.AccountSettingsNasBrowse(), locales.AccountSettingsNasHint(), func() {
					// TODO(mygo 1.0): this handler changes n.expanded, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.button("nas-expand", locales.SettingsFileOpen(), false).OnClick(func() {
						n.expanded = true
						s.forget("nas-account")
					})
				})
				return
			}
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
					*n = nasBrowser{expanded: true, account: saved.value}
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
		})
	})
}

func (s *shell) nasForm() {
	n := &s.nas
	field := func(key, label, hint string, value *string, kind fieldKind) {
		s.row(label, "", func() {
			input := keyboard(ui.TextInput(value).Key(key), kind).Placeholder(hint).Style(style.MinWidth(0), style.MaxWidth(320), style.Width(style.Fill)).Label(label)
			if value == &n.password {
				input.Password()
			}
		})
	}
	field("nas-folder", locales.SyncDavFolder(), "https://nas.example/dav/Music/", &n.folder, fieldURL)
	field("nas-user", locales.SyncDavUser(), "", &n.user, fieldCode)
	field("nas-password", locales.SyncDavPassword(), "", &n.password, fieldCode)
	account := app.NASAccount{Folder: strings.TrimSpace(n.folder), Username: strings.TrimSpace(n.user)}
	if account != n.pending {
		n.fingerprint = ""
	}
	label := locales.SyncConnect()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if strings.HasPrefix(strings.ToLower(account.Folder), "http://") {
		ui.Text(locales.AccountSettingsNasHttp()).Style(style.MaxWidth(680))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if n.fingerprint != "" {
		ui.Text(locales.AccountSettingsNasCertificate()).Style(style.MaxWidth(680))
		for start := 0; start < len(n.fingerprint); start += 16 {
			ui.Text(n.fingerprint[start : start+16])
		}
		label = locales.AccountSettingsNasTrust()
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		if s.button("nas-reject", locales.LibraryCancel(), false).Clicked() {
			n.fingerprint = ""
			n.password = ""
			return
		}
	}
	s.row(locales.AccountSettingsNasHint(), "", func() {
		// TODO(mygo 1.0): this handler changes n.fingerprint, n.pending, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("nas-connect", label, true).Disabled(account.Folder == "" || account.Username == "" || n.password == "").OnClick(func() {
			password, pin := n.password, n.fingerprint
			n.fingerprint = ""
			n.pending = account
			s.nasAccountRequest(account, func(ctx context.Context) ([]app.NASEntry, error) {
				return s.svc.Accounts.NASConnectPinned(ctx, account, password, pin)
			})
		})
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
			s.nas = nasBrowser{expanded: true, account: account, directory: directory, entries: entries}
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
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if n.directory != "" && s.button("nas-up", locales.AccountSettingsNasUp(), false).Clicked() {
			parent, _ := path.Split(n.directory)
			s.openNASDirectory(strings.TrimSuffix(parent, "/"))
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
