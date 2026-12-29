package playbackui

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// queueDispatch is a manual UI thread: Post queues tasks and drain runs them
// in order, count of posts exposed for coalescing assertions.
type queueDispatch struct {
	mu    sync.Mutex
	tasks []func()
	posts int
}

func (d *queueDispatch) Post(fn func()) {
	d.mu.Lock()
	d.tasks = append(d.tasks, fn)
	d.posts++
	d.mu.Unlock()
}

func (d *queueDispatch) drain() int {
	ran := 0
	for {
		d.mu.Lock()
		if len(d.tasks) == 0 {
			d.mu.Unlock()
			return ran
		}
		fn := d.tasks[0]
		d.tasks = d.tasks[1:]
		d.mu.Unlock()
		fn()
		ran++
	}
}

func (d *queueDispatch) postCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.posts
}

// uiServices is the player's app double: every track is a stream, and the
// settings keep autoplay and crossfade out of tests.
type uiServices struct {
	playertest.Services
	settings  settings.Settings
	streamErr error
}

func newUIServices() *uiServices {
	s := settings.Default()
	s.Autoplay = false
	s.Automix = false
	s.Crossfade = 0
	return &uiServices{settings: s}
}

func (s *uiServices) Prepare(_ context.Context, t media.Track) (player.Source, error) {
	return player.Source{Mode: player.ModeStream, URL: "url:" + t.ID, Track: t}, nil
}

func (s *uiServices) PrepareStream(_ context.Context, t media.Track) (player.Source, error) {
	if s.streamErr != nil {
		return player.Source{}, s.streamErr
	}
	return player.Source{Mode: player.ModeStream, URL: "url:" + t.ID, Track: t}, nil
}

func (s *uiServices) Settings() settings.Settings { return s.settings }

// uiStream is the audio engine double: it tells the player that it plays
// and pauses as the real engine does, and reports loaded URLs to tests.
type uiStream struct {
	playertest.Stream
	p      *player.Player
	mu     sync.Mutex
	calls  []string
	loaded chan string
}

func (s *uiStream) note(call string) {
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
}

func (s *uiStream) Load(url string, cue audio.Cue) error {
	s.note("load " + url)
	select {
	case s.loaded <- url:
	default:
	}
	if cue.Autoplay {
		return s.Play()
	}
	return nil
}

func (s *uiStream) Play() error {
	s.note("play")
	s.p.Playing(true)
	return nil
}

func (s *uiStream) Pause() {
	s.note("pause")
	s.p.Playing(false)
}

func (s *uiStream) Seek(t time.Duration) { s.note("seek") }

func (s *uiStream) callsCopy() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

func newTestPlayer(t *testing.T, saved player.Saved, setup ...func(*uiServices)) (*player.Player, *testP) {
	t.Helper()
	svc := newUIServices()
	for _, fn := range setup {
		fn(svc)
	}
	stream := &uiStream{loaded: make(chan string, 8)}
	p := player.New(svc, stream, playertest.Device{}, saved)
	stream.p = p
	t.Cleanup(p.Close)
	return p, &testP{t: t, p: p, stream: stream}
}

type testP struct {
	t      *testing.T
	p      *player.Player
	stream *uiStream
}

func (h *testP) waitPending() {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := h.p.WaitPending(ctx); err != nil {
		h.t.Fatalf("player tasks did not settle: %v", err)
	}
}

// waitFor waits until the player's published state satisfies cond, then
// drains all tasks posted to the UI thread.
func (h *testP) waitFor(desc string, cond func(player.State) bool) player.State {
	h.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		st := h.p.State()
		if cond(st) {
			h.waitPending()
			return h.p.State()
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out waiting for %s: state index=%d loading=%v playing=%v error=%q", desc, st.Index, st.Loading, st.Playing, st.Error)
		}
		time.Sleep(time.Millisecond)
	}
}

func track(id, title string) media.Track {
	return media.Track{
		ID:         "yt:" + id,
		Source:     media.SourceYouTube,
		Title:      title,
		Artists:    []media.Ref{{ID: "yt:artist", Name: "Artist"}},
		Album:      &media.Ref{ID: "yt:album", Name: "Album"},
		DurationMs: 180000,
	}
}

