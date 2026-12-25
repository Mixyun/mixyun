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
	"github.com/fzn0x/mixmusic/internal/gitsync"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("sync", 10, (*shell).syncSettings) }

// The keys of the drafts of the sync's inputs.
const (
	syncRepoKey    = "sync-repo"
	syncTokenKey   = "sync-token"
	davPasswordKey = "webdav-password"
)

// syncDraft is the draft of an input of the sync, by its key.
func (s *shell) syncDraft(key string) *draft {
	d := s.drafts[key]
	if d == nil {
		d = &draft{}
		s.drafts[key] = d
	}
	return d
}

// syncRevision is the signal that wakes the sync group as its state
// changes, shared by the page and the work beside the main thread.
func (s *shell) syncRevision() *ui.Signal[int] {
	f := &s.find
	if f.syncRev == nil {
		f.syncRev = ui.NewSignal(0)
	}
	return f.syncRev
}

func (s *shell) syncChanged() {
	if rev := s.find.syncRev; rev != nil {
		rev.Set(rev.Peek() + 1)
	}
}

// syncTokenPage is GitHub's page for a new fine-grained token, filled in
// for the sync: Contents read and write, for the longest GitHub allows,
// 366 days, rather than its 30.
const syncTokenPage = "https://github.com/settings/personal-access-tokens/new?name=Mixyun+sync&description=Syncs+Mixyun+between+computers&expires_in=366&contents=write"

// syncSettings sync the library, the settings and the history through a
// private GitHub repository of the user's (#62): set up, while nothing
// syncs; how it stands, and its choices, while it does.
func (s *shell) syncSettings() {
	c := ui.Current()
	rev := s.syncRevision()
	stop := s.a.Watch(func() {
		s.update(func() { rev.Set(rev.Peek() + 1) })
	})
	_ = c
	ui.OnCleanup(stop)
	ui.DynamicOn(rev.Get, func(_ int) {
		st := s.svc.Sync.Status()
		if st.Repo != "" {
			s.group(pick(st.WebDAV, "WebDAV", locales.SyncGroup()), func() { s.syncStatus(st) })
			return
		}
		s.group(locales.SyncProvider(), func() {
			if s.syncMerge != nil {
				s.found(locales.SyncFirstTitle(), "GitHub WebDAV", func() { s.syncAsk(s.syncMerge) })
				return
			}
			s.found(locales.SyncProvider(), "GitHub WebDAV NAS", func() {
				ui.Row().Style(style.Padding(12, 0)).Children(func() {
					labels := []string{"GitHub", "WebDAV"}
					sig := ui.NewSignal(max(0, min(s.syncProvider, 1)))
					seg := ui.NewSignal(s.syncProvider)
					_ = seg
					el := ui.Segmented(sig, labels...).Label(locales.SyncProvider())
					el.OnChange(func() {
						choice := sig.Peek()
						if s.syncBusy || choice == s.syncProvider {
							return
						}
						s.syncProvider = choice
						t := s.syncDraft(syncTokenKey)
						if t.sig != nil {
							t.sig.Set("")
						}
						t.text = ""
						d := s.syncDraft(davPasswordKey)
						if d.sig != nil {
							d.sig.Set("")
						}
						d.text = ""
						s.syncChanged()
					})
				})
			})
			if s.syncProvider == 1 {
				s.webDAVSetup()
			} else {
				s.syncSetup()
			}
		})
	})
}

