package control

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func lyricTrack(id string) media.Track {
	return media.Track{ID: id, Source: media.SourceNetEase, Title: "Song", Artists: []media.Ref{{Name: "Artist"}}}
}

func lyricService(t *testing.T, track media.Track, posMs int64, fn func(context.Context, media.Track) (LyricSource, error)) (Service, *player.Player) {
	t.Helper()
	saved := player.Saved{Position: int(posMs)}
	if track.ID != "" {
		saved.Tracks, saved.Index = []media.Track{track}, 0
	}
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, saved)
	t.Cleanup(p.Close)
	return Service{Player: p, Settings: settings.Default, Lyrics: fn}, p
}

func tripleLines() lyrics.Lyrics {
	return lyrics.Lyrics{Synced: true, Source: "Test", Lines: []lyrics.Line{
		{TimeMs: 1000, Text: "first"}, {TimeMs: 5000, Text: "second"}, {TimeMs: 9000, Text: "third"},
	}}
}

// TestLyricsLineAtPosition reads the line sung at the player's position, with
// a lyrics offset, before the first line and past the last.
func TestLyricsLineAtPosition(t *testing.T) {
	track := lyricTrack("ne:1")
	for _, tc := range []struct {
		name     string
		posMs    int64
		offsetMs int
		line     string
		index    int
		lineTime int
	}{
		{"before first", 200, 0, "", -1, 0},
		{"in second with offset", 5200, 100, "second", 1, 5000},
		{"offset before first", 5200, -4500, "", -1, 0},
		{"on third", 9500, 0, "third", 2, 9000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := lyricService(t, track, tc.posMs, func(context.Context, media.Track) (LyricSource, error) {
				return LyricSource{Lyrics: tripleLines(), OffsetMs: tc.offsetMs}, nil
			})
			res, err := svc.execute(context.Background(), Request{Command: "lyrics"})
			if err != nil || !res.OK && res.Error != "" {
				t.Fatalf("execute: %+v %v", res, err)
			}
			l := res.Lyrics
			if l == nil || l.State != LyricSynced || !l.Synced || l.Line != tc.line ||
				l.LineIndex != tc.index || l.LineTimeMs != tc.lineTime || l.PositionMs != tc.posMs ||
				l.TrackID != track.ID || l.OffsetMs != tc.offsetMs || l.Source != "Test" {
				t.Fatalf("lyrics = %+v", l)
			}
		})
	}
}

