package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) recordingMenu(m *ui.Menu, g searchSongGroup, t media.Track) {
	if t.ID == "" {
		return
	}
	label, preferred := locales.SearchGroupPrefer(), t.ID
	if s.a.RecordingChoice(t.ID).Preferred {
		label, preferred = locales.SearchGroupClearPreference(), ""
	}
	// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(label).OnClick(func() {
		ids := make([]string, len(g.platforms))
		for i, p := range g.platforms {
			ids[i] = p.Track.ID
		}
		if err := s.a.PreferRecording(ids, preferred); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		} else {
			delete(s.searchGroups.picked, g.key)
			for _, p := range g.platforms {
				key := trackIdentityKey(p.Source, p.Track)
				delete(s.searchGroups.picked, key)
				delete(s.searchGroups.primary, key)
			}
		}
	})
	m.Item(locales.SearchGroupSeparate()).OnClick(func() {
		s.separateRecording(t.ID, true)
	})
	m.Separator()
}

func (s *shell) separateRecording(id string, separate bool) {
	if err := s.a.SeparateRecording(id, separate); err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	// Former members shared one row key. Reusing it after a split would give
	// two independent controls the same identity.
	s.searchGroups.rowKey = nil
	if separate {
		s.notes = append(s.notes, player.Notice{Message: locales.SearchGroupSeparated(), Undo: func() { s.separateRecording(id, false) }})
	}
}
