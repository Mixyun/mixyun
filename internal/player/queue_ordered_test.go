package player

import (
	"slices"
	"testing"
)

// TestPlayTracksOrderedKeepsPageOrder plays a video from its second page
// with shuffle on: the pages stay in order, from the chosen one, and the
// user's shuffle stays on.
func TestPlayTracksOrderedKeepsPageOrder(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	h.p.PlayTracksOrdered(tracks("p1", "p2", "p3"), 1)
	h.wait("p2 playing", playing("p2"))
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"p1", "p2", "p3"}) {
		t.Fatalf("queue %v, want the pages in order", got)
	}
	if st := h.p.State(); st.Index != 1 || !st.Shuffle {
		t.Fatalf("state %+v, want index 1 with shuffle still on", st)
	}
}

// TestPlayTracksOrderedWhenStale keeps a late ordered play from replacing a
// play asked since.
func TestPlayTracksOrderedWhenStale(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	var stale string
	h.on(func(p *Player) { cur, _ := p.State().Current(); stale = cur.UID })
	h.p.PlayTracks(tracks("b"), 0)
	h.wait("b playing", playing("b"))
	h.p.PlayTracksOrderedWhen(stale, tracks("p1", "p2"), 1)
	h.on(func(*Player) {})
	if st := h.p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != "yt:b" {
		t.Fatalf("late ordered play replaced the newer one: %+v", st)
	}
}

// TestPlayTracksOrderedRestartContinues keeps an ordered video's pages in
// page order through a restart and carries on to the next page.
func TestPlayTracksOrderedRestartContinues(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	h.p.PlayTracksOrdered(tracks("p1", "p2", "p3"), 1)
	h.wait("p2 playing", playing("p2"))
	var saved Saved
	h.on(func(p *Player) { saved = savedOf(p.s, p.unshuffled, p.played) })
	if saved.Index != 1 || len(saved.Tracks) != 3 || saved.Tracks[1].ID != "yt:p2" || !saved.Shuffle {
		t.Fatalf("saved %+v", saved)
	}
	r := newHarness(t, saved)
	r.p.Play()
	r.wait("p2 playing after restart", playing("p2"))
	if got := queueIDs(r.p.State()); !slices.Equal(got, []string{"p1", "p2", "p3"}) {
		t.Fatalf("restored queue %v", got)
	}
	r.p.Ended()
	r.wait("p3 playing after restart", playing("p3"))
	if st := r.p.State(); st.Index != 2 || !st.Shuffle {
		t.Fatalf("continued %+v", st)
	}
}
