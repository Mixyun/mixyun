package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestVisualizerOfSilence draws nothing while MixMusic hears nothing, as
// of a Spotify device elsewhere: no flat line of bars, which would look
// broken.
func TestVisualizerOfSilence(t *testing.T) {
	s := newTestShell(t)
	s.st.Playing = true
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(240, 240).Background(ui.RGB(0, 0, 0)).Children(func() { s.visualizer(c, 80) })
	}, 240, 240)
	tt.Frame()
	img := tt.Image()
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			if r, g, b, _ := img.At(x, y).RGBA(); r|g|b != 0 {
				t.Fatalf("silence drew at (%d, %d)", x, y)
			}
		}
	}
}

// TestNowPlayingFillsTheWindow checks that the now playing page's lyrics
// take the window's height beside the sleeve: a taller window gives them
// as much more room.
func TestNowPlayingFillsTheWindow(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.navigate("/now-playing")
	s.panel = ""
	tt := ui.NewTester(s.view, 1280, 820)
	for range 4 {
		tt.Frame()
	}
	short := s.lyricsView.room
	tt.SetSize(1280, 1220)
	for range 4 {
		tt.Frame()
	}
	if tall := s.lyricsView.room; short < 420 || tall-short < 399 || tall-short > 401 {
		t.Errorf("lyrics took %v in a window 820 high, %v in one 1220 high", short, tall)
	}
}

// TestNowPlayingShortWindow keeps the lyrics room to the window's real
// height, however short: held at 300, the sleeve and its credits
// overflowed a page that doesn't scroll.
func TestNowPlayingShortWindow(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.navigate("/now-playing")
	s.panel = ""
	tt := ui.NewTester(s.view, 1280, 480)
	for range 4 {
		tt.Frame()
	}
	if room := s.lyricsView.room; room <= 0 || room >= 300 {
		t.Errorf("lyrics took %v in a window 480 high", room)
	}
}

func TestNowPlayingSeekResumesLyricsAfterScroll(t *testing.T) {
	var lines []lyrics.Line
	for i := range 45 {
		lines = append(lines, lyrics.Line{TimeMs: i * 5000, Text: "line " + count(i)})
	}
	s, tt := sungOn(t, "/now-playing", "en", lines, 2*time.Second)
	row, ok := tt.Find("line 2")
	if !ok {
		t.Fatal("missing lyric row")
	}
	tt.Scroll(row.X+row.W/2, row.Y+row.H/2, 0, 300)
	tt.Frame()
	view := &s.lyricsView.page
	if !readingLyrics(view) {
		t.Fatal("scroll did not reach the lyrics")
	}
	bar, ok := tt.Find("Seek")
	if !ok {
		t.Fatal("missing progress slider")
	}
	y := bar.Y + bar.H/2
	tt.Press(bar.X+bar.W/4, y)
	tt.Frame()
	tt.Move(bar.X+bar.W/2, y)
	tt.Frame()
	if !readingLyrics(view) {
		t.Fatal("drag interrupted reading before release")
	}
	tt.Release(bar.X+bar.W/2, y)
	tt.Frame()
	s.settle(t, func(st player.State) bool { return (st.Position - 100*time.Second).Abs() < 2*time.Second })
	tt.Frame()
	tt.Frame()
	if readingLyrics(view) || view.scrolled != 20 || !tt.HasText("line 20") {
		t.Fatalf("after seek at %v, following line %d, visible %q", s.st.Position, view.scrolled, tt.Texts())
	}
}