// TestLyricsNoLineStates tells no track, instrumental, no lyrics, unsynced
// lyrics and errors apart.
func TestLyricsNoLineStates(t *testing.T) {
	track := lyricTrack("ne:1")
	plain := lyrics.Plain("one\ntwo", "Test")
	plain.Instrumental = false
	for _, tc := range []struct {
		name  string
		track media.Track
		fn    func(context.Context, media.Track) (LyricSource, error)
		want  string
		err   bool
	}{
		{"no track", media.Track{}, nil, LyricNoTrack, false},
		{"instrumental", track, func(context.Context, media.Track) (LyricSource, error) {
			return LyricSource{Lyrics: lyrics.Lyrics{Instrumental: true, Source: "QQ Music"}}, nil
		}, LyricInstrumental, false},
		{"empty", track, func(context.Context, media.Track) (LyricSource, error) {
			return LyricSource{Lyrics: lyrics.Lyrics{Source: "Test"}}, nil
		}, LyricNone, false},
		{"not found", track, func(context.Context, media.Track) (LyricSource, error) {
			return LyricSource{}, lyrics.ErrNotFound
		}, LyricNone, false},
		{"not found yet", track, func(context.Context, media.Track) (LyricSource, error) {
			return LyricSource{}, lyrics.ErrNotFoundYet
		}, LyricNone, false},
		{"unsynced", track, func(context.Context, media.Track) (LyricSource, error) {
			return LyricSource{Lyrics: plain}, nil
		}, LyricUnsynced, false},
		{"unavailable", track, func(context.Context, media.Track) (LyricSource, error) {
			return LyricSource{}, lyrics.ErrUnavailable
		}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := lyricService(t, tc.track, 100, tc.fn)
			res, err := svc.execute(context.Background(), Request{Command: "lyrics"})
			if tc.err {
				if !errors.Is(err, lyrics.ErrUnavailable) {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err != nil || res.Lyrics == nil || res.Lyrics.State != tc.want || res.Lyrics.Line != "" || res.Lyrics.LineIndex != -1 {
				t.Fatalf("lyrics = %+v, %v", res.Lyrics, err)
			}
			if tc.want == LyricNoTrack && res.Lyrics.TrackID != "" {
				t.Errorf("no track named %q", res.Lyrics.TrackID)
			}
			if tc.want == LyricInstrumental && res.Lyrics.Source != "QQ Music" {
				t.Errorf("source = %q", res.Lyrics.Source)
			}
		})
	}
}

// TestLyricsWithoutService is an error, not no lyrics.
func TestLyricsWithoutService(t *testing.T) {
	svc, _ := lyricService(t, lyricTrack("ne:1"), 0, nil)
	_, err := svc.execute(context.Background(), Request{Command: "lyrics"})
	if err == nil || err.Error() != "lyrics unavailable" {
		t.Fatalf("error = %v", err)
	}
}

// TestLyricsCanceled keeps cancellation an error so callers retry.
func TestLyricsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc, _ := lyricService(t, lyricTrack("ne:1"), 0, func(ctx context.Context, _ media.Track) (LyricSource, error) {
		return LyricSource{}, ctx.Err()
	})
	if _, err := svc.execute(ctx, Request{Command: "lyrics"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

// TestLyricsTrackChangedLateAnswer returns no line of the old track when the
// track changes while its lyrics are being asked for.
func TestLyricsTrackChangedLateAnswer(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	a, b := lyricTrack("ne:1"), lyricTrack("ne:2")
	svc, p := lyricService(t, a, 100, func(_ context.Context, got media.Track) (LyricSource, error) {
		if got.ID != a.ID {
			t.Errorf("asked for %q", got.ID)
		}
		close(entered)
		<-release
		return LyricSource{Lyrics: lyrics.Lyrics{Synced: true, Source: "Test", Lines: []lyrics.Line{
			{TimeMs: 0, Text: "old line"}, {TimeMs: 1000, Text: "old line 2"},
		}}}, nil
	})
	type answer struct {
		res Response
		err error
	}
	done := make(chan answer, 1)
	go func() {
		res, err := svc.execute(context.Background(), Request{Command: "lyrics"})
		done <- answer{res, err}
	}()
	<-entered
	p.PlayTracks([]media.Track{b}, 0)
	deadline := time.Now().Add(3 * time.Second)
	for {
		st := p.State()
		if cur, ok := st.Current(); ok && cur.Track.ID == b.ID {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("track didn't change: %+v", p.State())
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	got := <-done
	if got.err != nil || got.res.Lyrics == nil || got.res.Lyrics.State != LyricTrackChanged ||
		got.res.Lyrics.Line != "" || got.res.Lyrics.TrackID != b.ID || got.res.Lyrics.LineIndex != -1 {
		t.Fatalf("lyrics = %+v, %v", got.res.Lyrics, got.err)
	}
	if got.res.Status == nil || got.res.Status.Track == nil || got.res.Status.Track.ID != b.ID {
		t.Fatalf("status = %+v", got.res.Status)
	}
}

// TestLyricsJSONKeepsTracksArray keeps the old JSON shape, with lyrics added.
func TestLyricsJSONKeepsTracksArray(t *testing.T) {
	data, err := json.Marshal(Response{OK: true, Tracks: []Track{}, Lyrics: &Lyric{State: LyricSynced, Synced: true, Line: "line", LineIndex: 0}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"tracks":[]`) || !strings.Contains(string(data), `"lyrics":{`) {
		t.Fatalf("json = %s", data)
	}
}

// TestLyricsRequestValidation rejects arguments of other commands.
func TestLyricsRequestValidation(t *testing.T) {
	for _, r := range []Request{
		{Command: "lyrics", ID: "ne:1"},
		{Command: "lyrics", Query: "song"},
		{Command: "lyrics", Source: media.SourceNetEase},
		{Command: "lyrics", Limit: 1},
	} {
		if err := r.Validate(); err == nil {
			t.Errorf("accepted %+v", r)
		}
	}
	if err := (Request{Command: "lyrics"}).Validate(); err != nil {
		t.Fatal(err)
	}
}
