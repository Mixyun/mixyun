package player

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

type fallbackServices struct {
	*fakeServices
	local, online []media.Track
	requests      atomic.Int32
	started       chan struct{}
}

func (s *fallbackServices) FallbackTracks(ctx context.Context, _ media.Track, local bool) []media.Track {
	s.requests.Add(1)
	if s.started != nil {
		close(s.started)
		<-ctx.Done()
	}
	if local {
		return s.local
	}
	return s.online
}

func fallbackHarness(t *testing.T, svc *fallbackServices, enabled bool) *harness {
	return newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		svc.fakeServices = f
		f.settings.AutoSourceFallback = enabled
		f.prepare = func(tr media.Track) (Source, error) {
			if tr.ID == "yt:song" {
				return Source{}, errors.New("unavailable")
			}
			return streamOf(tr), nil
		}
		return svc
	})
}

func TestSourceFallbackLocalFirst(t *testing.T) {
	orig, alt := sourcePair()
	local := orig
	local.Source, local.ID = media.SourceFile, "file:local"
	svc := &fallbackServices{local: []media.Track{alt, local}}
	h := fallbackHarness(t, svc, true)
	h.p.PlayTracks([]media.Track{orig, track("next")}, 0)
	h.wait("local playing", func(p *Player) bool { return current(p.s) == local.ID && p.s.Playing && len(h.notices()) > 0 })
	st := h.p.State()
	if st.Index != 0 || len(st.Queue) != 2 || st.Queue[1].Track.ID != "yt:next" || svc.requests.Load() != 1 || h.notices()[0].FallbackSource != media.SourceFile {
		t.Fatalf("unexpected fallback: %+v, %v", st, h.notices())
	}
}

func TestSourceFallbackDefaultOff(t *testing.T) {
	orig, alt := sourcePair()
	svc := &fallbackServices{online: []media.Track{alt}}
	h := fallbackHarness(t, svc, settings.Default().AutoSourceFallback)
	h.p.PlayTracks([]media.Track{orig}, 0)
	h.wait("original failure", func(p *Player) bool { return p.s.Error == "unavailable" })
	if svc.requests.Load() != 0 {
		t.Fatal("unexpected fallback search")
	}
}

func TestSourceFallbackBudgetAndFilters(t *testing.T) {
	orig, alt := sourcePair()
	live := orig
	live.ID, live.Title, live.Source = "file:live", orig.Title+" (Live)", media.SourceFile
	disabled := orig
	disabled.ID, disabled.Source = "nas:off", media.SourceNAS
	dup := alt
	dup.ID = "jf:other"
	third := orig
	third.ID, third.Source = "sp:third", media.SourceSpotify
	fourth := orig
	fourth.ID, fourth.Source = "zz:fourth", "zz"
	svc := &fallbackServices{local: []media.Track{live, disabled}, online: []media.Track{orig, alt, dup, third, fourth}}
	h := fallbackHarness(t, svc, true)
	svc.with(func(f *fakeServices) {
		f.settings.SourcesOff = []string{settings.SourceNAS}
		f.prepare = func(tr media.Track) (Source, error) { return Source{}, errors.New("unavailable") }
	})
	h.p.PlayTracks([]media.Track{orig, track("next")}, 0)
	h.wait("all failed", func(p *Player) bool { return p.s.Error != "" })
	svc.with(func(f *fakeServices) {
		if !slices.Equal(f.prepared, []string{orig.ID, dup.ID, third.ID}) {
			t.Errorf("prepared: %v", f.prepared)
		}
	})
	if st := h.p.State(); st.Index != 0 || st.Queue[0].Track.ID != orig.ID || st.Loading || len(h.p.Failures()) != 1 {
		t.Fatalf("failure state: %+v", st)
	}
}

func TestSourceFallbackSkipCancels(t *testing.T) {
	orig, alt := sourcePair()
	svc := &fallbackServices{local: []media.Track{alt}, started: make(chan struct{})}
	h := fallbackHarness(t, svc, true)
	h.p.PlayTracks([]media.Track{orig, track("next")}, 0)
	select {
	case <-svc.started:
	case <-time.After(2 * time.Second):
		t.Fatal("search did not start")
	}
	h.p.Next()
	h.wait("next", playing("next"))
	if len(h.notices()) > 0 {
		t.Fatal(h.notices())
	}
}

func TestSourceFallbackDecodeThenResume(t *testing.T) {
	orig, alt := sourcePair()
	local := orig
	local.Source, local.ID = media.SourceFile, "file:broken"
	svc := &fallbackServices{local: []media.Track{local}, online: []media.Track{alt}}
	h := fallbackHarness(t, svc, true)
	h.stream.silence("broken")
	svc.with(func(f *fakeServices) {
		f.prepare = func(tr media.Track) (Source, error) {
			src := streamOf(tr)
			if tr.ID == local.ID {
				src.URL = "url:yt:broken"
			}
			return src, nil
		}
	})
	h.p.PlayTracks([]media.Track{orig, track("next")}, 0)
	h.wait("original", playing("song"))
	cur, _ := h.p.State().Current()
	h.p.Time(25*time.Second, 200*time.Second)
	h.on(func(p *Player) { p.retry.n = len(retryWaits) })
	h.p.Error("stream broke")
	h.wait("local opening", func(p *Player) bool { return current(p.s) == local.ID && p.s.Loading })
	h.p.Error("decode failed")
	h.wait("alternate playing", func(p *Player) bool { return current(p.s) == alt.ID && p.s.Playing && !p.s.Loading })
	st := h.p.State()
	if st.Position < 25*time.Second || st.Queue[0].UID != cur.UID || st.Index != 0 || len(st.Queue) != 2 {
		t.Fatalf("unexpected resume: %+v", st)
	}
	h.on(func(p *Player) { p.retry.n = len(retryWaits) })
	h.p.Error("another failure")
	h.wait("budget exhausted", func(p *Player) bool { return p.s.Error != "" })
	if svc.requests.Load() != 2 {
		t.Fatalf("restarted search %d", svc.requests.Load())
	}
}

