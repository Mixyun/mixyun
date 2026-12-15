package main

import (
	"context"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestLyricsLoadsEvictedOnProviderChange checks the shared desktop fetch
// path: the panel, mini panel, float and notch keep lyrics under
// "lyrics:<track id>". Registering or releasing a provider drops those
// loads so each window asks again instead of showing the old answer.
func TestLyricsLoadsEvictedOnProviderChange(t *testing.T) {
	s := newTestShell(t)
	asks := 0
	get := func(context.Context) (string, error) {
		asks++
		return "answer", nil
	}
	waitDone := func(l *loaded[string]) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !l.done; time.Sleep(time.Millisecond) {
			s.drain()
			if time.Now().After(deadline) {
				t.Fatal("the load didn't answer")
			}
		}
	}
	first := fetch(s, "lyrics:yt:1", get)
	waitDone(first)
	if asks != 1 {
		t.Fatalf("asked %d times, want 1", asks)
	}

	release := s.a.RegisterLyricsProvider(app.LyricsProvider{
		ID: "lrclib", Name: "LRCLIB",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{}, lyrics.ErrNotFound
		},
	})
	defer release()

	second := fetch(s, "lyrics:yt:1", get)
	if second == first {
		t.Fatal("the old lyrics load survived registration")
	}
	waitDone(second)
	if asks != 2 {
		t.Errorf("asked %d times after registration, want 2", asks)
	}

	// What isn't lyrics stays, as do loads of other tracks until asked.
	other := fetch(s, "other", get)
	waitDone(other)
	if again := fetch(s, "other", get); again != other {
		t.Fatal("a non-lyrics load was dropped")
	}

	before := asks
	release()
	third := fetch(s, "lyrics:yt:1", get)
	if third == second {
		t.Fatal("the old lyrics load survived release")
	}
	waitDone(third)
	if asks != before+1 {
		t.Errorf("asked %d times after release, want %d", asks, before+1)
	}
}
