package playbackui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

func TestPlaybackBarComponent(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	a, b := track("a", "Alpha"), track("b", "Beta")
	h.playTracks([]media.Track{a, b}, 0, d)

	mounts := 0
	view := func() {
		mounts++
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			PlaybackBar(m, BarOptions{})
		})
	}
	tt := ui.NewTester(view, 560, 160)
	if mounts != 1 {
		t.Fatalf("view mounted %d times, want 1", mounts)
	}
	if !tt.HasText("Alpha") {
		t.Fatalf("initial texts = %v, want track title Alpha", tt.Texts())
	}
	if !tt.HasExactText("Pause") {
		t.Fatalf("initial texts = %v, want Pause label", tt.Texts())
	}
	if !tt.HasText("3:00") {
		t.Fatalf("initial texts = %v, want track length 3:00", tt.Texts())
	}

	// Progress updates only the time binding: no elements are made again
	// and the component stays mounted once.
	before := tt.Stats()
	p.Time(42*time.Second, 180*time.Second)
	h.waitFor("progress 42s", func(s player.State) bool { return s.Position == 42*time.Second })
	d.drain()
	tt.Frame()
	after := tt.Stats()
	if after.Made != before.Made {
		t.Fatalf("progress update created %d nodes, want 0", after.Made-before.Made)
	}
	if mounts != 1 {
		t.Fatalf("progress update mounted component %d times, want 1", mounts)
	}
	if !tt.HasText("0:42") || tt.HasText("0:00") {
		t.Fatalf("texts after progress = %v, want 0:42 and no 0:00", tt.Texts())
	}

	// Clicking Pause calls the real player's Toggle.
	if err := tt.Click("Pause"); err != nil {
		t.Fatalf("click Pause: %v", err)
	}
	h.waitFor("paused by click", func(s player.State) bool { return !s.Playing })
	d.drain()
	tt.Frame()
	if p.State().Playing {
		t.Fatal("player is still playing after clicking Pause")
	}
	if !tt.HasText("Play") {
		t.Fatalf("texts after pause = %v, want Play", tt.Texts())
	}

	// Keyboard activation: Space on the focused play button resumes the
	// real player.
	if err := tt.Focus("Play"); err != nil {
		t.Fatalf("focus Play: %v", err)
	}
	tt.Key(0, ui.KeySpace)
	h.waitFor("playing by Space", func(s player.State) bool { return s.Playing })
	d.drain()
	tt.Frame()
	if !tt.HasText("Pause") {
		t.Fatalf("texts after Space = %v, want Pause", tt.Texts())
	}

	// Enter on the focused pause button pauses it again.
	if err := tt.Focus("Pause"); err != nil {
		t.Fatalf("focus Pause: %v", err)
	}
	tt.Key(0, ui.KeyEnter)
	h.waitFor("paused by Enter", func(s player.State) bool { return !s.Playing })
	d.drain()
	tt.Frame()
	if !tt.HasText("Play") {
		t.Fatalf("texts after Enter = %v, want Play", tt.Texts())
	}
	// Resume for the next check.
	m.Toggle()
	h.waitFor("playing for next", func(s player.State) bool { return s.Playing })
	d.drain()
	tt.Frame()

	// Metadata update with the same UID updates the title in place.
	updated := a
	updated.Title = "Alpha (Remastered)"
	p.Retagged([]media.Track{updated})
	h.waitFor("retagged title", func(s player.State) bool {
		cur, ok := s.Current()
		return ok && cur.Track.Title == "Alpha (Remastered)"
	})
	before = tt.Stats()
	d.drain()
	tt.Frame()
	after = tt.Stats()
	if after.Made != before.Made {
		t.Fatalf("title update created %d nodes, want 0", after.Made-before.Made)
	}
	if mounts != 1 {
		t.Fatalf("title update mounted component %d times, want 1", mounts)
	}
	if !tt.HasExactText("Alpha (Remastered)") || tt.HasExactText("Alpha") {
		t.Fatalf("texts after retag = %v", tt.Texts())
	}

	// Next switches to the second real queue entry.
	if err := tt.Click("Next"); err != nil {
		t.Fatalf("click Next: %v", err)
	}
	st := h.waitFor("second entry current", func(s player.State) bool { return s.Index == 1 })
	d.drain()
	tt.Frame()
	if cur, ok := st.Current(); !ok || cur.Track.Title != "Beta" {
		t.Fatalf("player current = %+v ok=%v, want Beta", cur, ok)
	}
	if !tt.HasText("Beta") {
		t.Fatalf("texts after Next = %v, want Beta", tt.Texts())
	}
	if mounts != 1 {
		t.Fatalf("track change mounted component %d times, want 1", mounts)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("writes in owned scopes: %v", w)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Fatalf("static effects: %v", e)
	}
}

func TestToggleIconFollowsSignals(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{Tracks: []media.Track{track("a", "Alpha")}, Index: 0})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.waitPending()
	d.drain()
	// Saved queue is paused/unloaded: play icon.
	if got := ToggleIcon(m); got != "play" {
		t.Fatalf("ToggleIcon = %q before play, want play", got)
	}
	h.playTracks([]media.Track{track("a", "Alpha")}, 0, d)
	if got := ToggleIcon(m); got != "pause" {
		t.Fatalf("ToggleIcon = %q while playing, want pause", got)
	}
}

func TestClockFormatting(t *testing.T) {
	if got := Clock(62 * time.Second); got != "1:02" {
		t.Fatalf("Clock(62s) = %q", got)
	}
	if got := ClockLength(213260 * time.Millisecond); got != "3:34" {
		t.Fatalf("ClockLength(213.26s) = %q, want 3:34", got)
	}
}

func TestPlaybackBarWithIcons(t *testing.T) {
	p, h := newTestPlayer(t, player.Saved{})
	d := &queueDispatch{}
	m := newTestModel(t, p, d)
	h.playTracks([]media.Track{track("a", "Alpha")}, 0, d)
	play := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M7 4v16l12-8z"/></svg>`))
	pause := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M7 4v16M17 4v16"/></svg>`))
	icons := map[string]*ui.SVG{"play": play, "pause": pause, "previous": play, "next": play}
	tt := ui.NewTester(func() {
		PlaybackBar(m, BarOptions{Icon: func(name string) *ui.SVG { return icons[name] }})
	}, 560, 160)
	if _, ok := tt.Find("Pause"); !ok {
		t.Fatalf("no accessible Pause button with icons; texts=%v", tt.Texts())
	}
	// The icon variant carries the accessible labels, not visible words.
	if err := tt.Click("Pause"); err != nil {
		t.Fatalf("click icon Pause: %v", err)
	}
	h.waitFor("paused via icon button", func(s player.State) bool { return !s.Playing })
	d.drain()
	tt.Frame()
	if _, ok := tt.Find("Play"); !ok {
		t.Fatalf("no accessible Play label after pause; texts=%v", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}