// loadAndSound starts playing tracks at start, waits for the stream to load
// and lets the stream sound, clearing Loading and Buffering.
func (h *testP) playTracks(tracks []media.Track, start int, d *queueDispatch) player.State {
	h.t.Helper()
	h.p.PlayTracks(tracks, start)
	select {
	case <-h.stream.loaded:
	case <-time.After(3 * time.Second):
		h.t.Fatal("stream did not load")
	}
	h.waitPending()
	h.p.Time(time.Millisecond, time.Duration(180)*time.Second)
	st := h.waitFor("playing state", func(s player.State) bool { return !s.Loading && !s.Buffering })
	d.drain()
	return st
}

func newTestModel(t *testing.T, p *player.Player, d *queueDispatch) *Model {
	t.Helper()
	m := New(p, d.Post)
	t.Cleanup(m.Close)
	return m
}

func TestInitialSnapshot(t *testing.T) {
	tracks := []media.Track{track("a", "Alpha"), track("b", "Beta")}
	saved := player.Saved{Tracks: tracks, Index: 0, Position: 5000, Shuffle: true, Repeat: player.RepeatAll}
	p, h := newTestPlayer(t, saved)
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	st := p.State()
	cur, ok := st.Current()
	if !ok {
		t.Fatal("saved queue has no current entry")
	}
	if got := m.Current.Peek(); !got.Present || got.UID != cur.UID {
		t.Fatalf("Current = %+v, want UID %q", got, cur.UID)
	}
	if got := m.Track.Peek(); !got.Present || got.Track.Title != "Alpha" {
		t.Fatalf("Track = %+v", got)
	}
	if got := m.Queue.Peek(); len(got.Items) != 2 || got.Index != 0 || !got.Shuffle || got.Repeat != player.RepeatAll {
		t.Fatalf("Queue = %+v", got)
	}
	if m.Position.Peek() != 5*time.Second {
		t.Fatalf("Position = %v, want 5s", m.Position.Peek())
	}
	if got := m.Duration.Peek(); got != 180*time.Second {
		t.Fatalf("Duration = %v, want 180s", got)
	}
	if m.Playing.Peek() {
		t.Fatal("Playing is true before any play")
	}
	if got := m.Volume.Peek(); got.Volume != st.Volume || got.Muted != st.Muted {
		t.Fatalf("Volume = %+v, state = %+v", got, st)
	}
	h.waitPending()
	d.drain()
}

func TestPlayPauseThroughModel(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{track("a", "Alpha")}, 0, d)
	if !m.Playing.Peek() {
		t.Fatal("Playing is false after the stream sounded")
	}

	m.Pause()
	h.waitFor("paused", func(s player.State) bool { return !s.Playing })
	d.drain()
	if m.Playing.Peek() {
		t.Fatal("Playing stayed true after Pause")
	}

	m.Play()
	h.waitFor("playing", func(s player.State) bool { return s.Playing })
	d.drain()
	if !m.Playing.Peek() {
		t.Fatal("Playing stayed false after Play")
	}

	m.Toggle()
	h.waitFor("toggled pause", func(s player.State) bool { return !s.Playing })
	d.drain()
	if m.Playing.Peek() {
		t.Fatal("Toggle did not pause")
	}
}

func TestRapidTrackSwitchKeepsFinalEntry(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{track("a", "Alpha"), track("b", "Beta"), track("c", "Gamma")}, 0, d)
	before := m.Current.Peek().UID

	// Two switches before the UI thread handles any posted task.
	m.Next()
	m.Next()
	st := h.waitFor("last entry current", func(s player.State) bool { return s.Index == 2 })
	cur, ok := st.Current()
	if !ok || cur.Track.Title != "Gamma" {
		t.Fatalf("state current = %+v ok=%v", cur, ok)
	}
	d.drain()
	if got := m.Current.Peek(); !got.Present || got.UID != cur.UID || got.UID == before {
		t.Fatalf("Current = %+v, want UID %q (before %q)", got, cur.UID, before)
	}
	if got := m.Track.Peek(); !got.Present || got.Track.Title != "Gamma" {
		t.Fatalf("Track = %+v, want Gamma", got)
	}
	if got := m.Queue.Peek(); got.Index != 2 {
		t.Fatalf("Queue.Index = %d, want 2", got.Index)
	}
}

