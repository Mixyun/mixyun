package library

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/media"
)

// TestSwap puts a library merged elsewhere, as a sync merges it, in place
// of the library: only while the file holds what the sync read.
func TestSwap(t *testing.T) {
	dir := t.TempDir()
	l := openIn(t, dir)
	if err := l.SetLiked(media.Track{ID: "a"}, true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "library.json")
	was, _ := os.ReadFile(path)
	v := l.Version()
	ok, err := l.Swap(was, []byte(`{"liked": [{"id": "b"}, {"id": "a"}], "disliked": [{"id": "c"}]}`))
	if err != nil || !ok {
		t.Fatalf("Swap = %v, %v", ok, err)
	}
	if !l.IsLiked("b") || !l.IsDisliked("c") || l.Version() == v {
		t.Error("the library didn't take the swap in")
	}
	// The library changed since: the swap waits for the sync to merge
	// again.
	if ok, err := l.Swap(was, []byte(`{"liked": []}`)); ok || err != nil {
		t.Errorf("a swap over a change went through: %v, %v", ok, err)
	}
	if !l.IsLiked("b") {
		t.Error("a refused swap changed the library")
	}
	now, _ := os.ReadFile(path)
	if _, err := l.Swap(now, []byte(`{broken`)); err == nil {
		t.Error("a swap that doesn't read went through")
	}
}

func TestSwapPlays(t *testing.T) {
	dir := t.TempDir()
	l := openIn(t, dir)
	clockFrom(l, time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local))
	if err := l.RecordPlay(media.Track{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, playLogName)
	was, _ := os.ReadFile(path)
	other := `{"at":"2026-12-01T08:00:00Z","id":"b"}` + "\n"
	ok, err := l.SwapPlays(was, append([]byte(other), was...))
	if err != nil || !ok {
		t.Fatalf("SwapPlays = %v, %v", ok, err)
	}
	if got := loggedIDs(l); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("the log holds %v, want [b a]", got)
	}
	if err := l.RecordPlay(media.Track{ID: "c"}); err != nil {
		t.Fatal(err)
	}
	if got := loggedIDs(openIn(t, dir)); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Errorf("after a restart, the log holds %v, want [b a c]", got)
	}
	if ok, _ := l.SwapPlays(was, []byte(other)); ok {
		t.Error("a swap over a play went through")
	}
}

func TestPositionsSwap(t *testing.T) {
	p, path := openPositions(t)
	p.Keep(episode("e"), 10*time.Minute, 0)
	// A change that waits to be written refuses a swap.
	if ok, _ := p.Swap(nil, []byte(`{}`)); ok {
		t.Error("a swap over a change not written went through")
	}
	if err := p.Flush(); err != nil {
		t.Fatal(err)
	}
	was, _ := os.ReadFile(path)
	v := p.Version()
	ok, err := p.Swap(was, []byte(`{"f": {"track": {"id": "f"}, "positionMs": 60000, "updated": "2026-12-01T09:00:00Z"}}`))
	if err != nil || !ok {
		t.Fatalf("Swap = %v, %v", ok, err)
	}
	if _, ok := p.Get("e"); ok {
		t.Error("the place the swap left out stays")
	}
	if pos, ok := p.Get("f"); !ok || pos.PositionMs != 60000 || p.Version() == v {
		t.Errorf("the swap's place is %+v, %v", pos, ok)
	}
}
