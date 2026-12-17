package player

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sponsorblock"
)

func targetTracks(ids ...string) []media.Track {
	out := make([]media.Track, len(ids))
	for i, id := range ids {
		out[i] = media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: id}
	}
	return out
}

// TestManualNextIgnoresRepeatOne keeps manual Next moving forward under
// repeat one, and preserves skipped entries and repeat-all wrapping.
func TestManualNextIgnoresRepeatOne(t *testing.T) {
	q := []Item{{Track: targetTracks("a")[0]}, {Track: targetTracks("b")[0]}}
	st := State{Queue: q, Index: 0, Repeat: RepeatOne}
	if next, _ := st.UpNext(); next.Track.ID != "yt:a" {
		t.Fatalf("UpNext under repeat one = %s", next.Track.ID)
	}
	if next, ok := st.ManualNext(); !ok || next.Track.ID != "yt:b" {
		t.Fatalf("ManualNext under repeat one = %+v, %v", next, ok)
	}
	skipped := []Item{{Track: targetTracks("a")[0]}, {Track: targetTracks("b")[0], Skip: SkipDisliked}, {Track: targetTracks("c")[0]}}
	st = State{Queue: skipped, Index: 0}
	if next, ok := st.ManualNext(); !ok || next.Track.ID != "yt:c" {
		t.Fatalf("ManualNext over skipped entry = %+v, %v", next, ok)
	}
	st = State{Queue: q, Index: 1, Repeat: RepeatAll}
	if next, ok := st.ManualNext(); !ok || next.Track.ID != "yt:a" {
		t.Fatalf("ManualNext repeat all = %+v, %v", next, ok)
	}
	st.Repeat = RepeatOff
	if next, ok := st.ManualNext(); ok {
		t.Fatalf("ManualNext at end = %+v, %v", next, ok)
	}
}

// TestPreviousEntryUsesEffectiveRestart checks the guard target against
// skipped parts, speed, live playback and skipped entries.
func TestPreviousEntryUsesEffectiveRestart(t *testing.T) {
	a, b := targetTracks("a")[0], targetTracks("b")[0]
	q := []Item{{Track: a}, {Track: b}}
	st := State{Queue: q, Index: 1, Position: 42 * time.Second, Duration: 200 * time.Second,
		Parts: []Part{{From: 0, To: 40 * time.Second}}, Speed: 1}
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:a" {
		t.Fatalf("previous after skipped intro = %+v, %v", prev, ok)
	}
	st.Position = 50 * time.Second
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:b" {
		t.Fatalf("previous past restart point = %+v, %v", prev, ok)
	}
	st.Position = 10 * time.Second
	st.Live = true
	st.Parts = nil
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:a" {
		t.Fatalf("previous of live track = %+v, %v", prev, ok)
	}
	st.Live = false
	st.Position = 45 * time.Second
	st.Duration = 200 * time.Second
	st.Parts = []Part{{From: 0, To: 40 * time.Second}}
	st.Speed = 2
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:a" {
		t.Fatalf("previous at 2x with skipped intro = %+v, %v", prev, ok)
	}
	st.Position = 45 * time.Second
	st.Parts = nil
	st.Speed = 2
	if prev, ok := st.PreviousEntry(); !ok || prev.Track.ID != "yt:b" {
		t.Fatalf("previous at 2x past restart point = %+v, %v", prev, ok)
	}
	skipped := State{Queue: []Item{{Track: a, Skip: SkipDisliked}, {Track: b}}, Index: 1, Repeat: RepeatAll}
	if prev, ok := skipped.PreviousEntry(); !ok || prev.Track.ID != "yt:b" {
		t.Fatalf("previous with only skipped before = %+v, %v", prev, ok)
	}
	skipped.Repeat = RepeatOff
	if prev, ok := skipped.PreviousEntry(); !ok || prev.Track.ID != "yt:b" {
		t.Fatalf("previous with skipped before and no repeat = %+v, %v", prev, ok)
	}
	if !slices.Equal([]string{a.ID, b.ID}, []string{"yt:a", "yt:b"}) {
		t.Fatal("test fixture changed")
	}
}

