package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// touchAlbum is a window of w by h on an album of twelve tracks, on a
// phone or not, as it sets onPhone, which the test puts back.
func touchAlbum(t *testing.T, phone bool, w, h int) (*shell, *ui.Tester, *loaded[media.Album]) {
	t.Helper()
	onPhone = phone
	s := newTestShell(t)
	l := pullAlbum(s, 12)
	tt := testerOf(t, s, w, h)
	show(s, tt, "/album/al-x")
	return s, tt, l
}

// titlePlaying is the title of the track the player plays, "" for none,
// once the player has handled the taps and clicks the test made.
func titlePlaying(t testing.TB, s *shell) string {
	t.Helper()
	s.drain()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.p.WaitPending(ctx); err != nil {
		t.Fatalf("the player didn't settle: %v", err)
	}
	s.drain()
	if cur, ok := s.p.State().Current(); ok {
		return cur.Track.Title
	}
	return ""
}

// TestPhoneTapPlays plays a track at a finger's tap on a phone (#891),
// where a computer's click selects nothing and plays nothing, and its
// double click plays.
func TestPhoneTapPlays(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		w, h := 1280, 820
		if phone {
			w, h = 390, 844
		}
		s, tt, _ := touchAlbum(t, phone, w, h)
		r, ok := tt.Find("Lantern 2")
		if !ok {
			t.Fatalf("on a phone %v, no Lantern 2: %q", phone, tt.Texts())
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		if phone {
			tap(s, tt, x, y)
			if got := titlePlaying(t, s); got != "Lantern 2" {
				t.Errorf("a phone's tap played %q", got)
			}
			continue
		}
		tt.ClickAt(ui.Point{X: x, Y: y})
		tt.Advance(time.Second)
		if got := titlePlaying(t, s); got != "" {
			t.Errorf("a computer's click played %q", got)
		}
		tt.ClickAt(ui.Point{X: x, Y: y})
		tt.ClickAt(ui.Point{X: x, Y: y})
		if got := titlePlaying(t, s); got != "Lantern 2" {
			t.Errorf("a computer's double click played %q", got)
		}
	}
}

// TestPhoneLongPressMenu opens a track's menu as a finger holds its row
// half a second, with Select, which starts picking tracks, and plays
// nothing as it lifts.
func TestPhoneLongPressMenu(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	s, tt, _ := touchAlbum(t, true, 390, 844)
	r, ok := tt.Find("Lantern 3")
	if !ok {
		t.Fatalf("no Lantern 3: %q", tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.FingerDown(ui.Point{X: x, Y: y})
	tt.Advance(700 * time.Millisecond)
	tt.FingerUp(ui.Point{X: x, Y: y})
	tt.Frame()
	if menu := tt.Menu(); !slices.Contains(menu, locales.TrackSelectItem()) {
		t.Errorf("a long press opened %q, not the track's menu", menu)
	}
	if got := titlePlaying(t, s); got != "" {
		t.Errorf("the long press played %q", got)
	}
}

// TestPhoneRowMenuShows shows each track's menu button on a phone, as a
// finger has no pointer to bring it, and keeps it unseen on a computer's
// rows the pointer isn't on.
func TestPhoneRowMenuShows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		w, h := 1280, 820
		if phone {
			w, h = 390, 844
		}
		_, tt, _ := touchAlbum(t, phone, w, h)
		tt.Frame()
		r, ok := tt.Find(locales.TracksMoreFor("Lantern 4"))
		if !ok {
			t.Fatalf("on a phone %v, no menu button on Lantern 4", phone)
		}
		if got := drawnIn(tt, r, w); got != phone {
			t.Errorf("on a phone %v, Lantern 4's menu button shows %v", phone, got)
		}
	}
}

// drawnIn reports whether anything is drawn in r of the window, w DIPs wide:
// a pixel unlike its top left one.
func drawnIn(tt *ui.Tester, r ui.Rect, w int) bool {
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / float32(w)
	x0, y0 := int(r.X*scale), int(r.Y*scale)
	ground := img.RGBAAt(x0, y0)
	for y := y0; y < int((r.Y+r.H)*scale); y++ {
		for x := x0; x < int((r.X+r.W)*scale); x++ {
			if img.RGBAAt(x, y) != ground {
				return true
			}
		}
	}
	return false
}

