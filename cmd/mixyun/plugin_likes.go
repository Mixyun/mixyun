package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

// Remote favorites are independent of the local heart. Don't infer membership
// from the local library or from a potentially partial list of remote likes.
func (s *shell) pluginLikeMenu(m *ui.Menu, t media.Track) {
	if _, _, ok := media.ParsePluginSource(t.Source); !ok || !s.sourceOn(t.Source) || s.pluginLikeBusy {
		return
	}
	entry, ok := s.a.PluginSources().Get(t.Source)
	if !ok || !entry.CanSetLiked {
		return
	}
	for _, on := range []bool{true, false} {
		label := locales.PluginLikeAdd(entry.Name)
		if !on {
			label = locales.PluginLikeRemove(entry.Name)
		}
		if m.Item(label).Chosen() {
			s.askPluginLike(entry, t, on, label)
		}
	}
}

func (s *shell) askPluginLike(entry pluginsources.Entry, t media.Track, on bool, label string) {
	if s.pluginLikeBusy {
		return
	}
	s.pluginLikeBusy = true
	reg := s.a.PluginSources()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		st, err := reg.Account(ctx, t.Source)
		s.update(func() {
			s.pluginLikeBusy = false
			current, ok := reg.Get(t.Source)
			if !ok || entry.Generation != current.Generation || s.asking != nil || !s.sourceOn(t.Source) {
				return
			}
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			if !st.SignedIn || st.ID == "" {
				s.notes = append(s.notes, notice(locales.PluginLikeSignIn(entry.Name)))
				return
			}
			who := st.ID
			if st.Name != "" {
				who = st.Name + " (" + st.ID + ")"
			}
			s.ask(entry.Name, locales.PluginLikeConfirm(label, t.Title, who), locales.PluginLikeOnce(), func() { s.writePluginLike(entry, st, t, on) })
		})
	}()
}

func (s *shell) writePluginLike(entry pluginsources.Entry, st pluginsources.AccountStatus, t media.Track, on bool) {
	if s.pluginLikeBusy || !s.sourceOn(t.Source) {
		return
	}
	reg := s.a.PluginSources()
	grant, err := reg.AllowLikes(t.Source, st)
	if err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	s.pluginLikeBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := reg.SetLiked(ctx, grant, t, on)
		reg.ReleaseLikes(grant)
		s.update(func() {
			s.pluginLikeBusy = false
			s.forget("plugin-liked:" + string(t.Source))
			s.forget("plugin-lists:" + string(t.Source))
			if err != nil {
				s.notes = append(s.notes, notice(locales.PluginLikeFailed(entry.Name)))
				return
			}
			s.notes = append(s.notes, notice(locales.PluginLikeDone(entry.Name)))
		})
	}()
}
