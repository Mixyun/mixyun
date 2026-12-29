package player

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// Only native outputs can prepare a second decoder without interrupting
// the current one. A cast receiver, for example, owns its own stream.
type qualityStream interface {
	StageQuality(context.Context, Source, settings.Quality) audio.Replacement
}

func (p *Player) cancelQuality() {
	if p.qualityCancel != nil {
		p.qualityCancel()
		p.qualityCtx, p.qualityCancel = nil, nil
	}
	p.qualityPending = false
}

// An explicit preference and a metered connection can both change the
// effective quality. An unrelated settings update must not reopen audio.
func (p *Player) checkQuality() {
	p.checkPreload()
	q := p.playbackQuality()
	if q == p.quality {
		return
	}
	p.quality = q
	p.cancelQuality()
	p.switchQuality()
}

func (p *Player) switchQuality() {
	p.qualityPending = false
	out, ok := p.stream.(qualityStream)
	if !ok || p.s.Remote || p.s.Live || p.s.Waiting || p.s.Error != "" || p.atEnd {
		return
	}
	if p.crossfading || p.retry.n != 0 || !p.loaded && p.s.Buffering {
		p.qualityPending = true
		return
	}
	src := p.s.Source
	if !p.loaded || src == nil || src.Mode != ModeStream || p.inSurround || !src.Track.RecordingSource().Info().SelectQuality || !p.sourceEnabled(src.Track) {
		return
	}
	// The native proxy resolves its stable URL at open time. Plugins issue
	// a different, short-lived handle for every quality request.
	q := p.quality
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	p.qualityCtx, p.qualityCancel = ctx, cancel
	candidate := *src
	await(p, func(context.Context) (audio.Replacement, error) {
		if _, _, plugin := media.ParsePluginSource(candidate.Track.RecordingSource()); plugin {
			fresh, err := p.svc.PrepareStream(ctx, candidate.Track)
			if err != nil || fresh.Live || fresh.Mode != ModeStream || fresh.URL == "" || fresh.Track.ID != candidate.Track.ID {
				return nil, err
			}
			candidate = fresh
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return out.StageQuality(ctx, candidate, q), nil
	}, func(swap audio.Replacement, _ error) {
		p.commitQuality(ctx, candidate, swap)
	})
}

func (p *Player) commitQuality(ctx context.Context, candidate Source, swap audio.Replacement) {
	if p.qualityCtx != ctx {
		return // superseded, even if the old request timed out
	}
	src := p.s.Source
	if ctx.Err() != nil || swap == nil || !p.loaded || p.crossfading || p.atEnd || p.inSurround || src == nil ||
		src.Track.ID != candidate.Track.ID || p.playbackQuality() != p.quality || !p.pluginValid(candidate) || !p.sourceEnabled(candidate.Track) {
		p.cancelQuality()
		return
	}
	switched, err := swap()
	if !switched && err == nil {
		p.after(25*time.Millisecond, func() { p.commitQuality(ctx, candidate, swap) })
		return
	}
	p.cancelQuality()
	if switched {
		p.cancelMix()
		// Keep any 5.1 discovery that arrived during stereo preparation.
		candidate.SurroundURL = src.SurroundURL
		candidate.LoadedURL, candidate.LoadedSurround = candidate.URL, false
		p.s.Source = &candidate
		p.currentParts(candidate.URL, candidate)
		p.emit(StateChange)
	}
}
