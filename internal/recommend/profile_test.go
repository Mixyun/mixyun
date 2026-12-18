package recommend

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func testTrack(id, title, artist, genre string) media.Track {
	return media.Track{
		ID:      id,
		Title:   title,
		Artists: []media.Ref{{Name: artist}},
		Genre:   genre,
	}
}

func TestProfileSignalsAreFlags(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	track := testTrack("sp:1", "Song", "Artist", "pop")
	p := NewProfile()

	if err := p.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	before := p.Snapshot(at).Track(track)
	if !before.Liked || before.Score <= 0 {
		t.Fatalf("like not recorded: %+v", before)
	}
	// Recording the same flag again changes nothing.
	if err := p.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if after := p.Snapshot(at).Track(track); after.Score != before.Score {
		t.Fatalf("like recorded twice changed score: %v -> %v", before.Score, after.Score)
	}

	// A dislike takes the like back.
	if err := p.Record(track, SignalDislike, at); err != nil {
		t.Fatal(err)
	}
	disliked := p.Snapshot(at).Track(track)
	if disliked.Liked || !disliked.Disliked || disliked.Score >= 0 {
		t.Fatalf("dislike did not replace like: %+v", disliked)
	}
	if !p.IsDisliked(track.ID) {
		t.Fatal("IsDisliked false after dislike")
	}

	// A favorite takes the dislike back again.
	if err := p.Record(track, SignalFavorite, at); err != nil {
		t.Fatal(err)
	}
	fav := p.Snapshot(at).Track(track)
	if fav.Disliked || !fav.Favorite || fav.Score <= 0 {
		t.Fatalf("favorite did not replace dislike: %+v", fav)
	}
	if p.IsDisliked(track.ID) {
		t.Fatal("IsDisliked true after favorite")
	}
}

func TestProfileUnknownSignalFails(t *testing.T) {
	p := NewProfile()
	track := testTrack("sp:1", "Song", "Artist", "pop")
	if err := p.Record(track, Signal("nope"), time.Now()); err == nil {
		t.Fatal("unknown signal accepted")
	}
	if err := p.Undo(track, Signal("nope"), time.Now()); err == nil {
		t.Fatal("unknown signal accepted by Undo")
	}
}

func TestProfileDecaysShortTermFasterThanLong(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	track := testTrack("sp:1", "Song", "Artist", "pop")
	p := NewProfile()
	if err := p.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}

	week := p.Snapshot(at.Add(ShortHalfLife)).Track(track)
	if math.Abs(week.Short-1) > 1e-6 {
		t.Fatalf("short term after one half-life = %v, want 1", week.Short)
	}
	if week.Long <= 1.9 {
		t.Fatalf("long term decayed too fast: %v", week.Long)
	}
	if want := 0.6*week.Long + 0.4*week.Short; math.Abs(week.Score-want) > 1e-9 {
		t.Fatalf("score %v, want %v", week.Score, want)
	}

	// The artist and genre carry the same signal as the track.
	if aff := p.Snapshot(at).Artist("Artist"); math.Abs(aff-2) > 1e-9 {
		t.Fatalf("artist affinity = %v, want 2", aff)
	}
	if aff := p.Snapshot(at).Genre("pop"); math.Abs(aff-2) > 1e-9 {
		t.Fatalf("genre affinity = %v, want 2", aff)
	}
	if !p.Snapshot(at).HasArtist("artist") || !p.Snapshot(at).HasGenre("POP") {
		t.Fatal("known artist or genre not reported case-insensitively")
	}
}

