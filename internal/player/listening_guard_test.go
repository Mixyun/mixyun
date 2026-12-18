package player

import (
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recommend"
)

func neTrack(id string) media.Track {
	return media.Track{ID: media.PluginSourceID("test", "song", id), Source: media.PluginSource("test", "song"), Title: "Song " + id, DurationMs: 200000}
}

func learningTicks(h *harness, now *time.Time) func(int) {
	return func(position int) {
		h.on(func(*Player) { *now = now.Add(time.Second) })
		h.p.Time(time.Duration(position)*time.Second, 200*time.Second)
	}
}

func learningEvents(h *harness) []recommend.Event {
	var out []recommend.Event
	h.on(func(p *Player) { out = slices.Clone(p.listening.events) })
	return out
}

// TestNextWhenRefusedKeepsListeningInterval accumulates listening coverage,
// refuses Next onto a disabled plugin source entry without committing a skip,
// keeps the active interval, then commits one skip with the full coverage
// after the source is enabled and Next succeeds.
func TestNextWhenRefusedKeepsListeningInterval(t *testing.T) {
	h := newHarness(t, Saved{})
	now := time.Unix(100, 0)
	h.on(func(p *Player) { p.listening.clock = func() time.Time { return now } })
	h.p.SetLearning(true)
	queue := []media.Track{neTrack("1"), pluginTarget("BV1Yiz3YxEJM.303")}
	h.p.PlayTracks(queue, 0)
	h.wait("local playback", func(p *Player) bool { return p.s.Playing && !p.s.Loading })
	tick := learningTicks(h, &now)
	tick(1)
	tick(2)
	tick(3)
	biliOff := true
	allow := func(it Item) bool {
		return !(biliOff && it.Track.RecordingSource() == media.PluginSource("test", "test"))
	}
	if h.p.NextWhen(allow) {
		t.Fatal("Next loaded the disabled plugin source entry")
	}
	h.on(func(p *Player) {
		if len(p.listening.events) != 0 || p.s.LearnedPlays != 0 || p.listening.play == nil {
			t.Errorf("refused Next changed listening: events %d learned %d play nil %v",
				len(p.listening.events), p.s.LearnedPlays, p.listening.play == nil)
		}
	})
	tick(4)
	tick(5)
	biliOff = false
	if !h.p.NextWhen(allow) {
		t.Fatal("Next refused the enabled entry")
	}
	h.wait("switched to enabled plugin source", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == media.PluginSourceID("test", "test", "BV1Yiz3YxEJM.303")
	})
	events := learningEvents(h)
	if len(events) != 1 || events[0].TrackID != media.PluginSourceID("test", "song", "1") || !events[0].SkippedByUser() {
		t.Fatalf("want one user skip for ne:1, got %+v", events)
	}
	if events[0].Covered < 4*time.Second {
		t.Fatalf("coverage lost around refusal: %+v", events[0])
	}
	h.on(func(p *Player) {
		if p.s.LearnedPlays != 1 {
			t.Errorf("LearnedPlays = %d, want 1", p.s.LearnedPlays)
		}
	})
}

