package main

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/locales"
	"github.com/mixyun/mixyun/lyrics"
)

// TestVisualizerOfSilence draws nothing while MixYun hears nothing, as
// of a Spotify device elsewhere: no flat line of bars, which would look
// broken.
func TestVisualizerOfSilence(t *testing.T) {
	s := newTestShell(t)
	s.st.Playing = true
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(240), style.Height(240), style.Background(style.RGB(0, 0, 0))).Children(func() { s.visualizer(80) })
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
	s.refreshChrome()
	tt := ui.NewTester(s.view, 1280, 820)
	for range 4 {
		tt.Frame()
	}
	short := s.lyricsView.room
	tt.Resize(1280, 1220)
	for range 4 {
		tt.Frame()
	}
	if tall := s.lyricsView.room; short < 420 || tall-short < 399 || tall-short > 401 {
		t.Errorf("lyrics took %v in a window 820 high, %v in one 1220 high", short, tall)
	}
}

// Even a short desktop window gives the lyrics the full height.
func TestNowPlayingShortWindow(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.navigate("/now-playing")
	s.panel = ""
	s.refreshChrome()
	tt := ui.NewTester(s.view, 1280, 480)
	for range 4 {
		tt.Frame()
	}
	if room := s.lyricsView.room; room != 480 {
		t.Errorf("lyrics took %v in a window 480 high", room)
	}
}

func TestNowPlayingPointerControls(t *testing.T) {
	s := markedShell(t)
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/now-playing")
	check := func(want bool) {
		t.Helper()
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		for _, label := range []string{locales.TopbarBack(), locales.RailExpand()} {
			r, ok := tt.Find(label)
			if s.nowControls.vis.Peek() != want || (ok && r.H > 0 && r.W > 0) != want {
				t.Fatalf("want %q visible=%v, bounds=%v, found=%v", label, want, r, ok)
			}
		}
	}
	// The folded icons float directly over the stationary lyrics backdrop.
	before := tt.Image()
	tt.MoveTo(ui.Point{X: 900, Y: 410})
	check(true)
	after := tt.Image()
	for _, x := range []int{8, foldedRailWidth - 1} {
		if at(before, x, 160) != at(after, x, 160) {
			t.Errorf("showing the folded rail painted over the backdrop at x=%d", x)
		}
	}
	tt.Advance(2 * time.Second)
	tt.MoveTo(ui.Point{X: 900, Y: 420})
	tt.Frame()
	tt.Advance(time.Second)
	check(true)
	tt.Advance(2 * time.Second)
	check(false)
	tt.MoveTo(ui.Point{X: 640, Y: 410})
	check(true)
	tt.MoveTo(ui.Point{X: -10, Y: -10})
	check(false)
	tt.MoveTo(ui.Point{X: 640, Y: 410})
	check(true)
	if seek, ok := tt.Find(locales.PlayerSeek()); !ok || seek.X < s.railWidth() {
		t.Fatalf("navigation covers playback: %v", seek)
	}
}

func TestLyricsRailPointerActivity(t *testing.T) {
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{
		Synced: true, Source: "Plugin", Language: "zh", Lines: []lyrics.Line{{Text: "窗台上的小风车"}},
	}}
	s.set.LyricsTranslateTo = "zh"
	s.set.LyricsTranslate = []string{"", "zh"}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := tester(t, s)
	show(s, tt, "/now-playing")
	away := ui.Point{X: 460, Y: 360}
	tt.MoveTo(away)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	clock, ok := tt.Find(locales.LyricsShowAs())
	if !ok || clock.W == 0 {
		t.Fatal("missing sync button")
	}
	if tt.HasText(locales.LyricsTranslateLyrics()) || s.loads[s.translationKey(testTracks[0], "zh")] != nil {
		t.Fatal("offered or requested a translation into the lyrics' own language")
	}
	// A transparent icon still has bounds. Check what actually got painted
	// without navigating or rebuilding the page between pointer events.
	check := func(want bool) {
		t.Helper()
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		if got := inkIn(tt.Image(), clock, s.lk.accent); (got > 0) != want {
			t.Fatalf("sync button at %v: %d accent pixels, want visible=%v", clock, got, want)
		}
	}
	check(true)
	if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
		saveRenderFrame(t, tt, dir, "lyrics-tools")
	}
	tt.Advance(playbackIdle)
	check(false)
	tt.MoveTo(ui.Point{X: 460, Y: 366})
	check(true)
	tt.MoveTo(clock.Center())
	tt.Advance(playbackIdle + time.Second)
	check(true)
	tt.MoveTo(away)
	tt.Advance(playbackIdle + time.Second)
	check(false)
	tt.MoveTo(clock.Center())
	check(true)
	tt.ClickAt(clock.Center())
	if !s.set.LyricsPlain {
		t.Fatal("sync button did not respond after reappearing")
	}
	tt.ClickAt(clock.Center())
	if s.set.LyricsPlain {
		t.Fatal("sync button did not switch back to timed lyrics")
	}
	tt.MoveTo(away)
	tt.Advance(playbackIdle + time.Second)
	check(false)
	tt.MoveTo(clock.Center())
	check(true)
}

