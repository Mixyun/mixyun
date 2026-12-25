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

// syncTokenPage is GitHub's page for a new fine-grained token, filled in
// for the sync: Contents read and write, for the longest GitHub allows,
// 366 days, rather than its 30.
const syncTokenPage = "https://github.com/settings/personal-access-tokens/new?name=Mixyun+sync&description=Syncs+Mixyun+between+computers&expires_in=366&contents=write"

// syncSettings sync the library, the settings and the history through a
// private GitHub repository of the user's (#62): set up, while nothing
// syncs; how it stands, and its choices, while it does.
func (s *shell) syncSettings() {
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
				choice := s.syncProvider
				if s.segmented("sync-provider", locales.SyncProvider(), &choice, "GitHub", "WebDAV") && !s.syncBusy {
					s.syncProvider = choice
					s.syncDraft(syncTokenKey).text = ""
					s.syncDraft(davPasswordKey).text = ""
				}
			})
		})
		if s.syncProvider == 1 {
			s.webDAVSetup()
		} else {
			s.syncSetup()
		}
	})
}

func (s *shell) webDAVSetup() {
	s.found("WebDAV", locales.SyncDavHint(), func() {
		// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.SyncDavHint()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.Padding(12, 0))
		field := func(key, title, hint string, kind fieldKind) string {
			draft := s.syncDraft(key)
			s.row(title, "", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft.text in a *ui.Signal and pass it
				input := keyboard(ui.TextInput(&draft.text).Key(key), kind).Placeholder(hint).Style(style.MinWidth(0), style.MaxWidth(320), style.Width(style.Fill)).Label(title)
				if key == davPasswordKey {
					input.Password()
				}
			})
			return draft.text
		}
		folder := strings.TrimSpace(field("webdav-folder", locales.SyncDavFolder(), "https://nas.example/dav/mixyun/", fieldURL))
		user := strings.TrimSpace(field("webdav-user", locales.SyncDavUser(), "", fieldCode))
		password := field(davPasswordKey, locales.SyncDavPassword(), "", fieldCode)
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			s.button("webdav-connect", pick(s.syncBusy, locales.SyncChecking(), locales.SyncConnect()), true).Disabled(s.syncBusy || folder == "" || user == "" || password == "").OnClick(func() {
				s.syncConnect(folder, user, password)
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
		// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		s.row(locales.SyncRepoLabel(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep repo.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&repo.text).Key(syncRepoKey), fieldCode).Placeholder("owner/mixyun-sync").Style(style.MinWidth(0), style.MaxWidth(260), style.Width(style.Fill)).Label(locales.SyncRepoLabel())
		})
		s.row(locales.SyncTokenLabel(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep token.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&token.text).Key(syncTokenKey), fieldCode).Password(true).Placeholder("github_pat_…").Style(style.MinWidth(0), style.MaxWidth(260), style.Width(style.Fill)).Label(locales.SyncTokenLabel())
		})
		label := locales.SyncConnect()
		if s.syncBusy {
			label = locales.SyncChecking()
		}
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			r, tok := strings.TrimSpace(repo.text), strings.TrimSpace(token.text)
			s.button("sync-connect", label, true).Disabled(s.syncBusy || r == "" || tok == "").OnClick(func() {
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
				return
			}
			if p.First && len(p.FromRepo) > 0 {
				s.syncBusy = false
				s.syncMerge = &syncQuestion{repo: repo, user: user, token: token,
					message: locales.SyncFirstMessage(syncPartsText(p.FromRepo), syncPartsText(p.ToRepo))}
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
	// TODO(mygo 1.0): .Border(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Padding(16), style.Gap(12), style.Margin(12, 0), style.BorderWidth(1), style.BorderColor(k.border), style.Radius(k.radiusSm)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.SyncFirstTitle()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(q.message).Style(style.FontSize(k.bodySize()), style.MaxWidth(720))
		ui.Row().Style(style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): this handler changes s.syncMerge, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("sync-merge", locales.SyncFirstOk(), true).OnClick(func() {
				s.syncMerge = nil
				s.syncBegin(q.repo, q.user, q.token)
			})
			s.button("sync-merge-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
				s.syncMerge = nil
			})
		})
	})
}

// syncBegin keeps the token and syncs, beside the main thread.
func (s *shell) syncBegin(repo, user, token string) {
	s.syncBusy = true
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
			s.syncDraft(syncTokenKey).text = ""
			s.syncDraft(davPasswordKey).text = ""
			if err != nil {
				s.notes = append(s.notes, noticeOf(errors.New(syncProviderError(err, user != ""))))
				return
			}
			s.notes = append(s.notes, notice(locales.SyncStarted(s.svc.Sync.Status().Repo)))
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
				})
			})
		})
	}
	queue := st.Queue
	s.row(locales.SyncQueueTitle(), locales.SyncQueueAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&queue).Label(locales.SyncQueueTitle()).Changed() {
			if err := s.svc.Sync.SetQueue(queue); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		}
	}, "github sync queue")
	s.row(locales.SyncStopTitle(), locales.SyncStopAbout(), func() {
		s.button("sync-stop", locales.SyncStopButton(), false).OnClick(func() {
			s.ask(locales.SyncStopTitle(), locales.SyncStopAsk(st.Repo), locales.SyncStopButton(), func() {
				if err := s.svc.Sync.Stop(); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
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
