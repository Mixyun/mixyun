package player

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestCompletedPreloadChangesQuality(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(11*time.Second, 200*time.Second)
	h.wait("b preloaded", func(*Player) bool { return h.stream.has("preload url:yt:b") })
	h.svc.with(func(f *fakeServices) { f.settings.Quality = settings.QualitySaver })
	h.p.SettingsChanged(h.svc.Settings())
	h.wait("released", func(*Player) bool { return h.stream.has("preload ") })
	h.p.Time(12*time.Second, 200*time.Second)
	h.wait("replaced", func(*Player) bool { return h.stream.count("preload url:yt:b") == 2 })
	if h.stream.count("load ") != 1 || h.stream.sounding() != "url:yt:a" {
		t.Fatal(h.stream.copy())
	}
}

func TestPluginPreloadReused(t *testing.T) {
	for _, fade := range []int{0, 5} {
		h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.Crossfade = fade })
		list := tracks("a", "b")
		list[1].Source = media.PluginSource("demo", "music")
		list[1].ID = media.PluginSourceID("demo", "music", "b")
		h.p.PlayTracks(list, 0)
		h.wait("a playing", playing("a"))
		h.p.Time(11*time.Second, 200*time.Second)
		h.wait("plugin preloaded", func(*Player) bool { return h.stream.has("preload url:" + list[1].ID) })
		if fade == 0 {
			h.p.Next()
		} else {
			h.p.Time(196*time.Second, 200*time.Second)
		}
		h.wait("plugin playing", func(p *Player) bool { return current(p.s) == list[1].ID && p.s.Playing && p.loaded })
		h.svc.with(func(f *fakeServices) {
			if len(f.prepared) != 2 {
				t.Errorf("duplicate resolution: %v", f.prepared)
			}
		})
	}
}

// TestGaplessFollow has the engine run a file on this computer into the
// next one (#21), and follow nothing once the queue no longer has it next.
func TestGaplessFollow(t *testing.T) {
	h := newHarness(t, Saved{})
	local := tracks("a", "b", "c")
	for i := range local {
		local[i].Source = media.SourceFile
	}
	h.p.PlayTracks(local, 0)
	h.wait("a playing", playing("a"))
	h.p.Time(11*time.Second, 200*time.Second)
	h.wait("b followed", func(*Player) bool { return h.stream.has("follow url:yt:b") })
	h.p.RemoveAt(1)
	h.wait("b no longer followed", func(*Player) bool { return h.stream.has("follow ") })
}

// TestGaplessNotStreams leaves a stream to play after the track before it
// as it did: only files follow.
func TestGaplessNotStreams(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(11*time.Second, 200*time.Second)
	h.wait("b preloaded", func(*Player) bool { return h.stream.has("preload url:yt:b") })
	for _, c := range h.stream.copy() {
		if len(c) >= 6 && c[:6] == "follow" {
			t.Errorf("a stream was followed: %q", c)
		}
	}
}