func (s *shell) webDAVSetup() {
	s.found("WebDAV", locales.SyncDavHint(), func() {
		ui.Text(locales.SyncDavHint()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.Padding(12, 0))
		field := func(key, title, hint string, kind fieldKind) *ui.Signal[string] {
			d := s.syncDraft(key)
			sig := d.signal()
			s.row(title, "", func() {
				input := keyboard(ui.TextInput(sig), kind)
				if key == davPasswordKey {
					input.Password(true)
				}
				input.Placeholder(hint)
				el := input.Key(key).Style(style.MinWidth(0), style.MaxWidth(320), style.Width(style.Fill)).Label(title)
				el.OnChange(func() { d.text = sig.Peek() })
			})
			return sig
		}
		folder := field("webdav-folder", locales.SyncDavFolder(), "https://nas.example/dav/mixyun/", fieldURL)
		user := field("webdav-user", locales.SyncDavUser(), "", fieldCode)
		password := field(davPasswordKey, locales.SyncDavPassword(), "", fieldCode)
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			s.button("webdav-connect", pick(s.syncBusy, locales.SyncChecking(), locales.SyncConnect()), true).Disabled(func() bool {
				return s.syncBusy || strings.TrimSpace(folder.Get()) == "" || strings.TrimSpace(user.Get()) == "" || strings.TrimSpace(password.Get()) == ""
			}).OnClick(func() {
				f, u, p := strings.TrimSpace(folder.Peek()), strings.TrimSpace(user.Peek()), password.Peek()
				s.syncConnect(f, u, p)
			})
		})
	})
}

// syncQuestion is the question a first sync asks before it merges with a
// repository that holds another computer's data: what each side gives.
type syncQuestion struct {
	repo, user, token string
	message           string
}

// syncSetup asks for the repository and the token, then, before a first
// sync merges with another computer's data, whether to.
func (s *shell) syncSetup() {
	s.found(locales.SyncSetupTitle(), locales.SyncSetupAbout(), func() {
		ui.Text(locales.SyncSetupAbout()).Style(style.FontSize(s.lk.bodySize()), style.TextColor(s.lk.muted), style.Padding(12, 0))
		s.steps(
			func() {
				ui.Text(locales.SyncStep1() + " ")
				s.linkOf(locales.SyncStep1Link(), "https://github.com/new?visibility=private&name=mixyun-sync")
				ui.Text(" " + locales.SyncStep1Tail())
			},
			func() {
				ui.Text(locales.SyncStep2() + " ")
				s.linkOf(locales.SyncStep2Link(), syncTokenPage)
				ui.Text(" " + locales.SyncStep2Tail())
			},
			func() { ui.Text(locales.SyncStep3()) },
		)
		repo, token := s.syncDraft(syncRepoKey), s.syncDraft(syncTokenKey)
		rsig, tsig := repo.signal(), token.signal()
		s.row(locales.SyncRepoLabel(), "", func() {
			in := keyboard(ui.TextInput(rsig), fieldCode)
			in.Placeholder("owner/mixyun-sync")
			el := in.Key(syncRepoKey).Style(style.MinWidth(0), style.MaxWidth(260), style.Width(style.Fill)).Label(locales.SyncRepoLabel())
			el.OnChange(func() { repo.text = rsig.Peek() })
		})
		s.row(locales.SyncTokenLabel(), "", func() {
			in := keyboard(ui.TextInput(tsig), fieldCode)
			in.Password(true)
			in.Placeholder("github_pat_…")
			el := in.Key(syncTokenKey).Style(style.MinWidth(0), style.MaxWidth(260), style.Width(style.Fill)).Label(locales.SyncTokenLabel())
			el.OnChange(func() { token.text = tsig.Peek() })
		})
		label := locales.SyncConnect()
		if s.syncBusy {
			label = locales.SyncChecking()
		}
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			s.button("sync-connect", label, true).Disabled(func() bool {
				return s.syncBusy || strings.TrimSpace(rsig.Get()) == "" || strings.TrimSpace(tsig.Get()) == ""
			}).OnClick(func() {
				r, tok := strings.TrimSpace(rsig.Peek()), strings.TrimSpace(tsig.Peek())
				s.syncConnect(r, "", tok)
			})
		})
		s.hint(locales.SyncHint())
	})
}

