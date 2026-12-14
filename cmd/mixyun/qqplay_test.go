package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// testQQMIDs are the MIDs of two recordings of one title: QQ Music tells
// them apart, and so does a play.
const (
	testQQMID  = "003OUlho2HcRHC"
	testQQMID2 = "001aBcDe2FgHiJ"
)

// swapQQLookup gives the test a fake of the access question a QQ Music
// play asks, and puts the real one back after.
func swapQQLookup(t *testing.T, fn func(context.Context, string) (media.Track, error)) {
	t.Helper()
	old := qqLookup
	qqLookup = fn
	t.Cleanup(func() { qqLookup = old })
}

// waitNotes waits for the window to show a note, or fails.
func waitNotes(t *testing.T, s *shell) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); len(s.notes) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the window showed no note")
		}
		s.drain()
		time.Sleep(5 * time.Millisecond)
	}
}

// TestQQMusicRestrictedPlayKeepsQueue plays a recording anonymous listeners
// may not play: the queue keeps what it played, and the window says why.
func TestQQMusicRestrictedPlayKeepsQueue(t *testing.T) {
	s := newTestShell(t)
	var asked atomic.Bool
	var askedMID atomic.Value
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		asked.Store(true)
		askedMID.Store(mid)
		return media.Track{}, fmt.Errorf("%w (code 104003)", qqmusic.ErrRestricted)
	})
	keep := testTracks[0]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })

	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playTracks([]media.Track{qq}, 0)
	waitNotes(t, s)

	if !asked.Load() || askedMID.Load() != testQQMID {
		t.Fatalf("QQ Music was asked for %v, not %q alone", askedMID.Load(), testQQMID)
	}
	st := s.p.State()
	if len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("the queue was replaced by a song that can't play: %+v", st.Queue)
	}
	if got := s.notes[0].Message; !strings.Contains(got, "restricted") {
		t.Fatalf("the window's note is %q", got)
	}
	if !s.notes[0].Error {
		t.Errorf("the note of a refused play isn't an error: %+v", s.notes[0])
	}
}

// TestQQMusicPlayablePlayPlays plays a recording anonymous listeners may
// play: it replaces the queue once QQ Music says so.
func TestQQMusicPlayablePlayPlays(t *testing.T) {
	s := newTestShell(t)
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic, Title: "春日影"}, nil
	})
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "春日影"}
	s.playTracks([]media.Track{qq}, 0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 && st.Queue[0].Track.ID == qq.ID })
	if len(s.notes) != 0 {
		t.Errorf("a playable song was told of as a problem: %+v", s.notes)
	}
}

// TestQQMusicPlayAsksOnce keeps the question to the song played, not to
// every song of the list it came from.
func TestQQMusicPlayAsksOnce(t *testing.T) {
	s := newTestShell(t)
	var asked atomic.Int32
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		asked.Add(1)
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "春日影"}
	other := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID2), Source: media.SourceQQMusic, Title: "晴天"}
	s.playTracks([]media.Track{testTracks[0], qq, other}, 1)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 3 })
	if got := asked.Load(); got != 1 {
		t.Fatalf("QQ Music was asked %d times for one play", got)
	}
}

// TestOtherSourcesPlayWithoutAsking keeps QQ Music out of the play of a
// song of another source.
func TestOtherSourcesPlayWithoutAsking(t *testing.T) {
	s := newTestShell(t)
	var asked atomic.Int32
	swapQQLookup(t, func(_ context.Context, _ string) (media.Track, error) {
		asked.Add(1)
		return media.Track{}, errors.New("asked")
	})
	s.playTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	if got := asked.Load(); got != 0 {
		t.Fatalf("QQ Music was asked %d times for other sources", got)
	}
}

// TestQQMusicLateAnswerIsStale answers an old play's question after the
// user chose another song: the old answer changes nothing, neither the
// queue nor the notes.
func TestQQMusicLateAnswerIsStale(t *testing.T) {
	s := newTestShell(t)
	release := make(chan struct{})
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		if mid == testQQMID {
			<-release
			return media.Track{}, fmt.Errorf("%w", qqmusic.ErrRestricted)
		}
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	old := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	next := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID2), Source: media.SourceQQMusic, Title: "春日影"}
	s.playTracks([]media.Track{old}, 0)
	s.playTracks([]media.Track{next}, 0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 && st.Queue[0].Track.ID == next.ID })
	close(release)
	time.Sleep(20 * time.Millisecond)
	s.drain()
	if len(s.notes) != 0 {
		t.Fatalf("a stale answer was told of: %+v", s.notes)
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != next.ID {
		t.Fatalf("a stale answer changed the queue: %+v", st.Queue)
	}
}

