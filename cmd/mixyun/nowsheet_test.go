package main

import (
	"image"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/locales"
	"github.com/mixyun/mixyun/lyrics"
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

func sheetControl(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	var rect ui.Rect
	for _, node := range tt.AccessAll() {
		if node.Name == label && node.Role == ui.RoleButton {
			rect = node.Bounds
		}
	}
	if rect.H == 0 {
		t.Fatalf("missing %q", label)
	}
	return rect
}

// The half-height queue dismisses independently of the playing sheet.
func TestPhoneNowPlayingSheet(t *testing.T) {
	s, tt := sheetShell(t)
	for _, label := range []string{locales.PlayerPrevious(), locales.PlayerNext(), locales.PlayerSeek(), locales.PlayerQueue()} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("missing control %q", label)
		}
	}
	for _, label := range []string{locales.PanelClose(locales.NowPlayingTitle()), locales.LyricsFullScreen()} {
		if _, ok := tt.Find(label); ok {
			t.Errorf("obsolete control %q", label)
		}
	}
	queue := sheetControl(t, tt, locales.PlayerQueue())
	tap(s, tt, queue.X+queue.W/2, queue.Y+queue.H/2)
	settle(tt)
	dialog, ok := tt.AccessByRole(ui.RoleDialog, locales.PlayerQueue())
	if !ok || abs32(dialog.Bounds.Y-844*0.29) > 1 || abs32(dialog.Bounds.H-844*0.71) > 1 || !tt.HasText("Strobe") {
		t.Fatalf("queue %v, texts %q", dialog.Bounds, tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.queueOpenSignal().Peek() || !s.phone.sheet {
		t.Fatal("back should close only the queue")
	}
	for _, dismiss := range []func(){
		func() { tap(s, tt, 195, 200); settle(tt) },
		func() { fingerSwipe(tt, 195, 261, 195, 810) },
	} {
		tap(s, tt, queue.X+queue.W/2, queue.Y+queue.H/2)
		settle(tt)
		if !s.queueOpenSignal().Peek() {
			t.Fatal("queue did not reopen")
		}
		dismiss()
		if s.queueOpenSignal().Peek() || !s.phone.sheet {
			t.Fatal("dismissal should close only the queue")
		}
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.phone.sheet || s.router.Path() != "/" {
		t.Fatal("back should return to the original page")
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

// A swipe down, a wider window or a navigation closes the sheet.
func TestPhoneNowPlayingSheetCloses(t *testing.T) {
	s, tt := sheetShell(t)
	fingerSwipe(tt, 195, 60, 195, 820)
	if s.phone.sheet {
		t.Error("a swipe down left the sheet open")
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
	}{{412, 915, true}, {360, 640, false}, {320, 568, false}} {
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
		dialog, ok := tt.AccessByRole(ui.RoleDialog, locales.NowPlayingTitle())
		if !ok || dialog.Bounds.Y > 0.5 || dialog.Bounds.H < float32(d.h)-0.5 {
			t.Fatalf("player bounds %v", dialog.Bounds)
		}
		like := sheetControl(t, tt, locales.PlayerLike())
		if like.H < 44 || like.Y+like.H > bar.Y {
			t.Errorf("like button %v should sit above seek %v", like, bar)
		}
		next := sheetControl(t, tt, locales.PlayerNext())
		if next.Y < bar.Y+bar.H || next.Y+next.H > float32(d.h-48) || d.tall && next.Y+next.H < float32(d.h-112) {
			t.Errorf("%dx%d: next button %v", d.w, d.h, next)
		}
	}
}

// Changing between cover and lyrics keeps the seek bar in place.
func TestPhoneNowPlayingSheetLyrics(t *testing.T) {
	s, tt := sheetShell(t)
	before, _ := tt.Find(locales.PlayerSeek())
	fingerSwipe(tt, 320, 300, 70, 300)
	if after, ok := tt.Find(locales.PlayerSeek()); !ok || before != after || s.phone.pages.pageSignal().Peek() != sheetLyrics {
		t.Fatalf("seek moved from %v to %v on page %d", before, after, s.phone.pages.pageSignal().Peek())
	}
	if _, ok := tt.Find(locales.LyricsFullScreen()); ok {
		t.Error("unexpected expand button")
	}
	fingerSwipe(tt, 70, 300, 320, 300)
	if s.phone.pages.pageSignal().Peek() != sheetPlaying {
		t.Fatal("swipe back did not reveal cover")
	}
	tapOn(t, s, tt, s.lyricsTitle())
	settle(tt)
	if s.phone.pages.pageSignal().Peek() != sheetLyrics {
		t.Error("cover tap did not open lyrics")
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
	x, y := float32(196), float32(520)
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

func TestPhoneSheetExpandsFromPlayerBar(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	show(s, tt, albumPath("yt:album"))
	for _, reduce := range []bool{false, false, true} {
		tt.SetReduceMotion(reduce)
		settle(tt)
		bar := sheetControl(t, tt, locales.PlayerOpenNowPlaying())
		p := ui.Point{X: bar.X + 24, Y: bar.Y + bar.H/2}
		tt.FingerDown(p)
		tt.FingerUp(p)
		tt.Frame()
		// The full-size contents are clipped by the expanding bar. Its top
		// starts at the bar, higher than the bottom edge of the screen.
		first, ok := tt.Find(locales.PlayerSeek())
		if !ok {
			t.Fatal("player did not open")
		}
		tt.Advance(120 * time.Millisecond)
		middle, _ := tt.Find(locales.PlayerSeek())
		settle(tt)
		end, _ := tt.Find(locales.PlayerSeek())
		if reduce {
			if first != end || middle != end {
				t.Errorf("reduced motion: %v, %v, %v", first, middle, end)
			}
		} else if abs32(first.Y-end.Y-bar.Y) > 32 || middle.Y >= first.Y || middle.Y <= end.Y {
			t.Errorf("bar %v, seek during expansion: %v, %v, %v", bar, first, middle, end)
		}
		tt.Key(0, ui.KeyEscape)
		settle(tt)
	}
}

func TestPhoneLyricsArriveAfterOpening(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	l := s.loads["lyrics:"+testTracks[0].ID].(*loaded[lyrics.Lyrics])
	l.done = false
	s.phone.pages.pageSignal().Set(sheetPlaying)
	s.refreshChrome()
	settle(tt)
	if !tt.HasText(locales.LyricsLooking()) {
		t.Fatal("missing loading state")
	}
	l.done = true
	l.answers++
	l.readySig.Set(l.answers)
	settle(tt)
	if r, ok := tt.Find("Line number 10"); !ok || r.X < 0 || r.X >= 393 {
		t.Fatalf("late lyrics missing from player preview: %v", r)
	}
	s.phone.pages.pageSignal().Set(sheetLyrics)
	settle(tt)
	if !tt.HasText("Line number 10") {
		t.Fatal("lyrics never appeared")
	}
	tt.Advance(sheetLyricsIdle + sheetImmersionTime)
	if _, ok := tt.AccessNamed(locales.PlayerSeek()); ok {
		t.Fatal("controls stayed after lyrics arrived")
	}
}

func TestPhoneLyricsDragAndFling(t *testing.T) {
	s, tt, at := sheetLyricsAt(t, 20)
	fingerSwipe(tt, 80, 340, 320, 340)
	fingerSwipe(tt, 320, 340, 80, 340)
	line := func() float32 {
		t.Helper()
		b, ok := tt.Find("Line number 10")
		if !ok {
			t.Fatal("lost the starting line")
		}
		return b.Y
	}
	start := line()
	p := ui.Point{X: 350, Y: 500}
	tt.FingerDown(p)
	for i := range 10 {
		p.Y -= 12
		tt.FingerMove(p)
		if i == 4 {
			at(22)
		}
		tt.Advance(16 * time.Millisecond)
	}
	dragged := line()
	if delta := start - dragged; delta < 90 || delta > 122 {
		t.Fatalf("120 DIP drag moved lyrics by %.1f", delta)
	}
	tt.FingerUp(p)
	tt.Advance(100 * time.Millisecond)
	if delta := dragged - line(); delta < 12 {
		t.Errorf("fling stopped after %.1f DIPs", delta)
	}
	if !s.phone.sheet || s.phone.pages.Page.Peek() != sheetLyrics || !readingLyrics(&s.lyricsView.sheet) {
		t.Fatal("vertical swipe left the lyrics instead of scrolling")
	}
}

func TestPhoneLyricsImmersion(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	list := s.lyricsView.sheet.list
	normal := list.LayoutBounds().H
	middle := func() float32 { return stageMid(t, tt, "Line number 10") }
	start := middle()
	tt.Advance(sheetLyricsIdle - time.Second)
	last := start
	for range 30 {
		tt.Frame()
		if list.LayoutBounds().H != normal {
			t.Fatal("immersion resized the lyric list")
		}
		y := middle()
		if y < last-1 || y > last+12 {
			t.Fatalf("entering immersion jumped from %.1f to %.1f", last, y)
		}
		last = y
	}
	if last < start+40 || abs32(last-873.0/2) > 2 {
		t.Fatalf("lyrics did not move to screen center: %v", last)
	}
	pt := ui.Point{X: 180, Y: last}
	tt.FingerDown(pt)
	tt.FingerUp(pt)
	for range 30 {
		tt.Frame()
		y := middle()
		if y > last+1 || y < last-12 {
			t.Fatalf("waking controls jumped from %.1f to %.1f", last, y)
		}
		last = y
	}
	if stageAbs(last-start) > 1 || list.LayoutBounds().H != normal {
		t.Fatal("lyrics did not return to the original viewport")
	}
}

func TestPhoneLyricsImmersionReversal(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	middle := func() float32 { return stageMid(t, tt, "Line number 10") }
	normal := middle()
	tt.Advance(sheetLyricsIdle - time.Second + 180*time.Millisecond)
	if y := middle(); y <= normal || y >= 873.0/2 {
		t.Fatalf("expected partial expansion, got %v", y)
	}
	tapOn(t, s, tt, "Line number 11")
	if abs32(middle()-normal) > 1 || s.p.State().Position != 20*time.Second {
		t.Fatal("tap during fade should restore controls without seeking")
	}
	tt.SetReduceMotion(true)
	tt.Advance(sheetLyricsIdle)
	if abs32(middle()-873.0/2) > 2 {
		t.Fatal("reduced motion should enter immersion immediately")
	}
}

func TestPhoneLyricsIdle(t *testing.T) {
	s, tt, at := sheetLyricsAt(t, 20)
	list := s.lyricsView.sheet.list
	normal := list.LayoutBounds().H
	if abs32(normal-873) > 1 {
		t.Fatalf("expected full height lyrics, got %.1f DIPs", normal)
	}
	check := func(want bool) {
		t.Helper()
		for _, label := range []string{locales.PlayerSeek(), locales.CompactHeadMore(s.lyricsTitle()), locales.TopbarBack()} {
			if _, ok := tt.AccessNamed(label); ok != want {
				t.Errorf("%q visible = %v, want %v", label, ok, want)
			}
		}
	}
	tt.Advance(2 * time.Second)
	check(true)
	at(22)
	tt.Advance(sheetLyricsIdle)
	check(false)
	at(24)
	s.refreshChrome()
	settle(tt)
	check(false)
	if s.lyricsView.sheet.scrolled != 12 {
		t.Fatal("immersive lyrics stopped following playback")
	}
	// A tap in the former transport area must reach the expanded list.
	tap(s, tt, 190, 790)
	check(true)
	if got := s.p.State().Position; got != 24*time.Second || s.lyricsView.sheet.list.LayoutBounds().H != normal {
		t.Fatalf("waking controls changed playback to %v, viewport %v", got, s.lyricsView.sheet.list.LayoutBounds())
	}
	tapOn(t, s, tt, "Line number 14")
	s.settle(t, func(st player.State) bool { return st.Position == 28*time.Second })
	tapOn(t, s, tt, locales.TopbarBack())
	tt.Advance(sheetLyricsIdle + sheetImmersionTime)
	if _, ok := tt.AccessNamed(locales.PlayerSeek()); !ok || s.phone.pages.Page.Peek() != sheetPlaying {
		t.Fatal("cover page lost its controls")
	}
}

func TestPhoneLyricsSeekKeepsSheetOpen(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	settle(tt)
	lineCenter := func(n int) ui.Point {
		t.Helper()
		line, ok := tt.Find("Line number " + count(n))
		if !ok {
			t.Fatalf("missing line %d", n)
		}
		return ui.Point{X: line.X + line.W/2, Y: line.Y + line.H/2}
	}
	point := lineCenter(12)
	tt.FingerDown(point)
	tt.FingerUp(point)
	s.settle(t, func(st player.State) bool { return st.Position == 24*time.Second })
	// The stream can run out of buffered audio while seeking to the line.
	for _, buffering := range []bool{true, false} {
		s.p.Buffering(buffering)
		s.settle(t, func(st player.State) bool { return st.Buffering == buffering })
		for frame := range 12 {
			tt.Advance(16 * time.Millisecond)
			dialog, ok := tt.AccessByRole(ui.RoleDialog, locales.NowPlayingTitle())
			if !ok || abs32(dialog.Bounds.Y) > 0.5 || s.phone.pages.pageSignal().Peek() != sheetLyrics {
				t.Fatalf("buffering %v, frame %d: lyrics sheet at %v", buffering, frame, dialog.Bounds)
			}
			if !dialog.Bounds.Contains(lineCenter(12)) {
				t.Fatalf("buffering %v, frame %d: tapped line left the screen", buffering, frame)
			}
		}
	}
	if got := s.lyricsView.sheet.scrolled; got != 12 {
		t.Errorf("following line %d after tapping line 12", got)
	}
	// A second tap can span a change in the buffer state.
	point = lineCenter(11)
	tt.FingerDown(point)
	s.p.Buffering(true)
	s.settle(t, func(st player.State) bool { return st.Buffering })
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(point)
	s.settle(t, func(st player.State) bool { return st.Position == 22*time.Second })
	// Refreshing the controls must not replay the sheet's entrance either.
	s.refreshChrome()
	tt.Advance(16 * time.Millisecond)
	if dialog, ok := tt.AccessByRole(ui.RoleDialog, locales.NowPlayingTitle()); !ok || abs32(dialog.Bounds.Y) > 0.5 {
		t.Fatalf("sheet moved during a refresh: %v", dialog.Bounds)
	}
}

// TestPhoneLyricsRank sets the line sung apart in the sheet's synced
// lyrics by its size too (#1057): the adjacent lines are slightly smaller, their
// words starting where the line sung's do, and the next line sung grows
// to its size as the song reaches it, rather than jumps.
func TestPhoneLyricsRank(t *testing.T) {
	const adjacentScale = 0.97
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
	if !near(width(sung), 1) || !near(width(before), adjacentScale) || !near(width(after), adjacentScale) {
		t.Errorf("at line 10, lines 9, 10 and 11 are drawn at %v, %v and %v of their size, want %v, 1 and %v",
			width(before), width(sung), width(after), adjacentScale, adjacentScale)
	}
	if !near(width(box(12)), 0.94) || !near(width(box(13)), 0.92) {
		t.Error("distant lines should shrink progressively")
	}
	if !near(start(before), start(sung)) || !near(start(after), start(sung)) {
		t.Errorf("the words of lines 9, 10 and 11 start at %v, %v and %v", start(before), start(sung), start(after))
	}
	at(22)
	tt.Advance(200 * time.Millisecond)
	if w := width(box(11)); w <= adjacentScale || w >= 1 {
		t.Errorf("mid-transition, line 11 is drawn at %v of its size, want between %v and 1", w, adjacentScale)
	}
	tt.Advance(time.Second)
	if w, was := width(box(11)), width(box(10)); !near(w, 1) || !near(was, adjacentScale) {
		t.Errorf("at line 11, lines 10 and 11 are drawn at %v and %v of their size, want %v and 1", was, w, adjacentScale)
	}
}

// Reading can time out before the next cue, especially in an instrumental break.
func TestPhoneLyricsResumeSameLine(t *testing.T) {
	_, tt, _ := sheetLyricsAt(t, 20)
	center := stageMid(t, tt, "Line number 10")
	tt.Scroll(ui.Point{X: 196, Y: 440}, 0, 100)
	tt.Advance(time.Second)
	row, ok := tt.Find("Line number 11")
	if !ok || stageAbs(row.W-393) > 1 || stageAbs(stageMid(t, tt, "Line number 10")-center) < 30 {
		t.Fatalf("scroll should reveal full-size lyrics, got %v", row)
	}
	tt.Advance(10 * time.Second)
	tt.Advance(time.Second)
	if delta := stageMid(t, tt, "Line number 10") - center; stageAbs(delta) > 3 {
		t.Fatalf("current line still displaced by %v after reading", delta)
	}
}

// TestPhoneLyricsBlur blurs inactive synced lyric lines in the phone's now
// playing sheet while following the song, and clears the blur once the user
// scrolls to read.
func TestPhoneLyricsBlur(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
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
	if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
		renderTo(t, shell, window, dir, "sheet-lyrics-tools")
	}
	tapOn(t, shell, window, more)
	tapOn(t, shell, window, locales.LyricsTimingTitle())
	window.Advance(sheetLyricsIdle)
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
	window.Advance(sheetLyricsIdle)
	if _, ok := window.AccessNamed(locales.PlayerSeek()); !ok {
		t.Error("controls disappeared while picking lyrics")
	}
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

// A second swipe may reverse the first before its spring settles.
func TestPhoneLyricsSheetSwipe(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	fingerSwipe(tt, 120, 500, 280, 500)
	if s.phone.pages.pageSignal().Peek() != sheetPlaying {
		t.Fatal("swipe from lyrics did not reveal cover")
	}
	if readingLyrics(&s.lyricsView.sheet) {
		t.Errorf("horizontal pager swipe on lyrics falsely triggered reading mode")
	}
	// Reverse direction before the first spring comes to rest.
	quickSwipe := func(x0, x1 float32) {
		tt.FingerDown(ui.Point{X: x0, Y: 500})
		for i := float32(1); i <= 6; i++ {
			tt.FingerMove(ui.Point{X: x0 + (x1-x0)*i/6, Y: 500})
			tt.Advance(16 * time.Millisecond)
		}
		tt.FingerUp(ui.Point{X: x1, Y: 500})
		tt.Advance(48 * time.Millisecond)
	}
	quickSwipe(280, 120)
	if s.phone.pages.pageSignal().Peek() != sheetLyrics {
		t.Fatalf("first quick swipe left landed on page %d, want lyrics (%d)", s.phone.pages.pageSignal().Peek(), sheetLyrics)
	}
	quickSwipe(120, 280)
	settle(tt)
	if s.phone.pages.pageSignal().Peek() != sheetPlaying {
		t.Fatalf("second quick swipe right mid-transition landed on page %d, want playing (%d)", s.phone.pages.pageSignal().Peek(), sheetPlaying)
	}
}

func TestPhoneBarSwipe(t *testing.T) {
	asDevice(t, "android", 360, 640)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks[:3], 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 360, 640)
	show(s, tt, "/library")
	settle(tt)
	r, ok := tt.Find(locales.PlayerOpenNowPlaying())
	if !ok {
		t.Fatal("missing phone player")
	}
	x, y := r.X+r.W-20, r.Y+r.H/2
	fingerSwipe(tt, x, y, x-24, y)
	fingerSwipe(tt, x, y, x-52, y-90)
	tt.FingerDown(ui.Point{X: x, Y: y})
	tt.FingerMove(ui.Point{X: x - 80, Y: y})
	tt.Frame()
	tt.FingerCancel()
	settle(tt)
	if s.phone.sheet || s.p.State().Index != 0 {
		t.Fatal("short, vertical or canceled swipe activated the player")
	}
	fingerSwipe(tt, x, y, x-80, y)
	s.settle(t, func(st player.State) bool { return st.Index == 1 && st.Playing && !st.Loading })
	tt.Frame()
	fingerSwipe(tt, x-80, y, x, y)
	s.settle(t, func(st player.State) bool { return st.Index == 0 && st.Playing && !st.Loading })
	tt.Frame()
	if s.phone.sheet {
		t.Fatal("a swipe opened the sheet")
	}
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	if !s.phone.sheet || s.phone.pages.pageSignal().Peek() != sheetPlaying {
		t.Fatal("a tap after a swipe didn't open Now playing")
	}
}

func TestPhoneQueueShortcutAndTouch(t *testing.T) {
	asDevice(t, "android", 360, 640)
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: testTracks[:3]})
	tt := testerOf(t, s, 360, 640)
	show(s, tt, "/library")
	tapOn(t, s, tt, locales.PlayerQueue())
	settle(tt)
	if s.phone.sheet || !s.queueOpenSignal().Peek() || !tt.HasText(locales.LibraryTrackCount(2)) {
		t.Fatalf("queue shortcut opened page %d: %q", s.phone.pages.pageSignal().Peek(), tt.Texts())
	}
	a, ok := tt.Find(locales.PanelPlayTrack(testTracks[1].Title))
	b, found := tt.Find(locales.PanelPlayTrack(testTracks[2].Title))
	if !ok || !found || a.X < 0 || a.X >= 360 {
		t.Fatalf("queue covers missing: %v and %v", a, b)
	}
	x := a.X - gripDragWidth/2
	fingerSwipe(tt, x, a.Y+a.H/2, x, b.Y+b.H/2)
	s.settle(t, func(st player.State) bool { return st.Queue[1].Track.ID == testTracks[2].ID })
	tt.Frame()
	if s.p.State().Index != 0 {
		t.Fatal("drag played a track")
	}
	tapOn(t, s, tt, locales.TracksMoreFor(testTracks[1].Title))
	if s.p.State().Index != 0 {
		t.Fatal("opening the menu played the track")
	}
	settle(tt)
	tapOn(t, s, tt, locales.PanelRemoveFromQueue())
	settle(tt)
	tt.Frame()
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 })
	tt.Frame()
	tapOn(t, s, tt, testTracks[2].Title)
	s.settle(t, func(st player.State) bool { return st.Index == 1 && st.Playing })
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	if s.router.Path() != "/library" || s.phone.pages.pageSignal().Peek() != sheetPlaying || !s.phone.sheet {
		t.Fatal("opening Now playing from the bar lost the previous page or reopened the queue")
	}
	tapOn(t, s, tt, locales.TracksMoreFor(testTracks[2].Title))
	settle(tt)
	tapOn(t, s, tt, locales.PanelGoToAlbum())
	tt.Frame()
	settle(tt)
	if s.router.Location() != albumPath(testTracks[2].Album.ID) || s.phone.sheet {
		t.Fatalf("album link opened %q, sheet open %v", s.router.Location(), s.phone.sheet)
	}
}

// A second controller can reorder the queue between press and release.
// Two occurrences of the same track must still be independently removable.
func TestPhoneQueueMenuFollowsEntry(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{testTracks[0], testTracks[1], testTracks[1]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 390, 844)
	tapOn(t, s, tt, locales.PlayerQueue())
	settle(tt)
	tapOn(t, s, tt, locales.TracksMoreFor(testTracks[1].Title))
	settle(tt)
	a := s.actionSheetSignal().Peek()
	if a == nil || a.uid == "" {
		t.Fatal("missing queue actions")
	}
	tapOn(t, s, tt, locales.CollectionMore())
	settle(tt)
	remove, ok := tt.AccessByRole(ui.RoleMenuItem, locales.PanelRemoveFromQueue())
	if !ok {
		t.Fatalf("missing removal in %q", menuLabels(tt))
	}
	before := s.p.State().Queue
	pos := ui.Point{X: remove.Bounds.X + 10, Y: remove.Bounds.Y + remove.Bounds.H/2}
	tt.FingerDown(pos)
	s.p.MoveEntry(before[1].UID, before[2].UID)
	s.settle(t, func(st player.State) bool { return st.Queue[1].UID == before[2].UID })
	tt.FingerUp(pos)
	settle(tt)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 })
	if got := s.p.State().Queue[1].UID; got == a.uid {
		t.Errorf("removed the wrong occurrence, selected UID %q remains", got)
	}
}

