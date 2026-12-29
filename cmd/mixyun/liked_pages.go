package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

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

type likedCommand uint8

const (
	playLikes likedCommand = iota
	shuffleLikes
	downloadLikes
)

// Run the latest command on the combined, unfiltered list after loading.
type likedAction struct {
	location, from string
	command        likedCommand
}

func (s *shell) whenLiked(command likedCommand) {
	cur, _ := s.p.State().Current()
	s.likedAction = &likedAction{s.router.Location(), cur.UID, command}
	s.refreshPageView()
}

// Each view owns its scroll trigger, while requests and results belong to
// the source. Check after layout so short lists also fill the viewport.
type likedPageSource struct {
	key, name string
	source    media.Source
	load      *loaded[likedView]
}

func (s *shell) likedFooter(list string, pages []likedPageSource) {
	for _, p := range pages {
		l := p.load
		switch {
		case l.value.failure != nil:
			s.hintText(l.value.failure.Error())
			s.button(p.key+"-retry", locales.SearchMoreRetry(p.name), false).Disabled(l.pending).OnClick(func() {
				s.nextLiked(p.key, p.source, l)
			})
		case l.pending || s.likedRequests[p.key] != nil:
			s.hintText(p.name + " · " + locales.WidgetsLoading())
		case s.collecting && l.value.Next != nil:
			loc, sc := ui.Untrack(s.router.Location), s.pageScrolled()
			ui.AfterFrame(func() {
				if s.router.Location() != loc || s.pageScrolled() != sc || l.value.failure != nil || l.pending || s.likedRequests[p.key] != nil {
					return
				}
				all := s.searching(list) != "" || list == "liked" && s.likedAction != nil
				// MaxY can still reflect the old list on the first frame after an append.
				height := s.here.content.LayoutBounds().H
				nearEnd := s.here.view > 0 && height > 0 && height-s.here.view-sc.Y() <= 2*s.lk.row
				if all || nearEnd {
					s.nextLiked(p.key, p.source, l)
				}
			})
		}
	}
}

// Finish outside the page build. Don't replace a newer playback choice
// or carry a queued action to another page or account.
func (s *shell) finishLiked(liked []media.Track, incomplete bool, failure error) {
	a := s.likedAction
	if a == nil || !s.collecting {
		return
	}
	if incomplete && failure == nil {
		does := "plays"
		if a.command == shuffleLikes {
			does = "shuffles"
		} else if a.command == downloadLikes {
			does = locales.DownloadsButtonDownload()
		}
		s.hintText(locales.PlaylistReadLoadingThen(thousands(len(liked)), does))
		return
	}
	ui.AfterFrame(func() {
		if s.likedAction != a || s.router.Location() != a.location {
			return
		}
		s.likedAction = nil
		if failure != nil {
			s.pushNote(noticeOf(failure))
			return
		}
		if a.command == downloadLikes {
			s.downloadCollection(likedDownload(liked))
		} else if cur, _ := s.p.State().Current(); cur.UID == a.from {
			s.playAll(liked, a.command == shuffleLikes)
		}
	})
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
	if a := s.likedAction; a != nil && (closeAll || a.location != ui.Untrack(s.router.Location)) {
		s.likedAction = nil
	}
	for key, req := range s.likedRequests {
		if closeAll || !s.shown[key] || s.loads[key] != req.load || req.load.asks != req.ask {
			req.cancel()
			delete(s.likedRequests, key)
		}
	}
}