func TestQQMusicLateAnswerAfterOtherSource(t *testing.T) {
	s := newTestShell(t)
	release := make(chan struct{})
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		<-release
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	old := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	next := media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "春日影"}
	s.playTracks([]media.Track{old}, 0)
	s.playTracks([]media.Track{next}, 0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 && st.Queue[0].Track.ID == next.ID })
	close(release)
	time.Sleep(20 * time.Millisecond)
	s.drain()
	if err := s.p.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.notes) != 0 {
		t.Fatalf("a stale answer was told of: %+v", s.notes)
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != next.ID {
		t.Fatalf("a stale answer changed the queue: %+v", st.Queue)
	}
}

// TestQQMusicRestrictedPlayAllKeepsQueue plays a collection that starts with
// a QQ Music recording anonymous listeners may not play: the window says
// why, and the queue keeps what it played.
func TestQQMusicRestrictedPlayAllKeepsQueue(t *testing.T) {
	s := newTestShell(t)
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		return media.Track{}, fmt.Errorf("%w (code 104003)", qqmusic.ErrRestricted)
	})
	keep := testTracks[0]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playAll([]media.Track{qq, keep}, false)
	waitNotes(t, s)
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a collection led by a song that can't play replaced the queue: %+v", st.Queue)
	}
}

// TestQQMusicRestrictedPlayAtKeepsQueue chooses a QQ Music recording of the
// queue anonymous listeners may not play: the queue keeps the entry, and
// what plays stays current.
func TestQQMusicRestrictedPlayAtKeepsQueue(t *testing.T) {
	s := newTestShell(t)
	var asked atomic.Bool
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		asked.Store(true)
		return media.Track{}, fmt.Errorf("%w (code 104003)", qqmusic.ErrRestricted)
	})
	keep := testTracks[0]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.p.Enqueue([]media.Track{qq})
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 })
	s.playAt(1)
	waitNotes(t, s)
	if !asked.Load() {
		t.Error("QQ Music was not asked before playing its song")
	}
	st := s.p.State()
	if len(st.Queue) != 2 || st.Index != 0 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a refused entry changed the queue: index %d, %+v", st.Index, st.Queue)
	}
}

// TestQQMusicDisabledPlayAsksNothing plays a QQ Music song while the user
// turned the source off: QQ Music is asked nothing, the queue stays as it
// was, and the window says so.
func TestQQMusicDisabledPlayAsksNothing(t *testing.T) {
	s := newTestShell(t)
	var asked atomic.Bool
	swapQQLookup(t, func(_ context.Context, _ string) (media.Track, error) {
		asked.Store(true)
		return media.Track{}, nil
	})
	keep := testTracks[0]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.set.Customize.SourcesOff = []string{media.QQMusicSetting}
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playTracks([]media.Track{qq}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	if asked.Load() {
		t.Error("QQ Music was asked with the source off")
	}
	if len(s.notes) == 0 || !strings.Contains(s.notes[0].Message, "source disabled") {
		t.Fatalf("the window's note is %+v", s.notes)
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("the queue changed with the source off: %+v", st.Queue)
	}
}

// TestQQMusicLateAnswerAfterNextIsStale chooses a song from the queue while
// a QQ Music check is still out: the late answer changes nothing.
func TestQQMusicLateAnswerAfterNextIsStale(t *testing.T) {
	s := newTestShell(t)
	release := make(chan struct{})
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		<-release
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	keep := testTracks[0]
	s.playTracks([]media.Track{keep, testTracks[1]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playTracks([]media.Track{qq}, 0)
	s.nextTrack()
	close(release)
	time.Sleep(20 * time.Millisecond)
	s.drain()
	if err := s.p.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.notes) != 0 {
		t.Fatalf("a stale answer was told of: %+v", s.notes)
	}
	st := s.p.State()
	if len(st.Queue) != 2 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a stale answer replaced the queue: %+v", st.Queue)
	}
}

// TestQQMusicLateAnswerAfterRemoteEntryIsStale plays a QQ Music recording
// while its check is out, and lets remote control play another entry of the
// queue meanwhile, as its OpPlayEntry does: the late answer plays nothing.
func TestQQMusicLateAnswerAfterRemoteEntryIsStale(t *testing.T) {
	s := newTestShell(t)
	release := make(chan struct{})
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		<-release
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	first, second := testTracks[0], testTracks[1]
	s.playTracks([]media.Track{first, second}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playTracks([]media.Track{qq}, 0)
	uid := s.p.State().Queue[1].UID
	s.p.PlayEntry(uid)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == second.ID
	})
	close(release)
	time.Sleep(20 * time.Millisecond)
	s.drain()
	if err := s.p.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.notes) != 0 {
		t.Fatalf("a stale answer was told of: %+v", s.notes)
	}
	if st := s.p.State(); len(st.Queue) != 2 || st.Queue[len(st.Queue)-1].Track.ID != second.ID {
		t.Fatalf("a stale answer replaced the queue: %+v", st.Queue)
	}
	if cur, ok := s.p.State().Current(); !ok || cur.Track.ID != second.ID {
		t.Fatalf("a stale answer changed what plays: %+v", cur.Track)
	}
}

