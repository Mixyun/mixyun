package player

import (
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
			queue[0].ID, queue[0].Source = "ne:1", media.SourceNetEase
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
				if len(events) != 1 || events[0].TrackID != "ne:1" || events[0].SkippedByUser() != (end == "next") || events[0].Covered != 5*time.Second-time.Millisecond {
					t.Fatalf("unexpected listening events: %+v", events)
				}
				player.ClearLearning()
				harness.wait("cleared", func(current *Player) bool { return current.s.LearnedPlays == 0 && len(current.listening.events) == 0 })
			} else if len(events) > 0 {
				t.Fatalf("unexpected feedback: %+v", events)
			}
		})
	}
}
