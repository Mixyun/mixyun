package main

import (
	"image"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// sheetShell is a phone's window, 390 by 844 with an iPhone's bars, with
// three tracks queued, and its now playing sheet open from the player bar.
func sheetShell(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1], testTracks[2]}})
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, "/")
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	if !s.phone.sheet {
		t.Fatal("the player bar opened no sheet")
	}
	return s, tt
}

// settle lets what moves, as the sheet and its pages, come to rest.
func settle(tt *ui.Tester) {
	for range 10 {
		tt.Advance(100 * time.Millisecond)
	}
}

// fingerSwipe drags a finger from (x0, y0) to (x1, y1) and lets it go.
func fingerSwipe(tt *ui.Tester, x0, y0, x1, y1 float32) {
	tt.FingerDown(ui.Point{X: x0, Y: y0})
	for i := float32(1); i <= 10; i++ {
		tt.FingerMove(ui.Point{X: x0 + (x1-x0)*i/10, Y: y0 + (y1-y0)*i/10})
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(ui.Point{X: x1, Y: y1})
	settle(tt)
}

// TestPhoneNowPlayingSheet opens the now playing sheet from the phone's
// player bar, over the page shown: the cover and the controls first, then
// the queue by its chip and the lyrics by a swipe. Escape, as Android's
// back, closes it.
func TestPhoneNowPlayingSheet(t *testing.T) {
	s, tt := sheetShell(t)
	if s.router.Path() != "/" {
		t.Errorf("the sheet went to %q", s.router.Path())
	}
	for _, label := range []string{locales.PlayerShuffle(), locales.PlayerPrevious(), locales.PlayerSeek(), locales.LyricsFullScreen()} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the sheet's first page has no %q", label)
		}
	}
	tapOn(t, s, tt, s.lk.words(locales.PanelUpNext()))
	settle(tt)
	if s.phone.pages.pageSignal().Peek() != sheetQueue || !tt.HasText("Strobe") {
		t.Fatalf("Up next shows page %d: %q", s.phone.pages.pageSignal().Peek(), tt.Texts())
	}
	fingerSwipe(tt, 60, 500, 340, 500)
	if s.phone.pages.pageSignal().Peek() != sheetLyrics {
		t.Errorf("a swipe from the queue went to page %d, want the lyrics", s.phone.pages.pageSignal().Peek())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.Find(locales.PlayerShuffle()); s.phone.sheet || ok {
		t.Errorf("Escape left the sheet open %v, its controls showing %v", s.phone.sheet, ok)
	}
}

