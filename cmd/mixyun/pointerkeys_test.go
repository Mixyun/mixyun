package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
)

// pressSpace presses Space as a keyboard types it: the key goes down, its
// text comes, and the key goes up.
func pressSpace(s *shell, tt *ui.Tester) {
	tt.KeyPress(0, ui.KeySpace)
	tt.Type(" ")
	tt.KeyRelease(0, ui.KeySpace)
	s.drain()
	tt.Frame()
}

// spacePlays presses Space, and fails the test unless the player goes
// from playing to paused, or back.
func spacePlays(t *testing.T, s *shell, tt *ui.Tester, after string) {
	t.Helper()
	was := s.p.State().Playing
	pressSpace(s, tt)
	for deadline := time.Now().Add(5 * time.Second); s.p.State().Playing == was; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("Space after %s didn't play or pause", after)
		}
		s.drain()
	}
	tt.Frame()
}

// spaceStays presses Space, and fails the test if the player goes from
// playing to paused, or back, in a while.
func spaceStays(t *testing.T, s *shell, tt *ui.Tester, after string) {
	t.Helper()
	was := s.p.State().Playing
	pressSpace(s, tt)
	for deadline := time.Now().Add(300 * time.Millisecond); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		s.drain()
		if s.p.State().Playing != was {
			t.Errorf("Space after %s played or paused", after)
			break
		}
	}
	tt.Frame()
}

// playing is a shell playing the test's tracks.
func playing(t *testing.T) *shell {
	t.Helper()
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	return s
}

