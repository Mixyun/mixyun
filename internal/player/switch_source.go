package player

import (
	"context"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
)

// Keep the old stream until the engine reports progress on its replacement.
type sourceRestore struct {
	entry   Item
	source  Source
	at      time.Duration
	failure string
}

func (p *Player) sourceEnabled(t media.Track) bool {
	if svc, ok := p.svc.(interface{ SourceEnabled(media.Track) bool }); ok {
		return svc.SourceEnabled(t)
	}
	return p.svc.Settings().MediaOn(t.RecordingSource())
}

// A new load invalidates both pending preparation and any first-frame rollback.
func (p *Player) beginLoad() {
	p.cancelMix()
	p.loadToken++
	p.s.Interrupted = false
	p.cancelQuality()
	p.cancelFallback()
	p.fallbackUsed = false
	p.cancelSourceSwitch()
	p.switchBack = nil
}

func (p *Player) cancelSourceSwitch() {
	if p.switchCancel != nil {
		p.switchCancel()
		p.switchCancel = nil
	}
}

// CanSwitchSource limits switching to seekable streams of the same recording.
func (s State) CanSwitchSource(target media.Track) bool {
	cur, ok := s.Current()
	if !ok || s.Live || s.Loading || s.Waiting || s.Error != "" || s.Source == nil || s.Source.Mode != ModeStream {
		return false
	}
	return target.ID != "" && target.ID != cur.Track.ID && target.RecordingSource() != cur.Track.RecordingSource() &&
		match.SameRecording(cur.Track, target)
}

type recordingChoices interface {
	RecordingAllowed(id string) bool
	RecordingPreferred(id string) bool
}

func (p *Player) recordingAllowed(id string) bool {
	choices, ok := p.svc.(recordingChoices)
	return !ok || choices.RecordingAllowed(id)
}

func (p *Player) canSwitchSource(uid, id string, target media.Track) bool {
	cur, ok := p.s.Current()
	return ok && cur.UID == uid && cur.Track.ID == id && p.loaded && !p.crossfading && !p.atEnd && p.s.CanSwitchSource(target) &&
		p.recordingAllowed(id) && p.recordingAllowed(target.ID)
}

// SwitchSource resolves a matching recording while the current stream plays.
// The UID identifies a queue occurrence, the ID its currently displayed source.
func (p *Player) SwitchSource(uid, id string, target media.Track, failure string) {
	p.do(func() {
		if !p.canSwitchSource(uid, id, target) || p.refuses(target) {
			return
		}
		p.cancelSourceSwitch()
		if !p.sourceEnabled(target) {
			p.notify(Notice{Message: failure, Error: true})
			return
		}
		ctx, cancel := context.WithCancel(p.ctx)
		p.switchCancel = cancel
		await(p, func(context.Context) (Source, error) {
			resolve, stop := context.WithTimeout(ctx, 15*time.Second)
			defer stop()
			src, err := p.svc.Prepare(resolve, target)
			if err == nil {
				err = resolve.Err()
			}
			return src, err
		}, func(src Source, err error) {
			if ctx.Err() == context.Canceled {
				return
			}
			p.switchCancel = nil
			defer cancel()
			if !p.canSwitchSource(uid, id, target) {
				return
			}
			at := p.s.Position
			pastEnd := target.DurationMs > 0 && at >= ms(target.DurationMs)
			if err != nil || src.Mode != ModeStream || src.Live || src.URL == "" ||
				!p.sourceEnabled(target) || p.hides(target) || pastEnd {
				p.notify(Notice{Message: failure, Error: true})
				return
			}
			entry, _ := p.s.Current()
			prev := &sourceRestore{entry: entry, source: *p.s.Source, at: at, failure: failure}
			entry.Track, entry.Chosen, entry.Skip = target, true, ""
			p.replaceStream(entry, src, at, !p.paused)
			p.switchBack = prev
		})
	})
}

func (p *Player) restoreSource() bool {
	prev := p.switchBack
	p.switchBack = nil
	if prev == nil || !p.loaded || !p.sourceEnabled(prev.entry.Track) || p.hides(prev.entry.Track) {
		return false
	}
	p.replaceStream(prev.entry, prev.source, prev.at, !p.paused)
	p.notify(Notice{Message: prev.failure, Error: true})
	return true
}

// Replace just this occurrence in both queue orders. Retaining its UID also
// keeps the existing play count and the position in an endless queue.
func (p *Player) replaceCurrent(entry Item) {
	p.s.Queue = slices.Clone(p.s.Queue)
	p.s.Queue[p.s.Index] = entry
	for i, it := range p.unshuffled {
		if it.UID == entry.UID {
			p.unshuffled = slices.Clone(p.unshuffled)
			p.unshuffled[i] = entry
			break
		}
	}
	p.emit(QueueChange)
	p.emit(TrackChange)
}

func (p *Player) replaceStream(entry Item, src Source, at time.Duration, autoplay bool) {
	p.listening.resetInterval()
	p.hold()
	p.replaceCurrent(entry)
	p.stereoOnly = false
	p.readyURL, p.inSurround = "", false
	p.prefetched, p.following = "", ""
	p.clearParts()
	p.s.Position, p.s.Duration = at, ms(entry.Track.DurationMs)
	p.s.Playing = false
	p.s.Loading, p.s.Buffering = autoplay, autoplay
	p.loadStream(src, at, autoplay)
	p.report()
}