// TestPhoneSheetSeekKeepsTheFinger seeks where a finger drags the sheet's
// seek bar, either way from its middle, at once or after holding it, while
// the bar and the sheet's pages stay (#1038). The pages took the finger
// from the bar and slid along with it, toward the lyrics, and the seek
// stayed at the middle, where the finger went down.
func TestPhoneSheetSeekKeepsTheFinger(t *testing.T) {
	for _, hold := range []time.Duration{0, 200 * time.Millisecond} {
		at := map[float32]float64{}
		for _, dir := range []float32{-1, 1} {
			asDevice(t, "android", 393, 873)
			s := newTestShell(t)
			s.p.PlayTracks(testTracks[:1], 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := testerOf(t, s, 393, 873)
			s.openNowSheet()
			tt.Frame()
			settle(tt)
			bar, ok := tt.Find(locales.PlayerSeek())
			if !ok {
				t.Fatalf("the sheet has no seek bar: %q", tt.Texts())
			}
			x, y := bar.X+bar.W/2, bar.Y+bar.H/2
			tt.FingerDown(ui.Point{X: x, Y: y})
			tt.Advance(hold)
			for i := float32(1); i <= 8; i++ {
				tt.FingerMove(ui.Point{X: x + dir*i*12, Y: y})
				tt.Advance(16 * time.Millisecond)
			}
			moved, _ := tt.Find(locales.PlayerSeek())
			at[dir] = s.seekTo.Peek()
			tt.FingerUp(ui.Point{X: x + dir*96, Y: y})
			settle(tt)
			if moved.X != bar.X || s.phone.pages.pageSignal().Peek() != sheetPlaying {
				t.Errorf("a drag of %+.0f after %v: the bar went from %v to %v, and the sheet to page %d",
					dir*96, hold, bar.X, moved.X, s.phone.pages.pageSignal().Peek())
			}
		}
		// 96 DIPs either way of the bar's middle: a third of the track at least.
		if at[1]-at[-1] < 60 {
			t.Errorf("after %v, a drag back sought %.1f s and one on %.1f s", hold, at[-1], at[1])
		}
	}
}

// TestPhoneNowPlayingSheetCloses closes the sheet by a swipe down from its
// top, by its button, as the window widens past a phone's, and as a link in
// it opens another page.
func TestPhoneNowPlayingSheetCloses(t *testing.T) {
	s, tt := sheetShell(t)
	fingerSwipe(tt, 195, 60, 195, 820)
	if s.phone.sheet {
		t.Error("a swipe down left the sheet open")
	}

	s, tt = sheetShell(t)
	tapOn(t, s, tt, locales.PanelClose(locales.NowPlayingTitle()))
	settle(tt)
	if s.phone.sheet {
		t.Error("its close button left the sheet open")
	}

	s, tt = sheetShell(t)
	tt.Resize(1280, 820)
	if s.phone.sheet {
		t.Error("a window as wide as a computer's kept the sheet")
	}

	s, tt = sheetShell(t)
	s.navigate(albumPath("yt:album"))
	tt.Frame()
	if s.phone.sheet {
		t.Error("another page shown, the sheet stayed open over it")
	}
}

// TestPhoneSheetFillsTheScreen lays the sheet's first page out over the
// whole screen of a tall phone, as a Galaxy S24+'s 412 by 915 DIPs: the
// cover at the top, the title, the seek bar and the buttons at the foot,
// not with the foot empty (#1036). A short phone's page keeps its buttons
// under its seek bar, and scrolls.
func TestPhoneSheetFillsTheScreen(t *testing.T) {
	for _, d := range []struct {
		w, h int
		tall bool
	}{{412, 915, true}, {360, 640, false}} {
		asDevice(t, "android", d.w, d.h)
		s := newTestShell(t)
		s.p.PlayTracks(testTracks[:1], 0)
		s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
		tt := testerOf(t, s, d.w, d.h)
		tt.SetInsets(24, 0, 48, 0)
		s.openNowSheet()
		tt.Frame()
		settle(tt)
		bar, ok := tt.Find(locales.PlayerSeek())
		if !ok {
			t.Fatalf("%dx%d: the sheet shows no seek bar: %q", d.w, d.h, tt.Texts())
		}
		// The sheet's like button, under its seek bar: the player bar under
		// the sheet has one too.
		var like ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Name == locales.PlayerLike() && a.Bounds.Y > bar.Y {
				like = a.Bounds
			}
		}
		if like.H == 0 {
			t.Fatalf("%dx%d: the sheet shows no like button under its seek bar", d.w, d.h)
		}
		// The page's foot: the screen's, over the home bar, less the page's
		// padding and the buttons' room.
		if foot := float32(d.h - 48 - 24 - 48); d.tall && like.Y+like.H < foot {
			t.Errorf("%dx%d: the buttons end at %v, over an empty foot from %v", d.w, d.h, like.Y+like.H, foot)
		}
	}
}

// TestPhoneNowPlayingSheetStage opens the full-screen lyrics from the
// sheet's first page and from its lyrics.
func TestPhoneNowPlayingSheetStage(t *testing.T) {
	s, tt := sheetShell(t)
	tapOn(t, s, tt, locales.LyricsFullScreen())
	if !s.stageOpenSignal().Peek() {
		t.Error("the sheet's full screen button left the lyrics closed")
	}
	s.stageOpenSignal().Set(false)
	s.phone.pages.pageSignal().Set(sheetLyrics)
	settle(tt)
	// The pager keeps the page before off screen, whose clipped button comes
	// first in the tree; click finds the button that shows and takes clicks.
	if err := tt.Click(locales.LyricsFullScreen()); err != nil {
		t.Fatalf("no full screen button on the sheet's lyrics: %v", err)
	}
	settle(tt)
	if !s.stageOpenSignal().Peek() {
		t.Error("the sheet's lyrics' full screen button left them closed")
	}
}