type offlineFallbackServices struct {
	*fallbackServices
	*fakeNet
}

func TestSourceFallbackStall(t *testing.T) {
	old := stallCheck
	stallCheck = 15 * time.Millisecond
	t.Cleanup(func() { stallCheck = old })
	orig, _ := sourcePair()
	local := orig
	local.Source, local.ID = media.SourceFile, "file:copy"
	svc := &offlineFallbackServices{&fallbackServices{local: []media.Track{local}}, newNet(true)}
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		svc.fakeServices = f
		f.settings.AutoSourceFallback = true
		return svc
	})
	h.p.PlayTracks([]media.Track{orig, track("next")}, 0)
	h.wait("original", playing("song"))
	uid := h.p.State().Queue[0].UID
	h.p.Time(42*time.Second, 200*time.Second)
	svc.fakeNet.set(false)
	h.p.Buffering(true)
	h.wait("local recovery", func(p *Player) bool { return current(p.s) == local.ID && p.s.Playing && !p.s.Loading })
	if st := h.p.State(); st.Position < 42*time.Second || st.Queue[0].UID != uid || st.Index != 0 || svc.requests.Load() != 1 {
		t.Fatalf("lost position or queue: %+v", st)
	}
}

func TestSourceFallbackOffline(t *testing.T) {
	for _, name := range []string{"resume local", "wait for network"} {
		t.Run(name, func(t *testing.T) {
			orig, alt := sourcePair()
			svc := &offlineFallbackServices{&fallbackServices{online: []media.Track{alt}}, newNet(false)}
			if name == "resume local" {
				local := orig
				local.Source, local.ID = media.SourceFile, "file:copy"
				svc.local = []media.Track{local}
			}
			h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
				svc.fakeServices = f
				f.settings.AutoSourceFallback = true
				f.prepare = func(tr media.Track) (Source, error) {
					if tr.ID == orig.ID {
						return Source{}, ErrOffline
					}
					return streamOf(tr), nil
				}
				return svc
			})
			h.p.PlayTracks([]media.Track{orig, track("next")}, 0)
			if name == "resume local" {
				h.wait("local copy", func(p *Player) bool { return current(p.s) == "file:copy" && p.s.Playing })
			} else {
				h.wait("waiting", func(p *Player) bool { return p.s.Waiting && p.s.Index == 0 && p.s.WillPlay })
			}
			if svc.requests.Load() != 1 {
				t.Fatal("queried online provider while offline")
			}
		})
	}
}

func TestSourceFallbackDisableDuringSearch(t *testing.T) {
	original, alternate := sourcePair()
	svc := &fallbackServices{local: []media.Track{alternate}, started: make(chan struct{})}
	h := fallbackHarness(t, svc, true)
	h.p.PlayTracks([]media.Track{original}, 0)
	select {
	case <-svc.started:
	case <-time.After(2 * time.Second):
		t.Fatal("search did not start")
	}
	svc.with(func(f *fakeServices) { f.settings.AutoSourceFallback = false })
	h.p.SettingsChanged(svc.Settings())
	h.wait("original failure", func(p *Player) bool { return p.s.Error == "unavailable" && p.fallback == nil })
	if got := h.p.State().Queue[0].Track.ID; got != original.ID {
		t.Fatalf("stale selection %q", got)
	}
}

type correctedFallback struct {
	*fallbackServices
	excluded, preferred string
}

func (s *correctedFallback) RecordingAllowed(id string) bool   { return id != s.excluded }
func (s *correctedFallback) RecordingPreferred(id string) bool { return id == s.preferred }

func TestSourceFallbackHonorsCorrection(t *testing.T) {
	orig, alt := sourcePair()
	rejected := alt
	rejected.ID = "jf:bad"
	preferred := alt
	preferred.ID = "jf:preferred"
	svc := &correctedFallback{fallbackServices: &fallbackServices{online: []media.Track{alt, rejected, preferred}}, excluded: rejected.ID, preferred: preferred.ID}
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		svc.fakeServices = f
		f.settings.AutoSourceFallback = true
		f.prepare = func(tr media.Track) (Source, error) {
			if tr.ID == orig.ID {
				return Source{}, errors.New("unavailable")
			}
			return streamOf(tr), nil
		}
		return svc
	})
	h.p.PlayTracks([]media.Track{orig}, 0)
	h.wait("preferred recording", func(p *Player) bool { return p.s.Playing && current(p.s) == preferred.ID })
	h.p.PlayTracks([]media.Track{rejected}, 0)
	h.wait("separate recording", func(p *Player) bool { return p.s.Playing && current(p.s) == rejected.ID && !p.s.Loading })
	h.on(func(p *Player) { p.retry.n = len(retryWaits) })
	h.p.Error("stopped")
	h.wait("separate recording does not switch back", func(p *Player) bool { return p.s.Error != "" && current(p.s) == rejected.ID })
	if svc.requests.Load() != 2 {
		t.Fatal("separate recording triggered automatic search")
	}
}
