package match

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func sameArtistTrack(id, title, artist string, duration int) media.Track {
	return media.Track{ID: id, Title: title, Artists: []media.Ref{{Name: artist}}, DurationMs: duration}
}

// TestPartialTitleOverlapIsNotSameRecording checks that two songs of one
// artist that share a word of their names, as "Love Story" and "Love Song",
// are never taken for one recording without stronger evidence.
func TestPartialTitleOverlapIsNotSameRecording(t *testing.T) {
	story := sameArtistTrack("sp:1", "Love Story", "Taylor Swift", 180000)
	song := sameArtistTrack("yt:1", "Love Song", "Taylor Swift", 180000)
	a := Evaluate(story, song)
	if a.Version != VerdictUncertain {
		t.Fatalf("verdict = %s, want uncertain: %+v", a.Version, a)
	}
	if a.Accepted() || SameRecording(story, song) {
		t.Fatalf("partial title overlap accepted as the same recording: %+v", a)
	}
	if a.Title >= 1 {
		t.Errorf("title score = %v, want less than 1", a.Title)
	}
	if _, v := BestVerdict(story, items(song)); v != VerdictUncertain {
		t.Errorf("BestVerdict = %s, want uncertain", v)
	}
	if _, ok := Best(story, items(song)); ok {
		t.Error("Best accepted a partial title overlap")
	}
	got := Aggregate([]SourceResults{
		{Source: media.SourceSpotify, Results: media.SearchResults{Tracks: []media.Track{story}}},
		{Source: media.SourceYouTube, Results: media.SearchResults{Tracks: []media.Track{song}}},
	})
	if len(got) != 2 {
		t.Fatalf("aggregate merged two different songs: %+v", got)
	}
	for _, g := range got {
		if len(g.Platforms) != 1 {
			t.Errorf("group %q holds %d platforms, want 1", g.Key, len(g.Platforms))
		}
	}
}

// TestSequelNumbersKeepSongsApart checks that a sequel number distinguishes
// two songs of one title, while the ways of writing the same number do not.
func TestSequelNumbersKeepSongsApart(t *testing.T) {
	first := sameArtistTrack("sp:1", "The Unforgiven", "Metallica", 180000)
	second := sameArtistTrack("yt:1", "The Unforgiven II", "Metallica", 180000)
	a := Evaluate(first, second)
	if a.Version != VerdictDifferent || a.Accepted() || SameRecording(first, second) {
		t.Fatalf("sequel accepted as the first song: %+v", a)
	}
	if a.Score >= Threshold {
		t.Errorf("sequel score = %.3f, want below threshold", a.Score)
	}
	if _, v := BestVerdict(first, items(second)); v != VerdictDifferent {
		t.Errorf("BestVerdict = %s, want different", v)
	}
	if _, ok := Best(first, items(second)); ok {
		t.Error("Best accepted a sequel")
	}
	got := Aggregate([]SourceResults{
		{Source: media.SourceSpotify, Results: media.SearchResults{Tracks: []media.Track{first}}},
		{Source: media.SourceYouTube, Results: media.SearchResults{Tracks: []media.Track{second}}},
	})
	if len(got) != 2 {
		t.Fatalf("aggregate merged a song with its sequel: %+v", got)
	}

	third := sameArtistTrack(media.PluginSourceID("test", "ne", "1"), "The Unforgiven III", "Metallica", 180000)
	if a := Evaluate(second, third); a.Version != VerdictDifferent {
		t.Errorf("second and third parts got %s, want different", a.Version)
	}

	// The same number written out another way is the same song.
	written := sameArtistTrack(media.PluginSourceID("test", "ne", "2"), "The Unforgiven, Pt. 2", "Metallica", 180000)
	if a := Evaluate(second, written); a.Version != VerdictSame || !a.Accepted() {
		t.Errorf("part written another way rejected: %+v", a)
	}
	if !SameRecording(second, written) {
		t.Error("part written another way is not the same recording")
	}
}