// TestPhoneLyricsStayWhereScrolled keeps the sheet's synced lyrics where a
// finger scrolled them, to read the lines to come, for ten seconds as the
// song goes on to other lines, then follows the song again (#1053): they
// went back to the line sung after four, while still read.
func TestPhoneLyricsStayWhereScrolled(t *testing.T) {
	s, tt, at := sheetLyricsAt(t, 20)
	if got := s.lyricsView.sheet.scrolled; got != 10 {
		t.Fatalf("at 20 s the lyrics follow line %d, want 10", got)
	}
	// A finger scrolls ahead, then rests as its user reads.
	x, y := float32(196), float32(700)
	tt.FingerDown(ui.Point{X: x, Y: y})
	for i := 1; i <= 10; i++ {
		tt.FingerMove(ui.Point{X: x, Y: y - float32(i)*30})
		tt.Advance(16 * time.Millisecond)
	}
	// Still as it lifts, so that it flings nothing on.
	tt.Advance(300 * time.Millisecond)
	tt.FingerUp(ui.Point{X: x, Y: y - 300})
	read, ok := tt.Find("Line number 20")
	if !ok {
		t.Fatalf("the finger didn't scroll to line 20: %q", tt.Texts())
	}
	// Six seconds on, three lines later: still where the finger left them.
	tt.Advance(6 * time.Second)
	at(26)
	if got, _ := tt.Find("Line number 20"); got != read || s.lyricsView.sheet.scrolled != 10 {
		t.Errorf("six seconds on, line 20 went from %v to %v, the lyrics follow line %d", read, got, s.lyricsView.sheet.scrolled)
	}
	// Past ten seconds, the lyrics follow the song again.
	tt.Advance(5 * time.Second)
	at(32)
	tt.Advance(time.Second)
	if got := s.lyricsView.sheet.scrolled; got != 16 {
		t.Errorf("eleven seconds on, the lyrics follow line %d, want 16", got)
	}
}

// sheetLyricsAt opens the now playing sheet's lyrics on an Android phone,
// 393 by 873, with a song playing whose 40 synced lines, "Line number
// one" on, each last two seconds, at sec seconds into it. at moves the
// song to another second. The time of the user's scrolling is the
// Tester's.
func sheetLyricsAt(t *testing.T, sec int) (s *shell, tt *ui.Tester, at func(sec int)) {
	t.Helper()
	asDevice(t, "android", 393, 873)
	s = newTestShell(t)
	track := testTracks[0]
	var lines []lyrics.Line
	for i := range 40 {
		lines = append(lines, lyrics.Line{TimeMs: i * 2000, Text: "Line number " + count(i)})
	}
	s.loads["lyrics:"+track.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: lines}}
	s.p.PlayTracks([]media.Track{track}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt = testerOf(t, s, 393, 873)
	was := lyricsNow
	t.Cleanup(func() { lyricsNow = was })
	lyricsNow = tt.Now
	at = func(sec int) {
		t.Helper()
		pos := time.Duration(sec) * time.Second
		s.p.Time(pos, 200*time.Second)
		s.settle(t, func(st player.State) bool { return st.Position == pos })
		tt.Frame()
	}
	at(sec)
	s.openNowSheet()
	s.phone.pages.pageSignal().Set(sheetLyrics)
	tt.Frame()
	tt.Advance(time.Second)
	return s, tt, at
}

// TestPhoneLyricsRank sets the line sung apart in the sheet's synced
// lyrics by its size too (#1057): the others are drawn at restScale, their
// words starting where the line sung's do, and the next line sung grows
// to its size as the song reaches it, rather than jumps.
func TestPhoneLyricsRank(t *testing.T) {
	_, tt, at := sheetLyricsAt(t, 20)
	box := func(n int) ui.Rect {
		t.Helper()
		r, ok := tt.Find("Line number " + count(n))
		if !ok {
			t.Fatalf("no line %d: %q", n, tt.Texts())
		}
		return r
	}
	// The width of a line, and where its words start, 24 DIPs in by its
	// scale.
	width := func(r ui.Rect) float32 { return r.W / 393 }
	start := func(r ui.Rect) float32 { return r.X + 24*r.W/393 }
	near := func(a, b float32) bool { return a-b < 0.01 && b-a < 0.01 }
	sung, before, after := box(10), box(9), box(11)
	if !near(width(sung), 1) || !near(width(before), restScale) || !near(width(after), restScale) {
		t.Errorf("at line 10, lines 9, 10 and 11 are drawn at %v, %v and %v of their size, want %v, 1 and %v",
			width(before), width(sung), width(after), restScale, restScale)
	}
	if !near(start(before), start(sung)) || !near(start(after), start(sung)) {
		t.Errorf("the words of lines 9, 10 and 11 start at %v, %v and %v", start(before), start(sung), start(after))
	}
	at(22)
	tt.Advance(rankMotion / 3)
	if w := width(box(11)); w <= restScale+0.01 || w >= 0.99 {
		t.Errorf("a third of the way, line 11 is drawn at %v of its size, want between %v and 1", w, restScale)
	}
	tt.Advance(time.Second)
	if w, was := width(box(11)), width(box(10)); !near(w, 1) || !near(was, restScale) {
		t.Errorf("at line 11, lines 10 and 11 are drawn at %v and %v of their size, want %v and 1", was, w, restScale)
	}
}

