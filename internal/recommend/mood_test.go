package recommend

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestPersonalMoodRanking(t *testing.T) {
	a := media.Track{ID: "a", Moods: []string{"calm", "calm"}}
	b := media.Track{ID: "b", Moods: []string{"calm"}}
	songs := []media.Track{{ID: "plain", Tags: []string{"calm"}}, {ID: "match", Moods: []string{"calm", "calm"}}}
	opts := RankOptions{Personal: true, LibraryLikes: []media.Track{a, a}}
	result := Rank(songs, opts)
	if result[0].Score != result[1].Score {
		t.Fatalf("duplicate like: %+v", result)
	}
	opts.LibraryLikes = append(opts.LibraryLikes, b)
	result = Rank(songs, opts)
	if result[0].Track.ID != "match" || result[0].Reason != "matches your preferred mood" || result[0].Score-result[1].Score != 0.5 {
		t.Fatalf("mood match: %+v", result)
	}
	opts.Personal = false
	result = Rank(songs, opts)
	if result[0].Score != result[1].Score {
		t.Fatal("non-personal selection used mood")
	}
}

func TestMoodFeedback(t *testing.T) {
	now := time.Now()
	p := NewProfile()
	a := media.Track{ID: "a", Moods: []string{"calm"}}
	b := media.Track{ID: "b", Moods: []string{"calm"}}
	score := func() float64 { return buildMoodAffinity(nil, nil, p.Snapshot(now), defaultKey).score(a.Moods) }
	for _, track := range []media.Track{a, a, b} {
		if err := p.Record(track, SignalSkip, now); err != nil {
			t.Fatal(err)
		}
	}
	if score() >= 0 {
		t.Fatal("skips did not lower affinity")
	}
	if err := p.Undo(b, SignalSkip, now); err != nil {
		t.Fatal(err)
	}
	if score() != 0 {
		t.Fatal("a single recording counted twice")
	}
	for _, track := range []media.Track{a, a, b} {
		if err := p.Record(track, SignalComplete, now); err != nil {
			t.Fatal(err)
		}
	}
	if score() <= 0 {
		t.Fatal("completions did not restore affinity")
	}
	if err := p.ForgetTrack(a.ID); err != nil {
		t.Fatal(err)
	}
	if score() != 0 {
		t.Fatal("forgotten track still contributes")
	}
}
