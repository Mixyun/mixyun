package lyricssources

import (
	"context"
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestQQMusicMID(t *testing.T) {
	const mid = "003OUlho2HcRHA"
	for _, c := range []struct {
		name  string
		track media.Track
		mid   string
		ok    bool
	}{
		{"its own recording", media.Track{ID: "qq:" + mid, Source: media.SourceQQMusic}, mid, true},
		{"a queue entry of only the ID", media.Track{ID: "qq:" + mid}, mid, true},
		{"a MID that isn't one", media.Track{ID: "qq:short", Source: media.SourceQQMusic}, "", false},
		{"another source", media.Track{ID: "ne:42", Source: media.SourceNetEase}, "", false},
		{"an ID of another source", media.Track{ID: "yt:abcdefghijk", Source: media.SourceQQMusic}, "", false},
		{"no ID", media.Track{Source: media.SourceQQMusic}, "", false},
	} {
		mid, ok := QQMusicMID(c.track)
		if ok != c.ok || mid != c.mid {
			t.Errorf("%s: MID %q, %v; want %q, %v", c.name, mid, ok, c.mid, c.ok)
		}
	}
}

const qqSampleLRC = "[ti:Sample]\n[00:01.00]First line\n[00:04.50]Second line\n[00:09.25]Third line\n"

func TestParseQQMusic(t *testing.T) {
	l, ok := ParseQQMusic(qqmusic.SongLyrics{MID: "003OUlho2HcRHA", LRC: qqSampleLRC, Translation: "[00:01.00]Uno"})
	if !ok || !l.Synced || l.Source != QQMusicSource || len(l.Lines) != 3 {
		t.Fatalf("lyrics = %+v, %v", l, ok)
	}
	if l.Lines[0].Text != "First line" || l.Lines[0].TimeMs != 1000 || l.Lines[2].TimeMs != 9250 {
		t.Errorf("lines = %+v", l.Lines)
	}

	// A piece of music has no sung lines, and no lines at all.
	l, ok = ParseQQMusic(qqmusic.SongLyrics{MID: "003OUlho2HcRHA", Instrumental: true})
	if !ok || !l.Instrumental || l.Source != QQMusicSource || len(l.Lines) != 0 {
		t.Errorf("instrumental: %+v, %v", l, ok)
	}

	// A line or none shows as no lyrics: one line would never move.
	for name, lrc := range map[string]string{
		"one line": "[00:01.00]Only line",
		"nothing":  "",
		"no times": "First line\nSecond line",
	} {
		if l, ok := ParseQQMusic(qqmusic.SongLyrics{LRC: lrc}); ok {
			t.Errorf("%s: lyrics = %+v", name, l)
		}
	}
}

// qqCustomize has QQ Music on or off as on says.
func qqCustomize(on bool) settings.Customize {
	c := settings.Default().Customize
	if !on {
		c.SourcesOff = []string{settings.SourceQQMusic}
	}
	return c
}

func TestQQMusicLyrics(t *testing.T) {
	qqTrack := media.Track{ID: "qq:003OUlho2HcRHA", Source: media.SourceQQMusic, Title: "Same Title"}
	asked := ""
	fetch := func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		asked = mid
		return qqmusic.SongLyrics{MID: mid, LRC: qqSampleLRC}, nil
	}

	l, ok, err := QQMusicLyrics(context.Background(), qqTrack, qqCustomize(true), fetch)
	if err != nil || !ok || l.Source != QQMusicSource || asked != "003OUlho2HcRHA" {
		t.Errorf("on: lyrics = %+v, %v, %v; asked %q", l, ok, err, asked)
	}

	// Switched off, QQ Music isn't asked at all.
	asked = ""
	if _, ok, err := QQMusicLyrics(context.Background(), qqTrack, qqCustomize(false), fetch); ok || err != nil || asked != "" {
		t.Errorf("off: ok %v, %v; asked %q", ok, err, asked)
	}

	// A track of another source is never QQ Music's own, even with the same
	// title.
	asked = ""
	ne := media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "Same Title"}
	if _, ok, err := QQMusicLyrics(context.Background(), ne, qqCustomize(true), fetch); ok || err != nil || asked != "" {
		t.Errorf("other source: ok %v, %v; asked %q", ok, err, asked)
	}
}

// TestQQMusicLyricsPastNoLyrics tells a recording QQ Music has no lyrics of,
// and one whose answer shows no lyrics, from a failure to answer.
func TestQQMusicLyricsPastNoLyrics(t *testing.T) {
	track := media.Track{ID: "qq:003OUlho2HcRHA", Source: media.SourceQQMusic}
	for name, fetch := range map[string]func(context.Context, string) (qqmusic.SongLyrics, error){
		"no lyrics": func(context.Context, string) (qqmusic.SongLyrics, error) {
			return qqmusic.SongLyrics{}, qqmusic.ErrNoLyrics
		},
		"too few lines": func(context.Context, string) (qqmusic.SongLyrics, error) {
			return qqmusic.SongLyrics{LRC: "[00:01.00]Only line"}, nil
		},
	} {
		l, ok, err := QQMusicLyrics(context.Background(), track, qqCustomize(true), fetch)
		if ok || err != nil || len(l.Lines) != 0 {
			t.Errorf("%s: %+v, %v, %v", name, l, ok, err)
		}
	}

	// A source that couldn't be asked is a failure, which the caller may
	// show as such but never caches as the lyrics of the track.
	down := errors.New("qqmusic: QQ Music answered HTTP 429")
	if _, ok, err := QQMusicLyrics(context.Background(), track, qqCustomize(true),
		func(context.Context, string) (qqmusic.SongLyrics, error) { return qqmusic.SongLyrics{}, down }); ok || !errors.Is(err, down) {
		t.Errorf("down: ok %v, %v", ok, err)
	}
	if _, ok, err := QQMusicLyrics(context.Background(), track, qqCustomize(true),
		func(context.Context, string) (qqmusic.SongLyrics, error) {
			return qqmusic.SongLyrics{}, context.Canceled
		}); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: ok %v, %v", ok, err)
	}
}

// TestQQMusicLyricsCancelled asks with a context that ends first: no answer,
// and no lyrics kept.
func TestQQMusicLyricsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, ok, err := QQMusicLyrics(ctx, media.Track{ID: "qq:003OUlho2HcRHA", Source: media.SourceQQMusic}, qqCustomize(true),
		func(ctx context.Context, _ string) (qqmusic.SongLyrics, error) {
			return qqmusic.SongLyrics{}, ctx.Err()
		})
	if ok || !errors.Is(err, context.Canceled) {
		t.Errorf("ok %v, %v", ok, err)
	}
}
