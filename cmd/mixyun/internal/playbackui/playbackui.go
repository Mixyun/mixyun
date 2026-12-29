// Package playbackui holds the reactive playback state of Mixyun's native
// interface. It turns internal/player's published State and Event contract
// into MyGo signals, written only on the UI thread through a Dispatch.
//
// The package depends on internal/player, internal/media and MyGo's public
// signal API only; it does not import cmd/mixyun or share UI state with the
// player core.
package playbackui

import (
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// Dispatch schedules fn to run on the UI thread that owns the model's
// signals. In the app this is ui.Context.Post, captured while the view is
// being built. Tests provide a queue they drain explicitly.
type Dispatch func(fn func())

// Entry identifies the current queue entry independently of its metadata.
// UID distinguishes duplicate tracks in one queue; Present is false when
// the queue has no current entry.
type Entry struct {
	Present bool
	UID     string
}

// TrackSnapshot is the metadata of the current entry. It is a separate
// signal from Entry so the same UID retagged while current is visible.
// Track is a read-only copy of the player's published entry; its slices
// and pointers must not be mutated by readers.
type TrackSnapshot struct {
	Present bool
	Track   media.Track
}

// QueueSnapshot is the queue shown by a list and the current entry's index.
// Items shares the player's published queue slice read-only: the player
// replaces rather than mutates a published queue, and a new slice means
// queue content changed. It is never copied or walked on progress-only
// updates.
type QueueSnapshot struct {
	Items   []player.Item
	Index   int
	Shuffle bool
	Repeat  player.Repeat
}

// Current returns the current entry of the queue snapshot.
func (q QueueSnapshot) Current() (player.Item, bool) {
	if q.Index < 0 || q.Index >= len(q.Items) {
		return player.Item{}, false
	}
	return q.Items[q.Index], true
}

// UpNext returns the entry a natural end plays next, matching
// player.State.UpNext without retaining the whole player State.
func (q QueueSnapshot) UpNext() (player.Item, bool) {
	if q.Repeat == player.RepeatOne {
		return q.Current()
	}
	for i := max(q.Index+1, 0); i < len(q.Items); i++ {
		if q.Items[i].Skip == "" {
			return q.Items[i], true
		}
	}
	if q.Repeat == player.RepeatAll {
		for i := 0; i <= q.Index && i < len(q.Items); i++ {
			if q.Items[i].Skip == "" {
				return q.Items[i], true
			}
		}
	}
	return player.Item{}, false
}

// VolumeState is the volume and mute state of the current output.
type VolumeState struct {
	Volume float64
	Muted  bool
	Remote bool
}

// SourceState is how the current track plays. HasSource is false until the
// player has prepared a source.
type SourceState struct {
	HasSource   bool
	Mode        player.Mode
	TrackID     string
	TrackSource media.Source
	Speed       float64
	Live        bool
	Waiting     bool
	WillPlay    bool
}

// Model is the UI-thread playback state. Its zero value is not ready; make
// one with New and call Close when the window or component unmounts.
type Model struct {
	player   *player.Player
	dispatch Dispatch
	cancel   func()
	closed   atomic.Bool
	once     sync.Once

	// mu guards pending and scheduled, touched by the player goroutine's
	// event callback and by the UI thread's flush.
	mu        sync.Mutex
	pending   uint8
	scheduled bool

	// writeMu serializes publishing and Close so no signal is written
	// after Close returns. It is held only on the UI thread.
	writeMu sync.Mutex

	// Signals consumed by independent parts of the interface.
	Current      *ui.Signal[Entry]
	Track        *ui.Signal[TrackSnapshot]
	Queue        *ui.Signal[QueueSnapshot]
	Playing      *ui.Signal[bool]
	Loading      *ui.Signal[bool]
	Buffering    *ui.Signal[bool]
	Waiting      *ui.Signal[bool]
	Error        *ui.Signal[string]
	MixAt        *ui.Signal[time.Duration]
	Position     *ui.Signal[time.Duration]
	SeekRevision *ui.Signal[uint64]
	Duration     *ui.Signal[time.Duration]
	Volume       *ui.Signal[VolumeState]
	VolumeLevel  *ui.Signal[float64] // Volume, or 0 while muted
	Source       *ui.Signal[SourceState]

	lastPresent bool
	lastUID     string
}

const (
	bitTrack    = 1 << uint(player.TrackChange)
	bitState    = 1 << uint(player.StateChange)
	bitProgress = 1 << uint(player.Progress)
	bitQueue    = 1 << uint(player.QueueChange)
	bitAll      = bitTrack | bitState | bitProgress | bitQueue
)

// New creates the model for p and immediately publishes its first snapshot
// on the calling (UI) thread. dispatch must not write signals itself; it
// schedules on the UI thread. Subscribe happens before the initial State
// read so an event between the two cannot be missed.
func New(p *player.Player, dispatch Dispatch) *Model {
	if p == nil {
		panic("playbackui: nil player")
	}
	if dispatch == nil {
		panic("playbackui: nil dispatch")
	}
	m := &Model{
		player:       p,
		dispatch:     dispatch,
		MixAt:        ui.NewSignal(time.Duration(0)),
		Current:      ui.NewSignal(Entry{}),
		Track:        ui.NewSignalFunc(TrackSnapshot{}, equalTrack),
		Queue:        ui.NewSignalFunc(QueueSnapshot{}, equalQueue),
		Playing:      ui.NewSignal(false),
		Loading:      ui.NewSignal(false),
		Buffering:    ui.NewSignal(false),
		Waiting:      ui.NewSignal(false),
		Error:        ui.NewSignal(""),
		Position:     ui.NewSignal(time.Duration(0)),
		SeekRevision: ui.NewSignal(uint64(0)),
		Duration:     ui.NewSignal(time.Duration(0)),
		Volume:       ui.NewSignal(VolumeState{}),
		VolumeLevel:  ui.NewSignal(float64(0)),
		Source:       ui.NewSignal(SourceState{}),
	}
	// Subscribe before the first snapshot read. Events delivered after this
	// point schedule a flush; a concurrent flush is serialized by writeMu
	// and publishing an unchanged snapshot wakes no reader.
	m.cancel = p.Subscribe(m.onEvent)
	m.writeMu.Lock()
	m.publish(bitAll, p.State(), true)
	m.writeMu.Unlock()
	return m
}

// Close unsubscribes and makes every already-posted or late flush a no-op.
// It is safe to call more than once and after the window has gone.
func (m *Model) Close() {
	m.once.Do(func() {
		m.closed.Store(true)
		if m.cancel != nil {
			m.cancel()
		}
		m.mu.Lock()
		m.pending = 0
		m.scheduled = false
		m.mu.Unlock()
		// Wait for a flush already running on another goroutine (tests with
		// concurrent Close) to finish before returning.
		m.writeMu.Lock()
		m.writeMu.Unlock()
	})
}

// onEvent runs on the player's goroutine and must return quickly: it only
// records the event bits and asks the UI thread to flush. Progress events
// coalesce; state, track and queue changes are preserved until flushed.
func (m *Model) onEvent(ev player.Event) {
	if m.closed.Load() {
		return
	}
	bit := uint8(1) << uint(ev)
	m.mu.Lock()
	m.pending |= bit
	post := !m.scheduled
	if post {
		m.scheduled = true
	}
	m.mu.Unlock()
	if post {
		m.dispatch(m.posted)
	}
}

// posted is the UI-thread task scheduled by onEvent.
func (m *Model) posted() {
	if m.closed.Load() {
		return
	}
	m.mu.Lock()
	if m.closed.Load() {
		m.mu.Unlock()
		return
	}
	bits := m.pending
	m.pending = 0
	m.scheduled = false
	m.mu.Unlock()
	if bits == 0 {
		return
	}
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	if m.closed.Load() {
		return
	}
	m.publish(bits, m.player.State(), false)
}

// publish writes the snapshot fields selected by bits. On a progress-only
// update it neither copies nor walks the queue, nor touches entry metadata.
func (m *Model) publish(bits uint8, st player.State, initial bool) {
	progress := bits&^bitProgress == 0
	if !progress {
		cur, ok := st.Current()
		uid := ""
		if ok {
			uid = cur.UID
		}
		entryChanged := ok != m.lastPresent || uid != m.lastUID
		m.Current.Set(Entry{Present: ok, UID: uid})
		// Metadata is compared with DeepEqual so retagging the same UID
		// (QueueChange without TrackChange) still wakes Track readers.
		if initial || bits&(bitTrack|bitQueue) != 0 || entryChanged {
			m.Track.Set(TrackSnapshot{Present: ok, Track: cur.Track})
		}
		m.lastPresent, m.lastUID = ok, uid

		if initial || bits&(bitTrack|bitState|bitQueue) != 0 {
			m.Queue.Set(QueueSnapshot{
				Items:   st.Queue,
				Index:   st.Index,
				Shuffle: st.Shuffle,
				Repeat:  st.Repeat,
			})
		}
		m.MixAt.Set(st.Mix.At)
		m.Playing.Set(st.Playing)
		m.Loading.Set(st.Loading)
		m.Buffering.Set(st.Buffering)
		m.Waiting.Set(st.Waiting)
		m.Error.Set(st.Error)
		m.Volume.Set(VolumeState{Volume: st.Volume, Muted: st.Muted, Remote: st.Remote})
		level := st.Volume
		if st.Muted {
			level = 0
		}
		m.VolumeLevel.Set(level)
		src := SourceState{Speed: st.Speed, Live: st.Live, Waiting: st.Waiting, WillPlay: st.WillPlay}
		if st.Source != nil {
			src.HasSource = true
			src.Mode = st.Source.Mode
			src.TrackID = st.Source.Track.ID
			src.TrackSource = st.Source.Track.Source
		}
		m.Source.Set(src)
	}
	m.Position.Set(st.Position)
	m.SeekRevision.Set(st.SeekRevision)
	m.Duration.Set(st.Duration)
}

func equalTrack(a, b TrackSnapshot) bool {
	if a.Present != b.Present {
		return false
	}
	if !a.Present {
		return true
	}
	// Track holds only values and slices; DeepEqual sees a metadata change
	// of the same UID. This runs only on track/queue changes, not progress.
	return reflect.DeepEqual(a.Track, b.Track)
}

func equalQueue(a, b QueueSnapshot) bool {
	if a.Index != b.Index || a.Shuffle != b.Shuffle || a.Repeat != b.Repeat || len(a.Items) != len(b.Items) {
		return false
	}
	if len(a.Items) == 0 {
		return true
	}
	// The player replaces the published queue slice on every change and
	// shares it across progress ticks, so the same head means the same
	// read-only contents.
	return &a.Items[0] == &b.Items[0]
}

// Transport commands delegate to the real player; the player resolves the
// current entry on its own goroutine when the command runs.
func (m *Model) Play()                { m.player.Play() }
func (m *Model) Pause()               { m.player.Pause() }
func (m *Model) Toggle()              { m.player.Toggle() }
func (m *Model) Next()                { m.player.Next() }
func (m *Model) Previous()            { m.player.Previous() }
func (m *Model) Seek(d time.Duration) { m.player.Seek(d) }
func (m *Model) SetVolume(v float64)  { m.player.SetVolume(v) }
func (m *Model) ToggleMute()          { m.player.ToggleMute() }
func (m *Model) ToggleShuffle()       { m.player.ToggleShuffle() }
func (m *Model) CycleRepeat()         { m.player.CycleRepeat() }

// HasCurrent reports whether Track currently holds a track, reading the
// entry signal once without subscribing.
func (m *Model) HasCurrent() bool { return m.Current.Peek().Present }

// CurrentTrack returns the current track without subscribing. Use the
// Track signal in bindings for reactive display.
func (m *Model) CurrentTrack() (media.Track, bool) {
	s := m.Track.Peek()
	return s.Track, s.Present
}