// TestEqualISRCBeatsPartialTitle checks that an identical ISRC still makes
// one recording of two tracks whose titles only partly overlap.
func TestEqualISRCBeatsPartialTitle(t *testing.T) {
	story := sameArtistTrack("sp:1", "Love Story", "Taylor Swift", 180000)
	story.ISRC = "USABC2400001"
	other := sameArtistTrack("yt:1", "Love Song", "Taylor Swift", 180000)
	other.ISRC = "USABC2400001"
	a := Evaluate(story, other)
	if a.Version != VerdictSame || !a.Accepted() {
		t.Fatalf("equal ISRC with partial title rejected: %+v", a)
	}
	if !SameRecording(story, other) {
		t.Error("equal ISRC not the same recording")
	}
}

// TestAggregateKeysTellRecordingsApart checks that two recordings one title
// and artist cannot tell apart, as two masters with different ISRCs, keep
// distinct keys, whatever the order of the input.
func TestAggregateKeysTellRecordingsApart(t *testing.T) {
	first := sameArtistTrack("sp:1", "Song", "Artist", 180000)
	first.Source = media.SourceSpotify
	first.ISRC = "USABC2400001"
	second := sameArtistTrack(media.PluginSourceID("test", "ne", "1"), "Song", "Artist", 180000)
	second.Source = media.PluginSource("test", "ne")
	second.ISRC = "USABC2400002"

	a := Aggregate([]SourceResults{
		{Source: media.SourceSpotify, Results: media.SearchResults{Tracks: []media.Track{first}}},
		{Source: media.PluginSource("test", "ne"), Results: media.SearchResults{Tracks: []media.Track{second}}},
	})
	b := Aggregate([]SourceResults{
		{Source: media.PluginSource("test", "ne"), Results: media.SearchResults{Tracks: []media.Track{second}}},
		{Source: media.SourceSpotify, Results: media.SearchResults{Tracks: []media.Track{first}}},
	})
	if len(a) != 2 || len(b) != 2 {
		t.Fatalf("groups = %d and %d, want 2", len(a), len(b))
	}
	keys := map[string]bool{}
	for _, g := range a {
		if keys[g.Key] {
			t.Errorf("duplicate key %q", g.Key)
		}
		keys[g.Key] = true
		if !strings.Contains(g.Key, "isrc:") {
			t.Errorf("key %q carries no ISRC", g.Key)
		}
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("keys depend on input order:\n%+v\n%+v", a, b)
	}

	// Two takes far apart in length and without an ISRC stay apart too.
	short := sameArtistTrack("sp:2", "Song", "Artist", 180000)
	long := sameArtistTrack(media.PluginSourceID("test", "ne", "2"), "Song", "Artist", 300000)
	c := Aggregate([]SourceResults{
		{Source: media.SourceSpotify, Results: media.SearchResults{Tracks: []media.Track{short}}},
		{Source: media.PluginSource("test", "ne"), Results: media.SearchResults{Tracks: []media.Track{long}}},
	})
	if len(c) != 2 {
		t.Fatalf("takes of different length merged: %+v", c)
	}
	if c[0].Key == c[1].Key {
		t.Errorf("takes of different length share key %q", c[0].Key)
	}
	d := Aggregate([]SourceResults{
		{Source: media.PluginSource("test", "ne"), Results: media.SearchResults{Tracks: []media.Track{long}}},
		{Source: media.SourceSpotify, Results: media.SearchResults{Tracks: []media.Track{short}}},
	})
	if !reflect.DeepEqual(c, d) {
		t.Errorf("keys depend on input order:\n%+v\n%+v", c, d)
	}
}

func TestRecordingKeysWithinDurationBucket(t *testing.T) {
	var tracks []media.Track
	for _, ms := range []int{216000, 224000} {
		tracks = append(tracks, sameArtistTrack(fmt.Sprint(ms), "Song", "Band", ms))
	}
	groups := Aggregate([]SourceResults{{Results: media.SearchResults{Tracks: tracks}}})
	if len(groups) != 2 || groups[0].Key == groups[1].Key {
		t.Fatalf("edits shared a group or key: %+v", groups)
	}
}
