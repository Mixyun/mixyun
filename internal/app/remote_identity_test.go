package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

func TestRemoteStateCarriesMediaIdentities(t *testing.T) {
	queue := []player.Item{
		{UID: "entry-1", Track: media.Track{ID: "sp:x", Source: media.SourceSpotify, Title: "Song"}},
		{UID: "entry-2", Track: media.Track{ID: "yt:dQw4w9WgXcQ", Source: media.SourceYouTube, Title: "Other"}},
		{UID: "entry-3", Track: media.Track{ID: "file:cGF0aA==", Source: media.SourceFile, Title: "Local"}},
		{UID: "entry-yt", Track: media.Track{ID: "yt:dQw4w9WgXcQ", Title: "Old YT"}},
		{UID: "entry-mismatch", Track: media.Track{ID: "yt:dQw4w9WgXcQ", Source: media.SourceSpotify, Title: "Mismatch"}},
	}
	got := remoteStateOf(player.State{Queue: queue, Index: 0, Volume: 1})
	if got.Track == nil || got.Track.ID != "sp:x" || got.Track.Entry != "entry-1" {
		t.Fatalf("current track = %+v", got.Track)
	}
	if len(got.Next) != 4 {
		t.Fatalf("next tracks = %+v", got.Next)
	}
	if got.Next[0].ID != "yt:dQw4w9WgXcQ" || got.Next[0].Entry != "entry-2" {
		t.Errorf("YouTube next track = %+v", got.Next[0])
	}
	if got.Next[1].ID != "" || got.Next[1].Entry != "entry-3" {
		t.Errorf("local track leaked an identity: %+v", got.Next[1])
	}
	if got.Next[2].ID != "yt:dQw4w9WgXcQ" || got.Next[2].Entry != "entry-yt" {
		t.Errorf("ID-only entry lost its media ID: %+v", got.Next[2])
	}
	if got.Next[3].ID != "" || got.Next[3].Entry != "entry-mismatch" {
		t.Errorf("mismatched source kept its media ID: %+v", got.Next[3])
	}
}

type countingSearcher struct{ calls int }

func (s *countingSearcher) Search(context.Context, string, youtube.Filter) ([]media.Item, error) {
	s.calls++
	return nil, errors.New("network search must not run while building remote state")
}

func TestRemoteStateMatchDoesNotSearch(t *testing.T) {
	a := newQuietApp(t, nil)
	known, err := store.Open(filepath.Join(t.TempDir(), "matches.json"), map[string]media.Track{})
	if err != nil {
		t.Fatal(err)
	}
	known.Set(map[string]media.Track{"sp:matched": {ID: "yt:dQw4w9WgXcQ", Source: media.SourceYouTube, Title: "Song"}})
	spy := &countingSearcher{}
	a.matcher = &match.Matcher{YouTube: spy, Known: known}
	p := a.GoPlayer()
	for _, track := range []media.Track{
		{ID: "sp:matched", Source: media.SourceSpotify, Title: "Matched", DurationMs: 2000},
		{ID: "sp:unknown", Source: media.SourceSpotify, Title: "Unknown", DurationMs: 2000},
	} {
		p.PlayTracks([]media.Track{track}, 0)
		waitPlayer(t, p, "the track "+track.ID, func(s player.State) bool {
			cur, ok := s.Current()
			return ok && cur.Track.ID == track.ID
		})
		got := remoteHost{a}.State()
		if got.Track == nil || got.Track.ID != track.ID {
			t.Fatalf("state track = %+v, want %s", got.Track, track.ID)
		}
	}
	if spy.calls != 0 {
		t.Errorf("remote state searched the network %d times", spy.calls)
	}
}