// TestNextWhenAsyncLabelDefersSkip waits for an async label check before
// committing the user skip: a skip to an allowed source commits once, and a
// skip onto a refused entry commits nothing and keeps the interval.
func TestNextWhenAsyncLabelDefersSkip(t *testing.T) {
	t.Run("allowed", func(t *testing.T) {
		gate := make(chan struct{})
		a := neTrack("a")
		b := tracks("b")[0]
		d := tracks("d")[0]
		h, l := newLabeled(t, Saved{Tracks: []media.Track{a, b, d}, Index: 0}, []string{"b"})
		now := time.Unix(100, 0)
		h.on(func(p *Player) { p.listening.clock = func() time.Time { return now } })
		l.with(func(l *labeled) { l.gate = gate })
		h.p.SetLearning(true)
		h.p.Play()
		h.wait("a playing", func(p *Player) bool {
			cur, ok := p.s.Current()
			return ok && cur.Track.ID == media.PluginSourceID("test", "song", "a") && p.s.Playing && !p.s.Loading && !p.s.Buffering
		})
		tick := learningTicks(h, &now)
		tick(1)
		tick(2)
		tick(3)
		if !h.p.NextWhen(onlyPluginAllowed) {
			t.Fatal("Next refused the allowed label-checked entry")
		}
		h.wait("b checked", func(*Player) bool { return slices.Contains(l.checks(), "yt:b") })
		h.on(func(p *Player) {
			if len(p.listening.events) != 0 || p.s.LearnedPlays != 0 {
				t.Errorf("skip committed before label resolved: events %d learned %d", len(p.listening.events), p.s.LearnedPlays)
			}
		})
		close(gate)
		h.wait("d playing", playing("d"))
		h.on(func(p *Player) {
			if len(p.listening.events) != 1 || p.s.LearnedPlays != 1 {
				t.Errorf("after label skip: events %d learned %d", len(p.listening.events), p.s.LearnedPlays)
			}
			if len(p.listening.events) == 1 && (!p.listening.events[0].SkippedByUser() || p.listening.events[0].TrackID != media.PluginSourceID("test", "song", "a") || p.listening.events[0].Covered < 2*time.Second) {
				t.Errorf("unexpected event %+v", p.listening.events[0])
			}
		})
	})
	t.Run("refused", func(t *testing.T) {
		gate := make(chan struct{})
		a := neTrack("a")
		b := tracks("b")[0]
		c := pluginTarget("BV1Yiz3YxEJM.303")
		h, l := newLabeled(t, Saved{Tracks: []media.Track{a, b, c}, Index: 0}, []string{"b"})
		now := time.Unix(100, 0)
		h.on(func(p *Player) { p.listening.clock = func() time.Time { return now } })
		l.with(func(l *labeled) { l.gate = gate })
		h.p.SetLearning(true)
		h.p.Play()
		h.wait("a playing", func(p *Player) bool {
			cur, ok := p.s.Current()
			return ok && cur.Track.ID == media.PluginSourceID("test", "song", "a") && p.s.Playing && !p.s.Loading && !p.s.Buffering
		})
		tick := learningTicks(h, &now)
		tick(1)
		tick(2)
		if !h.p.NextWhen(onlyPluginAllowed) {
			t.Fatal("Next refused checking B")
		}
		h.wait("b checked", func(*Player) bool { return slices.Contains(l.checks(), "yt:b") })
		close(gate)
		h.wait("a restored", func(p *Player) bool {
			cur, ok := p.s.Current()
			return p.passing.gate == nil && !p.s.Loading && ok && cur.Track.ID == media.PluginSourceID("test", "song", "a") && p.s.Index == 0
		})
		tick(3)
		tick(4)
		h.on(func(p *Player) {
			if len(p.listening.events) != 0 || p.s.LearnedPlays != 0 {
				t.Errorf("refused async skip changed listening: events %d learned %d", len(p.listening.events), p.s.LearnedPlays)
			}
			if p.listening.play == nil {
				t.Error("active listening interval was cleared on refusal")
			}
		})
	})
}

// TestNextWhenQuickMovesCommitOneSkip keeps two rapid Next moves from
// committing a skip for the second refused move, while the first accepted
// move commits once.
func TestNextWhenQuickMovesCommitOneSkip(t *testing.T) {
	h := newHarness(t, Saved{})
	now := time.Unix(100, 0)
	h.on(func(p *Player) { p.listening.clock = func() time.Time { return now } })
	h.p.SetLearning(true)
	queue := []media.Track{neTrack("1"), neTrack("2"), pluginTarget("BV1Yiz3YxEJM.303")}
	h.p.PlayTracks(queue, 0)
	h.wait("local playback", func(p *Player) bool { return p.s.Playing && !p.s.Loading })
	tick := learningTicks(h, &now)
	tick(1)
	tick(2)
	tick(3)
	held, release := make(chan struct{}), make(chan struct{})
	h.p.do(func() {
		close(held)
		<-release
	})
	<-held
	results := make(chan bool, 2)
	go func() { results <- h.p.NextWhen(onlyPluginAllowed) }()
	go func() { results <- h.p.NextWhen(onlyPluginAllowed) }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		h.p.mu.Lock()
		n := len(h.p.tasks)
		h.p.mu.Unlock()
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the two Next moves were not queued")
		}
	}
	close(release)
	allowed := 0
	for range 2 {
		if <-results {
			allowed++
		}
	}
	if allowed != 1 {
		t.Fatalf("%d of two quick Next moves allowed, want 1", allowed)
	}
	h.wait("switched to second song", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == media.PluginSourceID("test", "song", "2") && p.s.Index == 1
	})
	h.on(func(p *Player) {
		if len(p.listening.events) != 1 || p.s.LearnedPlays != 1 {
			t.Errorf("quick moves committed %d events, learned %d; want 1", len(p.listening.events), p.s.LearnedPlays)
		}
		if len(p.listening.events) == 1 && (p.listening.events[0].TrackID != media.PluginSourceID("test", "song", "1") || !p.listening.events[0].SkippedByUser()) {
			t.Errorf("unexpected event %+v", p.listening.events[0])
		}
	})
}