func TestProfileUndoTakesSignalsBack(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	track := testTrack("sp:1", "Song", "Artist", "pop")
	p := NewProfile()
	for range 2 {
		if err := p.Record(track, SignalComplete, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Record(track, SignalSkip, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Undo(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Undo(track, SignalSkip, at); err != nil {
		t.Fatal(err)
	}
	got := p.Snapshot(at).Track(track)
	if got.Liked || got.Plays != 2 || got.Skips != 0 {
		t.Fatalf("after undo: %+v", got)
	}
	if err := p.Undo(track, SignalComplete, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Undo(track, SignalComplete, at); err != nil {
		t.Fatal(err)
	}
	// All signals are gone, so the track is forgotten and its entities
	// drop back to zero.
	if !p.Snapshot(at).Empty() {
		t.Fatalf("profile not empty after undoing everything: %+v", p.Summary(at))
	}
	// Undoing a signal the track never had does nothing.
	if err := p.Undo(track, SignalFavorite, at); err != nil {
		t.Fatal(err)
	}
	if !p.Snapshot(at).Empty() {
		t.Fatal("undo of absent signal changed the profile")
	}
}

func TestProfileDislikeToggleAndForget(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := testTrack("sp:1", "One", "Artist A", "pop")
	b := testTrack("sp:2", "Two", "Artist B", "rock")
	p := NewProfile()
	if err := p.Record(a, SignalComplete, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Record(b, SignalComplete, at); err != nil {
		t.Fatal(err)
	}

	if err := p.SetDisliked(a, true, at); err != nil {
		t.Fatal(err)
	}
	if !p.Snapshot(at).Disliked(a) || p.Snapshot(at).Disliked(b) {
		t.Fatal("SetDisliked(true) wrong")
	}
	if err := p.SetDisliked(a, false, at); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot(at).Disliked(a) {
		t.Fatal("SetDisliked(false) left the dislike")
	}

	// Forgetting a track drops it without touching the other one.
	if err := p.ForgetTrack(a.ID); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot(at).Track(a).Plays != 0 {
		t.Fatalf("forgotten track still known: %+v", p.Snapshot(at).Track(a))
	}
	if p.Snapshot(at).Track(b).Plays != 1 {
		t.Fatal("forgetting one track touched another")
	}

	if err := p.ForgetArtist("Artist B"); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot(at).HasArtist("Artist B") {
		t.Fatal("artist not forgotten")
	}
	if err := p.ForgetGenre("pop"); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot(at).HasGenre("pop") {
		t.Fatal("genre not forgotten")
	}

	if err := p.Clear(); err != nil {
		t.Fatal(err)
	}
	if !p.Snapshot(at).Empty() {
		t.Fatal("Clear left signals behind")
	}
}

func TestProfileSummaryOrdersStrongestFirst(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	strong := testTrack("sp:1", "Strong", "Loved", "pop")
	weak := testTrack("sp:2", "Weak", "Meh", "rock")
	p := NewProfile()
	if err := p.Record(strong, SignalFavorite, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Record(weak, SignalComplete, at); err != nil {
		t.Fatal(err)
	}
	summary := p.Summary(at)
	if len(summary) == 0 {
		t.Fatal("empty summary")
	}
	for i := 1; i < len(summary); i++ {
		if summary[i].Score > summary[i-1].Score {
			t.Fatalf("summary not ordered by score: %+v", summary)
		}
	}
	found := false
	for _, entry := range summary {
		if entry.Kind == "track" && entry.Key == "sp:1" && entry.Favorite {
			found = true
		}
		if entry.Kind == "track" && entry.Key == "sp:2" && entry.Favorite {
			t.Fatalf("weak track marked favorite: %+v", entry)
		}
	}
	if !found {
		t.Fatalf("strong track missing from summary: %+v", summary)
	}
	if summary[0].Score != 3 {
		t.Fatalf("strongest score = %v, want the favorite's 3", summary[0].Score)
	}
}

func TestProfilePersistsAcrossOpens(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "recommend.json")
	track := testTrack("sp:1", "Song", "Artist", "pop")
	p, err := OpenProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Snapshot(at).Empty() {
		t.Fatal("new profile not empty")
	}
	if err := p.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Snapshot(at).Track(track)
	if !got.Liked || got.Score != p.Snapshot(at).Track(track).Score {
		t.Fatalf("reloaded profile differs: %+v", got)
	}
}

func TestOpenProfileMovesCorruptFileAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recommend.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := OpenProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Snapshot(time.Now()).Empty() {
		t.Fatal("corrupt profile was not empty")
	}
	if _, err := os.Stat(path + ".broken"); err != nil {
		t.Fatalf("corrupt file not moved aside: %v", err)
	}
}

func TestNilProfileIsSafe(t *testing.T) {
	var p *Profile
	at := time.Now()
	track := testTrack("sp:1", "Song", "Artist", "pop")
	if err := p.Record(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Undo(track, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if p.IsDisliked(track.ID) {
		t.Fatal("nil profile dislikes a track")
	}
	if !p.Snapshot(at).Empty() {
		t.Fatal("nil profile snapshot not empty")
	}
	if p.Summary(at) != nil {
		t.Fatal("nil profile has a summary")
	}
}