func TestNowPlayingPointerMenus(t *testing.T) {
	outputs := []app.OutputDevice{{ID: "hp", Name: "Headphones"}, {ID: "sp", Name: "Speakers", Default: true}}
	for _, tc := range []struct{ button, item string }{
		{locales.SpeedTitle(), "1.5×"},
		{locales.OutputChoiceButton(locales.OutputChoiceSystemDefault()), "Headphones"},
		{locales.RailYourMixes(), locales.RailLikedSongs()},
	} {
		t.Run(tc.button, func(t *testing.T) {
			s := miniShell(t, outputs)
			tt := tester(t, s)
			// Exercise the in-window device menu alongside the speed and mixes popovers.
			tt.SetSystemMenus(false)
			settleOutput(t, s, tt)
			show(s, tt, "/now-playing")
			tt.MoveTo(ui.Point{X: 900, Y: 410})
			tt.Frame()
			tt.Advance(controlsFade.Duration)
			click(t, s, tt, tc.button)
			item, ok := tt.Find(tc.item)
			if !ok {
				t.Fatalf("menu did not show %q", tc.item)
			}
			tt.MoveTo(item.Center())
			tt.Frame()
			tt.Advance(playbackIdle + time.Second)
			if r, ok := tt.Find(tc.item); !ok || r != item {
				t.Fatalf("after hovering %q, got %v (found=%v), want %v", tc.item, r, ok, item)
			}
			tt.ClickAt(item.Center())
			tt.Frame()
			switch tc.button {
			case locales.SpeedTitle():
				if got := s.svc.Preferences.Get().SongSpeed; got != 1.5 {
					t.Fatalf("song speed = %v", got)
				}
				tt.Advance(playbackIdle + time.Second)
				if r, ok := tt.Find(locales.TopbarBack()); ok && r.H > 0 {
					t.Fatal("top bar stayed visible after choosing a speed")
				}
			case locales.RailYourMixes():
				if got := s.router.Path(); got != "/library/liked" {
					t.Fatalf("opened %q", got)
				}
			case locales.OutputChoiceButton(locales.OutputChoiceSystemDefault()):
				if got := s.svc.Preferences.Get().OutputDevice.ID; got != "hp" {
					t.Fatalf("output device = %q", got)
				}
			}
		})
	}
}

func TestNowPlayingQueueLayout(t *testing.T) {
	s := markedShell(t)
	tt := testerOf(t, s, 1067, 730)
	show(s, tt, "/now-playing")
	click(t, s, tt, locales.PlayerQueue())
	tt.Advance(4 * time.Second)
	tt.Advance(time.Second)
	next, found := tt.Find(locales.PanelPlayTrack(testTracks[1].Title))
	second, ok := tt.Find(locales.PanelPlayTrack(testTracks[2].Title))
	if !ok || !found || next.Y > 120 || next.X != second.X || next.W <= second.W || next.Y+next.H >= second.Y {
		t.Fatalf("next %v, second %v", next, second)
	}
	before, _ := tt.Find(testTracks[1].Title)
	tt.MoveTo(ui.Point{X: next.X + 10, Y: next.Y + 10})
	tt.Frame()
	if after, ok := tt.Find(testTracks[1].Title); !ok || before != after {
		t.Fatalf("hover moved the track title from %v to %v", before, after)
	}
	click(t, s, tt, locales.PanelRemoveTrack(testTracks[1].Title))
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-1 })
	tt.Frame()
	if promoted, ok := tt.Find(locales.PanelPlayTrack(testTracks[2].Title)); !ok || promoted != next {
		t.Fatalf("new next track did not take the first slot: %v, want %v", promoted, next)
	}
}