func TestSameTrackDifferentUID(t *testing.T) {
	a := track("a", "Alpha")
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{a, a}, 0, d)
	first := m.Current.Peek()
	if !first.Present || first.UID == "" {
		t.Fatalf("initial entry = %+v", first)
	}
	entryRuns := 0
	entry := ui.NewMemo(func() Entry {
		entryRuns++
		return m.Current.Get()
	})
	trackRuns := 0
	trk := ui.NewMemo(func() string {
		trackRuns++
		return m.Track.Get().Track.Title
	})
	entry.Get()
	trk.Get()

	m.Next()
	st := h.waitFor("second duplicate current", func(s player.State) bool { return s.Index == 1 })
	d.drain()
	cur, _ := st.Current()
	if got := m.Current.Peek(); !got.Present || got.UID != cur.UID || got.UID == first.UID {
		t.Fatalf("Current = %+v, want a new UID %q (first %q)", got, cur.UID, first.UID)
	}
	gotEntry := entry.Get()
	if got := trk.Get(); got != "Alpha" {
		t.Fatalf("Track title = %q, want Alpha", got)
	}
	if gotEntry.UID != cur.UID {
		t.Fatalf("entry consumer saw %+v, want %q", gotEntry, cur.UID)
	}
	if entryRuns != 2 {
		t.Fatalf("entry consumer ran %d times, want 2 (entry changed)", entryRuns)
	}
	if trackRuns != 1 {
		t.Fatalf("track metadata consumer ran %d times, want 1 (same track metadata)", trackRuns)
	}
	_ = entry
}

func TestSameUIDMetadataUpdateVisible(t *testing.T) {
	a := track("a", "Alpha")
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{a}, 0, d)
	uid := m.Current.Peek().UID

	trackRuns := 0
	title := ui.NewMemo(func() string {
		trackRuns++
		return m.Track.Get().Track.Title
	})
	entryRuns := 0
	entry := ui.NewMemo(func() Entry {
		entryRuns++
		return m.Current.Get()
	})
	if got := title.Get(); got != "Alpha" {
		t.Fatalf("initial title = %q", got)
	}
	entry.Get()

	updated := a
	updated.Title = "Alpha (Remastered)"
	p.Retagged([]media.Track{updated})
	st := h.waitFor("retagged", func(s player.State) bool {
		cur, ok := s.Current()
		return ok && cur.Track.Title == "Alpha (Remastered)"
	})
	d.drain()
	if got := m.Current.Peek().UID; got != uid {
		t.Fatalf("UID changed to %q, want %q", got, uid)
	}
	cur, _ := st.Current()
	if cur.UID != uid {
		t.Fatalf("player UID %q, want %q", cur.UID, uid)
	}
	if got := title.Get(); got != "Alpha (Remastered)" {
		t.Fatalf("title = %q, want updated metadata", got)
	}
	if trackRuns != 2 {
		t.Fatalf("track consumer ran %d times, want 2", trackRuns)
	}
	if got := entry.Get(); got.UID != uid {
		t.Fatalf("entry = %+v, want same UID", got)
	}
	if entryRuns != 1 {
		t.Fatalf("entry consumer ran %d times, want 1 (same UID)", entryRuns)
	}
}

func TestProgressCoalescesWithoutWakingOtherConsumers(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{track("a", "Alpha"), track("b", "Beta")}, 0, d)

	trackRuns := 0
	trackMemo := ui.NewMemo(func() string {
		trackRuns++
		return m.Track.Get().Track.Title
	})
	queueRuns := 0
	queueMemo := ui.NewMemo(func() int {
		queueRuns++
		return m.Queue.Get().Index
	})
	entryRuns := 0
	entryMemo := ui.NewMemo(func() Entry {
		entryRuns++
		return m.Current.Get()
	})
	trackMemo.Get()
	queueMemo.Get()
	entryMemo.Get()
	if trackRuns != 1 || queueRuns != 1 || entryRuns != 1 {
		t.Fatalf("baseline runs track=%d queue=%d entry=%d", trackRuns, queueRuns, entryRuns)
	}

	postsBefore := d.postCount()
	for i := 1; i <= 100; i++ {
		p.Time(time.Duration(i)*10*time.Millisecond, 180*time.Second)
	}
	h.waitPending()
	if got := d.postCount() - postsBefore; got != 1 {
		t.Fatalf("100 progress updates posted %d UI tasks, want 1 coalesced task", got)
	}
	d.drain()
	if got := m.Position.Peek(); got != time.Second {
		t.Fatalf("final Position = %v, want 1s", got)
	}
	if trackRuns != 1 || queueRuns != 1 || entryRuns != 1 {
		t.Fatalf("progress woke consumers track=%d queue=%d entry=%d, want 1 each", trackRuns, queueRuns, entryRuns)
	}
}