func TestPhoneQueueScrollAfterRemoval(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	album := pullAlbum(s, 50)
	s.p.PlayTracks(album.value.Tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 390, 844)
	tapOn(t, s, tt, locales.PlayerQueue())
	settle(tt)
	tt.Scroll(ui.Point{X: 150, Y: 680}, 0, 600)
	settle(tt)
	before, ok := tt.Find("Lantern 13")
	if !ok || before.Y < 844*0.29 || before.Y+before.H > 844 {
		t.Fatalf("queue did not scroll to the target: %v", before)
	}
	tapOn(t, s, tt, locales.TracksMoreFor("Lantern 13"))
	settle(tt)
	tapOn(t, s, tt, locales.PanelRemoveFromQueue())
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 49 })
	settle(tt)
	if after, ok := tt.Find("Lantern 14"); !ok || abs32(after.Y-before.Y) > 1 {
		t.Errorf("next row moved to %v, want %v", after, before)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	tapOn(t, s, tt, locales.PlayerQueue())
	settle(tt)
	if y := s.phone.queueScroll.Y(); y != 0 {
		t.Errorf("queue reopened at %v", y)
	}
}

func TestPhoneGoToAlbumAlreadyShowing(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	album := pullAlbum(s, 10).value
	album.Tracks[1].Album = &media.Ref{ID: album.ID, Name: album.Title}
	s.p.PlayTracks(album.Tracks, 1)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 390, 844)
	path := albumPath(album.ID)
	show(s, tt, path)
	for _, button := range []string{locales.PlayerOpenNowPlaying(), locales.PlayerQueue()} {
		tapOn(t, s, tt, button)
		settle(tt)
		more := sheetControl(t, tt, locales.TracksMoreFor(album.Tracks[1].Title))
		tap(s, tt, more.X+more.W/2, more.Y+more.H/2)
		settle(tt)
		tapOn(t, s, tt, locales.PanelGoToAlbum())
		settle(tt)
		if s.router.Location() != path || s.phone.sheet || s.queueOpenSignal().Peek() || s.actionSheetSignal().Peek() != nil {
			t.Fatalf("going to the album from %q did not reveal %q", button, path)
		}
	}
	s.router.Back()
	if s.router.Location() != "/" {
		t.Errorf("album navigation added history: back to %q", s.router.Location())
	}
}

