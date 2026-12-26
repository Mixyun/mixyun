package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// feels records the haptics played, as a phone would play them.
func feels(t *testing.T, phone bool) *[]string {
	t.Helper()
	var played []string
	wasFeel, wasPhone := feel, onPhone
	feel = func(kind string) { played = append(played, kind) }
	onPhone = phone
	t.Cleanup(func() { feel, onPhone = wasFeel, wasPhone })
	return &played
}

// TestHaptics ticks under the finger on a phone (#910): as a track is
// liked and no longer.
func TestHaptics(t *testing.T) {
	played := feels(t, true)
	s := newTestShell(t)
	s.setLiked(testTracks[0], true)
	eventually(t, s, "the like", func() bool { return s.a.IsLiked(testTracks[0].ID) })
	s.setLiked(testTracks[0], false)
	eventually(t, s, "the unlike", func() bool { return !s.a.IsLiked(testTracks[0].ID) })
	s.drain()
	want := []string{feelLight, feelSelection}
	if !slices.Equal(*played, want) {
		t.Errorf("played %q, want %q", *played, want)
	}
}

// TestNoHapticsOnComputers plays nothing on a computer.
func TestNoHapticsOnComputers(t *testing.T) {
	played := feels(t, false)
	s := newTestShell(t)
	s.setLiked(testTracks[0], true)
	// The library writes the like beside the main thread: it lands before
	// the test's folder goes.
	eventually(t, s, "the like", func() bool { return s.a.IsLiked(testTracks[0].ID) })
	s.drain()
	if len(*played) != 0 {
		t.Errorf("a computer played %q", *played)
	}
}

// TestQueueDragTicks ticks as a row of the queue drops in its new place,
// on a tablet's wide window.
func TestQueueDragTicks(t *testing.T) {
	played := feels(t, true)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	from, ok := tt.Find(testTracks[4].Title)
	to, ok2 := tt.Find(testTracks[1].Title)
	if !ok || !ok2 {
		t.Fatalf("the queue doesn't list the tracks: %q", tt.Texts())
	}
	tt.Press(ui.Point{X: from.X + 4, Y: from.Y + 4}, 0)
	for step := float32(1); step <= 8; step++ {
		tt.MoveTo(ui.Point{X: from.X + 4, Y: from.Y + 4 + (to.Y-from.Y)*step/8})
		tt.Frame()
	}
	tt.Release(ui.Point{X: to.X + 4, Y: to.Y + 4})
	tt.Frame()
	s.settle(t, func(st player.State) bool { return st.Queue[1].Track.ID == testTracks[4].ID })
	if !slices.Equal(*played, []string{feelSelection}) {
		t.Errorf("the drop played %q", *played)
	}
}

// TestHapticsSettingToggle turns phone haptic feedback off and back on in
// Settings › Appearance, silencing tabs and likes while off.
func TestHapticsSettingToggle(t *testing.T) {
	played := feels(t, true)
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 2000)
	show(s, tt, settingsPath("appearance", ""))
	if !s.set.Haptics {
		t.Fatal("Haptics should default to true")
	}
	toggleHaptics := func() {
		t.Helper()
		r, ok := tt.Find(locales.AppearanceHapticsTitle())
		if !ok {
			t.Fatalf("no Haptic feedback row in %q", tt.Texts())
		}
		tap(s, tt, 390-40, r.Y+r.H/2)
	}
	// Turning Haptics off in Settings saves the preference and stops haptics.
	toggleHaptics()
	if s.svc.Preferences.Get().Haptics {
		t.Fatal("tapping Haptic feedback switch did not disable it")
	}
	*played = nil
	tapTab(s, tt, 390, 2000, 0, 2)
	s.setLiked(testTracks[0], true)
	eventually(t, s, "the like with haptics off", func() bool { return s.a.IsLiked(testTracks[0].ID) })
	s.drain()
	if len(*played) != 0 {
		t.Errorf("with Haptics off, played %q", *played)
	}
	// Turning Haptics back on ticks immediately and re-enables tab ticks.
	show(s, tt, settingsPath("appearance", ""))
	toggleHaptics()
	if !s.svc.Preferences.Get().Haptics {
		t.Fatal("tapping Haptic feedback switch did not re-enable it")
	}
	if !slices.Equal(*played, []string{feelLight}) {
		t.Errorf("turning Haptics on played %q, want [%s]", *played, feelLight)
	}
	*played = nil
	tapTab(s, tt, 390, 2000, 0, 1)
	if !slices.Equal(*played, []string{feelSelection}) {
		t.Errorf("tab tap with Haptics on played %q, want [%s]", *played, feelSelection)
	}
}
