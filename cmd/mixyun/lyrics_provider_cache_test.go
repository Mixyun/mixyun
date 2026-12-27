package main

import (
	"context"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestNowPlayingReplacesTranslationWithLyricsProvider(t *testing.T) {
	s := newTestShell(t)
	disableBuiltinLyricsSources(t, s)
	prefs := s.svc.Preferences.Get()
	for i := range prefs.LyricsSources {
		prefs.LyricsSources[i].Off = prefs.LyricsSources[i].Key != settings.LyricsLRCLIB
	}
	if _, err := s.svc.Preferences.Set(prefs); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.set.LyricsTranslate = []string{"es"}
	s.set.LyricsTranslateTo = "en"
	s.panel = ""
	s.refreshChrome()

	register := func(original, translation string) {
		t.Cleanup(s.a.RegisterLyricsProvider(app.LyricsProvider{
			ID: settings.LyricsLRCLIB, Name: "Fixture",
			Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
				return lyrics.Lyrics{Synced: true, Language: "es", Lines: []lyrics.Line{
					{Text: original, Translation: translation},
					{TimeMs: 4000, Text: "La noche llega", Translation: "The night is coming"},
				}}, nil
			},
		}))
	}
	const oldTranslation = "The morning sky is clear"
	const newTranslation = "The sun shines on the sea"
	register("El cielo está claro", oldTranslation)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 940, 620)
	show(s, tt, "/now-playing")
	waitText(t, s, tt, oldTranslation)

	register("El sol brilla sobre el mar", newTranslation)
	tt.Frame()
	waitText(t, s, tt, "El sol brilla sobre el mar")
	if tt.HasText(oldTranslation) {
		t.Fatal("the replacement lyrics show the previous provider's translation")
	}
	waitText(t, s, tt, newTranslation)
}

func TestRefreshedLyricsInvalidateDerivedText(t *testing.T) {
	s := newTestShell(t)
	track := testTracks[0]
	key := "lyrics:" + track.ID
	old := lyrics.Lyrics{Language: "ja", Lines: []lyrics.Line{{Text: "春", Translation: "Spring"}}}
	s.loads[key] = &loaded[lyrics.Lyrics]{done: true, value: old}
	derived := []string{s.translationKey(track, "en"), romajiKey(track), romanizedKey(track, "ja")}
	for _, key := range derived {
		s.loads[key] = &loaded[string]{done: true, value: "Spring"}
	}
	other := romajiKey(testTracks[1])
	s.loads[other] = &loaded[string]{done: true}
	refresh := func(lines []lyrics.Line) {
		t.Helper()
		s.refetch(key)
		load := fetch(s, key, func(context.Context) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{Language: old.Language, Lines: lines}, nil
		})
		want := load.asks
		waitFor(t, s, func() bool { return load.answers == want })
	}
	refresh([]lyrics.Line{{Text: "春", Translation: "Spring"}})
	for _, key := range derived {
		if s.loads[key] == nil {
			t.Errorf("unchanged lyrics dropped %q", key)
		}
	}
	refresh([]lyrics.Line{{Text: "春", Translation: "Springtime"}})
	for _, key := range derived {
		if s.loads[key] != nil {
			t.Errorf("updated lyrics kept %q", key)
		}
	}
	if s.loads[other] == nil {
		t.Fatal("refresh dropped another track's romaji")
	}
}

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
