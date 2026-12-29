package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestNowPlayingLineFocus(t *testing.T) {
	opening := pageLineFocus(0, -1, false)
	current := pageLineFocus(2, 2, false)
	next := pageLineFocus(3, 2, false)
	far := pageLineFocus(6, 2, false)
	if current.opacity != 1 || current.scale != 1 || current.blur != 0 ||
		next.blur != 0 || next.scale >= current.scale || next.opacity >= current.opacity ||
		far.opacity >= next.opacity || far.blur <= 0 {
		t.Fatalf("current %+v, next %+v, distant %+v", current, next, far)
	}
	if opening.opacity >= current.opacity || opening.opacity <= next.opacity || opening.blur != 0 ||
		pageLineFocus(2, -1, false) != pageLineFocus(4, 2, false) {
		t.Fatalf("intro does not preview the first line: %+v", opening)
	}
	if pageLineFocus(6, 2, true) != current || pageLineFocus(3, -1, true) != current {
		t.Error("reading should restore every line")
	}
}

func TestNowPlayingIntro(t *testing.T) {
	lines := introLines()
	lines[0].Text = "By the morning light the last of the rain has gone"
	s, tt := sungIn(t, "en", lines, time.Second)
	defer tt.Close()
	// Look above the first line for the cue, independently of the text metrics.
	first, ok := tt.Find(lines[0].Text)
	if !ok || s.lyricsView.page.scrolled != -1 {
		t.Fatalf("missing intro: %v", first)
	}
	// Measure contrast with the adjacent background. The entire opening
	// line, including the cue, is deliberately translucent.
	cue := func() int {
		img := tt.Image()
		n := 0
		for y := int(first.Y - first.H*1.6); y < int(first.Y-4); y++ {
			ground := img.RGBAAt(int(first.X)-8, y)
			for x := int(first.X) - 3; x < int(first.X+first.H*2); x++ {
				c := img.RGBAAt(x, y)
				if max(c.R, ground.R)-min(c.R, ground.R) > 100 {
					n++
				}
			}
		}
		return n
	}
	at := func(pos time.Duration) {
		t.Helper()
		s.p.Time(pos, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == pos })
		tt.Frame()
		tt.Advance(time.Second)
	}
	start := cue()
	at(9 * time.Second)
	before := cue()
	if before <= start || s.lyricsView.page.scrolled != -1 {
		t.Fatalf("intro cue did not advance: %d to %d", start, before)
	}
	at(10 * time.Second)
	if y := stageMid(t, tt, lines[0].Text); stageAbs(y-first.Center().Y) > 2 {
		t.Fatalf("opening line jumped from %v to %v", first.Center().Y, y)
	}
	if n := cue(); n != 0 || s.lyricsView.page.scrolled != 0 {
		t.Fatalf("intro still shown: %d pixels, following %d", n, s.lyricsView.page.scrolled)
	}
	at(9 * time.Second)
	if cue() != before || s.lyricsView.page.scrolled != -1 {
		t.Fatal("rewinding did not restore the intro")
	}
}

func TestNowPlayingResumesSameLine(t *testing.T) {
	lines := make([]lyrics.Line, 30)
	for i := range lines {
		lines[i] = lyrics.Line{TimeMs: i * 10000, Text: "Long verse " + count(i)}
	}
	s, tt := sungIn(t, "en", lines, 101*time.Second)
	defer tt.Close()
	was := lyricsNow
	lyricsNow = tt.Now
	t.Cleanup(func() { lyricsNow = was })
	tt.Advance(time.Second)
	current := lines[10].Text
	r, ok := tt.Find(current)
	if !ok {
		t.Fatal("missing current line")
	}
	tt.Scroll(r.Center(), 0, 180)
	tt.Frame()
	tt.Advance(time.Second)
	if !readingLyrics(&s.lyricsView.page) || stageAbs(stageMid(t, tt, current)-r.Center().Y) < 80 {
		t.Fatal("scroll did not move the lyrics")
	}
	tt.Advance(lyricsPause())
	tt.Advance(time.Second)
	if y := stageMid(t, tt, current); stageAbs(y-r.Center().Y) > 3 {
		t.Fatalf("after reading, same line at %v, want %v", y, r.Center().Y)
	}
}

func TestNowPlayingBrowseLyrics(t *testing.T) {
	lines := introLines()
	s, tt := sungIn(t, "en", lines, 20*time.Second)
	defer tt.Close()
	tt.Advance(time.Second)
	inspect := lines[13].Text
	row, ok := tt.Find(inspect)
	if !ok {
		t.Fatal("missing upcoming lyric")
	}
	clear := func() bool {
		r, found := tt.Find(inspect)
		return found && inkIn(tt.Image(), r, s.lk.text) > 0
	}
	if clear() {
		t.Error("distant line starts at full contrast")
	}
	tt.MoveTo(row.Center())
	tt.Frame()
	tt.Advance(time.Second)
	if !clear() || readingLyrics(&s.lyricsView.page) {
		t.Fatal("pointing should reveal just this line without stopping follow")
	}
	tt.Advance(playbackIdle + time.Second)
	tt.Advance(time.Second)
	if clear() {
		t.Error("stationary pointer kept a second line highlighted")
	}
	tt.MoveTo(ui.Point{X: 180, Y: 300})
	tt.Frame()
	tt.Advance(time.Second)
	if clear() {
		t.Error("line stayed highlighted after pointer left")
	}
	s.lyricPick.start(testTracks[0].ID)
	tt.Frame()
	tt.Advance(time.Second)
	if !clear() {
		t.Fatal("distant line still blurred while picking lyrics")
	}
	s.p.Time(22*time.Second, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 22*time.Second })
	tt.Frame()
	tt.Advance(time.Second)
	if s.lyricsView.page.scrolled != 10 {
		t.Fatal("auto-follow moved the lyrics during selection")
	}
	s.p.Seek(30 * time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 30*time.Second })
	tt.Frame()
	tt.Advance(time.Second)
	if s.lyricsView.page.scrolled != 10 || !clear() {
		t.Fatal("seeking moved the lyrics during selection")
	}
	s.lyricPick.reset()
	tt.Frame()
	tt.Advance(time.Second)
	if s.lyricsView.page.scrolled != 20 {
		t.Fatal("auto-follow did not resume after selection")
	}
}
