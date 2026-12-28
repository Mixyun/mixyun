package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lyricsSourceNames are the sources of lyrics in their own order, as
// their rows name them.
var lyricsSourceNames = []string{"Better Lyrics", "Unison", "LRCLIB", "YouTube Music", "YouTube captions"}

// lyricsSourcesShell shows Settings › Playback with the sources of lyrics
// in view.
func lyricsSourcesShell(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/settings/lyrics")
	if !reveal(tt, "Better Lyrics, on") || !reveal(tt, "YouTube captions, on") {
		t.Fatalf("Settings › Playback lists no sources of lyrics: %q", tt.Texts())
	}
	return s, tt
}

// sourceRowOrder returns the sources of lyrics as their rows show, from
// the top down, each with ", off" after it when it's off.
func sourceRowOrder(tt *ui.Tester) []string {
	var labels []string
	for _, name := range lyricsSourceNames {
		labels = append(labels, name+", on", name+", off")
	}
	return byTop(tt, labels, func(l string) string { return l })
}

// keptSources returns the keys of the sources of lyrics as settings.json
// keeps them, in their order.
func keptSources(s *shell) []string {
	var keys []string
	for _, src := range s.svc.Preferences.Get().SourceOrder() {
		k := src.Key
		if src.Off {
			k += " off"
		}
		keys = append(keys, k)
	}
	return keys
}

// dragSourceRow drags the grip handle of the row labelled from onto the row
// labelled onto.
func dragSourceRow(t *testing.T, s *shell, tt *ui.Tester, from, onto string) {
	t.Helper()
	a, ok := tt.Find(from)
	b, ok2 := tt.Find(onto)
	if !ok || !ok2 {
		t.Fatalf("no rows %q and %q: %q", from, onto, tt.Texts())
	}
	x := a.X + gripDragWidth/2
	tt.Press(ui.Point{X: x, Y: a.Y + a.H/2}, 0)
	for step := float32(1); step <= 8; step++ {
		tt.MoveTo(ui.Point{X: x, Y: a.Y + a.H/2 + (b.Y-a.Y)*step/8})
		tt.Frame()
	}
	tt.Release(ui.Point{X: x, Y: b.Y + b.H/2})
	s.drain()
	tt.Frame()
}