// TestQQMusicLateAnswerAfterRemoteNextIsStale skips through the remote, as
// an assistant's next does, while a QQ Music check is out: the late answer
// plays nothing.
func TestQQMusicLateAnswerAfterRemoteNextIsStale(t *testing.T) {
	s := newTestShell(t)
	release := make(chan struct{})
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		<-release
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	first, second := testTracks[0], testTracks[1]
	s.playTracks([]media.Track{first, second}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playTracks([]media.Track{qq}, 0)
	s.p.RemoteNext()
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == second.ID
	})
	close(release)
	time.Sleep(20 * time.Millisecond)
	s.drain()
	if err := s.p.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.notes) != 0 {
		t.Fatalf("a stale answer was told of: %+v", s.notes)
	}
	if st := s.p.State(); len(st.Queue) != 2 {
		t.Fatalf("a stale answer replaced the queue: %+v", st.Queue)
	}
	if cur, ok := s.p.State().Current(); !ok || cur.Track.ID != second.ID {
		t.Fatalf("a stale answer changed what plays: %+v", cur.Track)
	}
}

// TestQQMusicRestrictedShuffledPlayAllKeepsQueue shuffles a collection of
// one QQ Music recording anonymous listeners may not play: it is asked of,
// and refused, leaving the queue as it was.
func TestQQMusicRestrictedShuffledPlayAllKeepsQueue(t *testing.T) {
	s := newTestShell(t)
	var asked atomic.Bool
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		asked.Store(true)
		return media.Track{}, fmt.Errorf("%w (code 104003)", qqmusic.ErrRestricted)
	})
	keep := testTracks[0]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playAll([]media.Track{qq}, true)
	waitNotes(t, s)
	if !asked.Load() {
		t.Error("a shuffled collection of a QQ Music song was not asked of")
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a shuffled song that can't play replaced the queue: %+v", st.Queue)
	}
}

// TestQQMusicRestrictedPlayAllSkipsPassedOverFirst plays a collection whose
// first song is disliked, so it starts at the second, a QQ Music recording
// anonymous listeners may not play: that song is asked of, and refused,
// leaving the queue as it was.
func TestQQMusicRestrictedPlayAllSkipsPassedOverFirst(t *testing.T) {
	s := newTestShell(t)
	var asked atomic.Bool
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		asked.Store(true)
		return media.Track{}, fmt.Errorf("%w (code 104003)", qqmusic.ErrRestricted)
	})
	disliked, keep := testTracks[0], testTracks[1]
	if err := s.svc.Collection.SetDisliked(t.Context(), disliked, true); err != nil {
		t.Fatal(err)
	}
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playAll([]media.Track{disliked, qq}, false)
	waitNotes(t, s)
	if !asked.Load() {
		t.Error("QQ Music was not asked of the song the collection starts at")
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a collection that would start on a song that can't play replaced the queue: %+v", st.Queue)
	}
}

// TestQQMusicOffWhileCheckingDropsAnswer turns QQ Music off while its check
// of a play is out: the answer, which is playable, plays nothing of a
// source the user turned off, and the queue stays as it was.
func TestQQMusicOffWhileCheckingDropsAnswer(t *testing.T) {
	s := newTestShell(t)
	release := make(chan struct{})
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		<-release
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	keep := testTracks[0]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playTracks([]media.Track{qq}, 0)
	s.set.Customize.SourcesOff = []string{media.QQMusicSetting}
	close(release)
	time.Sleep(20 * time.Millisecond)
	s.drain()
	if err := s.p.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.notes) == 0 || !strings.Contains(s.notes[0].Message, "source disabled") {
		t.Fatalf("the window's note is %+v", s.notes)
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a source turned off meanwhile replaced the queue: %+v", st.Queue)
	}
}

// unknownAIPlayer is testPlayer whose app doesn't know a song's AI label
// until asked, as YouTube's check is: the track ai is labeled as made with
// AI when asked.
type unknownAIPlayer struct {
	testPlayer
	ai    string
	gate  chan struct{}
	asked chan struct{}
}

func (p unknownAIPlayer) Settings() settings.Settings {
	s := settings.Default()
	s.SkipAI = true
	return s
}

func (p unknownAIPlayer) KnownLabel(t media.Track) player.Label {
	if t.ID == p.ai {
		return player.LabelUnknown
	}
	return player.LabelNone
}

func (p unknownAIPlayer) Label(_ context.Context, t media.Track, _ bool) player.Label {
	if p.asked != nil {
		select {
		case p.asked <- struct{}{}:
		default:
		}
	}
	if p.gate != nil {
		<-p.gate
	}
	if t.ID == p.ai {
		return player.LabelAI
	}
	return player.LabelNone
}

