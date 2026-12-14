package control

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// testQQMID is the MID of a QQ Music recording of a song.
const testQQMID = "003OUlho2HcRHC"

// playingService is a control service whose player keeps one track queued,
// and whose lookup is the test's.
func playingService(t *testing.T, lookup func(context.Context, media.Source, string) (media.Track, error)) (Service, *player.Player, media.Track) {
	t.Helper()
	keep := media.Track{ID: "yt:dQw4w9WgXcQ", Source: media.SourceYouTube, Title: "Keep"}
	p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, player.Saved{Tracks: []media.Track{keep}})
	t.Cleanup(p.Close)
	svc := Service{Player: p, Settings: settings.Default, Lookup: lookup}
	return svc, p, keep
}

// TestRestrictedQQMusicPlayKeepsQueue plays a QQ Music recording anonymous
// listeners may not play: the command fails, and the queue stays as it was,
// as a terminal's play before #154 did not.
func TestRestrictedQQMusicPlayKeepsQueue(t *testing.T) {
	asked := false
	svc, p, keep := playingService(t, func(_ context.Context, source media.Source, id string) (media.Track, error) {
		asked = true
		if source != media.SourceQQMusic || id != testQQMID {
			t.Errorf("looked up %q of %q", id, source)
		}
		return media.Track{}, fmt.Errorf("%w (code 104003)", qqmusic.ErrRestricted)
	})
	_, err := svc.execute(context.Background(), Request{Command: "play", ID: media.ID(media.SourceQQMusic, testQQMID)})
	if !errors.Is(err, qqmusic.ErrRestricted) {
		t.Fatalf("error = %v", err)
	}
	if !asked {
		t.Error("QQ Music was not asked before the queue changed")
	}
	if st := p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("the queue changed for a song that can't play: %+v", st.Queue)
	}
}

// TestQQMusicPlayOffKeepsQueue plays a QQ Music recording after the user
// turned the source off: the command fails before asking, and the queue
// stays as it was.
func TestQQMusicPlayOffKeepsQueue(t *testing.T) {
	svc, p, keep := playingService(t, func(context.Context, media.Source, string) (media.Track, error) {
		t.Error("QQ Music was asked with the source off")
		return media.Track{}, nil
	})
	prefs := settings.Default()
	prefs.SourcesOff = []string{settings.SourceQQMusic}
	svc.Settings = func() settings.Settings { return prefs }
	_, err := svc.execute(context.Background(), Request{Command: "play", ID: media.ID(media.SourceQQMusic, testQQMID)})
	if err == nil || err.Error() != "source disabled" {
		t.Fatalf("error = %v", err)
	}
	if st := p.State(); len(st.Queue) != 1 || st.Queue[0].Track.ID != keep.ID {
		t.Fatalf("the queue changed with the source off: %+v", st.Queue)
	}
}