// clickSwitch clicks the switch named name.
func clickSwitch(t *testing.T, s *shell, tt *ui.Tester, name string) {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleSwitch, name)
	if !ok {
		t.Fatalf("no switch %q: %q", name, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
	s.drain()
	tt.Frame()
}

// TestLyricsSourcesRows lists the sources of lyrics in their own order,
// each with what it gets, moves one by dragging it onto another, and
// keeps the order in settings.json; reset to default puts it back.
func TestLyricsSourcesRows(t *testing.T) {
	s, tt := lyricsSourcesShell(t)
	s.settingsHelp().Set(true)
	tt.Frame()
	want := []string{"Better Lyrics, on", "Unison, on", "LRCLIB, on", "YouTube Music, on", "YouTube captions, on"}
	if got := sourceRowOrder(tt); !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if !tt.HasText(lyricsSourceText()[settings.LyricsCaptions].sent) || !tt.HasText(lyricsSourcesAbout()) {
		t.Errorf("the rows don't say what each source gets: %q", tt.Texts())
	}
	if info, ok := tt.AccessNamed("reset to default"); !ok || !info.Disabled {
		t.Errorf("reset to default, of the sources as they come: %+v, %v", info, ok)
	}
	dragSourceRow(t, s, tt, "LRCLIB, on", "Better Lyrics, on")
	want = []string{"LRCLIB, on", "Better Lyrics, on", "Unison, on", "YouTube Music, on", "YouTube captions, on"}
	if got := sourceRowOrder(tt); !slices.Equal(got, want) {
		t.Errorf("dragged up, rows %q, want %q", got, want)
	}
	if got, want := keptSources(s), []string{"lrclib", "betterlyrics", "unison", "youtube", "captions"}; !slices.Equal(got, want) {
		t.Errorf("settings.json keeps %q, want %q", got, want)
	}
	click(t, s, tt, "reset to default")
	if got := s.svc.Preferences.Get().LyricsSources; len(got) != 0 {
		t.Errorf("reset keeps %+v", got)
	}
}

// TestLyricsSourcesKeys moves the source whose row has the focus with
// Alt+Down and Alt+Up, which keeps the focus on it as it moves.
func TestLyricsSourcesKeys(t *testing.T) {
	s, tt := lyricsSourcesShell(t)
	row := "Unison, on"
	click(t, s, tt, row)
	press := func(key ui.Key) {
		tt.Key(ui.Alt, key)
		s.drain()
		tt.Frame()
		tt.Frame()
	}
	press(ui.KeyDown)
	press(ui.KeyDown)
	if got, want := keptSources(s), []string{"betterlyrics", "lrclib", "youtube", "unison", "captions"}; !slices.Equal(got, want) {
		t.Errorf("after Alt+Down twice, settings.json keeps %q, want %q", got, want)
	}
	if info, _ := tt.AccessNamed(row); !info.Focused {
		t.Error("the focus didn't follow the source down")
	}
	press(ui.KeyUp)
	if got, want := keptSources(s), []string{"betterlyrics", "lrclib", "unison", "youtube", "captions"}; !slices.Equal(got, want) {
		t.Errorf("after Alt+Up, settings.json keeps %q, want %q", got, want)
	}
}

// TestLyricsSourcesSwitches switches sources off, and keeps the last one
// on from being switched off.
func TestLyricsSourcesSwitches(t *testing.T) {
	s, tt := lyricsSourcesShell(t)
	for _, name := range lyricsSourceNames[1:] {
		clickSwitch(t, s, tt, name)
	}
	if got, want := keptSources(s), []string{"betterlyrics", "unison off", "lrclib off", "youtube off", "captions off"}; !slices.Equal(got, want) {
		t.Fatalf("settings.json keeps %q, want %q", got, want)
	}
	last := "Better Lyrics, the last source on"
	if info, ok := tt.AccessByRole(ui.RoleSwitch, last); !ok || !info.Disabled || !info.Checked {
		t.Fatalf("the last source's switch: %+v, %v", info, ok)
	}
	clickSwitch(t, s, tt, last)
	if got := keptSources(s); got[0] != "betterlyrics" {
		t.Errorf("the last source on switched off: %q", got)
	}
	if got := sourceRowOrder(tt); len(got) != 5 || got[1] != "Unison, off" {
		t.Errorf("rows %q", got)
	}
}

// TestLyricsPreferWordsRow turns word-by-word lyrics first on, off at
// first, and finds the row by a search for "karaoke".
func TestLyricsPreferWordsRow(t *testing.T) {
	s, tt := lyricsSourcesShell(t)
	if s.svc.Preferences.Get().LyricsPreferWords {
		t.Fatal("on at first")
	}
	clickSwitch(t, s, tt, "Prefer word-by-word lyrics")
	if !s.svc.Preferences.Get().LyricsPreferWords {
		t.Error("the switch didn't save lyricsPreferWords")
	}
	for _, q := range []string{"karaoke", "lyrics sources", "LRCLIB", "caption language"} {
		show(s, tt, settingsPath("", q))
		if !tt.HasText("Prefer word-by-word lyrics") && !tt.HasText("Lyrics sources") && !tt.HasText("Caption language") {
			t.Errorf("searching %q finds none of the rows: %q", q, tt.Texts())
		}
	}
}

// TestLyricsSourcesLookAgain looks the lyrics of the track that plays up
// again once the sources change.
func TestLyricsSourcesLookAgain(t *testing.T) {
	s, tt := lyricsSourcesShell(t)
	key := "lyrics:" + testTracks[0].ID
	kept := &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Source: "Unison", Lines: []lyrics.Line{{Text: "Paper kites"}}}}
	s.loads[key] = kept
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	clickSwitch(t, s, tt, "Unison")
	if l, ok := s.loads[key]; ok && l == any(kept) {
		t.Error("the lyrics kept of the track that plays stay")
	}
}

