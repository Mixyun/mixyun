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

func TestRemoteStateCarriesMediaAndMatchIdentities(t *testing.T) {
	queue := []player.Item{
		{UID: "entry-1", Track: media.Track{ID: "sp:x", Source: media.SourceSpotify, Title: "Song"}},
		{UID: "entry-2", Track: media.Track{ID: "ne:9", Source: media.SourceNetEase, Title: "Other"}},
		{UID: "entry-3", Track: media.Track{ID: "file:cGF0aA==", Source: media.SourceFile, Title: "Local"}},
		{UID: "entry-qq", Track: media.Track{ID: "qq:AbCdEf12345678", Title: "Old QQ"}},
		{UID: "entry-mismatch", Track: media.Track{ID: "ne:9", Source: media.SourceQQMusic, Title: "Mismatch"}},
	}
	match := func(t media.Track) (media.Track, bool) {
		switch t.ID {
		case "sp:x":
			return media.Track{ID: "ne:7", Source: media.SourceNetEase}, true
		case "ne:9":
			return t, true
		}
		return media.Track{}, false
	}
	got := remoteStateOfMatched(player.State{Queue: queue, Index: 0, Volume: 1}, match)
	if got.Track == nil || got.Track.ID != "sp:x" || got.Track.NeteaseID != "ne:7" || got.Track.Entry != "entry-1" {
		t.Fatalf("current track = %+v", got.Track)
	}
	if len(got.Next) != 4 {
		t.Fatalf("next tracks = %+v", got.Next)
	}
	if got.Next[0].ID != "ne:9" || got.Next[0].NeteaseID != "ne:9" || got.Next[0].Entry != "entry-2" {
		t.Errorf("NetEase next track = %+v", got.Next[0])
	}
	if got.Next[1].ID != "" || got.Next[1].NeteaseID != "" || got.Next[1].Entry != "entry-3" {
		t.Errorf("local track leaked an identity: %+v", got.Next[1])
	}
	if got.Next[2].ID != "qq:AbCdEf12345678" || got.Next[2].Entry != "entry-qq" {
		t.Errorf("ID-only QQ entry lost its media ID: %+v", got.Next[2])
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
	known.Set(map[string]media.Track{"sp:matched": {ID: "ne:5", Source: media.SourceNetEase, Title: "Song"}})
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
		want := ""
		if track.ID == "sp:matched" {
			want = "ne:5"
		}
		if got.Track.NeteaseID != want {
			t.Errorf("%s NeteaseID = %q, want %q", track.ID, got.Track.NeteaseID, want)
		}
	}
	if spy.calls != 0 {
		t.Errorf("remote state searched the network %d times", spy.calls)
	}
}