// Swiping the credits should scroll a long queue, even though its rows
// support both tapping and drag-and-drop.
func TestPhoneQueueScroll(t *testing.T) {
	asDevice(t, "android", 360, 640)
	s := newTestShell(t)
	var tracks []media.Track
	for range 5 {
		tracks = append(tracks, testTracks...)
	}
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 360, 640)
	settle(tt)
	tapOn(t, s, tt, locales.PlayerQueue())
	settle(tt)
	before, ok := tt.Find(testTracks[2].Title)
	if !ok || before.Y > 600 {
		t.Fatalf("missing queue title at %v", before)
	}
	x, y := before.X+10, before.Y+before.H/2
	tt.FingerDown(ui.Point{X: x, Y: y})
	for i := float32(1); i <= 8; i++ {
		tt.FingerMove(ui.Point{X: x, Y: y - 16*i})
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(300 * time.Millisecond)
	tt.FingerUp(ui.Point{X: x, Y: y - 128})
	settle(tt)
	if after, ok := tt.Find(testTracks[2].Title); !ok || after.Y >= before.Y-60 || !s.queueOpenSignal().Peek() {
		t.Fatalf("scroll moved title from %v to %v, sheet open %v", before, after, s.queueOpenSignal().Peek())
	}
	st := s.p.State()
	if st.Index != 0 || st.Queue[4].Track.ID != testTracks[4].ID {
		t.Fatal("scroll selected or reordered a track")
	}
}