// TestPhoneLyricsBlur blurs inactive synced lyric lines in the phone's now
// playing sheet while following the song, and clears the blur once the user
// scrolls to read.
func TestPhoneLyricsBlur(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-sheet-lyrics")
	}
	far, ok := tt.Find("Line number 14")
	if !ok {
		t.Fatalf("no line 14: %q", tt.Texts())
	}
	blurred := tt.Image()
	// Scrolling manually enters reading mode, clearing the blur so lines are crisp.
	tt.Scroll(ui.Point{X: far.X + far.W/2, Y: far.Y + far.H/2}, 0, 1)
	tt.Advance(time.Second)
	crisp := tt.Image()
	far2, ok := tt.Find("Line number 14")
	if !ok {
		t.Fatalf("no line 14 after scroll: %q", tt.Texts())
	}
	// Compare peak contrast inside line 14: the blurred image spreads ink out
	// so its peak pixel luminance deviates less from background than crisp.
	bg := crisp.RGBAAt(4, int(far2.Y)+4)
	peak := func(img *image.RGBA, r ui.Rect) int {
		best := 0
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X) + 20; x < int(r.X)+160; x++ {
				p := img.RGBAAt(x, y)
				d := absInt(int(p.R)-int(bg.R)) + absInt(int(p.G)-int(bg.G)) + absInt(int(p.B)-int(bg.B))
				if d > best {
					best = d
				}
			}
		}
		return best
	}
	if pb, pc := peak(blurred, far), peak(crisp, far2); pb >= pc {
		t.Errorf("line 14 was not blurred while following (peak contrast blurred=%d, crisp=%d)", pb, pc)
	}
}

func TestPhoneLyricsToolbar(t *testing.T) {
	shell, window, _ := sheetLyricsAt(t, 20)
	more := locales.CompactHeadMore(shell.lyricsTitle())
	if _, ok := window.Find(locales.LyricsTimingField()); ok {
		t.Fatal("timing controls open by default")
	}
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, shell, window, dir, "sheet-lyrics-tools")
	}
	tapOn(t, shell, window, more)
	tapOn(t, shell, window, locales.LyricsTimingTitle())
	if _, ok := window.Find(locales.LyricsTimingField()); !ok {
		t.Fatal("timing controls did not open")
	}
	tapOn(t, shell, window, more)
	tapOn(t, shell, window, locales.LyricsPlainText())
	if !shell.set.LyricsPlain || shell.phone.timingTrack != "" {
		t.Fatal("switching to plain text did not dismiss timing")
	}
	tapOn(t, shell, window, more)
	tapOn(t, shell, window, locales.LyricsShareLines())
	if !shell.lyricPick.picking(testTracks[0].ID) {
		t.Fatal("share did not select the current song")
	}
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// TestPhoneLyricsSheetSwipe verifies that a moderate horizontal swipe on the
// lyrics sheet crosses cleanly without marking lyrics as user-scrolled, and
// consecutive swipes mid-transition continue on to the next page.
func TestPhoneLyricsSheetSwipe(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	// A moderate ~35% swipe left crosses cleanly from Lyrics to Up next.
	fingerSwipe(tt, 280, 500, 140, 500)
	if s.phone.pages.pageSignal().Peek() != sheetQueue {
		t.Fatalf("35%% swipe left from lyrics landed on page %d, want queue (%d)", s.phone.pages.pageSignal().Peek(), sheetQueue)
	}
	if readingLyrics(&s.lyricsView.sheet) {
		t.Errorf("horizontal pager swipe on lyrics falsely triggered reading mode")
	}
	// Two consecutive swipes right without waiting for the first spring to stop
	// cross from Up next -> Lyrics -> Now playing without stalling on Lyrics.
	quickSwipe := func(x0, x1 float32) {
		tt.FingerDown(ui.Point{X: x0, Y: 500})
		for i := float32(1); i <= 6; i++ {
			tt.FingerMove(ui.Point{X: x0 + (x1-x0)*i/6, Y: 500})
			tt.Advance(16 * time.Millisecond)
		}
		tt.FingerUp(ui.Point{X: x1, Y: 500})
		tt.Advance(48 * time.Millisecond)
	}
	quickSwipe(120, 280)
	if s.phone.pages.pageSignal().Peek() != sheetLyrics {
		t.Fatalf("first quick swipe right landed on page %d, want lyrics (%d)", s.phone.pages.pageSignal().Peek(), sheetLyrics)
	}
	quickSwipe(120, 280)
	settle(tt)
	if s.phone.pages.pageSignal().Peek() != sheetPlaying {
		t.Fatalf("second quick swipe right mid-transition landed on page %d, want playing (%d)", s.phone.pages.pageSignal().Peek(), sheetPlaying)
	}
}