// TestPhoneTilePlays shows the play circle of each tile that plays on a
// phone, as a finger has no pointer to bring it, and on a computer only
// under the pointer.
func TestPhoneTilePlays(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		onPhone = phone
		s := newTestShell(t)
		tt := testerOf(t, s, 390, 844)
		s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(1, 2)}
		show(s, tt, "/")
		if _, got := tt.Find(locales.TilesPlay("Album 0")); got != phone {
			t.Errorf("on a phone %v, Album 0's play circle shows %v", phone, got)
		}
	}
}

// TestPhonePullRefresh refreshes the page a finger pulls past its top on a
// phone, with the system's own indicator, which spins until the page has
// what it asked again for. A wheel or a touchpad pulls no strip there. A
// desktop's scrolling has no overscroll for a finger to pull, so the test
// pulls as MyGo tells a pull (pullToRefresh).
func TestPhonePullFromMiddle(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	defer func(was func(ui.Element, *ui.Signal[bool], func())) { pullToRefresh = was }(pullToRefresh)
	fire := false
	var refreshing *ui.Signal[bool]
	var onRefresh func()
	pullToRefresh = func(_ ui.Element, r *ui.Signal[bool], fn func()) {
		refreshing, onRefresh = r, fn
	}
	trigger := func() {
		if !fire {
			return
		}
		fire = false
		refreshing.Set(true)
		onRefresh()
	}
	shell, window, album := touchAlbum(t, true, 390, 600)
	window.Scroll(ui.Point{X: 195, Y: 300}, 0, 140)
	window.Advance(time.Second)
	if shell.pageY() <= 0 {
		t.Fatal("album did not scroll away from the top")
	}
	before := album.asks
	window.FingerDown(ui.Point{X: 195, Y: 150})
	for step := 1; step <= 10; step++ {
		window.FingerMove(ui.Point{X: 195, Y: 150 + float32(step)*36})
		window.Advance(16 * time.Millisecond)
	}
	if shell.pageY() != 0 {
		t.Fatalf("pull did not reach the top: %v", shell.pageY())
	}
	fire = true
	window.FingerUp(ui.Point{X: 195, Y: 510})
	trigger()
	window.Frame()
	if fire || album.asks != before || refreshing.Peek() {
		t.Fatal("a gesture starting in the middle refreshed the album")
	}
	window.Advance(time.Second)
	window.FingerDown(ui.Point{X: 195, Y: 150})
	window.FingerMove(ui.Point{X: 195, Y: 410})
	fire = true
	window.FingerUp(ui.Point{X: 195, Y: 410})
	trigger()
	window.Frame()
	if album.asks != before+1 {
		t.Fatal("fresh pull from the top did not refresh once")
	}
}

func TestPhonePullRefresh(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	defer func(was func(ui.Element, *ui.Signal[bool], func())) { pullToRefresh = was }(pullToRefresh)
	pulls := 0
	var refreshing *ui.Signal[bool]
	var onRefresh func()
	pullToRefresh = func(_ ui.Element, r *ui.Signal[bool], fn func()) {
		refreshing, onRefresh = r, fn
	}
	trigger := func() {
		if pulls == 0 {
			return
		}
		pulls--
		refreshing.Set(true)
		onRefresh()
	}
	s, tt, l := touchAlbum(t, true, 390, 844)
	notches(tt, 195, 400, 3)
	if shown, _ := pulling(tt); shown {
		t.Error("a phone shows the wheel's strip")
	}
	asks := l.asks
	pulls = 1
	trigger()
	tt.Frame()
	if l.asks == asks || !s.pull.touch.Peek() {
		t.Fatalf("a pull asked again %v, the indicator spins %v", l.asks != asks, s.pull.touch.Peek())
	}
	// The answers come as the window's would (Window.Update): each with a
	// frame.
	for range 5 {
		s.drain()
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	if s.refreshing() || s.pull.touch.Peek() {
		t.Errorf("the page has what it asked for: refreshing %v, the indicator spins %v", s.refreshing(), s.pull.touch.Peek())
	}
}