// syncConnect checks the repository and the token beside the main thread,
// and starts syncing: at once into an empty repository, once the user
// agreed to merge with one that holds another computer's data.
func (s *shell) syncConnect(repo, user, token string) {
	s.syncBusy = true
	s.syncChanged()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var p app.SyncPreview
		var err error
		if user != "" {
			p, err = s.svc.Sync.CheckWebDAV(ctx, repo, user, token)
		} else {
			p, err = s.svc.Sync.Check(ctx, repo, token)
		}
		s.update(func() {
			if err != nil {
				s.syncBusy = false
				s.notes = append(s.notes, noticeOf(errors.New(syncProviderError(err, user != ""))))
				s.syncChanged()
				return
			}
			if p.First && len(p.FromRepo) > 0 {
				s.syncBusy = false
				s.syncMerge = &syncQuestion{repo: repo, user: user, token: token,
					message: locales.SyncFirstMessage(syncPartsText(p.FromRepo), syncPartsText(p.ToRepo))}
				s.syncChanged()
				return
			}
			s.syncBegin(repo, user, token)
		})
	}()
}

// syncAsk asks q in the group: merge starts syncing, cancel goes back to
// the repository and the token.
func (s *shell) syncAsk(q *syncQuestion) {
	k := &s.lk
	ui.Column().Style(style.Padding(16), style.Gap(12), style.Margin(12, 0), style.BorderWidth(1), style.BorderColor(k.border), style.Radius(k.radiusSm)).Children(func() {
		ui.Text(locales.SyncFirstTitle()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		ui.Text(q.message).Style(style.FontSize(k.bodySize()), style.MaxWidth(720))
		ui.Row().Style(style.Gap(8)).Children(func() {
			s.button("sync-merge", locales.SyncFirstOk(), true).OnClick(func() {
				s.syncMerge = nil
				s.syncBegin(q.repo, q.user, q.token)
			})
			s.button("sync-merge-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
				s.syncMerge = nil
				s.syncChanged()
			})
		})
	})
}

// syncBegin keeps the token and syncs, beside the main thread.
func (s *shell) syncBegin(repo, user, token string) {
	s.syncBusy = true
	s.syncChanged()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var err error
		if user != "" {
			err = s.svc.Sync.BeginWebDAV(ctx, repo, user, token)
		} else {
			err = s.svc.Sync.Begin(ctx, repo, token)
		}
		s.update(func() {
			s.syncBusy = false
			for _, key := range []string{syncTokenKey, davPasswordKey} {
				d := s.syncDraft(key)
				if d.sig != nil {
					d.sig.Set("")
				}
				d.text = ""
			}
			if err != nil {
				s.notes = append(s.notes, noticeOf(errors.New(syncProviderError(err, user != ""))))
			} else {
				s.notes = append(s.notes, notice(locales.SyncStarted(s.svc.Sync.Status().Repo)))
			}
			s.syncChanged()
		})
	}()
}

// syncStatus tells how the sync stands, and holds its choices.
func (s *shell) syncStatus(st app.SyncStatus) {
	s.row(locales.SyncRepoTitle(st.Repo), syncStatusText(st), func() {
		s.button("sync-now", locales.SyncNow(), false).Disabled(st.Running).OnClick(func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				err := s.svc.Sync.Now(ctx)
				s.update(func() {
					if err != nil {
						s.notes = append(s.notes, noticeOf(errors.New(syncProviderError(err, st.WebDAV))))
						return
					}
					s.notes = append(s.notes, notice(locales.SyncDone()))
					s.syncChanged()
				})
			}()
		})
	}, "github sync repository")
	if len(st.Conflicts) > 0 {
		paths := make([]string, len(st.Conflicts))
		for i, cf := range st.Conflicts {
			paths[i] = cf.Path
		}
		s.found("", locales.SyncConflicts(syncPartsText(paths)), func() {
			s.hint(locales.SyncConflicts(syncPartsText(paths)))
			ui.Row().Style(style.Padding(0, 0, 12, 0)).Children(func() {
				s.button("sync-conflicts-ok", locales.SyncConflictsOk(), false).OnClick(func() {
					s.svc.Sync.Seen()
					s.syncChanged()
				})
			})
		})
	}
	s.row(locales.SyncQueueTitle(), locales.SyncQueueAbout(), func() {
		queue := ui.NewSignal(st.Queue)
		el := s.pointerKeys(ui.Switch(queue, "").Label(locales.SyncQueueTitle()))
		el.OnChange(func() {
			if err := s.svc.Sync.SetQueue(queue.Peek()); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		})
	}, "github sync queue")
	s.row(locales.SyncStopTitle(), locales.SyncStopAbout(), func() {
		s.button("sync-stop", locales.SyncStopButton(), false).OnClick(func() {
			s.ask(locales.SyncStopTitle(), locales.SyncStopAsk(st.Repo), locales.SyncStopButton(), func() {
				if err := s.svc.Sync.Stop(); err != nil {
					s.notes = append(s.notes, noticeOf(err))
					return
				}
				s.syncChanged()
			})
		})
	}, "github sync disconnect")
}

