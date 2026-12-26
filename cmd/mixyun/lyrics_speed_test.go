package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestSungWordsSpeedWithOffsets(t *testing.T) {
	// Keep a visible part of the timed word even without a Hangul fallback font.
	lines := []lyrics.Line{
		{TimeMs: 1000, Text: "종이 배 Boat", Words: []lyrics.Word{word("종이", 1000, 2000), word("배 Boat", 2000, 3000)}},
		{TimeMs: 60000, Text: "바다"},
	}
	s := newTestShell(t)
	ly := lyrics.Lyrics{Synced: true, Source: "Unison", Language: "ko", Lines: lines}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: ly}
	s.set.LyricsRomanize = map[string]string{"ko": settings.RomanizeUnder}
	s.set.LyricsOffset = 200
	s.svc.Catalog.SetLyricsOffset(testTracks[0], ly, ms(150))
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	s.p.Time(ms(1200), 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == ms(1200) })
	tt := testerOf(t, s, 1280, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	show(s, tt, "/now-playing")
	for deadline := time.Now().Add(10 * time.Second); !tt.HasText("jongi bae Boat") && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		s.drain()
		tt.Frame()
	}
	s.p.Time(ms(1300), 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == ms(1300) })
	tt.Frame()
	tt.Advance(ms(200))
	check := func(want bool) {
		t.Helper()
		sub := max(s.lk.bodySize(), s.lyricsView.pageLayout.size*0.5)
		for text, r := range map[string]ui.Rect{
			"배 Boat":   wordsAt(t, s, tt, "종이 배 Boat", "종이", "배 Boat")[1],
			"bae Boat": wordsOf(t, s, tt, sub, 400, "jongi bae Boat", "jongi", "bae Boat")[1],
		} {
			if got := inkIn(tt.Image(), r, s.lk.accent); (got > 0) != want {
				t.Errorf("%s: last word has %d accent pixels, want lit=%v, bounds=%v", text, got, want, r)
			}
		}
	}
	// Before: 1300 + 200 elapsed + 150 per track + 200 global = 1850 ms.
	check(false)
	st := s.svc.Preferences.Get()
	st.SongSpeed = 2
	s.p.SettingsChanged(st)
	s.settle(t, func(state player.State) bool { return state.Speed == 2 })
	tt.Frame()
	// Only the global output delay scales: 1300 + 200 + 150 + 400 = 2050 ms.
	check(true)
	if got := s.lyricsShift(testTracks[0], ly); got != ms(550) {
		t.Errorf("at 2×: shift = %v, want 550ms", got)
	}
}