func TestNowPlayingDeck(t *testing.T) {
	s := markedShell(t)
	s.panel = "queue"
	s.refreshChrome()
	tt := testerOf(t, s, 1100, 800)
	show(s, tt, "/now-playing")
	for _, size := range [][2]int{{1100, 800}, {600, 480}, {1280, 480}} {
		w, h := size[0], size[1]
		tt.Resize(float32(w), float32(h))
		tt.MoveTo(ui.Point{X: float32(w) / 2, Y: float32(h) / 2})
		for range 4 {
			tt.Frame()
		}
		tt.Advance(time.Second)
		seek, ok := tt.Find(locales.PlayerSeek())
		next, found := tt.Find(locales.PlayerNext())
		// The deck stays in the left half of the space beside navigation.
		if !ok || !found || seek.X < s.railWidth() || seek.X+seek.W > (float32(w)+s.railWidth())/2 || next.Y < seek.Y+seek.H || next.Y+next.H > float32(h) || next.X < seek.X || next.X+next.W > seek.X+seek.W {
			t.Fatalf("%v: seek %v, next %v", size, seek, next)
		}
		click(t, s, tt, locales.PlayerQueue())
		if after, _ := tt.Find(locales.PlayerSeek()); !s.nowQueue || after != seek {
			t.Fatalf("queue moved seek from %v to %v", seek, after)
		}
		click(t, s, tt, locales.PlayerQueue())
		if s.nowQueue || s.panel != "queue" {
			t.Fatal("player queue changed the library panel")
		}
	}
}

func TestNowPlayingCentersSongEnds(t *testing.T) {
	lines := []lyrics.Line{{Text: "First verse"}, {TimeMs: 5000, Text: "Last verse"}}
	for i, line := range lines {
		_, tt := sungOn(t, "/now-playing", "en", lines, time.Duration(1+5*i)*time.Second)
		for range 4 {
			tt.Frame()
		}
		tt.Advance(time.Second)
		r, ok := tt.Find(line.Text)
		if y := r.Y + r.H/2; !ok || y < 430 || y > 470 {
			t.Errorf("%q at %v, want center near 450", line.Text, r)
		}
	}
}

func TestNowPlayingGlidesBetweenLines(t *testing.T) {
	var lines []lyrics.Line
	for i := range 24 {
		lines = append(lines, lyrics.Line{TimeMs: i * 3000, Text: "line " + count(i)})
	}
	s, tt := sungOn(t, "/now-playing", "en", lines, 30*time.Second)
	tt.Advance(time.Second)
	center := stageMid(t, tt, "line 10")
	start := stageMid(t, tt, "line 11")
	s.p.Time(33*time.Second, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 33*time.Second })
	tt.Frame()
	first := stageMid(t, tt, "line 11")
	tt.Advance(180 * time.Millisecond)
	mid := stageMid(t, tt, "line 11")
	// A high-refresh display can exhaust the initial layout guard before
	// the animation has landed. The next line must still follow the song.
	s.lyricsView.page.autoFrames = 0
	tt.Advance(time.Second)
	end := stageMid(t, tt, "line 11")
	if stageAbs(first-start) > 3 || mid >= first || mid <= center+3 || stageAbs(end-center) > 3 {
		t.Fatalf("next line at %v → %v → %v → %v, want a glide to %v", start, first, mid, end, center)
	}
	s.p.Time(36*time.Second, 200*time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 36*time.Second })
	tt.Advance(time.Second)
	if y := stageMid(t, tt, "line 12"); stageAbs(y-center) > 3 {
		t.Fatalf("after the glide, next line at %v, want %v", y, center)
	}
}

