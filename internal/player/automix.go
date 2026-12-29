package player

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/lyrics"
)

// MixHost supplies the same audio and lyric sources as normal playback.
// Remote receivers don't implement this interface.
type MixHost interface {
	MixEngine() *audio.Engine
	MixCacheDir() string
	MixRangesAllowed() bool
	MixLyrics(context.Context, media.Track) (lyrics.Lyrics, error)
}

type mixJob struct {
	current, next string
	preload       *readyPreload
	stop          context.CancelFunc
	cancelCue     func() bool
	at            time.Duration
	options       mixOptions
}

type mixOptions struct {
	fade  time.Duration
	bars  int
	keys  bool
	speed float64
}

func fadeLength(s settings.Settings) time.Duration {
	if s.Automix && s.Crossfade == 0 {
		return 6 * time.Second
	}
	return time.Duration(s.Crossfade) * time.Second
}

func mixSettings(s settings.Settings) mixOptions {
	o := mixOptions{fade: fadeLength(s), speed: s.SongSpeed}
	if s.Automix {
		o.bars, o.keys = s.MixBars, s.MatchKeys
	}
	return o
}

func (p *Player) cancelMix() {
	if j := p.mix; j != nil {
		j.stop()
		if j.cancelCue != nil {
			j.cancelCue()
		}
		p.mix = nil
		if p.s.Mix.At != 0 {
			p.s.Mix = audio.MixPlan{}
			p.emit(StateChange)
		}
	}
}

func (p *Player) checkMix() {
	j := p.mix
	if j == nil {
		return
	}
	next, ok := p.s.UpNext()
	if !ok || p.preloadReady != j.preload || next.UID != j.preload.item.UID || next.Skip != "" ||
		p.s.Source == nil || p.s.Source.LoadedURL != j.current || !p.loaded || p.s.Remote || p.s.Live || len(p.s.Parts) != 0 ||
		p.retry.n != 0 || !p.mayStart(next) || j.options != mixSettings(p.svc.Settings()) || !p.validPreload(next) {
		p.cancelMix()
	}
}

func (p *Player) prepareMix(next Item, set settings.Settings, fade time.Duration) {
	if j := p.mix; j != nil {
		// A decoder failure or late network response mustn't suppress the
		// normal end-of-track path. The render thread wins a simultaneous start.
		if j.cancelCue != nil && p.s.Position > j.at+time.Second && !j.cancelCue() {
			p.cancelMix()
		}
		return
	}
	host, ok := p.stream.(MixHost)
	if !ok || !p.validPreload(next) || next.Skip != "" || p.s.Duration < 45*time.Second ||
		p.heard(p.s.Duration-p.s.Position) <= fade || next.Track.DurationMs > 0 && next.Track.DurationMs < 45000 {
		return
	}
	engine := host.MixEngine()
	if engine == nil || engine.Mixing() {
		return
	}
	current := *p.s.Source
	ready := p.preloadReady
	ctx, stop := context.WithCancel(p.ctx)
	job := &mixJob{current: current.LoadedURL, next: ready.src.audio(p.surround), preload: ready, options: mixSettings(set), stop: stop}
	p.mix = job
	await(p, func(context.Context) (audio.MixPlan, error) {
		return p.mixes.plan(ctx, engine, host, job, current.Track, ready.src.Track)
	}, func(plan audio.MixPlan, err error) {
		stop()
		if p.mix != job || err != nil || p.crossfading || plan.At <= p.s.Position || p.heard(plan.At) < fade {
			return
		}
		p.checkMix()
		if p.mix != job {
			return
		}
		job.cancelCue = engine.ScheduleMix(job.current, job.next, plan, func() {
			p.do(func() {
				if p.mix != job {
					return
				}
				index := p.indexOf(next.UID)
				if index < 0 {
					return
				}
				p.crossfading = true
				p.enterFade(next, ready.src, index, plan.Duration, plan.Start, job.next)
				p.after(fadeCheck, p.fadeEnded)
			})
		})
		job.at = plan.At
		if job.cancelCue != nil && set.Automix {
			p.s.Mix = plan
			p.emit(StateChange)
		}
	})
}

// Cache the two edges independently, keyed by the actual recording and
// file revision. The cache never stores lyrics, URLs or plugin handles.
type mixCache struct {
	once sync.Once
	file *store.File[map[string]mixEntry]
}

type mixEntry struct {
	Points audio.MixPoints
	Saved  int64
}

func (c *mixCache) measure(ctx context.Context, e *audio.Engine, host MixHost, url string, t media.Track, tail bool) (audio.MixPoints, error) {
	src, closeSource, version, err := e.MixSource(ctx, url, tail, host.MixRangesAllowed())
	if err != nil {
		return audio.MixPoints{}, err
	}
	defer closeSource()
	c.once.Do(func() {
		if dir := host.MixCacheDir(); dir != "" {
			c.file, _ = store.Open(filepath.Join(dir, "mixpoints.json"), map[string]mixEntry{})
		}
	})
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%t/%d", t.ID, version, tail, t.DurationMs))))
	if c.file != nil {
		if entry, ok := c.file.Get()[key]; ok && entry.Points.Valid() {
			return entry.Points, nil
		}
	}
	points, err := audio.MeasureMix(ctx, src, tail)
	if err == nil && c.file != nil && ctx.Err() == nil {
		_ = c.file.Update(func(entries *map[string]mixEntry) error {
			if *entries == nil {
				*entries = make(map[string]mixEntry)
			}
			if len(*entries) >= 5000 {
				oldest := key
				for id, item := range *entries {
					if old, ok := (*entries)[oldest]; !ok || item.Saved < old.Saved {
						oldest = id
					}
				}
				delete(*entries, oldest)
			}
			(*entries)[key] = mixEntry{points, time.Now().Unix()}
			return nil
		})
	}
	return points, err
}

func (c *mixCache) plan(ctx context.Context, e *audio.Engine, h MixHost, j *mixJob, a, b media.Track) (audio.MixPlan, error) {
	var out, in audio.MixPoints
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return audio.MixPlan{}, ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		work, cancel := context.WithTimeout(ctx, 12*time.Second)
		if out.Length == 0 {
			out, err = c.measure(work, e, h, j.current, a, true)
		}
		if out.Length != 0 && in.Length == 0 {
			in, err = c.measure(work, e, h, j.next, b, false)
		}
		cancel()
		if err == nil || !errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
	}
	if err != nil {
		return audio.MixPlan{}, err
	}
	var av, bv audio.Vocals
	o := j.options
	if o.bars != 0 && min(out.Confidence, in.Confidence) >= 0.2 {
		lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		av = vocals(lookup, h, a)
		bv = vocals(lookup, h, b)
	}
	return audio.PlanMix(out, in, av, bv, o.speed, o.fade, o.bars, o.keys), ctx.Err()
}

func vocals(ctx context.Context, h MixHost, t media.Track) audio.Vocals {
	l, err := h.MixLyrics(ctx, t)
	if err != nil || !l.Synced && !l.Instrumental {
		return audio.Vocals{}
	}
	v := audio.Vocals{Known: l.Instrumental}
	for i, line := range l.Lines {
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		start, end := line.TimeMs, line.TimeMs+4500
		if i+1 < len(l.Lines) {
			end = min(end, l.Lines[i+1].TimeMs)
		}
		if n := len(line.Words); n > 0 {
			start, end = line.Words[0].StartMs, line.Words[n-1].EndMs
		}
		if end > start {
			v.Lines = append(v.Lines, [2]time.Duration{ms(start), ms(end)})
		}
	}
	v.Known = v.Known || len(v.Lines) > 0
	return v
}
