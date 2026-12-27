package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// Playback changes have different lifetimes. Keep the pager and its drag
// state alive when the transport changes, and the dock alive across routes.
type phoneTrackKey struct {
	uid, id, title, art, artists string
	present, queued, live        bool
	chrome                       uint64
}

func (s *shell) phoneTrackKey() phoneTrackKey {
	m := s.playback
	t := m.Track.Get()
	return phoneTrackKey{
		uid: m.Current.Get().UID, id: t.Track.ID, title: t.Track.Title,
		artists: names(t.Track.Artists), art: artworkURL(t.Track.Artwork, backdropPixels),
		present: t.Present, queued: len(m.Queue.Get().Items) > 0,
		live: m.Source.Get().Live, chrome: s.chromeRev.Get(),
	}
}

func (s *shell) phoneBottom() float32 {
	if s.playback.Current.Get().Present || len(s.playback.Queue.Get().Items) > 0 {
		return phoneFoot
	}
	return phoneTabH + phoneFloat
}

type phoneQueueKey struct {
	head          *player.Item
	index, length int
}

func (s *shell) phoneQueueKey() phoneQueueKey {
	q := s.playback.Queue.Get()
	key := phoneQueueKey{index: q.Index, length: len(q.Items)}
	if len(q.Items) > 0 {
		key.head = &q.Items[0]
	}
	return key
}

type phoneToggleKey struct{ playing, loading, waiting, buffering, willPlay bool }

func (s *shell) phoneToggleKey() phoneToggleKey {
	m := s.playback
	return phoneToggleKey{m.Playing.Get(), m.Loading.Get(), m.Waiting.Get(), m.Buffering.Get(), m.Source.Get().WillPlay}
}

func (s *shell) phoneRatings() *ui.Signal[uint64] {
	if s.phone.ratings == nil {
		s.phone.ratings = ui.NewSignal(uint64(0))
	}
	return s.phone.ratings
}

// A rating can change both the heart and the dislike on the same track.
// Re-read the persisted value after the asynchronous write, including errors.
func (s *shell) phoneRating(key string, t media.Track, size float32, dislike bool) {
	rev := s.phoneRatings()
	look := s.lk
	ui.DynamicOn(func() bool {
		rev.Get()
		if dislike {
			return s.a.IsDisliked(t.ID)
		}
		return s.a.IsLiked(t.ID)
	}, func(on bool) {
		// The sheet has its own contrasting playback palette.
		prev := s.lk
		s.lk = look
		defer func() { s.lk = prev }()
		if dislike {
			label := locales.PlayerDislike()
			if on {
				label = locales.PlayerUndislike()
			}
			s.ratingButton(key, "dislike", label, on, size, func() { s.setDisliked(t, !on) })
			return
		}
		label := locales.PlayerLike()
		if on {
			label = locales.PlayerUnlike()
		}
		s.ratingButton(key, "heart", label, on, size, func() { s.setLiked(t, !on) })
	})
}

func (s *shell) ratingChanged(done func()) {
	s.updateWith(func() {
		done()
		if rev := s.phone.ratings; rev != nil {
			rev.Set(rev.Peek() + 1)
		}
	}, func() bool {
		if !s.phone.on {
			return true
		}
		// These pages have no rating-dependent membership or ordering.
		switch section(s.router.Path()) {
		case "album", "settings":
			return false
		}
		return true
	})
}
