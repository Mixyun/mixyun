package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPageEntry(t *testing.T) {
	for _, c := range []struct {
		from, to  string
		back, rtl bool
		want      style.Transform
		moves     bool
	}{
		{"/", "/search", false, false, style.Transform{Y: 10}, true},
		{"/search", "/settings", false, false, style.Transform{Y: 10}, true},
		{"/album/1", "/library", false, false, style.Transform{Y: 10}, true},
		{"/search", "/album/1", false, false, style.Transform{X: 24}, true},
		{"/album/1", "/artist/2", false, false, style.Transform{X: 24}, true},
		{"/search", "/album/1", false, true, style.Transform{X: -24}, true},
		{"/album/1", "/search", true, false, style.Transform{X: -24}, true},
		{"/library/liked", "/library/downloads", false, false, style.Transform{}, false},
		{"/settings", "/settings/accounts", false, false, style.Transform{}, false},
	} {
		got, moves := pageEntry(c.from, c.to, c.back, c.rtl)
		if got != c.want || moves != c.moves {
			t.Errorf("pageEntry(%q, %q, back %v, rtl %v) = %+v, %v; want %+v, %v", c.from, c.to, c.back, c.rtl, got, moves, c.want, c.moves)
		}
	}
}

// empty is a text of the stats page while nothing was counted.
const empty = "Nothing counted yet"

// TestPanelGrowsAndSettles opens and closes the queue in a layout that
// moves: the panel grows from the window's edge, and shrinks back to it,
// and the window asks for no frame once it's still.
func TestPanelGrowsAndSettles(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutExpressive)
	title := s.lk.words(locales.PanelUpNext())
	s.togglePanel("queue")
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	mid, _ := tt.Find(title)
	tt.Advance(time.Second)
	end, ok := tt.Find(title)
	if !ok || mid.X <= end.X {
		t.Errorf("the panel's title is at %v on the way, and at %v once open", mid.X, end.X)
	}
	settled(t, tt)
	s.togglePanel("queue")
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	if closing, ok := tt.Find(title); !ok || closing.X <= end.X {
		t.Errorf("closing, the panel's title is at %v, %v", closing.X, ok)
	}
	tt.Advance(time.Second)
	if tt.HasText(title) {
		t.Error("the closed panel still shows")
	}
	settled(t, tt)
}

// TestPanelOpenAtLaunch shows a panel the settings restore at once.
func TestPanelOpenAtLaunch(t *testing.T) {
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.Layout = settings.LayoutExpressive
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.panel = "queue"
	s.refreshChrome()
	tt := tester(t, s)
	if r, ok := tt.Find(s.lk.words(locales.PanelUpNext())); !ok || r.W == 0 || tt.FrameRequested() {
		t.Errorf("the panel there at launch shows at %v, %v, asking for frames %v", r, ok, tt.FrameRequested())
	}
}

// TestPageRisesAndSettles goes to another page in a layout that moves:
// it comes in from a little below, and the window settles.
func TestPageRisesAndSettles(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutExpressive)
	s.navigate("/stats")
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	mid, _ := tt.Find(empty)
	tt.Advance(time.Second)
	end, ok := tt.Find(empty)
	if !ok || mid.Y <= end.Y {
		t.Errorf("the page's text is at %v as it comes in, and at %v once in", mid.Y, end.Y)
	}
	settled(t, tt)
}

