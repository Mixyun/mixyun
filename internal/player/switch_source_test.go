package player

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func sourcePair() (media.Track, media.Track) {
	original := track("song", "Artist")
	alternate := original
	alternate.ID, alternate.Source = "jf:song", media.SourceJellyfin
	return original, alternate
}

func TestSwitchSourcePreservesPausedShuffle(t *testing.T) {
	h := newHarness(t, Saved{})
	orig, alt := sourcePair()
	h.p.PlayTracks([]media.Track{orig, orig, track("next")}, 0)
	h.wait("original", playing("song"))
	h.p.SetShuffle(true)
	h.p.Pause()
	h.p.Seek(42 * time.Second)
	h.wait("paused", func(p *Player) bool { return p.s.Shuffle && !p.s.Playing && p.s.Position == 42*time.Second })
	before := h.p.State()
	cur, _ := before.Current()
	h.p.SwitchSource(cur.UID, orig.ID, alt, "failed")
	h.wait("switch", func(p *Player) bool { return current(p.s) == alt.ID })
	h.p.SetShuffle(false)
	h.wait("unshuffle", func(p *Player) bool { return !p.s.Shuffle })
	st := h.p.State()
	if st.Playing || st.Loading || st.Position != 42*time.Second || st.Index != 0 || len(st.Queue) != 3 || st.Queue[0].UID != cur.UID || st.Queue[0].Track.ID != alt.ID || st.Queue[1].Track.ID != orig.ID || before.Queue[before.Index].Track.ID != orig.ID {
		t.Fatalf("unexpected state after switch: %+v", st)
	}
	if got := h.stream.lastLoad(); got != "load url:jf:song 42s false" {
		t.Fatalf("load: %s", got)
	}
}

func TestSwitchSourceRefusalAndDecodeFailure(t *testing.T) {
	orig, alt := sourcePair()
	for _, mode := range []string{"refused", "decode"} {
		t.Run(mode, func(t *testing.T) {
			h := newHarness(t, Saved{}, func(f *fakeServices) {
				f.prepare = func(tr media.Track) (Source, error) {
					if tr.ID == alt.ID {
						if mode == "refused" {
							return Source{}, errors.New("denied")
						}
						src := streamOf(tr)
						src.URL = "url:yt:silent"
						return src, nil
					}
					return streamOf(tr), nil
				}
			})
			h.stream.silence("silent")
			h.p.PlayTracks([]media.Track{orig, track("next")}, 0)
			h.wait("playing", playing("song"))
			cur, _ := h.p.State().Current()
			h.p.Seek(11 * time.Second)
			h.p.SwitchSource(cur.UID, orig.ID, alt, "failed")
			if mode == "decode" {
				h.wait("opening replacement", func(p *Player) bool { return current(p.s) == alt.ID && p.s.Loading })
				h.p.Error("decode failed")
			}
			h.wait("original retained", func(p *Player) bool { return len(h.notices()) == 1 && playing("song")(p) })
			st := h.p.State()
			if st.Queue[0].UID != cur.UID || st.Position < 11*time.Second || st.Index != 0 || st.Error != "" {
				t.Fatalf("state: %+v", st)
			}
		})
	}
}

type waitingSource struct {
	*fakeServices
	started  chan struct{}
	canceled chan struct{}
}

func (s *waitingSource) Prepare(ctx context.Context, tr media.Track) (Source, error) {
	if tr.ID != "jf:song" {
		return s.fakeServices.Prepare(ctx, tr)
	}
	close(s.started)
	<-ctx.Done()
	close(s.canceled)
	return streamOf(tr), nil
}

func TestSwitchSourceSuperseded(t *testing.T) {
	for _, action := range []string{"skip", "switch again"} {
		t.Run(action, func(t *testing.T) {
			orig, alt := sourcePair()
			slow := &waitingSource{started: make(chan struct{}), canceled: make(chan struct{})}
			h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services { slow.fakeServices = f; return slow })
			h.p.PlayTracks([]media.Track{orig, track("next")}, 0)
			h.wait("playing", playing("song"))
			cur, _ := h.p.State().Current()
			h.p.SwitchSource(cur.UID, orig.ID, alt, "failed")
			select {
			case <-slow.started:
			case <-time.After(time.Second):
				t.Fatal("preparation never started")
			}
			want := "next"
			if action == "skip" {
				h.p.Next()
			} else {
				alt.ID = "jf:second"
				want = alt.ID
				h.p.SwitchSource(cur.UID, orig.ID, alt, "failed")
			}
			select {
			case <-slow.canceled:
			case <-time.After(time.Second):
				t.Fatal("stale preparation still running")
			}
			h.wait("latest choice", func(p *Player) bool { return current(p.s) == want && p.s.Playing && !p.s.Loading })
			if len(h.notices()) != 0 {
				t.Fatal(h.notices())
			}
		})
	}
}
