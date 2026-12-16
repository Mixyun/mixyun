package recommend

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %.12f, want %.12f", what, got, want)
	}
}

// TestUndoAfterHalfLifeLeavesNothing takes a like back a week later: what
// it added has faded since, and taking the raw weight from the faded total
// must not leave a negative preference behind.
func TestUndoAfterHalfLifeLeavesNothing(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	track := testTrack("ne:1", "Song", "Artist", "pop")
	p := NewProfile()
	if err := p.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	later := at.Add(ShortHalfLife)
	if err := p.Undo(track, SignalLike, later); err != nil {
		t.Fatal(err)
	}
	if !p.Snapshot(later).Empty() {
		t.Errorf("profile after undoing the like a week later: %+v", p.Snapshot(later))
	}
	if summary := p.Summary(later); len(summary) != 0 {
		t.Errorf("summary after undoing the like a week later: %+v", summary)
	}
}

// TestUndoAcrossHalfLifeLeavesOtherSignals compares a profile after undoing
// one of two likes a week later with a profile that only ever had the other
// like, for the track, its artist and its genre.
func TestUndoAcrossHalfLifeLeavesOtherSignals(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	later := at.Add(ShortHalfLife)
	first := testTrack("ne:1", "One", "Artist", "pop")
	second := testTrack("ne:2", "Two", "Artist", "pop")

	undone := NewProfile()
	for _, track := range []media.Track{first, second} {
		if err := undone.Record(track, SignalLike, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := undone.Undo(first, SignalLike, later); err != nil {
		t.Fatal(err)
	}

	only := NewProfile()
	if err := only.Record(second, SignalLike, at); err != nil {
		t.Fatal(err)
	}

	got, want := undone.Snapshot(later), only.Snapshot(later)
	if got.Track(first).Score != 0 || got.Track(first).Liked {
		t.Errorf("undone track still known: %+v", got.Track(first))
	}
	near(t, "track score", got.Track(second).Score, want.Track(second).Score)
	near(t, "artist affinity", got.Artist("Artist"), want.Artist("Artist"))
	near(t, "genre affinity", got.Genre("pop"), want.Genre("pop"))
	if got.HasArtist("Artist") != want.HasArtist("Artist") || got.HasGenre("pop") != want.HasGenre("pop") {
		t.Errorf("known entities differ: %+v vs %+v", got, want)
	}
}

// TestSwitchingSignalsAtDifferentTimesLeavesOnlyTheNewOne checks that a
// dislike recorded a week after a like replaces it entirely: no share of
// the faded like stays behind.
func TestSwitchingSignalsAtDifferentTimesLeavesOnlyTheNewOne(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	later := at.Add(ShortHalfLife)
	track := testTrack("ne:1", "Song", "Artist", "pop")

	switched := NewProfile()
	if err := switched.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if err := switched.Record(track, SignalDislike, later); err != nil {
		t.Fatal(err)
	}

	only := NewProfile()
	if err := only.Record(track, SignalDislike, later); err != nil {
		t.Fatal(err)
	}

	got, want := switched.Snapshot(later), only.Snapshot(later)
	near(t, "track score", got.Track(track).Score, want.Track(track).Score)
	near(t, "track long", got.Track(track).Long, want.Track(track).Long)
	near(t, "track short", got.Track(track).Short, want.Track(track).Short)
	near(t, "artist affinity", got.Artist("Artist"), want.Artist("Artist"))
	near(t, "genre affinity", got.Genre("pop"), want.Genre("pop"))
	if got.Track(track).Liked || !got.Track(track).Disliked {
		t.Errorf("flags after switching = %+v", got.Track(track))
	}
	if got.Track(track).Score >= 0 {
		t.Errorf("dislike score = %v, want negative", got.Track(track).Score)
	}
}

// TestUndoAfterRestart undoes a signal from a profile read back from its
// file, a week after it was recorded.
func TestUndoAfterRestart(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	later := at.Add(ShortHalfLife)
	path := filepath.Join(t.TempDir(), "recommend.json")
	track := testTrack("ne:1", "Song", "Artist", "pop")

	p, err := OpenProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Undo(track, SignalLike, later); err != nil {
		t.Fatal(err)
	}
	if !reopened.Snapshot(later).Empty() {
		t.Errorf("profile after undoing across a restart: %+v", reopened.Snapshot(later))
	}
	if summary := reopened.Summary(later); len(summary) != 0 {
		t.Errorf("summary after undoing across a restart: %+v", summary)
	}
	again, err := OpenProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Snapshot(later).Empty() {
		t.Errorf("profile after the undo was saved: %+v", again.Snapshot(later))
	}
}

// TestForgetTrackLeavesOtherTracksShare records two songs of one artist
// and genre at different times, forgets the first a week later, and checks
// the artist, the genre and the other song equal a profile that only ever
// recorded the other song.
func TestForgetTrackLeavesOtherTracksShare(t *testing.T) {
	firstAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	secondAt := firstAt.Add(3 * 24 * time.Hour)
	forgetAt := firstAt.Add(ShortHalfLife)
	first := testTrack("ne:1", "One", "Artist", "pop")
	second := testTrack("ne:2", "Two", "Artist", "pop")

	p := NewProfile()
	if err := p.Record(first, SignalLike, firstAt); err != nil {
		t.Fatal(err)
	}
	if err := p.Record(first, SignalComplete, firstAt); err != nil {
		t.Fatal(err)
	}
	if err := p.Record(second, SignalComplete, secondAt); err != nil {
		t.Fatal(err)
	}
	if err := p.ForgetTrack(first.ID); err != nil {
		t.Fatal(err)
	}

	only := NewProfile()
	if err := only.Record(second, SignalComplete, secondAt); err != nil {
		t.Fatal(err)
	}

	got, want := p.Snapshot(forgetAt), only.Snapshot(forgetAt)
	if got.Track(first).Score != 0 || got.Track(first).Plays != 0 {
		t.Errorf("forgotten track still known: %+v", got.Track(first))
	}
	near(t, "other track score", got.Track(second).Score, want.Track(second).Score)
	near(t, "artist affinity", got.Artist("Artist"), want.Artist("Artist"))
	near(t, "genre affinity", got.Genre("pop"), want.Genre("pop"))
	if summary := p.Summary(forgetAt); len(summary) != 3 {
		// The other track, its artist and its genre; nothing of the first.
		t.Errorf("summary after forgetting one song = %+v", summary)
	}
}

// TestForgetUsesRecordedEntities forgets a track whose metadata has since
// changed: the artist and genre recorded with its signals lose their
// share, and the new names never gain one.
func TestForgetUsesRecordedEntities(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	recorded := testTrack("ne:1", "Song", "Old Artist", "pop")
	renamed := testTrack("ne:1", "Song", "New Artist", "rock")
	p := NewProfile()
	if err := p.Record(recorded, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if err := p.ForgetTrack(renamed.ID); err != nil {
		t.Fatal(err)
	}
	s := p.Snapshot(at)
	if !s.Empty() {
		t.Errorf("profile after forgetting with renamed metadata: %+v", s)
	}
	if s.HasArtist("New Artist") || s.HasGenre("rock") {
		t.Errorf("renamed artist or genre kept a share: %+v", s)
	}

	// Undoing with renamed metadata takes the share out the same way.
	p = NewProfile()
	if err := p.Record(recorded, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Undo(renamed, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if s := p.Snapshot(at); !s.Empty() {
		t.Errorf("profile after undoing with renamed metadata: %+v", s)
	}
}