// syncStatusText tells how the last sync went.
func syncStatusText(st app.SyncStatus) string {
	switch {
	case st.Running:
		return locales.SyncRunning()
	case st.Failure != app.SyncOK && !st.Failed.Before(st.Synced):
		if st.WebDAV {
			return locales.SyncDavFailure()
		}
		return syncFailureText(st.Failure, "")
	case st.Synced.IsZero():
		return locales.SyncNever()
	}
	return locales.SyncLast(syncTime(st.Synced, time.Now()))
}

// syncTime is when, as the status tells it: the time of a sync of today,
// and the date too of one before.
func syncTime(when, now time.Time) string {
	if y, m, d := when.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return when.Format("15:04")
	}
	return when.Format("2006-01-02 15:04")
}

func syncProviderError(err error, dav bool) string {
	if !dav {
		return syncErrorText(err)
	}
	switch {
	case errors.Is(err, gitsync.ErrDAVAddress):
		return locales.SyncDavHint()
	case errors.Is(err, gitsync.ErrDAVVersion):
		return locales.SyncDavVersion()
	case errors.Is(err, gitsync.ErrTooBig):
		return locales.SyncDavLimit()
	default:
		return locales.SyncDavFailure()
	}
}

// syncErrorText says why a sync didn't go through.
func syncErrorText(err error) string {
	var se *app.SyncError
	if errors.As(err, &se) {
		return syncFailureText(se.Failure, se.Err.Error())
	}
	return syncFailureText(app.SyncOther, err.Error())
}

// syncFailureText says the failure f, whose error says detail.
func syncFailureText(f app.SyncFailure, detail string) string {
	switch f {
	case app.SyncPublic:
		return locales.SyncFailPublic()
	case app.SyncBadToken:
		return locales.SyncFailToken()
	case app.SyncNoRepo:
		return locales.SyncFailRepo()
	case app.SyncForbidden:
		return locales.SyncFailForbidden()
	case app.SyncOffline:
		return locales.SyncFailOffline()
	case app.SyncTooBig:
		return locales.SyncFailTooBig()
	}
	if detail == "" {
		detail = string(f)
	}
	return locales.SyncFailOther(strings.TrimPrefix(detail, "gitsync: "))
}

// syncPartsText names the parts of the data the files at paths are, each
// once, in the order of the parts; nothing, for none.
func syncPartsText(paths []string) string {
	order := []struct {
		part, name string
	}{
		{gitsync.LibraryFile, locales.SyncPartLibrary()},
		{gitsync.PlaysFile, locales.SyncPartPlays()},
		{gitsync.SettingsFile, locales.SyncPartSettings()},
		{gitsync.PositionsFile, locales.SyncPartPositions()},
		{gitsync.QueueFile, locales.SyncPartQueue()},
		{gitsync.AddonsDir, locales.SyncPartAddons()},
		{gitsync.CoversDir, locales.SyncPartCovers()},
	}
	var names []string
	for _, o := range order {
		if slices.ContainsFunc(paths, func(p string) bool { return p == o.part || strings.HasPrefix(p, o.part+"/") }) {
			names = append(names, o.name)
		}
	}
	if len(names) == 0 {
		return locales.SyncNothing()
	}
	return and(names)
}