// TestNextWhenChecksInPlayerTask holds the player loop while queuing two
// quick Next moves, as two quick key presses do: only the first reaches the
// enabled entry, the second sees it as current and refuses the disabled one.
func TestNextWhenChecksInPlayerTask(t *testing.T) {
	h := newHarness(t, Saved{Tracks: tracks("a", "b", "c"), Index: 0})
	held, release := make(chan struct{}), make(chan struct{})
	h.p.do(func() {
		close(held)
		<-release
	})
	<-held
	results := make(chan bool, 2)
	allow := func(it Item) bool { return it.Track.ID != "yt:c" }
	go func() { results <- h.p.NextWhen(allow) }()
	go func() { results <- h.p.NextWhen(allow) }()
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
		t.Fatalf("%d of two quick Next moves were allowed, want 1", allowed)
	}
	h.on(func(p *Player) {
		if p.s.Index != 1 || len(p.s.Queue) != 3 || p.s.Queue[1].Track.ID != "yt:b" {
			t.Errorf("after two quick Next moves: index %d queue %v", p.s.Index, queueIDs(p.State()))
		}
	})
	if strings.Contains(strings.Join(h.stream.copy(), "\n"), "yt:c") {
		t.Fatalf("the disabled entry was loaded: %q", h.stream.copy())
	}
}

// TestPreviousWhenChecksInPlayerTask holds the player loop while queuing
// two quick Previous moves: the second refuses the disabled entry.
func TestPreviousWhenChecksInPlayerTask(t *testing.T) {
	h := newHarness(t, Saved{Tracks: tracks("a", "b", "c"), Index: 2})
	held, release := make(chan struct{}), make(chan struct{})
	h.p.do(func() {
		close(held)
		<-release
	})
	<-held
	results := make(chan bool, 2)
	allow := func(it Item) bool { return it.Track.ID != "yt:a" }
	go func() { results <- h.p.PreviousWhen(allow) }()
	go func() { results <- h.p.PreviousWhen(allow) }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		h.p.mu.Lock()
		n := len(h.p.tasks)
		h.p.mu.Unlock()
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the two Previous moves were not queued")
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
		t.Fatalf("%d of two quick Previous moves were allowed, want 1", allowed)
	}
	h.on(func(p *Player) {
		if p.s.Index != 1 || len(p.s.Queue) != 3 || p.s.Queue[1].Track.ID != "yt:b" {
			t.Errorf("after two quick Previous moves: index %d queue %v", p.s.Index, queueIDs(p.State()))
		}
	})
	if strings.Contains(strings.Join(h.stream.copy(), "\n"), "yt:a") {
		t.Fatalf("the disabled entry was loaded: %q", h.stream.copy())
	}
}

