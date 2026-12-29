package player

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

type qualityOutput struct {
	*fakeStream
	staged  chan context.Context
	release chan error
}

func (s *qualityOutput) StageQuality(ctx context.Context, src Source, q settings.Quality) audio.Replacement {
	s.record("stage %s %s", src.URL, q)
	s.staged <- ctx
	return func() (bool, error) {
		select {
		case err := <-s.release:
			if err != nil {
				return false, err
			}
			s.record("switch %s %s", src.URL, q)
			return true, nil
		default:
			return false, nil
		}
	}
}

func (h *harness) stageQuality() *qualityOutput {
	out := &qualityOutput{h.stream, make(chan context.Context, 4), make(chan error, 4)}
	h.on(func(p *Player) { p.stream = out })
	return out
}

func (h *harness) quality(q settings.Quality) {
	h.svc.with(func(f *fakeServices) { f.settings.Quality = q })
	h.p.SettingsChanged(h.svc.Settings())
}

func TestQualitySwitchSuperseded(t *testing.T) {
	h := newHarness(t, Saved{})
	out := h.stageQuality()
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("playing", playing("a"))
	h.quality(settings.QualitySaver)
	h.wait("saver staged", func(*Player) bool { return len(out.staged) > 0 })
	first := <-out.staged
	h.quality(settings.QualityBest)
	h.wait("best staged", func(*Player) bool { return len(out.staged) > 0 })
	second := <-out.staged
	h.p.Next()
	h.wait("next", playing("b"))
	if first.Err() == nil || second.Err() == nil || out.count("switch ") != 0 {
		t.Fatal(out.copy())
	}
}

func TestQualitySwitchFailureAndPreload(t *testing.T) {
	h := newHarness(t, Saved{})
	out := h.stageQuality()
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("playing", playing("a"))
	h.p.Time(12*time.Second, 200*time.Second)
	h.wait("preloaded", func(p *Player) bool { return p.preloadReady != nil })
	before := h.p.State()
	h.quality(settings.QualitySaver)
	h.wait("staged", func(p *Player) bool { return len(out.staged) > 0 && p.preloadReady == nil })
	h.p.Time(13*time.Second, 200*time.Second)
	h.wait("new preload", func(p *Player) bool { return p.preloadReady != nil && p.preloadReady.quality == settings.QualitySaver })
	out.release <- errors.New("decoder unavailable")
	h.wait("failed", func(p *Player) bool { return p.qualityCancel == nil })
	h.quality(settings.QualitySaver)
	h.on(func(p *Player) {
		if p.s.Source != before.Source || !playing("a")(p) || p.s.Position != 13*time.Second || p.s.Error != "" || p.retry.n != 0 || p.preloadReady == nil || out.count("load ") != 1 || out.count("stage ") != 1 {
			t.Error(out.copy())
		}
	})
}

func TestQualitySwitchRespectsSurround(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = func(tr media.Track) (Source, error) { return surroundOf(tr), nil } })
	out := h.stageQuality()
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("playing", playing("a"))
	h.quality(settings.QualitySaver)
	h.wait("staged", func(p *Player) bool { return len(out.staged) > 0 })
	ctx := <-out.staged
	h.setSurround(true)
	h.wait("surround", func(p *Player) bool { return p.inSurround && ctx.Err() != nil })
	h.quality(settings.QualityBest)
	h.on(func(p *Player) {
		if !p.inSurround || p.qualityCancel != nil || out.count("stage ") != 1 {
			t.Error(out.copy())
		}
	})
}

func TestQualitySwitchAfterCrossfade(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.Crossfade = 1 })
	out := h.stageQuality()
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("first", playing("a"))
	out.holdFade(true)
	h.p.Time(199*time.Second, 200*time.Second)
	h.wait("crossfading", func(*Player) bool { return out.has("crossfade url:yt:b 1s") })
	h.quality(settings.QualitySaver)
	h.on(func(p *Player) {
		if !p.qualityPending || p.qualityCancel != nil {
			t.Error("interrupted the fade")
		}
	})
	out.holdFade(false)
	out.release <- nil
	h.wait("switched after fade", func(*Player) bool { return out.count("switch url:yt:b ") == 1 })
	if out.count("load ") != 1 || out.count("stage ") != 1 {
		t.Fatal(out.copy())
	}
}

func TestQualitySwitchPluginResolutionFailure(t *testing.T) {
	remove, err := media.RegisterPluginSource("quality", "demo", "Demo", media.PluginSourceCapabilities{SelectQuality: true})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.streamErr = errors.New("no other quality") })
	out := h.stageQuality()
	tr := media.Track{ID: media.PluginSourceID("quality", "demo", "a"), Source: media.PluginSource("quality", "demo"), Title: "Song"}
	h.p.PlayTracks([]media.Track{tr}, 0)
	h.wait("plugin playing", func(p *Player) bool { return p.s.Playing && p.loaded })
	src := h.p.State().Source
	h.quality(settings.QualitySaver)
	h.wait("plugin failed", func(p *Player) bool { return p.quality == settings.QualitySaver && p.qualityCancel == nil })
	h.svc.with(func(f *fakeServices) {
		if f.streamed != 1 {
			t.Errorf("requested %d times", f.streamed)
		}
	})
	if s := h.p.State(); !s.Playing || s.Source != src || s.Error != "" || out.count("stage ") != 0 || out.count("load ") != 1 {
		t.Fatal(out.copy())
	}
}