// TestQQMusicPlayAllAfterLateAILabelKeepsQueue plays a collection whose
// first song YouTube labels as made with AI only when asked, followed by a
// QQ Music recording anonymous listeners may not play: once the label is
// known, the start is the QQ Music song, which is asked of and refused,
// leaving the queue as it was.
func TestQQMusicPlayAllAfterLateAILabelKeepsQueue(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services {
		return unknownAIPlayer{testPlayer: testPlayer{a: a}, ai: testTracks[0].ID}
	}, player.Saved{})
	var asked atomic.Bool
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		asked.Store(true)
		return media.Track{}, fmt.Errorf("%w (code 104003)", qqmusic.ErrRestricted)
	})
	keep := testTracks[2]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playAll([]media.Track{testTracks[0], qq}, false)
	waitNotes(t, s)
	if !asked.Load() {
		t.Error("QQ Music was not asked of the song the collection starts at once the label is known")
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a collection led by a passed-over song replaced the queue: %+v", st.Queue)
	}
}

// TestQQMusicPlayAllAfterLateAILabelPlaysCheckedStart plays the same
// collection when the QQ Music song may play: the collection plays from the
// entry validated, with the song the label passed over still marked.
func TestQQMusicPlayAllAfterLateAILabelPlaysCheckedStart(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services {
		return unknownAIPlayer{testPlayer: testPlayer{a: a}, ai: testTracks[0].ID}
	}, player.Saved{})
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playAll([]media.Track{testTracks[0], qq}, false)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return st.Playing && ok && cur.Track.ID == qq.ID
	})
	st := s.p.State()
	if len(st.Queue) != 2 || st.Index != 1 || st.Queue[0].Skip != player.SkipMadeWithAI {
		t.Fatalf("the collection didn't start at the entry checked: index %d, %+v", st.Index, st.Queue)
	}
}

// TestQQMusicPlayAllStalePreparationPlaysNothing chooses another play while
// a collection is preparing its labels: the preparation is stale, QQ Music
// is asked nothing of it, and what the user chose plays on.
func TestQQMusicPlayAllStalePreparationPlaysNothing(t *testing.T) {
	gate := make(chan struct{})
	labelAsked := make(chan struct{}, 1)
	s := newTestShellWith(t, nil, func(a *app.App) player.Services {
		return unknownAIPlayer{testPlayer: testPlayer{a: a}, ai: testTracks[0].ID, gate: gate, asked: labelAsked}
	}, player.Saved{})
	var asked atomic.Bool
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		asked.Store(true)
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	keep := testTracks[2]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playAll([]media.Track{testTracks[0], qq}, false)
	select {
	case <-labelAsked:
	case <-time.After(5 * time.Second):
		t.Fatal("the collection never asked the AI label")
	}
	next := testTracks[1]
	s.playTracks([]media.Track{next}, 0)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return st.Playing && ok && cur.Track.ID == next.ID && len(st.Queue) == 1
	})
	close(gate)
	time.Sleep(20 * time.Millisecond)
	s.drain()
	if err := s.p.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if asked.Load() {
		t.Error("QQ Music was asked of a stale collection")
	}
	if len(s.notes) != 0 {
		t.Fatalf("a stale collection was told of: %+v", s.notes)
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != next.ID {
		t.Fatalf("a stale collection replaced the queue: %+v", st.Queue)
	}
}

// TestQQMusicPlayAllDroppedWhenSkipSettingsChange disables skipping AI
// songs while a QQ Music collection's check is out: the preparation is
// stale, so its playable answer plays nothing and the queue stays as it was.
func TestQQMusicPlayAllDroppedWhenSkipSettingsChange(t *testing.T) {
	s := newTestShell(t)
	release := make(chan struct{})
	swapQQLookup(t, func(_ context.Context, mid string) (media.Track, error) {
		<-release
		return media.Track{ID: media.ID(media.SourceQQMusic, mid), Source: media.SourceQQMusic}, nil
	})
	keep := testTracks[0]
	s.playTracks([]media.Track{keep}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	qq := media.Track{ID: media.ID(media.SourceQQMusic, testQQMID), Source: media.SourceQQMusic, Title: "晴天"}
	s.playAll([]media.Track{qq}, false)
	s.settle(t, nil)
	prefs := s.svc.Preferences.Get()
	prefs.SkipAI = !prefs.SkipAI
	s.p.SettingsChanged(prefs)
	close(release)
	time.Sleep(20 * time.Millisecond)
	s.drain()
	if err := s.p.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.notes) != 0 {
		t.Fatalf("a stale collection was told of: %+v", s.notes)
	}
	if st := s.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("a stale collection replaced the queue: %+v", st.Queue)
	}
}
