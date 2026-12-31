package player

import (
	"context"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/media"
)

func focusHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.AutoPause = true })
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	return h
}

func interrupted(p *Player) bool { return p.s.Interrupted && !p.s.Playing && p.paused }

func TestAudioFocus(t *testing.T) {
	h := focusHarness(t)
	type observer struct {
		ctx    context.Context
		report func(bool, bool)
	}
	observers := make(chan observer, 2)
	h.p.WatchAudio(func(ctx context.Context, report func(bool, bool)) {
		observers <- observer{ctx, report}
		<-ctx.Done()
	})
	var obs observer
	select {
	case obs = <-observers:
	case <-time.After(3 * time.Second):
		t.Fatal("monitor did not start")
	}
	h.p.Time(12*time.Second, 200*time.Second)
	obs.report(true, true)
	h.wait("automatic pause", interrupted)
	obs.report(true, true)
	obs.report(false, true)
	obs.report(true, true)
	h.on(func(p *Player) {
		if p.focus.quiet != nil || !interrupted(p) {
			t.Error("short gap resumed music")
		}
	})
	obs.report(false, true)
	obs.report(false, false)
	h.on(func(p *Player) {
		if p.focus.quiet != nil || !interrupted(p) {
			t.Error("unavailable monitor counted as idle")
		}
	})
	obs.report(false, true)
	h.wait("resume after last stream", playing("a"))
	if h.stream.count("pause") != 1 || h.stream.count("load") != 1 || h.p.State().Position != 12*time.Second {
		t.Fatalf("lost place or duplicate pause: %v", h.stream.copy())
	}
	obs.report(true, true)
	h.wait("second interruption", interrupted)
	h.p.Toggle()
	h.wait("explicit play", playing("a"))
	obs.report(true, true)
	h.on(func(p *Player) {
		if !playing("a")(p) || p.paused {
			t.Error("manual play not respected")
		}
	})
	h.p.Pause()
	h.wait("manual pause", func(p *Player) bool { return !p.s.Playing && !p.s.Interrupted })
	select {
	case <-obs.ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("watch still running")
	}
	h.p.Play()
	h.wait("manual play", playing("a"))
	obs.report(true, true)
	h.on(func(p *Player) {
		if p.paused {
			t.Error("old monitor paused new playback")
		}
	})
}

func TestInterruptionHonorsUser(t *testing.T) {
	for _, action := range []string{"already paused", "pause again", "sleep", "disable", "replacement", "system veto"} {
		t.Run(action, func(t *testing.T) {
			h := focusHarness(t)
			if action == "already paused" {
				h.p.Pause()
			}
			h.p.Interrupt()
			h.p.Interrupt()
			h.wait("paused", func(p *Player) bool { return !p.s.Playing && p.paused })
			switch action {
			case "pause again":
				h.p.Pause()
			case "sleep":
				h.p.Sleeping()
			case "disable":
				s := h.svc.Settings()
				s.AutoPause = false
				h.p.SettingsChanged(s)
			case "replacement":
				h.p.TakeOver(tracks("a"), 0, 0, false, false, RepeatOff)
				h.wait("replacement", func(p *Player) bool { return p.loaded && len(p.s.Queue) == 1 })
			case "system veto":
				h.p.EndInterruption(false)
			}
			h.p.EndInterruption(true)
			h.on(func(p *Player) {
				if p.s.Interrupted || !p.paused || p.s.Playing || h.stream.count("play") != 1 {
					t.Errorf("unwanted resume: %q", h.stream.copy())
				}
			})
		})
	}
}

func TestAutoPauseOffByDefault(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.p.WatchAudio(func(context.Context, func(bool, bool)) { t.Error("watch started with auto-pause off") })
	h.on(func(p *Player) {
		if p.focus.stop != nil {
			t.Error("watch still active")
		}
	})
	// A phone still has to honor system focus loss, but a subsequent
	// focus gain must not start playback with auto-pause turned off.
	h.p.Interrupt()
	h.wait("system pause", func(p *Player) bool { return !p.s.Playing && p.paused })
	h.p.EndInterruption(true)
	h.on(func(p *Player) {
		if p.s.Playing || p.s.Interrupted || !p.paused {
			t.Error("unexpected resume")
		}
	})
}

func TestAutoPauseDisabledDuringPlayback(t *testing.T) {
	h := focusHarness(t)
	ob := nextObserver(t, watchFocus(t, h.p))
	s := h.svc.Settings()
	s.AutoPause = false
	h.p.SettingsChanged(s)
	select {
	case <-ob.ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("watch still running after disabling auto-pause")
	}
	ob.report(true, true)
	h.on(func(p *Player) {
		if p.focus.stop != nil || p.paused || !playing("a")(p) {
			t.Error("old monitor interrupted playback after disabling auto-pause")
		}
	})
}

func TestPhoneInterruptionAfterEngineStopped(t *testing.T) {
	h := focusHarness(t)
	h.stream.Pause() // iOS output can stop before the main thread's notification
	h.p.Interrupt()
	h.wait("phone interrupt", interrupted)
	h.p.EndInterruption(true)
	h.p.EndInterruption(true)
	h.wait("phone resume", playing("a"))
	if h.stream.count("play") != 2 {
		t.Errorf("unexpected resume count: %q", h.stream.copy())
	}
}

func TestAudioFocusSpotify(t *testing.T) {
	for _, local := range []bool{true, false} {
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.settings.AutoPause = true
			f.prepare = onDevice
			if local {
				f.prepare = here
			}
		})
		own := &fakeDevice{}
		h.p.SpotifyHere(own)
		h.p.PlayTracks([]media.Track{spotifyTrack("1")}, 0)
		h.wait("spotify playing", func(p *Player) bool { return p.connect.active() && p.s.Playing })
		h.p.Interrupt()
		if local {
			h.wait("web view paused", interrupted)
			h.p.EndInterruption(true)
			h.wait("web view playing", func(p *Player) bool { return p.s.Playing && own.has("resume") })
		} else {
			h.on(func(p *Player) {
				if p.s.Interrupted || !p.s.Playing || h.device.has("pause") {
					t.Error("Spotify Connect interrupted")
				}
			})
		}
	}
}

func TestInterruptionLeavesCastAlone(t *testing.T) {
	h := focusHarness(t)
	remote := newCastStream(h)
	h.p.SetOutput(Output{Stream: remote})
	h.wait("cast playing", func(p *Player) bool { return p.s.Remote && playing("a")(p) })
	h.p.Interrupt()
	h.p.EndInterruption(true)
	h.on(func(p *Player) {
		if p.s.Interrupted || remote.count("pause") != 0 {
			t.Error("local focus affected cast")
		}
	})
}
