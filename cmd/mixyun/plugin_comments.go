package main

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/plugins"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/locales"
)

// Pages live only as long as this dialog. Going back does not query the
// service again, and a failed next page leaves the last good one visible.
type commentView struct {
	track        media.Track
	entry        pluginsources.Entry
	pages        []pluginsources.Comments
	index        int
	loading, end bool
	failure      string
	cancel       context.CancelFunc
	open         *ui.Signal[bool]
}

func (s *shell) commentEntry(t media.Track) (pluginsources.Entry, bool) {
	if s.mini.win != nil || t.IsEpisode() || !s.sourceOn(t.Source) {
		return pluginsources.Entry{}, false
	}
	src, id, err := media.ParseID(t.ID)
	if err != nil || src != t.Source || !media.ValidPluginNative(id) {
		return pluginsources.Entry{}, false
	}
	entry, ok := s.a.PluginSources().Get(src)
	if !ok || !entry.Comments {
		return pluginsources.Entry{}, false
	}
	return entry, true
}

func (s *shell) openTrackComments(t media.Track) bool {
	entry, ok := s.commentEntry(t)
	if !ok {
		return false
	}
	s.closeComments()
	v := &commentView{track: t, entry: entry, open: ui.NewSignal(true)}
	s.comments = v
	s.readComments(v)
	return true
}

func (s *shell) commentMenu(m *ui.Menu, t media.Track) {
	if _, ok := s.commentEntry(t); !ok {
		return
	}
	m.Item(locales.PluginCommentsMenu()).OnClick(func() {
		s.openTrackComments(t)
	})
}

func (s *shell) closeComments() {
	if v := s.comments; v != nil {
		if v.cancel != nil {
			v.cancel()
		}
		s.comments = nil
		v.open.Set(false)
		v.pages = nil
	}
}

func (s *shell) commentsCurrent(v *commentView) bool {
	reg := s.a.PluginSources()
	e, ok := reg.Get(v.track.Source)
	return ok && e.Generation == v.entry.Generation && s.sourceOn(e.Source) && (len(v.pages) == 0 || v.pages[0].Current(reg))
}

func (s *shell) readComments(v *commentView) {
	if s.comments != v || v.loading {
		return
	}
	if !s.commentsCurrent(v) {
		s.closeComments()
		return
	}
	if v.index+1 < len(v.pages) {
		v.index++
		v.failure = ""
		s.refreshDialogs()
		return
	}
	reg := s.a.PluginSources()
	read := func(ctx context.Context) (pluginsources.Comments, error) { return reg.TrackComments(ctx, v.track) }
	if len(v.pages) > 0 {
		read = v.pages[v.index].Next
	}
	if read == nil || v.end {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	v.cancel, v.loading, v.failure = cancel, true, ""
	s.refreshDialogs()
	go func() {
		defer cancel()
		page, err := read(ctx)
		if err == nil {
			err = ctx.Err()
		}
		s.updateNoPage(func() {
			if s.comments != v {
				return
			}
			v.loading = false
			if !s.commentsCurrent(v) || errors.Is(err, pluginsources.ErrAccountChanged) || err == nil && !page.Current(reg) {
				s.closeComments()
				return
			}
			if err != nil {
				v.failure = locales.PluginCommentsFailed()
				var e *plugins.SourceError
				if errors.Is(err, context.DeadlineExceeded) {
					v.failure = locales.PluginDiagnosticsReason("TIMEOUT")
				} else if errors.As(err, &e) {
					v.failure = locales.PluginDiagnosticsReason(e.Code)
				}
				return
			}
			if len(page.Items) == 0 && len(v.pages) > 0 {
				v.end = true
				return
			}
			v.pages = append(v.pages, page)
			v.index = len(v.pages) - 1
		})
	}()
}

func (s *shell) commentsDialog() {
	v := s.comments
	if v == nil {
		return
	}
	if !s.commentsCurrent(v) {
		s.closeComments()
		return
	}
	ui.Watch(v.open.Get, func(open, _ bool) {
		if !open && s.comments == v {
			s.closeComments()
		}
	})
	k := &s.lk
	title := locales.PluginCommentsTitle(v.entry.Name)
	s.dialog(v.open, dialogOptions{key: "track-comments", title: title, width: 580}, func() {
		ui.Text(v.track.Title).Style(style.FontWeight(style.Bold))
		if len(v.pages) > 0 {
			page := v.pages[v.index]
			if len(page.Items) == 0 {
				s.hint(locales.PluginCommentsEmpty())
			}
			for _, c := range page.Items {
				line := c.Author
				if line == "" {
					line = locales.PluginCommentsAnonymous()
				}
				if c.TimeMs > 0 {
					line += " · " + time.UnixMilli(c.TimeMs).Format("2006-01-02 15:04")
				}
				if c.Likes > 0 {
					line += " · " + locales.PluginCommentsLikes(strconv.FormatInt(c.Likes, 10))
				}
				ui.Column().Style(style.Gap(4)).Children(func() {
					ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					ui.Text(c.Text).Style(style.FontSize(k.bodySize())).Selectable()
				})
			}
		}
		if v.loading {
			s.hint(locales.WidgetsLoading())
		}
		if v.failure != "" {
			ui.Text(v.failure).Style(style.TextColor(k.danger))
		}
	}, func() {
		if v.index > 0 {
			s.dialogButton("comments-prev", locales.AccountSettingsNasPrevious(), false).Disabled(v.loading).OnClick(func() { v.index--; v.failure = ""; s.refreshDialogs() })
		}
		if v.failure != "" {
			s.dialogButton("comments-retry", locales.DownloadsRetry(), false).OnClick(func() { s.readComments(v) })
		} else if v.index+1 < len(v.pages) || len(v.pages) > 0 && !v.end && v.pages[v.index].Next != nil {
			s.dialogButton("comments-next", locales.AccountSettingsNasNext(), false).Disabled(v.loading).OnClick(func() { s.readComments(v) })
		}
		s.dialogButton("comments-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(s.closeComments)
	})
}
