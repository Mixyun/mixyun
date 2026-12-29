package main

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

// A load owns one source's accumulated likes. Both Library views reuse it.
type likedView struct {
	pluginsources.LikedSongs
	failure error
}

type likedRequest struct {
	load   *loaded[likedView]
	ask    int
	cancel context.CancelFunc
}

func (s *shell) pluginLiked(source media.Source) (string, *loaded[likedView]) {
	key := "plugin-liked:" + string(source)
	s.keepFresh(key, homeFresh)
	return key, fetch(s, key, func(ctx context.Context) (likedView, error) {
		page, err := s.a.PluginSources().LikedFirst(ctx, source)
		return libraryRead(likedView{LikedSongs: page}, err)
	})
}

func (s *shell) moreLiked(key string, entry pluginsources.Entry, l *loaded[likedView]) {
	if l.value.Next == nil {
		return
	}
	label := locales.LibraryMoreLiked(entry.Name, count(len(l.value.Tracks)))
	if l.value.failure != nil {
		s.hint(l.value.failure.Error())
		label = locales.SearchMoreRetry(entry.Name)
	}
	busy := s.likedRequests[key] != nil || l.pending
	if busy {
		label = entry.Name + " · " + locales.WidgetsLoading()
	}
	s.button(key+"-next", label, false).Disabled(busy).OnClick(func() { s.nextLiked(key, entry.Source, l) })
}

func (s *shell) nextLiked(key string, source media.Source, l *loaded[likedView]) {
	if s.loads[key] != l || s.likedRequests[key] != nil || l.pending || l.value.Next == nil || !s.sourceOn(source) {
		return
	}
	reg := s.a.PluginSources()
	if !l.value.Current(reg) {
		s.forget(key)
		return
	}
	read := l.value.Next
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	req := &likedRequest{l, l.asks, cancel}
	if s.likedRequests == nil {
		s.likedRequests = make(map[string]*likedRequest)
	}
	s.likedRequests[key] = req
	l.value.failure = nil
	s.refreshPageView()
	go func() {
		defer cancel()
		page, err := read(ctx)
		if err == nil {
			err = ctx.Err()
		}
		s.updateLoad(func() {
			if s.likedRequests[key] != req {
				return
			}
			delete(s.likedRequests, key)
			if s.loads[key] != l || req.ask != l.asks || !s.sourceOn(source) {
				return
			}
			if !l.value.Current(reg) || err == nil && !page.Current(reg) {
				s.forget(key)
				return
			}
			if err != nil {
				_, l.value.failure = libraryRead(page, err)
				return
			}
			// Preserve a stable backing slice until an actual append. The merged
			// view and track tools key their caches by slice identity and length.
			if len(page.Tracks) > 0 {
				l.value.Tracks = append(l.value.Tracks, page.Tracks...)
			}
			l.value.Next = page.Next
		}, key)
	}()
}

// Cancel superseded reads on refresh, navigation, account change and close.
func (s *shell) pruneLikedRequests(closeAll bool) {
	for key, req := range s.likedRequests {
		if closeAll || !s.shown[key] || s.loads[key] != req.load || req.load.asks != req.ask {
			req.cancel()
			delete(s.likedRequests, key)
		}
	}
}