// TestWhenUsesEffectiveTargets checks repeat-one Next and Previous with a
// skipped intro and live playback in the same player task as the move.
func TestWhenUsesEffectiveTargets(t *testing.T) {
	h := newHarness(t, Saved{Tracks: tracks("a", "b"), Index: 0, Repeat: RepeatOne})
	if h.p.NextWhen(func(it Item) bool { return it.Track.ID != "yt:b" }) {
		t.Fatal("repeat-one Next moved onto a refused entry")
	}
	h.on(func(p *Player) {
		if p.s.Index != 0 {
			t.Errorf("refused repeat-one Next changed index to %d", p.s.Index)
		}
	})
	r := newHarness(t, Saved{Tracks: tracks("b", "a"), Index: 0, Repeat: RepeatOne})
	if !r.p.NextWhen(func(it Item) bool { return it.Track.ID != "yt:b" }) {
		t.Fatal("repeat-one Next refused leaving the current entry for an allowed one")
	}
	r.on(func(p *Player) {
		if p.s.Index != 1 {
			t.Errorf("repeat-one Next did not move to index 1: %d", p.s.Index)
		}
	})

	marked, _ := newMarking(t, map[string][]sponsorblock.Segment{
		"yt:b": {{Kind: sponsorblock.Sponsor, From: 0, To: 40 * sec}},
	}, "yt:b")
	marked.p.PlayTracks(tracks("a", "b"), 1)
	marked.wait("b playing", playing("b"))
	marked.wait("b parts", func(p *Player) bool { return len(p.s.Parts) == 1 })
	marked.p.Time(42*sec, 200*sec)
	marked.wait("b at 42s", func(p *Player) bool { return p.s.Position == 42*sec })
	if marked.p.PreviousWhen(func(it Item) bool { return it.Track.ID != "yt:a" }) {
		t.Fatal("Previous across skipped intro moved onto a refused entry")
	}
	marked.on(func(p *Player) {
		if p.s.Index != 1 || p.s.Position != 42*sec {
			t.Errorf("refused Previous changed state: index %d position %v", p.s.Index, p.s.Position)
		}
	})

	live := newHarness(t, Saved{Tracks: tracks("a", "b"), Index: 1, Position: 10000})
	live.on(func(p *Player) { p.s.Live = true })
	if live.p.PreviousWhen(func(it Item) bool { return it.Track.ID != "yt:a" }) {
		t.Fatal("Previous of a live track moved onto a refused entry")
	}
	live.on(func(p *Player) {
		if p.s.Index != 1 || p.s.Position != 10*time.Second {
			t.Errorf("refused live Previous changed state: index %d position %v", p.s.Index, p.s.Position)
		}
	})
}

// TestNextWhenUsesSourceAtMoveTime checks the guard reads the source setting
// when each queued move runs, so a source change before the loop resumes is
// honoured by both quick presses.
func TestNextWhenUsesSourceAtMoveTime(t *testing.T) {
	for _, disabled := range []bool{true, false} {
		h := newHarness(t, Saved{Tracks: tracks("a", "b", "c"), Index: 0})
		held, release := make(chan struct{}), make(chan struct{})
		h.p.do(func() {
			close(held)
			<-release
		})
		<-held
		results := make(chan bool, 2)
		sourceOff := true
		allow := func(it Item) bool { return !(sourceOff && it.Track.ID == "yt:c") }
		go func() { results <- h.p.NextWhen(allow) }()
		go func() { results <- h.p.NextWhen(allow) }()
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
		sourceOff = disabled
		close(release)
		allowed := 0
		for range 2 {
			if <-results {
				allowed++
			}
		}
		wantAllowed, wantIndex := 2, 2
		if disabled {
			wantAllowed, wantIndex = 1, 1
		}
		if allowed != wantAllowed {
			t.Fatalf("disabled=%v: %d moves allowed, want %d", disabled, allowed, wantAllowed)
		}
		h.on(func(p *Player) {
			if p.s.Index != wantIndex {
				t.Errorf("disabled=%v: index %d, want %d", disabled, p.s.Index, wantIndex)
			}
		})
	}
}

func pluginTarget(id string) media.Track {
	return media.Track{ID: media.PluginSourceID("test", "test", id), Source: media.PluginSource("test", "test"), Title: id}
}

func onlyPluginAllowed(it Item) bool {
	return it.Track.RecordingSource() != media.PluginSource("test", "test")
}