// TestLyricsSourcesDragOnlyFromGrip verifies that dragging or swiping over the
// text area of a lyrics source row does not start a reorder (and scrolls the
// page on touch screens), while dragging its left grip handle reorders it.
func TestLyricsSourcesDragOnlyFromGrip(t *testing.T) {
	s, tt := lyricsSourcesShell(t)
	want := []string{"Better Lyrics, on", "Unison, on", "LRCLIB, on", "YouTube Music, on", "YouTube captions, on"}
	a, ok := tt.Find("LRCLIB, on")
	b, ok2 := tt.Find("Better Lyrics, on")
	if !ok || !ok2 {
		t.Fatalf("no source rows: %q", tt.Texts())
	}
	for _, x := range []float32{a.X + gripDragWidth + 6, a.X + a.W/2} {
		tt.Press(ui.Point{X: x, Y: a.Y + a.H/2}, 0)
		for step := float32(1); step <= 8; step++ {
			tt.MoveTo(ui.Point{X: x, Y: a.Y + a.H/2 + (b.Y-a.Y)*step/8})
			tt.Frame()
		}
		tt.Release(ui.Point{X: x, Y: b.Y + b.H/2})
		s.drain()
		tt.Frame()
		if got := sourceRowOrder(tt); !slices.Equal(got, want) {
			t.Fatalf("dragging row text at x=%v reordered rows to %q, want %q", x, got, want)
		}
	}

	// On a phone, swiping vertically over the row's text scrolls the settings
	// page instead of grabbing the row, while dragging the grip handle reorders.
	const w, h = 360, 800
	asDevice(t, "android", w, h)
	ps := newTestShell(t)
	pt := testerOf(t, ps, w, h)
	show(ps, pt, "/settings/lyrics")
	if !reveal(pt, "LRCLIB, on") {
		t.Fatalf("no LRCLIB row on phone: %q", pt.Texts())
	}
	// Scroll a bit further so Better Lyrics, Unison and LRCLIB all sit well
	// above the floating bottom bars.
	pt.Scroll(ui.Point{X: w / 2, Y: 200}, 0, 120)
	pt.Frame()
	row, ok := pt.Find("LRCLIB, on")
	if !ok {
		t.Fatalf("no LRCLIB row on phone: %q", pt.Texts())
	}
	if row.Y < 48 || row.Y+row.H > float32(h)-phoneFoot {
		t.Fatalf("LRCLIB row at %v is not inside the visible phone viewport", row)
	}
	scrollBefore := ps.here.scroll.Y()
	xText := row.X + gripDragWidth + 6
	pt.FingerDown(ui.Point{X: xText, Y: row.Y + row.H/2})
	for step := float32(1); step <= 8; step++ {
		pt.FingerMove(ui.Point{X: xText, Y: row.Y + row.H/2 - 18*step})
		pt.Frame()
	}
	pt.Advance(300 * time.Millisecond)
	pt.FingerUp(ui.Point{X: xText, Y: row.Y + row.H/2 - 144})
	ps.drain()
	pt.Frame()
	if got := sourceRowOrder(pt); !slices.Equal(got, want) {
		t.Errorf("finger swipe on row text reordered rows to %q, want %q", got, want)
	}
	if ps.here.scroll.Y() <= scrollBefore {
		t.Errorf("finger swipe on row text did not scroll page: scroll.Y %v -> %v", scrollBefore, ps.here.scroll.Y())
	}

	// Scroll back so Better Lyrics and LRCLIB are both cleanly in view, then
	// drag LRCLIB's left grip handle onto Better Lyrics with a finger.
	current, ok := pt.Find("LRCLIB, on")
	if !ok {
		t.Fatal("source disappeared during the swipe")
	}
	pt.Scroll(ui.Point{X: w / 2, Y: 200}, 0, current.Y+current.H/2-h/2)
	pt.Frame()
	from, ok := pt.Find("LRCLIB, on")
	onto, ok2 := pt.Find("Better Lyrics, on")
	if !ok || !ok2 {
		t.Fatalf("rows not visible for grip drag: %q", pt.Texts())
	}
	if onto.Y < 48 || from.Y+from.H > float32(h)-phoneFoot {
		t.Fatalf("rows %v -> %v outside visible viewport", from, onto)
	}
	xGrip := from.X + gripDragWidth/2
	pt.FingerDown(ui.Point{X: xGrip, Y: from.Y + from.H/2})
	for step := float32(1); step <= 8; step++ {
		pt.FingerMove(ui.Point{X: xGrip, Y: from.Y + from.H/2 + (onto.Y+onto.H/2-(from.Y+from.H/2))*step/8})
		pt.Frame()
	}
	pt.FingerUp(ui.Point{X: xGrip, Y: onto.Y + onto.H/2})
	ps.drain()
	pt.Frame()
	wantReordered := []string{"lrclib", "betterlyrics", "unison", "youtube", "captions"}
	if got := keptSources(ps); !slices.Equal(got, wantReordered) {
		t.Errorf("finger drag on grip kept %q, want %q", got, wantReordered)
	}
}
