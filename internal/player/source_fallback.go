package player

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
)

type fallbackCatalog interface {
	FallbackTracks(ctx context.Context, original media.Track, local bool) []media.Track
}

// One budget per failed play, including streams that open but never sound.
type sourceFallback struct {
	original        Item
	at              time.Duration
	exhausted       func()
	offline         bool
	catalog         fallbackCatalog
	cancel          context.CancelFunc
	candidates      []media.Track
	tried           []media.Source
	online, opening bool
}

func (p *Player) cancelFallback() {
	if f := p.fallback; f != nil {
		if f.cancel != nil {
			f.cancel()
		}
		p.fallback = nil
	}
}

func (p *Player) prepareFailed(err error, at time.Duration, autoplay bool) {
	offline := errors.Is(err, ErrOffline)
	p.tryFallback(autoplay, offline, func() {
		if offline && p.skipOffline(p.s.Index, autoplay) {
			return
		}
		if !p.offline(err, at, autoplay) {
			p.fail(err.Error())
		}
	})
}

func (p *Player) tryFallback(autoplay, offline bool, exhausted func()) {
	cur, ok := p.s.Current()
	catalog, available := p.svc.(fallbackCatalog)
	if !ok || !available || !autoplay || p.s.Live || p.fallback != nil || p.fallbackUsed || !p.svc.Settings().AutoSourceFallback ||
		!p.recordingAllowed(cur.Track.ID) || cur.Track.Video || spoken(cur.Track) || strings.TrimSpace(cur.Track.Title) == "" || strings.TrimSpace(cur.Track.ArtistNames()) == "" {
		exhausted()
		return
	}
	p.cancelSourceSwitch()
	f := &sourceFallback{original: cur, at: p.s.Position, exhausted: exhausted, offline: offline, catalog: catalog}
	p.fallback = f
	p.s.Loading, p.s.Buffering = true, true
	p.emit(StateChange)
	p.findFallback(f)
}

func (p *Player) findFallback(f *sourceFallback) {
	ctx, cancel := context.WithTimeout(p.ctx, 7*time.Second)
	f.cancel = cancel
	local := !f.online
	await(p, func(context.Context) ([]media.Track, error) {
		defer cancel()
		tracks := f.catalog.FallbackTracks(ctx, f.original.Track, local)
		choices, _ := f.catalog.(recordingChoices)
		return rankFallbacks(f.original.Track, tracks, choices), nil
	}, func(tracks []media.Track, _ error) {
		if p.fallback != f {
			return
		}
		f.candidates = tracks
		p.nextFallback(f)
	})
}

func rankFallbacks(original media.Track, tracks []media.Track, choices recordingChoices) []media.Track {
	preferred := map[string]bool{}
	var ranked []match.PlatformTrack
	for _, track := range tracks {
		src := track.RecordingSource()
		if src == "" || src == original.RecordingSource() || track.ID == "" || track.ID == original.ID || track.Video || spoken(track) {
			continue
		}
		score := match.Evaluate(original, track)
		if score.Score < 0.8 || !score.Accepted() || match.Evaluate(track, original).Version != match.VerdictSame {
			continue
		}
		if choices != nil && choices.RecordingPreferred(track.ID) {
			preferred[track.ID] = true
		}
		ranked = append(ranked, match.PlatformTrack{Track: track, Source: src, Score: score.Score})
	}
	slices.SortFunc(ranked, func(a, b match.PlatformTrack) int {
		if a.Source != b.Source {
			if a.Source == media.SourceFile {
				return -1
			}
			if b.Source == media.SourceFile {
				return 1
			}
		}
		if preferred[a.Track.ID] != preferred[b.Track.ID] {
			if preferred[a.Track.ID] {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Track.ID, b.Track.ID))
	})
	out := make([]media.Track, len(ranked))
	for i, r := range ranked {
		out[i] = r.Track
	}
	return out
}

func (p *Player) fallbackAllowed(f *sourceFallback, t media.Track) bool {
	return p.recordingAllowed(f.original.Track.ID) && p.recordingAllowed(t.ID) &&
		p.sourceEnabled(t) && p.skipOf(t) == "" && (t.DurationMs <= 0 || ms(t.DurationMs) > f.at) &&
		(!p.checks(t) || p.knownLabel(t) != LabelUnknown)
}

func (p *Player) nextFallback(f *sourceFallback) {
	if p.recordingAllowed(f.original.Track.ID) && p.svc.Settings().AutoSourceFallback && len(f.tried) < 2 {
		for len(f.candidates) > 0 {
			t := f.candidates[0]
			f.candidates = f.candidates[1:]
			if f.offline && t.RecordingSource() != media.SourceFile {
				continue
			}
			if slices.Contains(f.tried, t.RecordingSource()) || !p.fallbackAllowed(f, t) {
				continue
			}
			f.tried = append(f.tried, t.RecordingSource())
			p.prepareFallback(f, t)
			return
		}
		if !f.online && !f.offline {
			f.online = true
			p.findFallback(f)
			return
		}
	}
	p.cancelFallback()
	f.exhausted()
}

func (p *Player) prepareFallback(f *sourceFallback, t media.Track) {
	ctx, cancel := context.WithTimeout(p.ctx, 6*time.Second)
	f.cancel = cancel
	await(p, func(context.Context) (Source, error) {
		defer cancel()
		src, err := p.svc.Prepare(ctx, t)
		if err == nil {
			err = ctx.Err()
		}
		return src, err
	}, func(src Source, err error) {
		if p.fallback != f {
			return
		}
		if err != nil || src.Live || src.Mode != ModeStream || src.URL == "" || !p.svc.Settings().AutoSourceFallback || !p.fallbackAllowed(f, t) {
			p.nextFallback(f)
			return
		}
		entry := f.original
		entry.Track = t
		p.replaceStream(entry, src, f.at, true)
		token := p.loadToken
		timer := p.after(12*time.Second, func() {
			if p.loadToken == token && p.fallback == f && f.opening && !p.s.Waiting {
				p.failedFallbackStream()
			}
		})
		f.cancel = func() { timer.Stop() }
		f.opening = true
		p.fallback = f
	})
}

func (p *Player) failedFallbackStream() bool {
	f := p.fallback
	if f == nil {
		return false
	}
	if f.opening {
		f.cancel()
		f.opening = false
		p.loaded = false
		p.unsounded = false
		p.s.Playing = false
		p.clearParts()
		p.stream.Unload()
		p.replaceCurrent(f.original)
		p.s.Source = nil
		p.s.Position, p.s.Duration = f.at, ms(f.original.Track.DurationMs)
		p.report()
		p.nextFallback(f)
	}
	return true
}
