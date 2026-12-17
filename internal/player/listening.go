package player

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/internal/settings"
)

type listening struct {
	sequence uint64
	play     *recommend.Play
	track    media.Track
	last     time.Time
	position time.Duration
	duration time.Duration
	clock    func() time.Time
	events   []recommend.Event
}

func (p *Player) SetLearning(enabled bool) {
	p.do(func() {
		p.s.Learning = enabled
		if !enabled {
			p.listening.resetInterval()
			p.listening.play = nil
		}
		p.emit(StateChange)
	})
}

func (p *Player) ClearLearning() {
	p.do(p.clearLearning)
}

func (p *Player) clearLearning() {
	p.listening = listening{sequence: p.listening.sequence, clock: p.listening.clock}
	p.s.LearnedPlays = 0
	p.emit(StateChange)
}

func (history *listening) resetInterval() {
	history.last = time.Time{}
}

func (p *Player) observeListening() {
	state := &p.s
	if !state.Learning {
		return
	}
	history := &p.listening
	entry, ok := state.Current()
	if !ok || !state.Playing || state.Buffering || state.Loading || state.Waiting || state.Remote || state.Live ||
		p.paused || !p.loaded || state.Source == nil || state.Source.Mode != ModeStream || entry.Track.Source != media.SourceNetEase ||
		!p.svc.Settings().SourceOn(settings.SourceNetEase) {
		history.resetInterval()
		return
	}
	if history.play == nil {
		history.sequence++
		origin := recommend.Queue
		if p.more != nil && p.indexOf(p.moreOf) >= 0 {
			origin = recommend.Roam
		}
		history.track = entry.Track
		history.play = recommend.Start(history.sequence, entry.Track.ID, origin, true)
	}
	now := history.clock()
	elapsed := now.Sub(history.last)
	delta := state.Position - history.position
	if !history.last.IsZero() && elapsed > 0 && elapsed <= 5*time.Second && delta > 0 {
		expected := time.Duration(float64(elapsed) * state.Speed)
		if delta <= expected+100*time.Millisecond {
			history.play.Heard(history.position, state.Position)
		}
	}
	history.last, history.position, history.duration = now, state.Position, state.Duration
}

func (p *Player) finishListening(reason recommend.EndReason) {
	history := &p.listening
	if history.play == nil {
		return
	}
	event, ok := history.play.Finish(reason, history.duration)
	history.play = nil
	history.resetInterval()
	if !ok || reason == recommend.RemoteSkip || reason == recommend.PlaybackError || reason == recommend.Interrupted {
		return
	}
	if event.TrackID == "" {
		event.TrackID = history.track.ID
	}
	event.Track = history.track
	history.track = media.Track{}
	const limit = 100
	if len(history.events) == limit {
		copy(history.events, history.events[1:])
		history.events = history.events[:limit-1]
	}
	history.events = append(history.events, event)
	p.s.LearnedPlays = len(history.events)
	p.emit(StateChange)
	if recorder, ok := p.svc.(ListeningRecorder); ok {
		go recorder.RecordListening(event)
	}
}

// acceptMove commits the manual Next's user skip when the move is actually
// accepted, before the next entry starts and interrupts the listening play.
// A refused move never commits it, keeping the active interval and count.
func (p *Player) acceptMove(m *move) {
	if m == nil || !m.userSkip || m.skipDone {
		return
	}
	m.skipDone = true
	p.finishListening(recommend.UserSkip)
}

func (p *Player) RemoteNext() {
	p.do(func() {
		p.finishListening(recommend.RemoteSkip)
		p.advance(false)
	})
}