// TestNextWhenSecondPressCarriesPendingSkip keeps the first manual Next's
// uncommitted user skip when a second Next takes over its pending label
// check: reaching an allowed next source commits the skip once, with the
// coverage heard before the pending check.
func TestNextWhenSecondPressCarriesPendingSkip(t *testing.T) {
	gate := make(chan struct{})
	a := neTrack("a")
	b := tracks("b")[0]
	c := neTrack("c")
	h, l := newLabeled(t, Saved{Tracks: []media.Track{a, b, c}, Index: 0}, nil)
	now := time.Unix(100, 0)
	h.on(func(p *Player) { p.listening.clock = func() time.Time { return now } })
	l.with(func(l *labeled) { l.gate = gate })
	h.p.SetLearning(true)
	h.p.Play()
	h.wait("a playing", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == media.PluginSourceID("test", "song", "a") && p.s.Playing && !p.s.Loading && !p.s.Buffering
	})
	tick := learningTicks(h, &now)
	tick(1)
	tick(2)
	tick(3)
	if !h.p.NextWhen(onlyPluginAllowed) {
		t.Fatal("first Next did not start checking the allowed B")
	}
	h.wait("b checked", func(*Player) bool { return slices.Contains(l.checks(), "yt:b") })
	if !h.p.NextWhen(onlyPluginAllowed) {
		t.Fatal("second Next did not reach the allowed C")
	}
	h.wait("c playing", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == media.PluginSourceID("test", "song", "c") && p.s.Index == 2
	})
	h.on(func(p *Player) {
		if len(p.listening.events) != 1 || p.s.LearnedPlays != 1 {
			t.Errorf("pending skip carried wrong: events %d learned %d", len(p.listening.events), p.s.LearnedPlays)
			return
		}
		if !p.listening.events[0].SkippedByUser() || p.listening.events[0].TrackID != media.PluginSourceID("test", "song", "a") || p.listening.events[0].Covered < 2*time.Second {
			t.Errorf("unexpected event %+v", p.listening.events[0])
		}
	})
	close(gate)
	h.on(func(p *Player) {
		if len(p.listening.events) != 1 || p.s.LearnedPlays != 1 {
			t.Errorf("old label callback committed again: events %d learned %d", len(p.listening.events), p.s.LearnedPlays)
		}
	})
}

// TestNextWhenSecondPressRefusedKeepsPendingSkip refuses a second Next onto
// a disabled plugin source page while the first label check is still pending:
// nothing is committed; the late first callback then plays the allowed
// checked entry and commits the pending skip once.
func TestNextWhenSecondPressRefusedKeepsPendingSkip(t *testing.T) {
	gate := make(chan struct{})
	a := neTrack("a")
	b := tracks("b")[0]
	c := pluginTarget("BV1Yiz3YxEJM.303")
	h, l := newLabeled(t, Saved{Tracks: []media.Track{a, b, c}, Index: 0}, nil)
	now := time.Unix(100, 0)
	h.on(func(p *Player) { p.listening.clock = func() time.Time { return now } })
	l.with(func(l *labeled) { l.gate = gate })
	h.p.SetLearning(true)
	h.p.Play()
	h.wait("a playing", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == media.PluginSourceID("test", "song", "a") && p.s.Playing && !p.s.Loading && !p.s.Buffering
	})
	tick := learningTicks(h, &now)
	tick(1)
	tick(2)
	tick(3)
	if !h.p.NextWhen(onlyPluginAllowed) {
		t.Fatal("first Next did not start checking the allowed B")
	}
	h.wait("b checked", func(*Player) bool { return slices.Contains(l.checks(), "yt:b") })
	if h.p.NextWhen(onlyPluginAllowed) {
		t.Fatal("second Next loaded the disabled plugin source entry")
	}
	h.on(func(p *Player) {
		if len(p.listening.events) != 0 || p.s.LearnedPlays != 0 || p.listening.play == nil {
			t.Errorf("refused second Next changed listening: events %d learned %d play nil %v",
				len(p.listening.events), p.s.LearnedPlays, p.listening.play == nil)
		}
	})
	close(gate)
	h.wait("b playing", playing("b"))
	h.on(func(p *Player) {
		if len(p.listening.events) != 1 || p.s.LearnedPlays != 1 {
			t.Errorf("late callback committed wrong: events %d learned %d", len(p.listening.events), p.s.LearnedPlays)
			return
		}
		if !p.listening.events[0].SkippedByUser() || p.listening.events[0].TrackID != media.PluginSourceID("test", "song", "a") {
			t.Errorf("unexpected event %+v", p.listening.events[0])
		}
	})
}
