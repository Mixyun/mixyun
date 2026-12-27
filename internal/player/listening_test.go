package player

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recommend"
)

func TestLearningIntervals(t *testing.T) {
	for _, end := range []string{"next", "natural", "remote", "failure", "clear", "disable", "default"} {
		t.Run(end, func(t *testing.T) {
			harness := newHarness(t, Saved{})
			player := harness.p
			now := time.Unix(100, 0)
			harness.on(func(current *Player) { current.listening.clock = func() time.Time { return now } })
			if end != "default" {
				player.SetLearning(true)
			}
			queue := tracks("one", "two")
			queue[0].ID, queue[0].Source = media.PluginSourceID("test", "song", "1"), media.PluginSource("test", "song")
			player.PlayTracks(queue, 0)
			harness.wait("local playback", func(current *Player) bool { return current.s.Playing && !current.s.Loading })
			tick := func(position int) {
				harness.on(func(current *Player) { now = now.Add(time.Second) })
				player.Time(time.Duration(position)*time.Second, 200*time.Second)
			}
			tick(1)
			tick(2)
			player.Seek(100 * time.Second)
			tick(101)
			tick(102)
			player.Buffering(true)
			tick(103)
			player.Buffering(false)
			tick(104)
			tick(105)
			player.Pause()
			harness.wait("paused", func(current *Player) bool { return !current.s.Playing })
			tick(106)
			player.Play()
			harness.wait("resumed", func(current *Player) bool { return current.s.Playing })
			tick(107)
			tick(108)
			tick(199)
			switch end {
			case "natural":
				player.Ended()
			case "remote":
				player.RemoteNext()
			case "failure":
				harness.on(func(current *Player) { current.fail("decode failure") })
			case "disable":
				player.SetLearning(false)
				player.Next()
			case "clear":
				player.ClearLearning()
				player.Next()
			default:
				player.Next()
			}
			var events []recommend.Event
			harness.on(func(current *Player) { events = slices.Clone(current.listening.events) })
			if end == "next" || end == "natural" {
				if len(events) != 1 || events[0].TrackID != media.PluginSourceID("test", "song", "1") || events[0].SkippedByUser() != (end == "next") || events[0].Covered != 5*time.Second-time.Millisecond {
					t.Fatalf("unexpected listening events: %+v", events)
				}
				deadline := time.Now().Add(2 * time.Second)
				for {
					var recorded []recommend.Event
					harness.svc.with(func(f *fakeServices) { recorded = slices.Clone(f.listening) })
					if len(recorded) == 1 {
						if recorded[0].TrackID != media.PluginSourceID("test", "song", "1") || recorded[0].SkippedByUser() != (end == "next") {
							t.Fatalf("unexpected recorded event: %+v", recorded)
						}
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("ListeningRecorder did not receive event for %s", end)
					}
					time.Sleep(time.Millisecond)
				}
				player.ClearLearning()
				harness.wait("cleared", func(current *Player) bool { return current.s.LearnedPlays == 0 && len(current.listening.events) == 0 })
			} else if len(events) > 0 {
				t.Fatalf("unexpected feedback: %+v", events)
			} else {
				time.Sleep(15 * time.Millisecond)
				var recorded []recommend.Event
				harness.svc.with(func(f *fakeServices) { recorded = slices.Clone(f.listening) })
				if len(recorded) > 0 {
					t.Fatalf("unexpected recorded feedback for %s: %+v", end, recorded)
				}
			}
		})
	}
}

func TestStateRoamingLifecycle(t *testing.T) {
	h := newHarness(t, Saved{})
	queue := tracks("one", "two")
	h.p.PlayEndless(queue, func(context.Context) ([]media.Track, error) { return nil, nil })
	h.wait("roaming active", func(p *Player) bool { return p.s.Roaming })

	h.p.ClearUpcoming()
	h.wait("roaming cleared on ClearUpcoming", func(p *Player) bool { return !p.s.Roaming })

	h.p.PlayEndless(queue, func(context.Context) ([]media.Track, error) { return nil, nil })
	h.wait("roaming active again", func(p *Player) bool { return p.s.Roaming })

	h.p.RemoveEntry(h.uid("two"))
	h.wait("roaming cleared on tail removal", func(p *Player) bool {
		return len(p.s.Queue) == 1 && !p.s.Roaming && p.more == nil && p.nextBatch == nil
	})

	h.p.PlayEndless(queue, func(context.Context) ([]media.Track, error) { return nil, nil })
	h.wait("roaming before replacement", func(p *Player) bool { return p.s.Roaming })
	h.p.PlayTracks(tracks("three"), 0)
	h.wait("roaming cleared on PlayTracks", func(p *Player) bool { return !p.s.Roaming })
}