// tabTo presses Tab until the element labelled label has the focus, and
// not only something holding it: a container holding other has it then.
func tabTo(t *testing.T, tt *ui.Tester, label, other string) {
	t.Helper()
	for range 150 {
		if tt.Focused(label) && (other == "" || !tt.Focused(other)) {
			return
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	t.Fatalf("Tab doesn't reach %q", label)
}

// TestPointerKeys leaves Space to play or pause after a click on MyGo's
// controls, and to the controls after Tab, and a text field takes it as
// typing.
func TestPointerKeys(t *testing.T) {
	s := playing(t)
	pressed, linked := 0, 0
	on, chosen, segment, field := ui.NewSignal(false), ui.NewSignal("alpha"), ui.NewSignal(0), ui.NewSignal("")
	view := func() {
		c := ui.Current()
		s.st = s.p.State()
		c.SetTheme(&s.lk.theme)
		s.runShortcuts()
		ui.Column().Style(style.Gap(12), style.Padding(16), style.Align(style.Start)).Children(func() {
			s.buttonBase().Style(style.Width(120), style.Height(32)).Label("the button").OnClick(func() {
				pressed++
			})
			s.switchOf(on).Label("the switch")
			s.selectOf(chosen, []string{"alpha", "beta", "gamma"}).Label("the select")
			s.segmented("segments", "the segments", segment, nil, "one", "two", "three")
			s.linkOf("the link", "").OnClick(func() {
				linked++
			})
			ui.TextInput(field).Key("field").Label("the field").Style(style.Width(200))
		})
	}
	tt := ui.NewTester(view, 640, 480)
	tt.Frame()

	click(t, s, tt, "the button")
	spacePlays(t, s, tt, "a click on a button")
	click(t, s, tt, "the switch")
	spacePlays(t, s, tt, "a click on a switch")
	click(t, s, tt, "the select")
	click(t, s, tt, "beta")
	spacePlays(t, s, tt, "choosing in a select")
	click(t, s, tt, "two")
	spacePlays(t, s, tt, "a click on a segment")
	click(t, s, tt, "the link")
	spacePlays(t, s, tt, "a click on a link")
	if pressed != 1 || !on.Get() || chosen.Get() != "beta" || tt.HasText("gamma") || segment.Get() != 1 || linked != 1 {
		t.Errorf("Space acted on what was clicked: button %d, switch %v, select %q (open %v), segment %d, link %d",
			pressed, on.Get(), chosen.Get(), tt.HasText("gamma"), segment.Get(), linked)
	}

	click(t, s, tt, "the field")
	spaceStays(t, s, tt, "a click in a text field")
	if field.Get() != " " {
		t.Errorf("Space typed %q in the text field", field.Get())
	}

	// A focus from Tab keeps Space for what it reached.
	tabTo(t, tt, "the button", "")
	spaceStays(t, s, tt, "Tab to a button")
	tabTo(t, tt, "the switch", "")
	spaceStays(t, s, tt, "Tab to a switch")
	tabTo(t, tt, "the select", "")
	spaceStays(t, s, tt, "Tab to a select")
	if pressed != 2 || on.Get() || !tt.HasText("gamma") {
		t.Errorf("Space after Tab: button %d, switch %v, select open %v", pressed, on.Get(), tt.HasText("gamma"))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// So does a focus whose ring Enter showed.
	click(t, s, tt, "the button")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	spaceStays(t, s, tt, "Enter on a clicked button")
	if pressed != 5 {
		t.Errorf("the button was pressed %d times, not 5", pressed)
	}

	// Play or pause on another key leaves Space to the controls, as MyGo
	// does; on Enter, it takes Enter after a click. A click hides the ring
	// as it moves the focus, from the field.
	s.set.Shortcuts = map[string]string{"player.toggle": "K"}
	s.shortcutsChanged()
	tt.Frame()
	click(t, s, tt, "the field")
	click(t, s, tt, "the button")
	spaceStays(t, s, tt, "a click, with play or pause on K")
	if pressed != 7 {
		t.Errorf("Space doesn't press a clicked button with play or pause on K: pressed %d", pressed)
	}
	s.set.Shortcuts = map[string]string{"player.toggle": "Enter"}
	s.shortcutsChanged()
	tt.Frame()
	click(t, s, tt, "the field")
	click(t, s, tt, "the button")
	was := s.p.State().Playing
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool { return st.Playing != was })
	tt.Frame()
	if pressed != 8 {
		t.Errorf("Enter pressed a clicked button with play or pause on it: pressed %d", pressed)
	}

	// While a shortcut is being recorded, the keys are the shortcut's.
	s.set.Shortcuts = nil
	s.shortcutsChanged()
	s.setSettingsRecording("player.mute")
	tt.Frame()
	click(t, s, tt, "the field")
	click(t, s, tt, "the button")
	spaceStays(t, s, tt, "a click while recording")
	if pressed != 10 {
		t.Errorf("Space while recording didn't reach the button: pressed %d", pressed)
	}
}

// TestSpaceAfterClicks plays or pauses with Space after a click on the
// window's controls, unless a text field has the keyboard.
func TestSpaceAfterClicks(t *testing.T) {
	t.Run("jump back in", func(t *testing.T) {
		s := playing(t)
		tt := testerOf(t, s, 1600, 1000)
		// The previous queue can still be playing while the tile starts its own.
		previous := s.p.State().Queue[0].UID
		click(t, s, tt, "Play "+testTracks[0].Title+" again")
		s.settle(t, func(st player.State) bool { return st.Playing && len(st.Queue) == 1 && st.Queue[0].UID != previous })
		s.p.Seek(42 * time.Second)
		s.settle(t, func(st player.State) bool { return st.Position >= 42*time.Second })
		tt.Frame()
		spacePlays(t, s, tt, "a click on jump back in")
		if st := s.p.State(); st.Playing || st.Position < 42*time.Second {
			t.Errorf("Space played the tile again: playing %v at %v", st.Playing, st.Position)
		}
	})
	t.Run("pivot", func(t *testing.T) {
		s := playing(t)
		tt := testerOf(t, s, 1600, 1000)
		click(t, s, tt, "yours")
		spacePlays(t, s, tt, "a click on a pivot")
	})
	t.Run("back to a tile", func(t *testing.T) {
		s := playing(t)
		tt := testerOf(t, s, 1600, 1000)
		for _, back := range []func(){
			func() { click(t, s, tt, "Back") },
			func() { tt.Key(0, ui.KeyBack); tt.Frame() },
		} {
			click(t, s, tt, "Liked songs")
			tt.Advance(time.Second)
			back()
			tt.Advance(time.Second)
			spacePlays(t, s, tt, "going back to the page of a tile clicked")
			tt.Advance(time.Second)
			if got := s.router.Path(); got != "/" {
				t.Errorf("Space went to %q", got)
			}
		}
	})
	t.Run("theme card", func(t *testing.T) {
		s := playing(t)
		tt := testerOf(t, s, 1600, 1400)
		show(s, tt, "/marketplace/themes")
		click(t, s, tt, "Aurora")
		spacePlays(t, s, tt, "a click on a theme")
	})
	t.Run("now playing", func(t *testing.T) {
		// The sidebar's tile shows where the sidebar has room for it, as
		// in a window 1000 tall but not 700; the player bar's artwork,
		// labelled as it, in any.
		for _, h := range []int{1000, 700} {
			s := playing(t)
			tt := testerOf(t, s, 1280, h)
			click(t, s, tt, "Open now playing")
			tt.Advance(time.Second)
			spacePlays(t, s, tt, "a click on what plays")
		}
	})
	t.Run("stats table", func(t *testing.T) {
		s := playing(t)
		if err := s.svc.Collection.RecordPlay(testTracks[0]); err != nil {
			t.Fatal(err)
		}
		tt := testerOf(t, s, 1280, 1600)
		show(s, tt, "/stats")
		click(t, s, tt, "show as a table")
		tt.Advance(time.Second)
		spacePlays(t, s, tt, "a click on show as a table")
		if !s.statsTable {
			t.Error("Space closed the table")
		}
	})
}

// TestSpaceAfterSearch takes the keyboard from a search with a click on
// the player's buttons or a track's, for Space to play or pause, and the
// one-key shortcuts, as M mutes.
func TestSpaceAfterSearch(t *testing.T) {
	s := playing(t)
	s.loads["search:lua"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		YouTube: media.SearchResults{Tracks: testTracks[:3]}}}
	tt := testerOf(t, s, 1600, 1000)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("lua")
	tt.Key(0, ui.KeyEnter)
	s.drain()
	tt.Frame()
	tt.Advance(time.Second)
	click(t, s, tt, "Pause")
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	spacePlays(t, s, tt, "searching, then a click on Pause")
	if s.query != "lua" {
		t.Errorf("Space went into the search box: %q", s.query)
	}

	s = playing(t)
	for _, tr := range testTracks[:3] {
		if err := s.svc.Collection.SetLiked(context.Background(), tr, true); err != nil {
			t.Fatal(err)
		}
	}
	tt = testerOf(t, s, 1600, 1000)
	show(s, tt, "/library/liked")
	if err := tt.Click("Search this list"); err != nil {
		t.Fatal(err)
	}
	tt.Type("m")
	tt.Frame()
	click(t, s, tt, "Pause "+testTracks[0].Title)
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt.Frame()
	spacePlays(t, s, tt, "searching a list, then a click on a track's Pause")
	tt.KeyPress(0, ui.KeyM)
	tt.Type("m")
	tt.KeyRelease(0, ui.KeyM)
	s.settle(t, func(st player.State) bool { return st.Muted })
	if q := s.tools["liked"].query; q != "m" {
		t.Errorf("the keys went into the list's search: %q", q)
	}
}

// TestSpaceAfterTab leaves Space to a tile Tab reached, which opens it.
func TestSpaceAfterTab(t *testing.T) {
	s := playing(t)
	tt := testerOf(t, s, 1600, 1000)
	tabTo(t, tt, "Liked songs", "jump back in")
	spaceStays(t, s, tt, "Tab to a tile")
	tt.Advance(time.Second)
	if got := s.router.Path(); got != "/library/liked" {
		t.Errorf("Space on the tile Tab reached went to %q", got)
	}
}

// TestTabAfterClick goes on from what was clicked: from a sidebar entry to
// the next.
func TestTabAfterClick(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	click(t, s, tt, "library")
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("record wall") {
		t.Error("Tab after a click on library doesn't go on to the record wall")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("stats") {
		t.Error("Tab from the record wall doesn't go on to stats")
	}
}

// TestMiniSpace leaves the mini player's buttons out of Space's way, as
// the mini player runs no shortcuts (#38).
func TestMiniSpace(t *testing.T) {
	s := playing(t)
	main := testerOf(t, s, 1280, 820)
	mini := ui.NewTester(s.miniView, 420, 132)
	mini.Frame()
	click(t, s, mini, "Next")
	s.settle(t, func(st player.State) bool { return st.Index == 1 })
	main.Frame()
	mini.Frame()
	spaceStays(t, s, mini, "a click on the mini player's Next")
	if i := s.p.State().Index; i != 1 {
		t.Errorf("Space in the mini player went to track %d", i)
	}
}

// TestRecordSpace records Space as a shortcut after a click on change.
func TestRecordSpace(t *testing.T) {
	s := playing(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/shortcuts")
	click(t, s, tt, "change the shortcut of Mute")
	pressSpace(s, tt)
	if s.set.Shortcuts["player.mute"] != "Space" || s.set.Shortcuts["player.toggle"] != "" {
		t.Errorf("Space wasn't recorded: %v", s.set.Shortcuts)
	}
}

// TestControlsLeaveSpace keeps the window's controls built on pointerKeys:
// MyGo's own controls would take Space after a
// click, and buttons keeping the focus where it was would leave it in the
// search box. The palette's rows and the dialogs' buttons are in dialogs,
// where the window's shortcuts wait; the sliders keep the focus for their
// arrows (#38), and the mini player runs no shortcuts.
func TestControlsLeaveSpace(t *testing.T) {
	raw := regexp.MustCompile(`ui\.(ButtonBase|Switch|Select|Link|ColorWell|SegmentedBase|CollapsibleBase|Collapsible)\(`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			at := name + ":" + count(i+1)
			switch {
			case raw.MatchString(line) && !allowedRaw(name, line):
				t.Errorf("%s builds a control without pointerKeys: %s", at, strings.TrimSpace(line))
			case strings.Contains(line, ".KeepFocus()") && name != "mini.go" && !strings.Contains(line, "ui.Slider(") &&
				!strings.Contains(line, "ui.StepSlider(") && !strings.Contains(line, "s.seekSlider(") && !strings.Contains(line, "s.volumeSlider("):
				t.Errorf("%s keeps the focus off a control: %s", at, strings.TrimSpace(line))
			}
		}
	}
}

// allowedRaw tells the lines that may build MyGo's controls as they come.
func allowedRaw(name, line string) bool {
	switch {
	case strings.Contains(line, "s.pointerKeys(ui."):
		return true
	case name == "widgets.go" && strings.Contains(line, "s.styledButton(ui.ButtonBase("):
		return true
	case name == "widgets.go" && strings.Contains(line, "ui.SegmentedBase("):
		return true
	case name == "stats.go" && strings.Contains(line, "ui.CollapsibleBase("):
		return true
	case name == "commands.go" && strings.Contains(line, `ui.ButtonBase().Key("palette-"+cmd.id)`):
		return true
	}
	return false
}
