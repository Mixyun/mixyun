package main

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addPickAction(25, (*shell).likesPicked) }

// Bulk changes are local. Remote writers require separate, per-track consent.
func (s *shell) likesPicked(tracks []media.Track) {
	s.button("picks-likes", locales.TrackSelectLocal(), false).Disabled(s.localLikesBusy).Menu(func(m *ui.Menu) {
		m.Item(locales.TrackSelectLocalAdd()).OnClick(func() { s.askLocalLikes(tracks, true) })
		m.Item(locales.TrackSelectLocalRemove()).OnClick(func() { s.askLocalLikes(tracks, false) })
	})
}

func (s *shell) askLocalLikes(tracks []media.Track, add bool) {
	if s.localLikesBusy || s.asking != nil || len(tracks) == 0 {
		return
	}
	title, body, action := locales.TrackSelectLocalRemove(), locales.TrackSelectLocalRemoveConfirm(len(tracks)), locales.LibraryRemove()
	if add {
		title, body, action = locales.TrackSelectLocalAdd(), locales.TrackSelectLocalAddConfirm(len(tracks)), locales.TrackSelectLocalSave()
	}
	selected := slices.Clone(tracks)
	revision := s.picks.sourceRevision
	page := s.picks.page
	hasPlugin := slices.ContainsFunc(selected, func(t media.Track) bool {
		_, _, plugin := media.ParsePluginSource(t.Source)
		return plugin
	})
	s.ask(title, body, action, func() {
		if s.localLikesBusy {
			return
		}
		if page != s.router.Location() || hasPlugin && revision != s.a.PluginSources().Revision() {
			if page == s.picks.page && revision == s.picks.sourceRevision {
				s.clearPicks()
			}
			s.pushNote(notice(locales.TrackSelectLocalExpired()))
			return
		}
		s.localLikesBusy = true
		s.touchPicks()
		go s.changeLocalLikes(selected, add)
	})
}

func (s *shell) changeLocalLikes(tracks []media.Track, add bool) {
	var n int
	var err error
	if add {
		n, err = s.saveLocalLikes(tracks)
	} else {
		n, err = s.svc.Collection.UnlikeTracks(tracks)
	}
	s.ratingChanged(func() {
		s.localLikesBusy = false
		s.touchPicks()
		if err != nil {
			s.pushNote(noticeOf(err))
			return
		}
		msg := locales.TrackSelectLocalRemoved(n)
		if add {
			msg = locales.TrackSelectLocalAdded(n)
		}
		s.pushNote(notice(msg))
	})
}

// A local like clears the dislike. Only notify the player about affected
// queue entries once the library update succeeds.
func (s *shell) saveLocalLikes(tracks []media.Track) (int, error) {
	var disliked []string
	for _, track := range tracks {
		if s.a.IsDisliked(track.ID) {
			disliked = append(disliked, track.ID)
		}
	}
	n, err := s.svc.Collection.LikeTracks(tracks)
	if err != nil {
		return 0, err
	}
	for _, id := range disliked {
		if !s.a.IsDisliked(id) {
			s.p.Disliked(id, false)
		}
	}
	return n, nil
}