// Reopen from lyrics. The previous swipe offset must not override the
// flight from the dock before the new pager has measured its width.
func TestPhoneFlight(t *testing.T) {
	s, tt, _ := sheetLyricsAt(t, 20)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	toggle := func() ui.Rect {
		r, ok := tt.Find(locales.PlayerPause())
		if !ok {
			t.Fatal("pause button missing")
		}
		return r
	}
	sleeve := func() ui.Rect {
		t.Helper()
		for _, n := range tt.AccessAll() {
			if n.Name == s.lyricsTitle() && abs32(n.Bounds.W-n.Bounds.H) < 1 && n.Bounds.W > 44 {
				return n.Bounds
			}
		}
		t.Fatal("missing sleeve")
		return ui.Rect{}
	}
	start := toggle()
	if err := tt.Click(locales.PlayerOpenNowPlaying()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for range 6 {
		tt.Advance(16 * time.Millisecond)
	}
	mid, opening := toggle(), sleeve()
	settle(tt)
	end, full := toggle(), sleeve()
	if mid.X >= start.X || mid.X <= end.X || opening.W >= full.W || opening.Y <= full.Y || opening.Y >= start.Y {
		t.Fatalf("toggle %v -> %v -> %v, cover %v -> %v", start, mid, end, opening, full)
	}
	tt.FingerDown(ui.Point{X: 320, Y: 300})
	for i := 1; i <= 6; i++ {
		tt.FingerMove(ui.Point{X: 320 - float32(i)*40, Y: 300})
		tt.Advance(16 * time.Millisecond)
	}
	half := sleeve()
	if half.W >= full.W || half.Y >= full.Y || half.X < 0 || toggle() != end {
		t.Fatalf("cover %v -> %v, toggle %v -> %v", full, half, end, toggle())
	}
	tt.FingerUp(ui.Point{X: 80, Y: 300})
	settle(tt)
	if s.phone.pages.pageSignal().Peek() != sheetLyrics || toggle() != end {
		t.Fatal("transport moved on entering lyrics")
	}
}

func TestPhonePlayerReturn(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		home bool
	}{
		{"dock", 360, 740, false}, {"home", 430, 900, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asDevice(t, "android", tc.w, tc.h)
			s := newTestShell(t)
			if tc.home {
				was := i18n.Locale()
				i18n.SetLocaleFunc(func() string { return "zh-Hans" })
				t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
			}
			tr := testTracks[0]
			tr.Artwork = []media.Image{{URL: stageCoverURL, Width: 600, Height: 600}}
			s.art.src = stageCover{}
			s.loads["lyrics:"+tr.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Lines: stageSong}}
			s.p.PlayTracks([]media.Track{tr}, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := testerOf(t, s, tc.w, tc.h)
			if tc.home {
				s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{Title: "Songs", Source: media.SourceYouTube, Items: []media.Item{{Kind: media.ItemTrack, Track: &tr}}}}}
			}
			tt.SetInsets(36, 0, 24, 0)
			show(s, tt, "/")
			coversLoad(t, s, tt)
			settle(tt)
			label := locales.PlayerOpenNowPlaying()
			if tc.home {
				label = tr.Title
			}
			open := func() { tapOn(t, s, tt, label); settle(tt) }
			open()
			if !s.phone.pages.covered.Peek() {
				t.Fatal("full player left the page painting underneath")
			}
			if !s.phone.sheet || s.phone.pages.fromHome != tc.home {
				t.Fatal("wrong source")
			}
			x := float32(tc.w) / 2
			tt.FingerDown(ui.Point{X: x, Y: 260})
			tt.FingerMove(ui.Point{X: x, Y: 285})
			tt.Frame()
			held := s.phone.pages.expand.Peek()
			if held >= 1 || s.phone.pages.covered.Peek() {
				t.Fatal("first pull did not expose the page")
			}
			tt.Advance(120 * time.Millisecond)
			if got := s.phone.pages.expand.Peek(); got != held {
				t.Fatalf("held player drifted from %v to %v", held, got)
			}
			tt.FingerUp(ui.Point{X: x, Y: 285})
			settle(tt)
			if !s.phone.sheet || !s.phone.pages.covered.Peek() || s.phone.pages.expand.Peek() != 1 {
				t.Fatal("short pull did not spring back")
			}
			tt.FingerDown(ui.Point{X: x, Y: 260})
			for i := 1; i <= 10; i++ {
				tt.FingerMove(ui.Point{X: x, Y: 260 + float32(i)*10})
				tt.Advance(16 * time.Millisecond)
			}
			if p := s.phone.pages.expand.Peek(); p <= 0 || p >= 1 {
				t.Fatalf("drag progress %v", p)
			}
			tt.FingerUp(ui.Point{X: x, Y: 360})
			tt.Advance(90 * time.Millisecond)
			if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
				saveRenderFrame(t, tt, dir, "return-"+tc.name)
			}
			dialog, ok := tt.AccessByRole(ui.RoleDialog, locales.NowPlayingTitle())
			src, _ := s.phone.pages.source()
			if !ok || dialog.Bounds.Y <= 0 || dialog.Bounds.Y >= src.Y || dialog.Bounds.W >= float32(tc.w) {
				t.Fatalf("return %v toward %v", dialog.Bounds, src)
			}
			settle(tt)
			if s.phone.sheet || s.phone.pages.expand.Peek() != 0 {
				t.Fatal("100 DIP pull did not close player")
			}
			open()
			tt.FingerDown(ui.Point{X: x, Y: 260})
			for i := 1; i <= 2; i++ {
				tt.FingerMove(ui.Point{X: x, Y: 260 + float32(i)*24})
			}
			tt.FingerUp(ui.Point{X: x, Y: 308})
			settle(tt)
			if s.phone.sheet {
				t.Fatal("short flick did not close player")
			}
			open()
			fingerSwipe(tt, x+90, 260, x-90, 260)
			if s.phone.pages.pageSignal().Peek() != sheetLyrics {
				t.Fatal("swipe did not open lyrics")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Advance(90 * time.Millisecond)
			if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
				saveRenderFrame(t, tt, dir, "lyrics-return-"+tc.name)
			}
			if p := s.phone.pages.expand.Peek(); p <= 0 || p >= 1 {
				t.Fatalf("back from lyrics skipped return: %v", p)
			}
			settle(tt)
			open()
			tt.FingerDown(ui.Point{X: x, Y: 260})
			tt.FingerMove(ui.Point{X: x, Y: 370})
			tt.CancelPress()
			settle(tt)
			if !s.phone.sheet || s.phone.pages.expand.Peek() != 1 {
				t.Fatal("cancelled drag closed player")
			}
			tapOn(t, s, tt, locales.NotchPanelClosePlayer())
			settle(tt)
			if s.phone.sheet {
				t.Fatal("collapse button left player open")
			}
		})
	}
}