// TestStageOpensAndCloses opens the full-screen lyrics in a layout that
// moves, and closes them: nothing asks for frames once they're still.
func TestStageOpensAndCloses(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutExpressive)
	show(s, tt, "/stats")
	if !tt.HasText(empty) {
		t.Fatal("the page beneath the stage did not open")
	}
	s.stageOpenSignal().Set(true)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	mid, _ := tt.AccessByRole(ui.RoleDialog, locales.LyricsFullScreen())
	tt.Advance(time.Second)
	end, ok := tt.AccessByRole(ui.RoleDialog, locales.LyricsFullScreen())
	if !ok || mid.Bounds.Y <= end.Bounds.Y {
		t.Errorf("the stage is at %v as it opens, and at %v (%v) once open", mid.Bounds, end.Bounds, ok)
	}
	if tt.HasText(empty) {
		t.Error("the page is still visible beneath the open stage")
	}
	s.stageOpenSignal().Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText(empty) {
		t.Error("the page did not return after closing the stage")
	}
	settled(t, tt)
}

// TestStageTransitionClosesSmoothlyAndInterrupts checks that the full-screen
// lyrics animate both in and out on phones (including in LayoutTiles), reveal
// the view underneath during the close transition without blocking it, unmount
// cleanly once settled, and reverse smoothly if re-opened mid-close.
func TestStageTransitionClosesSmoothlyAndInterrupts(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, layout := range []settings.Layout{settings.LayoutBlend, settings.LayoutTiles} {
		t.Run(string(layout), func(t *testing.T) {
			s, _ := themed(t, "mix", layout)
			tt := testerOf(t, s, 390, 844)
			emptyText := s.lk.words(empty)
			show(s, tt, "/stats")
			if !tt.HasText(emptyText) {
				t.Fatal("the page beneath the stage did not open")
			}

			// Open: starts below its resting place while revealing the page underneath.
			s.stageOpenSignal().Set(true)
			tt.Frame()
			tt.Advance(16 * time.Millisecond)
			mid, ok := tt.AccessByRole(ui.RoleDialog, locales.LyricsFullScreen())
			if !ok {
				t.Fatal("stage dialog not present while opening")
			}
			if !tt.HasText(emptyText) {
				t.Error("the page underneath vanished before the stage finished opening")
			}
			tt.Advance(time.Second)
			end, ok := tt.AccessByRole(ui.RoleDialog, locales.LyricsFullScreen())
			if !ok || mid.Bounds.Y <= end.Bounds.Y {
				t.Errorf("opening stage was at %v, resting at %v (%v)", mid.Bounds, end.Bounds, ok)
			}
			if tt.HasText(emptyText) {
				t.Error("the page is still visible beneath the settled open stage")
			}
			settled(t, tt)

			// Close: stays mounted while animating out, immediately revealing the
			// page underneath and dropping dialog role/modality.
			s.stageOpenSignal().Set(false)
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
			if !tt.Animating() {
				t.Error("stage unmounted immediately instead of animating out")
			}
			if !tt.HasText(emptyText) {
				t.Error("the page underneath did not reappear while closing the stage")
			}
			if _, stillDialog := tt.AccessByRole(ui.RoleDialog, locales.LyricsFullScreen()); stillDialog {
				t.Error("closing stage kept RoleDialog instead of becoming inert")
			}

			// Re-open mid-close: smoothly reverses back to open and settles.
			s.stageOpenSignal().Set(true)
			tt.Frame()
			tt.Advance(time.Second)
			_, shown := tt.AccessByRole(ui.RoleDialog, locales.LyricsFullScreen())
			if !s.stageOpenSignal().Peek() || !shown {
				t.Fatalf("re-opened mid-close: open=%v shown=%v", s.stageOpenSignal().Peek(), shown)
			}
			if tt.HasText(emptyText) {
				t.Error("the page remained visible after re-opening mid-close")
			}
			settled(t, tt)

			// Close completely and verify unmount + zero pending frames.
			s.stageOpenSignal().Set(false)
			tt.Frame()
			tt.Advance(time.Second)
			if _, sh := tt.AccessByRole(ui.RoleDialog, locales.LyricsFullScreen()); sh {
				t.Error("stage stayed shown after close animation finished")
			}
			if !tt.HasText(emptyText) {
				t.Error("the page did not return after closing the stage")
			}
			settled(t, tt)
		})
	}
}