// TestNextWhenPendingLabelGate keeps the guard on the resolved move: a
// second Next while B is still being checked must not jump from the pending
// gate to the disabled plugin source entry after it.
func TestNextWhenPendingLabelGate(t *testing.T) {
	gate := make(chan struct{})
	a, b := tracks("a", "b")[0], tracks("b")[0]
	c := pluginTarget("BV1Yiz3YxEJM.303")
	h, l := newLabeled(t, Saved{Tracks: []media.Track{a, b, c}, Index: 0}, nil)
	l.with(func(l *labeled) { l.gate = gate })
	h.p.Play()
	h.wait("a playing", playing("a"))
	h.p.Time(5*time.Second, 200*time.Second)
	h.wait("a at 5s", func(p *Player) bool { return p.s.Position == 5*time.Second })
	if !h.p.NextWhen(onlyPluginAllowed) {
		t.Fatal("first Next did not start checking the allowed B")
	}
	h.wait("b checked", func(*Player) bool { return slices.Contains(l.checks(), "yt:b") })
	if h.p.NextWhen(onlyPluginAllowed) {
		t.Fatal("second Next while B is checked loaded the disabled plugin source entry")
	}
	h.on(func(p *Player) {
		cur, _ := p.s.Current()
		if p.s.Index != 0 || cur.Track.ID != "yt:a" || len(p.s.Queue) != 3 || p.s.Position != 5*time.Second {
			t.Errorf("pending gate moved: index %d current %s position %v queue %d", p.s.Index, cur.Track.ID, p.s.Position, len(p.s.Queue))
		}
	})
	if strings.Contains(strings.Join(h.stream.copy(), "\n"), "BV1Yiz3YxEJM") {
		t.Fatalf("disabled plugin source was loaded: %q", h.stream.copy())
	}
	close(gate)
	h.wait("b playing", playing("b"))
	if strings.Contains(strings.Join(h.stream.copy(), "\n"), "BV1Yiz3YxEJM") {
		t.Fatalf("disabled plugin source was loaded after B passed: %q", h.stream.copy())
	}
}

// TestNextWhenLabelSkipChecksContinuation keeps a label check that skips B
// from continuing onto a disabled plugin source entry; it restores the current
// entry, and an allowed next source still switches normally.
func TestNextWhenLabelSkipChecksContinuation(t *testing.T) {
	gate := make(chan struct{})
	a, b := tracks("a", "b")[0], tracks("b")[0]
	c := pluginTarget("BV1Yiz3YxEJM.303")
	h, l := newLabeled(t, Saved{Tracks: []media.Track{a, b, c}, Index: 0}, []string{"b"})
	l.with(func(l *labeled) { l.gate = gate })
	h.p.Play()
	h.wait("a playing", playing("a"))
	h.p.Time(5*time.Second, 200*time.Second)
	h.wait("a at 5s", func(p *Player) bool { return p.s.Position == 5*time.Second })
	if !h.p.NextWhen(onlyPluginAllowed) {
		t.Fatal("Next did not start checking B")
	}
	h.wait("b checked", func(*Player) bool { return slices.Contains(l.checks(), "yt:b") })
	close(gate)
	h.wait("current restored after refused continuation", func(p *Player) bool {
		cur, ok := p.s.Current()
		return p.passing.gate == nil && !p.s.Loading && ok && cur.Track.ID == "yt:a" && p.s.Index == 0 && p.s.Position >= 5*time.Second && p.s.Position < 6*time.Second
	})
	h.on(func(p *Player) {
		if len(p.s.Queue) != 3 || p.s.Queue[0].Track.ID != "yt:a" {
			t.Errorf("refused continuation changed queue: %v", queueIDs(p.State()))
		}
		if p.s.Queue[1].Skip != SkipMadeWithAI {
			t.Errorf("B was not marked as AI-skipped: %q", p.s.Queue[1].Skip)
		}
		if p.s.Position < 5*time.Second || p.s.Position >= 6*time.Second {
			t.Errorf("refused continuation changed position to %v", p.s.Position)
		}
	})
	if strings.Contains(strings.Join(h.stream.copy(), "\n"), "BV1Yiz3YxEJM") {
		t.Fatalf("disabled plugin source was loaded after label skip: %q", h.stream.copy())
	}

	// The same label skip reaches an allowed next source normally.
	d := tracks("d")[0]
	h2, l2 := newLabeled(t, Saved{Tracks: []media.Track{a, b, d}, Index: 0}, []string{})
	l2.with(func(l *labeled) { l.known["yt:b"] = LabelAI })
	h2.p.Play()
	h2.wait("a playing", playing("a"))
	if !h2.p.NextWhen(onlyPluginAllowed) {
		t.Fatal("Next refused the allowed next source")
	}
	h2.wait("d playing", playing("d"))
	if !strings.Contains(strings.Join(h2.stream.copy(), "\n"), "yt:d") {
		t.Fatalf("allowed source was not loaded: %q", h2.stream.copy())
	}
}