func TestNowPlayingSeekResumesLyricsAfterScroll(t *testing.T) {
	for _, mode := range []string{"standard", "reduced"} {
		t.Run(mode, func(t *testing.T) {
			checkSeekAfterScroll(t, mode)
		})
	}
}

func checkSeekAfterScroll(t *testing.T, mode string) {
	t.Helper()
	var lines []lyrics.Line
	for i := range 45 {
		lines = append(lines, lyrics.Line{TimeMs: i * 5000, Text: "line " + count(i)})
	}
	s, tt := sungOn(t, "/now-playing", "en", lines, 2*time.Second)
	tt.SetPreferences(ui.Preferences{ReduceMotion: mode == "reduced"})
	tt.Frame()
	// Capture the actual interaction frames without advancing the test clock.
	capture := func(name string) {
		t.Helper()
		if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
			saveRenderFrame(t, tt, dir, "seek-"+mode+"-"+name)
		}
	}
	capture("01-start")
	row, ok := tt.Find("line 2")
	if !ok {
		t.Fatal("missing lyric row")
	}
	tt.Scroll(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}, 0, 300)
	tt.Frame()
	view := &s.lyricsView.page
	if !readingLyrics(view) {
		t.Fatal("scroll did not reach the lyrics")
	}
	capture("02-read")
	bar, ok := tt.Find("Seek")
	if !ok {
		t.Fatal("missing progress slider")
	}
	y := bar.Y + bar.H/2
	tt.Press(ui.Point{X: bar.X + bar.W/4, Y: y}, 0)
	tt.Frame()
	capture("03-press")
	tt.MoveTo(ui.Point{X: bar.X + bar.W/2, Y: y})
	tt.Frame()
	if !readingLyrics(view) {
		t.Fatal("drag interrupted reading before release")
	}
	capture("04-drag")
	tt.Release(ui.Point{X: bar.X + bar.W/2, Y: y})
	tt.Frame()
	s.settle(t, func(st player.State) bool { return (st.Position - 100*time.Second).Abs() < 2*time.Second })
	tt.Frame()
	tt.Frame()
	if readingLyrics(view) || view.scrolled != 20 || !tt.HasText("line 20") {
		t.Fatalf("after seek at %v, following line %d, visible %q", s.st.Position, view.scrolled, tt.Texts())
	}
	tt.Advance(time.Second)
	r, ok := tt.Find("line 20")
	if y := r.Y + r.H/2; !ok || y < 430 || y > 470 {
		t.Fatalf("after seek, line 20 at %v, want center near 450", r)
	}
	capture("05-follow")
}

// Centering the first and last lines leaves large scroll padding. In the
// middle of a song the list must also paint the lines inside that padding.
func TestLyricsFillTallWindow(t *testing.T) {
	lines := make([]lyrics.Line, 80)
	for i := range lines {
		lines[i] = lyrics.Line{TimeMs: i * 2000, Text: "Line " + count(i)}
	}
	for _, stage := range []bool{false, true} {
		var tt *ui.Tester
		if stage {
			_, tt = stageOn(t, lines, 81*time.Second, false)
		} else {
			_, tt = sungOn(t, "/now-playing", "en", lines, 81*time.Second)
		}
		defer tt.Close()
		tt.Resize(1101, 1196)
		for range 5 {
			tt.Frame()
		}
		tt.Advance(time.Second)
		top, bottom := float32(1196), float32(0)
		for _, line := range lines {
			if r, ok := tt.Find(line.Text); ok && r.Y >= 0 && r.Y+r.H <= 1196 {
				top = min(top, r.Y)
				bottom = max(bottom, r.Y+r.H)
			}
		}
		if r, ok := tt.Find(lines[40].Text); !ok || stageAbs(r.Y+r.H/2-598) > 45 {
			t.Errorf("stage=%v: current line off center: %v", stage, r)
		}
		if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
			name := "tall-page"
			if stage {
				name = "tall-stage"
			}
			saveRenderFrame(t, tt, dir, name)
		}
		if top > 200 || bottom < 996 {
			t.Errorf("stage=%v: lyrics only span y=%.0f..%.0f in a 1196 DIP window", stage, top, bottom)
		}
	}
}