func TestSeekUpdatesPositionAndRevision(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{track("a", "Alpha")}, 0, d)
	rev := m.SeekRevision.Peek()
	m.Seek(30 * time.Second)
	h.waitFor("seek applied", func(s player.State) bool { return s.Position == 30*time.Second })
	d.drain()
	if got := m.Position.Peek(); got != 30*time.Second {
		t.Fatalf("Position = %v, want 30s", got)
	}
	if got := m.SeekRevision.Peek(); got <= rev {
		t.Fatalf("SeekRevision = %d, want > %d", got, rev)
	}
	found := false
	for _, c := range h.stream.callsCopy() {
		if c == "seek" {
			found = true
		}
	}
	if !found {
		t.Fatal("stream.Seek was not called")
	}
}

func TestQueueUpdateDoesNotRearmTrackMetadata(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{track("a", "Alpha"), track("b", "Beta")}, 0, d)

	queueRuns := 0
	queueSize := ui.NewMemo(func() int {
		queueRuns++
		return len(m.Queue.Get().Items)
	})
	trackRuns := 0
	title := ui.NewMemo(func() string {
		trackRuns++
		return m.Track.Get().Track.Title
	})
	if queueSize.Get() != 2 || title.Get() != "Alpha" {
		t.Fatal("unexpected initial queue/title")
	}
	p.Enqueue([]media.Track{track("c", "Gamma")})
	st := h.waitFor("queue grew", func(s player.State) bool { return len(s.Queue) == 3 })
	d.drain()
	if got := queueSize.Get(); got != 3 || queueRuns != 2 {
		t.Fatalf("queue size = %d runs = %d, want 3 and 2", got, queueRuns)
	}
	if trackRuns != 1 {
		t.Fatalf("queue update ran track metadata consumer %d times, want 1", trackRuns)
	}
	if got := m.Queue.Peek().Items[2].Track.Title; got != "Gamma" {
		t.Fatalf("new queue entry title = %q, want Gamma (state len %d)", got, len(st.Queue))
	}
}

func TestErrorIsPublished(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{}, func(s *uiServices) {
		s.streamErr = errors.New("no stream")
	})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	// Load a track but let it never sound, so a stream error fails at once
	// instead of retrying after a played stream breaks off.
	p.PlayTracks([]media.Track{track("a", "Alpha")}, 0)
	select {
	case <-h.stream.loaded:
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not load")
	}
	h.waitPending()
	d.drain()
	p.Error("decoder failed")
	st := h.waitFor("error state", func(s player.State) bool { return s.Error != "" })
	d.drain()
	if got := m.Error.Peek(); got == "" || got != st.Error {
		t.Fatalf("Error signal = %q, state = %q", got, st.Error)
	}
}

func TestCloseDropsLateTasksAndIsIdempotent(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{track("a", "Alpha")}, 0, d)

	beforePos := m.Position.Peek()
	postsBefore := d.postCount()
	// A progress event schedules a task, then the model closes before the
	// UI thread runs it.
	p.Time(20*time.Second, 180*time.Second)
	h.waitPending()
	if d.postCount() == postsBefore {
		t.Fatal("expected a posted flush task")
	}
	m.Close()
	m.Close()
	d.drain()
	if got := m.Position.Peek(); got != beforePos {
		t.Fatalf("late task changed Position to %v after Close (was %v)", got, beforePos)
	}

	postsAfterClose := d.postCount()
	p.Time(40*time.Second, 180*time.Second)
	h.waitPending()
	if got := d.postCount(); got != postsAfterClose {
		t.Fatalf("closed model posted %d tasks", got-postsAfterClose)
	}
	d.drain()
	if got := m.Position.Peek(); got != beforePos {
		t.Fatalf("Position changed after Close: %v -> %v", beforePos, got)
	}
}

func TestRepeatedMountAndUnmount(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{Tracks: []media.Track{track("a", "Alpha")}, Index: 0})
	d := &queueDispatch{}
	var old *Model
	for i := 0; i < 8; i++ {
		m := New(p, d.Post)
		if !m.Current.Peek().Present {
			t.Fatalf("mount %d: no current entry", i)
		}
		if old != nil {
			old.Close()
		}
		old = m
	}
	// Only the still-mounted model receives the next update.
	last := old
	before := last.Position.Peek()
	postsBefore := d.postCount()
	p.Time(7*time.Second, 180*time.Second)
	h.waitPending()
	if got := d.postCount() - postsBefore; got != 1 {
		t.Fatalf("after remount, one update posted %d tasks, want 1 (no duplicate subscriptions)", got)
	}
	d.drain()
	if got := last.Position.Peek(); got != before+7*time.Second {
		t.Fatalf("mounted model Position = %v, want %v", got, before+7*time.Second)
	}
	last.Close()
	last.Close()
}
