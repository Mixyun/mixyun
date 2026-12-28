package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestNowPlayingMultilingual(t *testing.T) {
	// The Latin cue keeps the pixel check meaningful without a CJK fallback font.
	const original = "Morning / 朝の駅で小さな青い傘を開いて、雨の向こうに海を探した"
	const latin = "Morning / asa no eki de chiisana aoi kasa o hiraite, ame no mukou ni umi o sagashita"
	const meaning = "At the morning station I opened a little blue umbrella and looked for the sea beyond the rain."
	lines := []lyrics.Line{
		{TimeMs: 0, Text: "列车经过，站台上的灯一盏一盏亮了起来"},
		{TimeMs: 10000, Text: original, Words: []lyrics.Word{word("Morning / 朝の駅で", 10000, 11000), word("小さな青い傘を開いて、", 11000, 12000), word("雨の向こうに", 12000, 13000), word("海を探した", 13000, 14000)}},
		{TimeMs: 15000, Text: "The platform slowly fills with light"},
		{TimeMs: 20000, Text: "風が吹いた"},
	}
	for _, tc := range []struct {
		theme string
		w, h  int
		scale float64
	}{{"mix", 1440, 900, 1}, {"daylight", 1440, 900, 1}, {"mix", 1067, 730, 1.3}, {"daylight", 1067, 730, 1.3}} {
		t.Run(fmt.Sprintf("%s-%d", tc.theme, tc.w), func(t *testing.T) {
			s := newTestShell(t)
			s.panel = ""
			st := s.svc.Preferences.Get()
			st.FollowSystem, st.Theme, st.FontScale = false, tc.theme, tc.scale
			st.CoverBackdrop = false
			st.LyricsTranslate = []string{"ja"}
			st.LyricsRomanize = map[string]string{"ja": settings.RomanizeUnder}
			if _, err := s.svc.Preferences.Set(st); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			track := testTracks[0]
			s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "ja", Lines: lines}}
			s.loads[romajiKey(track)] = &loaded[romaji.Lines]{done: true, value: romaji.Lines{Romaji: []string{"", latin, "", "kaze ga fuita"}, Readings: romaji.Read}}
			s.loads["lyrics-translation:"+track.ID+":en"] = &loaded[translated]{done: true, value: translated{lyrics.Translation{From: "ja", To: "en", Lines: []lyrics.TranslatedLine{{}, {Text: meaning}, {}, {Text: "A breeze came through"}}}, true}}
			s.p.PlayTracks(testTracks, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			s.p.Time(ms(10500), 40*time.Second)
			s.settle(t, func(st player.State) bool { return st.Position == ms(10500) })
			tt := testerOf(t, s, tc.w, tc.h)
			reduced := tc.w == 1067
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
			show(s, tt, "/now-playing")
			for range 4 {
				tt.Frame()
			}
			if s.lk.dark != (tc.theme == "mix") || s.lk.scale != float32(tc.scale) {
				t.Fatal("requested theme or text scale was not applied")
			}
			check := func() {
				t.Helper()
				var top, bottom float32
				for i, text := range []string{original, latin, meaning} {
					r, ok := tt.Find(text)
					if !ok || r.W <= 0 || r.H <= 0 || r.X < float32(tc.w)*0.4 || r.X+r.W > float32(tc.w) || r.Y < bottom || r.Y+r.H > float32(tc.h) {
						t.Fatalf("missing, overlapping or clipped %q: %v, previous bottom %v", text, r, bottom)
					}
					if i == 0 {
						top = r.Y
						if r.H < 1.5*s.lyricsView.pageLayout.size {
							t.Fatalf("original did not wrap: %v", r)
						}
					}
					bottom = r.Y + r.H
				}
				if d := (top + bottom - float32(tc.h)) / 2; d < -24 || d > 24 {
					t.Fatalf("lyric group off center by %.1f", d)
				}
			}
			check()
			dir := os.Getenv("MIXMUSIC_RENDER")
			name := fmt.Sprintf("%s-%d", tc.theme, tc.w)
			frame := 0
			capture := func() {
				if dir != "" && tc.w == 1067 {
					saveRenderFrame(t, tt, dir, fmt.Sprintf("%s-%03d", name, frame))
					frame++
				}
			}
			if dir != "" {
				saveRenderFrame(t, tt, dir, name)
			}
			// Browse away from the current line, then drag the slider back into it.
			row, _ := tt.Find(original)
			capture()
			tt.Scroll(ui.Point{X: row.X + row.W/2, Y: float32(tc.h) / 2}, 0, row.Y-8)
			tt.Frame()
			if !reduced {
				tt.Advance(250 * time.Millisecond)
			}
			if moved, ok := tt.Find(original); !ok || moved.Y < 0 || moved.Y >= 48 {
				t.Fatalf("wheel did not move the active line into the toolbar strip: %v", moved)
			}
			if !readingLyrics(&s.lyricsView.page) {
				t.Fatal("lyrics did not enter reading mode")
			}
			capture()
			if !s.nowControls.vis.Peek() {
				t.Fatal("scroll did not reveal top bar")
			}
			strip := ui.Rect{X: row.X, W: row.W, H: 48}
			if got := inkIn(tt.Image(), strip, s.lk.accent); got > 0 {
				t.Errorf("%d highlighted lyric pixels behind the toolbar", got)
			}
			tt.Advance(playbackIdle + 250*time.Millisecond)
			tt.Frame()
			if s.nowControls.vis.Peek() || inkIn(tt.Image(), strip, s.lk.accent) == 0 {
				t.Error("top of lyric did not return when toolbar hid")
			}
			capture()
			bar, ok := tt.Find("Seek")
			if !ok {
				t.Fatal("missing seek slider")
			}
			y := bar.Y + bar.H/2
			tt.Press(ui.Point{X: bar.X + bar.W*0.65, Y: y}, 0)
			tt.Frame()
			capture()
			for _, x := range []float32{0.55, 0.45, 0.35, 0.30} {
				tt.MoveTo(ui.Point{X: bar.X + bar.W*x, Y: y})
				tt.Frame()
				capture()
			}
			tt.Release(ui.Point{X: bar.X + bar.W*0.30, Y: y})
			tt.Frame()
			s.settle(t, func(st player.State) bool { return (st.Position - ms(12000)).Abs() < ms(800) })
			for range 4 {
				tt.Frame()
			}
			if !reduced {
				tt.Advance(time.Second)
			}
			if readingLyrics(&s.lyricsView.page) || s.lyricsView.page.scrolled != 1 {
				t.Fatal("seek did not resume following the timed line")
			}
			check()
			capture()
			if dir != "" && tc.w == 1067 {
				for i := 1; i <= 10; i++ {
					pos := ms(12000 + i*250)
					s.p.Time(pos, 40*time.Second)
					s.settle(t, func(st player.State) bool { return st.Position == pos })
					tt.Advance(ms(250))
					tt.Frame()
					capture()
				}
			}
		})
	}
}
