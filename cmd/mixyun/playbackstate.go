package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// usePlayback returns this window's playback state model, creating it on the
// first view build. Its signals are written only through c.Post, and the
// model unsubscribes from the player when the view or window goes away.
func (s *shell) usePlayback(c *ui.Context) *playbackui.Model {
	if s.playback != nil {
		return s.playback
	}
	m := playbackui.New(s.p, c.Post)
	s.playback = m
	if !s.stateBound {
		s.stateBound = true
		s.st = s.p.State()
		ui.WatchFunc(func() struct{} {
			m.Current.Get()
			m.Track.Get()
			m.Queue.Get()
			m.Playing.Get()
			m.Loading.Get()
			m.Buffering.Get()
			m.Waiting.Get()
			m.Error.Get()
			m.Position.Get()
			m.SeekRevision.Get()
			m.Duration.Get()
			m.Volume.Get()
			m.Source.Get()
			return struct{}{}
		}, func(_, _ struct{}) { s.st = s.p.State() }, nil)
	}
	ui.OnCleanup(func() { s.closePlaybackModel(m) })
	return m
}

func (s *shell) closePlaybackModel(m *playbackui.Model) {
	if s.playback == m {
		s.playback = nil
	}
	if m != nil {
		m.Close()
	}
}

func (s *shell) closePlayback() {
	if s.playback != nil {
		s.closePlaybackModel(s.playback)
	}
}

// barOptions connects the production playback bar parts to this shell's
// navigation, haptics and the real player through the model.
func (s *shell) barOptions() playbackui.BarOptions {
	return playbackui.BarOptions{
		Icon: icon,
		OnToggle: func() {
			s.tick(feelLight)
			if s.playback != nil {
				s.playback.Toggle()
			}
		},
		OnPrevious: func() {
			s.tick(feelLight)
			if s.playback != nil {
				s.playback.Previous()
			} else {
				s.prevTrack()
			}
		},
		OnNext: func() {
			s.tick(feelLight)
			if s.playback != nil {
				s.playback.Next()
			} else {
				s.nextTrack()
			}
		},
		OnOpenTrack: func(media.Track) {
			s.navigate("/now-playing")
		},
	}
}

// The desktop player bar and deck own the state of their controls. The
// toggle already binds playing and buffering directly to its icon and label.
type controlsKey struct {
	mixAt            time.Duration
	entry            playbackui.Entry
	source, live     bool
	loading, shuffle bool
	repeat           player.Repeat
}

func (s *shell) controlsKey() controlsKey {
	m := s.playback
	q := m.Queue.Get()
	// Speed and waiting are bound in place. Remounting the bar when the
	// engine acknowledges a speed change would close the open speed menu.
	src := m.Source.Get()
	return controlsKey{
		mixAt: m.MixAt.Get(),
		entry: m.Current.Get(), source: src.HasSource, live: src.Live, loading: m.Loading.Get(),
		shuffle: q.Shuffle, repeat: q.Repeat,
	}
}

// The player replaces the queue slice on edits but shares it across ticks.
type queueViewKey struct {
	head          *player.Item
	index, length int
}

func (s *shell) queueViewKey() queueViewKey {
	q := s.playback.Queue.Get()
	key := queueViewKey{index: q.Index, length: len(q.Items)}
	if len(q.Items) > 0 {
		key.head = &q.Items[0]
	}
	return key
}
